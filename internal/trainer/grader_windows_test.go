package trainer

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"sqltrainer/internal/localdb"
)

func TestBCNFAlternatives(t *testing.T) {
	task := Task{Attrs: []string{"a", "b", "c", "d"}, FDs: []FD{
		{[]string{"a"}, []string{"b"}},
		{[]string{"b"}, []string{"a"}},
		{[]string{"c"}, []string{"d"}},
	}, Preserve: true}
	for _, tc := range []struct{ name, answer, diagnostic string }{
		{"первый ключ", "AB(a,b)\nCD(c,d)\nAC(c,a)", ""},
		{"альтернативный ключ", "Facts(c,b); (d,c); Names(b,a)", ""},
		{"потери", "AB(a,b)\nCD(c,d)", "с потерями"},
		{"не НФБК", "Whole(a,b,c,d)", "нарушает НФБК"},
		{"пропущен атрибут", "AB(a,b)\nAC(a,c)", "отсутствуют атрибуты"},
		{"неизвестный атрибут", "ACX(a,c,x)", "Неизвестный"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			msg := checkBCNF(task, tc.answer)
			if (tc.diagnostic == "" && msg != "") || (tc.diagnostic != "" && !strings.Contains(msg, tc.diagnostic)) {
				t.Fatalf("ожидалось %q, получено %q", tc.diagnostic, msg)
			}
		})
	}
	projected := Task{Attrs: []string{"a", "b", "c", "d"}, FDs: []FD{
		{[]string{"a"}, []string{"b"}}, {[]string{"b"}, []string{"c"}},
	}}
	if msg := checkBCNF(projected, "ACD(a,c,d)\nAB(a,b)\nBC(b,c)"); !strings.Contains(msg, "нарушает НФБК") {
		t.Fatal("не обнаружена выведенная зависимость a → c в ACD:", msg)
	}
	preservation := Task{Attrs: []string{"student", "course", "tutor"}, FDs: []FD{
		{[]string{"student", "course"}, []string{"tutor"}}, {[]string{"tutor"}, []string{"course"}},
	}, Preserve: true}
	if msg := checkBCNF(preservation, "TC(tutor,course)\nST(student,tutor)"); !strings.Contains(msg, "не сохраняет зависимость") {
		t.Fatal("не обнаружена потеря зависимости:", msg)
	}
}

func TestPostgreSQLGrading(t *testing.T) {
	if os.Getenv("SQLTRAINER_PG_BIN") == "" {
		t.Skip("укажите SQLTRAINER_PG_BIN для интеграционного теста")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	db, err := localdb.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	g, err := NewGrader(ctx, c, db.AdminURL, db.ReaderURL, db.ReaderPassword)
	if err != nil {
		t.Fatal(err)
	}
	tasks := make(map[string]Task)
	for _, task := range c.Tasks {
		tasks[task.ID] = task
	}
	for _, tc := range []struct {
		name, id, answer string
		correct          bool
		diagnostic       string
	}{
		{"SQL JOIN вместо скалярного подзапроса", "sql-same-city", "-- альтернативный ответ\nSELECT s.supplier_id AS id FROM suppliers s JOIN suppliers ref ON ref.city=s.city WHERE ref.supplier_id=1;", true, ""},
		{"SQL EXISTS вместо IN", "sql-shared-days", "SELECT DISTINCT a.supplier_id FROM supplies a WHERE EXISTS (SELECT 1 FROM supplies b WHERE b.supplier_id=1 AND a.shipped=b.shipped)", true, ""},
		{"SQL EXCEPT вместо NOT EXISTS", "sql-supplier-none", "SELECT supplier_id FROM suppliers EXCEPT SELECT supplier_id FROM supplies", true, ""},
		{"SQL оконная функция и равные лидеры", "sql-students-reports", "WITH counts AS (SELECT student_id, DENSE_RANK() OVER (ORDER BY COUNT(*) DESC) AS r FROM reports GROUP BY student_id) SELECT full_name FROM students JOIN counts USING(student_id) WHERE r=1", true, ""},
		{"SQL жёсткий ответ совпадает только на примере", "sql-same-city", "SELECT supplier_id FROM suppliers WHERE city='Самара'", false, "дополнительном наборе"},
		{"SQL повторяющиеся строки", "sql-shared-products", "SELECT supplier_id FROM supplies WHERE product_id IN (SELECT product_id FROM supplies WHERE supplier_id=1)", false, "повторы"},
		{"SQL строка не равна NULL", "sql-order-not-shipped", "SELECT order_id, product_id FROM items WHERE shipped = NULL", false, "Ожидалось строк"},
		{"SQL неверный порядок", "sql-order-sort", "SELECT DISTINCT country,name FROM customers JOIN orders USING(customer_id) JOIN items USING(order_id) WHERE country IN ('Россия','Латвия') ORDER BY country DESC,name DESC", false, "порядок"},
		{"SQL лишний столбец", "sql-same-city", "SELECT supplier_id, name FROM suppliers", false, "столбцов"},
		{"SQL синтаксис", "sql-same-city", "SELECT FROMM suppliers", false, "PostgreSQL"},
		{"SQL изменение через CTE", "sql-same-city", "WITH x AS (DELETE FROM suppliers RETURNING supplier_id) SELECT * FROM x", false, "только чтение"},
		{"SQL несколько команд", "sql-same-city", "SELECT supplier_id FROM suppliers; SELECT 1", false, "PostgreSQL"},
		{"SQL тайм-аут", "sql-same-city", "SELECT 1 FROM pg_sleep(3)", false, "слишком долго"},
		{"SQL простой запрос после неудач", "sql-same-city", "SELECT supplier_id FROM suppliers WHERE city=(SELECT city FROM suppliers WHERE supplier_id=1)", true, ""},
		{"РА отбор до соединения", "ra-salary", "high := σ[salary > 100](r2); π[project_id](r4 ⋈ (r1 ⋈ high))", true, ""},
		{"РА результат в произвольном порядке атрибутов", "ra-one-school", "pairs := π[subject, school_id](subjects); others := ρ[sid=school_id](pairs); ds := σ[school_id != sid](pairs ⋈ others); pairs − (pairs ⋈ π[subject](ds))", true, ""},
		{"РА альтернативное решение через произведение", "ra-no-school", "π[district](pupils) − π[district](σ[district = school_district](π[district](pupils) × π[school_district](schools)))", true, ""},
		{"РА неподходящие схемы", "ra-no-school", "pupils − schools", false, "наборы имён"},
		{"РА нестрогое сравнение", "ra-salary", "π[project_id](σ[salary >= 100](r1 ⋈ r2) ⋈ r4)", false, "дополнительном наборе"},
		{"РА деление на усечённый список проектов", "ra-every-project", "(π[emp_id, project_id](r4) ÷ π[project_id](σ[project_id = 1](r3))) ∩ π[emp_id](r5)", false, "строк"},
		{"РА другой порядок соединения и сравнения", "ra-home-city", "all_t := π[team_id](events); wrong := π[team_id](σ[city <> home_city](events ⋈ teams)); π[team_name](teams ⋈ (all_t ∩ (all_t − wrong)))", true, ""},
		{"РА неизвестная операция", "ra-salary", "π[project_id](r1 + r4)", false, "Ожидался символ"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			task, ok := tasks[tc.id]
			if !ok {
				t.Fatalf("нет задания %s", tc.id)
			}
			got := g.Check(ctx, task, tc.answer)
			if got.Correct != tc.correct || !strings.Contains(got.Message, tc.diagnostic) {
				t.Fatalf("ожидалось correct=%v и %q, получено %+v", tc.correct, tc.diagnostic, got)
			}
		})
	}
	for _, task := range c.Tasks {
		t.Run("эталон/"+task.ID, func(t *testing.T) {
			if got := g.Check(ctx, task, task.Answer); !got.Correct {
				t.Fatalf("эталон отклонён: %+v", got)
			}
		})
	}
	t.Run("эталоны лабораторных", func(t *testing.T) {
		labCtx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		for number := 2; number <= len(Labs); number++ {
			for variant := 1; variant <= len(LabVariants); variant++ {
				for round := 1; round <= MaxLabRound; round++ {
					sheet, ok := MakeLabSheet(number, variant, round)
					if !ok || len(sheet.Tasks) < 2 {
						t.Fatalf("нет задач: ЛР %d, вариант %d, комплект %d", number, variant, round)
					}
					for _, task := range sheet.Tasks {
						if verdict := g.CheckLab(labCtx, task, task.answer); !verdict.Correct {
							t.Fatalf("ЛР %d/%d/%d %s: %s", number, variant, round, task.ID, verdict.Message)
						}
					}
				}
			}
		}
	})
	t.Run("ошибки в лабораторных", func(t *testing.T) {
		labCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		for _, tc := range []struct {
			lab, task         int
			input, diagnostic string
		}{
			{2, 0, "CREATE TABLE students(id integer PRIMARY KEY,name text NOT NULL); CREATE TABLE sess_inf(id integer PRIMARY KEY,parent_id integer NOT NULL,amount integer NOT NULL DEFAULT 15 CHECK(amount>0));", "Внешний ключ"},
			{3, 0, "UPDATE students SET active=true; DELETE FROM sess_inf; INSERT INTO students VALUES (19,'Новая',true);", "Удалите ровно"},
			{3, 1, "GRANT SELECT ON sess_inf TO lab_reader;", "только на родительскую"},
			{4, 0, "SELECT id,amount FROM sess_inf WHERE amount>=15", "отличается"},
			{4, 0, "SELECT 62,17", "дополнительных данных"},
			{4, 0, "WITH x AS (DELETE FROM sess_inf RETURNING id,amount) SELECT * FROM x", "PostgreSQL"},
			{5, 0, "SELECT p.id,COUNT(*) FROM students p LEFT JOIN sess_inf c ON p.id=c.parent_id GROUP BY p.id", "отличается"},
			{6, 0, "CREATE VIEW active_items AS SELECT id,name,active FROM students WHERE active", "WITH CHECK OPTION"},
			{7, 0, "CREATE FUNCTION f() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NEW; END; $$; CREATE TRIGGER t AFTER INSERT ON students FOR EACH ROW EXECUTE FUNCTION f();", "ровно одна"},
			{7, 0, "COMMIT; SELECT 1", "не входит"},
		} {
			sheet, _ := MakeLabSheet(tc.lab, 1, 1)
			if v := g.CheckLab(labCtx, sheet.Tasks[tc.task], tc.input); v.Correct || !strings.Contains(v.Message, tc.diagnostic) {
				t.Errorf("ЛР %d: ожидается %q, получено %+v", tc.lab, tc.diagnostic, v.Verdict)
			}
		}
	})
}

func TestLabSplit(t *testing.T) {
	commands, err := splitLabSQL("/* heading /* nested; */ ok */ CREATE FUNCTION f() RETURNS text LANGUAGE plpgsql AS $fn$ BEGIN RETURN 'a;b'; END; $fn$; -- ;\n INSERT INTO t VALUES (E'x\\'y;z');")
	if err != nil || len(commands) != 2 || !strings.Contains(commands[0], "'a;b'") {
		t.Fatalf("команды: %q, ошибка: %v", commands, err)
	}
	for _, bad := range []string{"/* unclosed", "SELECT 'unclosed", "CREATE FUNCTION f() AS $tag$ unclosed"} {
		if _, err := splitLabSQL(bad); err == nil {
			t.Fatalf("незакрытая конструкция принята: %q", bad)
		}
	}
}
