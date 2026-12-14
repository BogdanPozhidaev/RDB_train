package trainer

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type QuizQuestion struct {
	ID          string   `json:"id"`
	Text        string   `json:"text"`
	Options     []string `json:"options"`
	Answer      int      `json:"-"`
	Explanation string   `json:"-"`
}

type Lab struct {
	Number int            `json:"number"`
	Title  string         `json:"title"`
	Theory string         `json:"theory"`
	Quiz   []QuizQuestion `json:"quiz"`
}

type LabVariant struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	Parent string `json:"parent"`
	Child  string `json:"child"`
}

type LabTask struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Prompt      string `json:"prompt"`
	Schema      string `json:"schema"`
	lab         int
	ordered     bool
	setup       string
	alternate   string
	answer      string
	explanation string
	probes      []labProbe
}

type LabSheet struct {
	Lab     Lab        `json:"lab"`
	Variant LabVariant `json:"variant"`
	Round   int        `json:"round"`
	Tasks   []LabTask  `json:"tasks"`
}

type labProbe struct {
	command  string
	wantCode string
	message  string
}

func initLabDB(ctx context.Context, admin *pgx.Conn, readerURL, password string) (*pgx.ConnConfig, error) {
	commands := []string{
		"CREATE ROLE sql_lab_runner LOGIN PASSWORD '" + password + "'",
		"CREATE ROLE lab_reader NOLOGIN",
		"GRANT sql_reader TO sql_lab_runner WITH INHERIT FALSE, SET TRUE",
		"CREATE DATABASE trainer_labs",
		"REVOKE ALL ON DATABASE trainer_labs FROM PUBLIC",
		"GRANT CONNECT, CREATE ON DATABASE trainer_labs TO sql_lab_runner",
		"ALTER ROLE sql_lab_runner SET statement_timeout = '900ms'",
		"ALTER ROLE sql_lab_runner SET lock_timeout = '300ms'",
		"ALTER ROLE sql_lab_runner SET idle_in_transaction_session_timeout = '8s'",
		"ALTER ROLE sql_lab_runner SET temp_file_limit = '16MB'",
	}
	for _, command := range commands {
		if _, err := admin.Exec(ctx, command); err != nil {
			return nil, err
		}
	}
	config, err := pgx.ParseConfig(readerURL)
	if err != nil {
		return nil, err
	}
	config.User = "sql_lab_runner"
	config.Database = "trainer_labs"
	config.DefaultQueryExecMode = pgx.QueryExecModeExec
	return config, nil
}

type LabVerdict struct {
	Verdict
	Answer      string `json:"answer,omitempty"`
	Explanation string `json:"explanation,omitempty"`
}

func (g *Grader) CheckLab(ctx context.Context, task LabTask, answer string) LabVerdict {
	if strings.TrimSpace(answer) == "" {
		return LabVerdict{Verdict: Verdict{false, "Введите SQL."}}
	}
	if len(answer) > 8000 {
		return LabVerdict{Verdict: Verdict{false, "Ответ превышает 8 000 байт."}}
	}
	commands, err := splitLabSQL(answer)
	if err != nil {
		return LabVerdict{Verdict: Verdict{false, err.Error()}}
	}
	for _, command := range commands {
		if !labCommand[task.lab].MatchString(command) {
			return LabVerdict{Verdict: Verdict{false, "Эта команда не входит в набор операций текущей лабораторной."}}
		}
	}
	if (task.lab == 4 || task.lab == 5) && len(commands) != 1 {
		return LabVerdict{Verdict: Verdict{false, "Введите один запрос SELECT, при необходимости с WITH."}}
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	select {
	case g.labSlot <- struct{}{}:
		defer func() { <-g.labSlot }()
	case <-ctx.Done():
		return LabVerdict{Verdict: Verdict{false, "Проверка занята. Попробуйте ещё раз."}}
	}
	verdict := g.runLab(ctx, task, commands)
	return LabVerdict{verdict, task.answer, task.explanation}
}

var labCommand = map[int]*regexp.Regexp{
	2: regexp.MustCompile(`(?is)^(create\s+table|alter\s+table|drop\s+table)\b`),
	3: regexp.MustCompile(`(?is)^(insert\s+into|update|delete\s+from|grant\s+select|revoke\s+select|with)\b`),
	4: selectPrefix,
	5: selectPrefix,
	6: regexp.MustCompile(`(?is)^(create\s+(or\s+replace\s+)?view|insert\s+into|update|delete\s+from|with)\b`),
	7: regexp.MustCompile(`(?is)^create\s+(or\s+replace\s+)?(function|trigger)\b`),
}

func (g *Grader) runLab(ctx context.Context, task LabTask, commands []string) Verdict {
	conn, err := pgx.ConnectConfig(ctx, g.labConfig)
	if err != nil {
		return Verdict{false, "Учебная база лабораторных недоступна."}
	}
	defer conn.Close(context.Background())
	tx, err := conn.Begin(ctx)
	if err != nil {
		return Verdict{false, "Не удалось начать проверку."}
	}
	defer tx.Rollback(ctx)
	// The login owns only the objects in this transaction. It has no access to the regular fixtures.
	_, err = tx.Exec(ctx, "CREATE SCHEMA lab_case; SET LOCAL search_path = lab_case; "+task.setup)
	if err != nil {
		return Verdict{false, "Не удалось подготовить учебные данные."}
	}
	if task.lab == 4 || task.lab == 5 {
		if _, err = tx.Exec(ctx, "GRANT USAGE ON SCHEMA lab_case TO sql_reader; GRANT SELECT ON ALL TABLES IN SCHEMA lab_case TO sql_reader"); err != nil {
			return Verdict{false, "Не удалось настроить чтение учебных данных."}
		}
		for i, change := range []string{"", task.alternate} {
			if _, err = tx.Exec(ctx, "RESET ROLE; "+change+" SET LOCAL ROLE sql_reader"); err != nil {
				return Verdict{false, "Не удалось подготовить набор для сравнения."}
			}
			want, err := labQuery(ctx, tx, task.answer, task.ordered)
			if err != nil {
				return Verdict{false, "Не удалось вычислить эталонный результат."}
			}
			got, err := labQuery(ctx, tx, commands[0], task.ordered)
			if err != nil {
				return labError(ctx, err)
			}
			if got.columns != want.columns || !slices.Equal(got.rows, want.rows) {
				if i > 0 {
					return Verdict{false, "Ответ разошёлся на дополнительных данных. Проверьте граничные случаи."}
				}
				return Verdict{false, fmt.Sprintf("Результат отличается. Ожидается строк: %d, столбцов: %d.", len(want.rows), want.columns)}
			}
		}
		return Verdict{true, "Результат выборки совпал на обоих наборах."}
	}
	for i, command := range commands {
		// The extended protocol accepts just one statement, even if a splitter missed a separator.
		if _, err := conn.PgConn().ExecParams(ctx, command, nil, nil, nil, nil).Close(); err != nil {
			v := labError(ctx, err)
			v.Message = fmt.Sprintf("Команда %d. %s", i+1, v.Message)
			return v
		}
	}
	for _, p := range task.probes {
		if err := checkLabProbe(ctx, tx, p); err != nil {
			if ctx.Err() != nil {
				return labError(ctx, err)
			}
			return Verdict{false, p.message}
		}
	}
	return Verdict{true, "Все проверки состояния базы прошли."}
}

func labQuery(ctx context.Context, tx pgx.Tx, query string, ordered bool) (result, error) {
	// Query uses the extended protocol even for commands without parameters.
	rows, err := tx.Query(ctx, query, pgx.QueryExecModeExec)
	if err != nil {
		return result{}, err
	}
	return collectResult(rows, ordered)
}

func checkLabProbe(ctx context.Context, tx pgx.Tx, p labProbe) error {
	if p.wantCode == "bool" {
		var yes bool
		err := tx.QueryRow(ctx, p.command).Scan(&yes)
		if err == nil && !yes {
			return errors.New("expected condition is false")
		}
		return err
	}
	step, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	defer step.Rollback(ctx)
	_, err = step.Exec(ctx, p.command)
	if p.wantCode == "" {
		if err != nil {
			return err
		}
		return step.Commit(ctx)
	}
	var actual *pgconn.PgError
	if errors.As(err, &actual) && actual.Code == p.wantCode {
		return nil
	}
	return errors.New("unexpected SQLSTATE in probe")
}

func labError(ctx context.Context, err error) Verdict {
	var pgErr *pgconn.PgError
	if ctx.Err() != nil {
		return Verdict{false, "Время проверки истекло."}
	}
	if errors.As(err, &pgErr) {
		if pgErr.Code == "57014" {
			return Verdict{false, "Команда выполняется слишком долго."}
		}
		return Verdict{false, "PostgreSQL: " + pgErr.Message}
	}
	return Verdict{false, "Не удалось выполнить команду PostgreSQL."}
}

// SQL statements in the editor may contain dollar-quoted function bodies,
// quoted identifiers, escaped literals and nested block comments.
var labSQLPart = regexp.MustCompile(`(?is)^(?:\s+|--[^\r\n]*|"(?:[^"]|"")*"|E'(?:[^'\\]|''|\\.)*'|'(?:[^']|'')*'|\$[a-z_][a-z0-9_]*\$|\$\$|[a-z_][a-z0-9_$]*)`)

func splitLabSQL(script string) ([]string, error) {
	var commands []string
	var command strings.Builder
	flush := func() {
		s := strings.TrimSpace(command.String())
		if s != "" {
			commands = append(commands, s)
		}
		command.Reset()
	}
	for script != "" {
		if script[0] == ';' {
			flush()
			script = script[1:]
			continue
		}
		if strings.HasPrefix(script, "/*") {
			script = script[2:]
			for level := 1; level > 0; {
				if len(script) < 2 {
					return nil, errors.New("Закройте комментарий /* … */.")
				}
				switch script[:2] {
				case "/*":
					level++
					script = script[2:]
				case "*/":
					level--
					script = script[2:]
				default:
					script = script[1:]
				}
			}
			command.WriteByte(' ')
			continue
		}
		part := labSQLPart.FindString(script)
		if part == "" {
			if script[0] == '\'' || script[0] == '"' {
				return nil, errors.New("Закройте кавычки.")
			}
			command.WriteByte(script[0])
			script = script[1:]
			continue
		}
		script = script[len(part):]
		if strings.HasPrefix(part, "--") {
			command.WriteByte(' ')
			continue
		}
		if part[0] == '$' {
			end := strings.Index(script, part)
			if end < 0 {
				return nil, errors.New("Закройте блок " + part + ".")
			}
			end += len(part)
			command.WriteString(part)
			command.WriteString(script[:end])
			script = script[end:]
			continue
		}
		command.WriteString(part)
	}
	flush()
	if len(commands) == 0 || len(commands) > 12 {
		return nil, errors.New("Введите от одной до двенадцати SQL-команд.")
	}
	return commands, nil
}
