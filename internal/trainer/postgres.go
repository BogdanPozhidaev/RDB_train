package trainer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Grader struct {
	Catalog   Catalog
	config    *pgx.ConnConfig
	labConfig *pgx.ConnConfig
	labSlot   chan struct{}
	slots     chan struct{}
	expected  map[string][]result
}
type Verdict struct {
	Correct bool   `json:"correct"`
	Message string `json:"message"`
}
type result struct {
	columns int
	rows    []string
}

func NewGrader(ctx context.Context, c Catalog, adminURL, readerURL, password string) (*Grader, error) {
	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return nil, err
	}
	defer admin.Close(ctx)
	if !regexp.MustCompile(`^[a-f0-9]{32,64}$`).MatchString(password) {
		return nil, errors.New("invalid reader password")
	}
	_, err = admin.Exec(ctx, "CREATE ROLE sql_reader LOGIN PASSWORD '"+password+"'; "+
		"REVOKE TEMPORARY ON DATABASE postgres FROM PUBLIC; REVOKE CREATE ON SCHEMA public FROM PUBLIC; "+
		"ALTER ROLE sql_reader SET statement_timeout = '900ms'; ALTER ROLE sql_reader SET lock_timeout = '250ms'; "+
		"ALTER ROLE sql_reader SET work_mem = '2MB'; ALTER ROLE sql_reader SET temp_file_limit = '16MB'; "+
		"ALTER ROLE sql_reader SET idle_in_transaction_session_timeout = '4s'")
	if err != nil {
		return nil, err
	}
	labConfig, err := initLabDB(ctx, admin, readerURL, password)
	if err != nil {
		return nil, fmt.Errorf("учебная база лабораторных: %w", err)
	}
	for _, ds := range c.Datasets {
		for i := range len(ds.Variants) + 1 {
			if err := makeFixture(ctx, admin, ds, i); err != nil {
				return nil, fmt.Errorf("%s/%d: %w", ds.ID, i, err)
			}
		}
	}
	config, err := pgx.ParseConfig(readerURL)
	if err != nil {
		return nil, err
	}
	config.DefaultQueryExecMode = pgx.QueryExecModeExec
	g := &Grader{Catalog: c, config: config, labConfig: labConfig, labSlot: make(chan struct{}, 1), slots: make(chan struct{}, 2), expected: make(map[string][]result)}
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)
	for _, task := range c.Tasks {
		if task.Kind == "bcnf" {
			if msg := checkBCNF(task, task.Answer); msg != "" {
				return nil, fmt.Errorf("эталон %s: %s", task.ID, msg)
			}
			continue
		}
		ds, err := g.dataset(task)
		if err != nil {
			return nil, err
		}
		query, err := taskQuery(task, ds, task.Answer)
		if err != nil {
			return nil, fmt.Errorf("эталон %s: %w", task.ID, err)
		}
		for i := range len(ds.Variants) + 1 {
			want, err := execute(ctx, conn, fixtureName(ds.ID, i), query, task.Ordered)
			if err != nil {
				return nil, fmt.Errorf("эталон %s/%d: %w", task.ID, i, err)
			}
			if want.columns != len(task.Output) {
				return nil, fmt.Errorf("эталон %s: неверное число выходных столбцов", task.ID)
			}
			g.expected[task.ID] = append(g.expected[task.ID], want)
		}
	}
	return g, nil
}

func fixtureName(id string, i int) string { return fmt.Sprintf("fixture_%s_%d", id, i) }

func makeFixture(ctx context.Context, conn *pgx.Conn, ds Dataset, variant int) error {
	schema := quote(fixtureName(ds.ID, variant))
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "CREATE SCHEMA "+schema+"; GRANT USAGE ON SCHEMA "+schema+" TO sql_reader"); err != nil {
		return err
	}
	for j, t := range ds.Tables {
		declarations := make([]string, len(t.Columns))
		params := make([]string, len(t.Columns))
		for i, c := range t.Columns {
			declarations[i] = quote(c.Name) + " " + c.Type
			params[i] = fmt.Sprintf("$%d", i+1)
		}
		table := schema + "." + quote(t.Name)
		if _, err := tx.Exec(ctx, "CREATE TABLE "+table+" ("+strings.Join(declarations, ",")+
			"); GRANT SELECT ON "+table+" TO sql_reader"); err != nil {
			return err
		}
		rows := t.Rows
		if variant > 0 && ds.Variants[variant-1][j] != nil {
			rows = ds.Variants[variant-1][j]
		}
		for _, row := range rows {
			// Text parameters let PostgreSQL parse the fixture values using column types.
			args := make([]any, 1+len(row))
			args[0] = pgx.QueryExecModeExec
			for i, val := range row {
				if val != nil {
					args[i+1] = fmt.Sprint(val)
				}
			}
			if _, err := tx.Exec(ctx, "INSERT INTO "+table+" VALUES ("+strings.Join(params, ",")+")", args...); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

func (g *Grader) dataset(task Task) (Dataset, error) {
	for _, ds := range g.Catalog.Datasets {
		if ds.ID == task.Dataset {
			return ds, nil
		}
	}
	return Dataset{}, fmt.Errorf("набор данных %q отсутствует", task.Dataset)
}

func (g *Grader) Check(ctx context.Context, task Task, answer string) Verdict {
	if strings.TrimSpace(answer) == "" {
		return Verdict{false, "Введите ответ."}
	}
	if len(answer) > 8000 {
		return Verdict{false, "Ответ слишком длинный. Максимум — 8 000 байт."}
	}
	if task.Kind == "bcnf" {
		if msg := checkBCNF(task, answer); msg != "" {
			return Verdict{false, msg}
		}
		return Verdict{true, "Декомпозиция в НФБК, соединение без потерь."}
	}
	ds, err := g.dataset(task)
	if err != nil {
		return Verdict{false, "Учебный набор данных недоступен."}
	}
	query, err := taskQuery(task, ds, answer)
	if err != nil {
		return Verdict{false, err.Error()}
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	select {
	case g.slots <- struct{}{}:
		defer func() { <-g.slots }()
	case <-ctx.Done():
		return Verdict{false, "Проверка занята. Попробуйте ещё раз."}
	}
	conn, err := pgx.ConnectConfig(ctx, g.config)
	if err != nil {
		return Verdict{false, "Не удалось подключиться к учебной базе."}
	}
	defer conn.Close(context.Background())
	for i, want := range g.expected[task.ID] {
		got, err := execute(ctx, conn, fixtureName(ds.ID, i), query, task.Ordered)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				switch pgErr.Code {
				case "57014":
					return Verdict{false, "Запрос выполняется слишком долго."}
				case "25006", "42501":
					return Verdict{false, "Доступно только чтение учебных таблиц."}
				default:
					return Verdict{false, "PostgreSQL: " + pgErr.Message}
				}
			}
			if ctx.Err() != nil {
				return Verdict{false, "Время проверки истекло."}
			}
			return Verdict{false, err.Error()}
		}
		if got.columns != want.columns {
			return Verdict{false, fmt.Sprintf("Ожидалось столбцов: %d. Получено: %d.", want.columns, got.columns)}
		}
		if !slices.Equal(got.rows, want.rows) {
			if i > 0 {
				return Verdict{false, "Ответ совпал на предыдущих данных, но разошёлся на дополнительном наборе. Проверьте граничные случаи."}
			}
			if len(got.rows) != len(want.rows) {
				return Verdict{false, fmt.Sprintf("Ожидалось строк: %d. Получено: %d. Проверьте условия и повторы.", len(want.rows), len(got.rows))}
			}
			if task.Ordered {
				return Verdict{false, "Отличаются значения или порядок строк. Проверьте также ORDER BY."}
			}
			return Verdict{false, "Значения в результате отличаются от ожидаемых."}
		}
	}
	return Verdict{true, "Результат совпал на всех учебных наборах."}
}

func taskQuery(task Task, ds Dataset, answer string) (string, error) {
	if task.Kind == "ra" {
		return compileRA(answer, ds, task.Output)
	}
	if !selectPrefix.MatchString(answer) {
		return "", errors.New("Введите один запрос SELECT, при необходимости с WITH.")
	}
	return answer, nil
}

var selectPrefix = regexp.MustCompile(`(?is)^(?:\s|--[^\r\n]*(?:\r?\n|$)|/\*.*?\*/|\()*(?:select|with)\b`)

func execute(ctx context.Context, conn *pgx.Conn, schema, query string, ordered bool) (result, error) {
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return result{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL search_path = "+quote(schema)); err != nil {
		return result{}, err
	}
	rows, err := tx.Query(ctx, query)
	if err != nil {
		return result{}, err
	}
	return collectResult(rows, ordered)
}

func collectResult(rows pgx.Rows, ordered bool) (result, error) {
	defer rows.Close()
	fields := rows.FieldDescriptions()
	res := result{columns: len(fields)}
	for rows.Next() {
		if len(res.rows) >= 3000 {
			// The server timeout bounds further work if the driver must consume more rows.
			return result{}, errors.New("Запрос вернул слишком много строк.")
		}
		values := make([]any, len(fields))
		for i, b := range rows.RawValues() {
			if b == nil {
				continue
			}
			val := string(b)
			switch fields[i].DataTypeOID {
			case 20, 21, 23, 26, 700, 701, 1700:
				if n, ok := new(big.Rat).SetString(val); ok {
					val = n.RatString()
				}
				values[i] = [2]string{"number", val}
			case 16:
				values[i] = [2]string{"bool", val}
			default:
				values[i] = val
			}
		}
		b, err := json.Marshal(values)
		if err != nil {
			return result{}, err
		}
		res.rows = append(res.rows, string(b))
	}
	if err := rows.Err(); err != nil {
		return result{}, err
	}
	if !ordered {
		slices.Sort(res.rows)
	}
	return res, nil
}
