package trainer

import (
	"fmt"
	"strings"
)

var LabVariants = []LabVariant{
	{1, "Студенты и сессии", "students", "sess_inf"},
	{2, "Сотрудники и карьерная история", "employees", "job_history"},
	{3, "Блюда и состав меню", "menu", "ingredients"},
	{4, "Клиенты и покупки", "clients", "purchases"},
	{5, "Участники и доклады", "participants", "papers"},
}

func quiz(id, text string, options []string, answer int, explanation string) QuizQuestion {
	return QuizQuestion{id, text, options, answer, explanation}
}

var Labs = []Lab{
	{1, "Инструменты PostgreSQL", "psql — терминал с SQL и собственными командами с обратной косой чертой. pgAdmin — графический интерфейс. Начните со справки, просмотра списка баз и переключения подключения.", []QuizQuestion{
		quiz("connect", "Как переключить текущее подключение psql на базу test?", []string{`\l`, `\c test`, "CREATE DATABASE test;", "SELECT test;"}, 1, "Команда psql \\c открывает новое подключение. CREATE DATABASE создаёт базу."),
		quiz("list", "Какая команда psql выводит список баз?", []string{`\d`, `\q`, `\l`, `\c`}, 2, "\\l выводит список баз. \\d описывает отношения, \\q завершает psql."),
		quiz("help", "Какая команда показывает синтаксис CREATE DATABASE в psql?", []string{`\h CREATE DATABASE`, `\c CREATE DATABASE`, "DESCRIBE CREATE DATABASE;", "SHOW DATABASE;"}, 0, "\\h получает справку по инструкции SQL. \\? выводит справку по командам psql."),
		quiz("ddl", "К какому классу команд относится CREATE TABLE?", []string{"DML", "DQL", "Управление транзакциями", "DDL"}, 3, "CREATE TABLE определяет структуру данных, поэтому относится к DDL."),
		quiz("pgadmin", "Какая вкладка pgAdmin показывает SQL определения выбранного объекта?", []string{"Dashboard", "SQL", "Statistics", "Dependents"}, 1, "Вкладка SQL показывает инструкцию определения объекта."),
		quiz("drop", "Какая SQL-команда удаляет базу test?", []string{"DELETE DATABASE test;", "REMOVE test;", "DROP DATABASE test;", "DROP TABLE test;"}, 2, "DROP DATABASE удаляет базу. Для удаления нужно подключиться к другой базе."),
	}},
	{2, "Создание таблиц", "CREATE TABLE определяет структуру, ALTER TABLE меняет её. PRIMARY KEY задаёт уникальный обязательный ключ, REFERENCES проверяет наличие родителя, CHECK ограничивает значения, DEFAULT подставляется при пропуске поля.", []QuizQuestion{
		quiz("foreign", "Что проверяет внешний ключ?", []string{"Сортировку строк", "Наличие связанной строки в родительской таблице", "Доступность индекса для SELECT"}, 1, "Внешний ключ контролирует ссылочную целостность."),
		quiz("default", "Что произойдёт при явной вставке NULL в поле с DEFAULT и NOT NULL?", []string{"Подставится DEFAULT", "Запись будет пропущена", "PostgreSQL отклонит вставку"}, 2, "DEFAULT срабатывает при пропуске колонки или явном DEFAULT. NOT NULL запрещает NULL."),
	}},
	{3, "Изменение данных и права", "INSERT добавляет строки, UPDATE изменяет, DELETE удаляет. WHERE ограничивает изменение. GRANT и REVOKE меняют привилегии. Учебная роль lab_reader уже создана для упражнений.", []QuizQuestion{
		quiz("where", "Какие строки изменит UPDATE без WHERE?", []string{"Все строки таблицы", "Только первую", "Ни одной"}, 0, "Если нет WHERE, операция применяется ко всем строкам."),
		quiz("revoke", "Как отозвать право чтения таблицы?", []string{"DROP ROLE", "REVOKE SELECT ON TABLE … FROM …", "DENY TABLE …"}, 1, "REVOKE снимает соответствующую привилегию на объекте."),
	}},
	{4, "Создание запросов", "WHERE фильтрует строки до группировки, HAVING — группы после вычисления агрегатов. COUNT(*) считает строки. DISTINCT оставляет уникальные строки результата.", []QuizQuestion{
		quiz("having", "Где проверять COUNT(*) для каждой группы?", []string{"WHERE", "GROUP BY", "HAVING"}, 2, "HAVING применяется к группам после агрегации."),
		quiz("distinct", "Какая конструкция удаляет повторяющиеся строки результата?", []string{"DISTINCT", "ORDER BY", "LIMIT"}, 0, "DISTINCT сохраняет один экземпляр каждой строки результата."),
	}},
	{5, "Внешние соединения и подзапросы", "LEFT JOIN сохраняет строки слева без совпадений, подставляя NULL справа. Фильтр правой таблицы в WHERE может убрать эти строки. NOT EXISTS проверяет отсутствие подходящей строки в подзапросе.", []QuizQuestion{
		quiz("left", "Что вернёт LEFT JOIN для строки слева без пары?", []string{"Строку слева с NULL в правых полях", "Ничего", "Произвольную строку справа"}, 0, "Внешнее соединение сохраняет строку слева."),
		quiz("count", "Чем посчитать количество дочерних строк после LEFT JOIN?", []string{"Всегда COUNT(*)", "COUNT(child.id) для обязательного child.id", "SUM(child.id)"}, 1, "COUNT(child.id) пропускает NULL у родителя без дочерних строк."),
	}},
	{6, "Представления SQL", "CREATE VIEW сохраняет определение выборки. Простые представления над одной таблицей могут поддерживать вставку и обновление. WITH CHECK OPTION отклоняет изменения через представление, если строка перестанет удовлетворять его WHERE.", []QuizQuestion{
		quiz("view", "Что хранит обычное представление?", []string{"Независимую копию строк", "Только индексы", "Определение запроса"}, 2, "Обычное представление вычисляет результат по исходным таблицам."),
		quiz("option", "Что проверяет WITH CHECK OPTION?", []string{"Видимость изменённой строки через представление", "Наличие индекса", "Число столбцов"}, 0, "Изменение через представление должно сохранять видимость строки в нём."),
	}},
	{7, "PL/pgSQL и триггеры", "Функция триггера объявляется RETURNS trigger. В построчном триггере NEW доступна при INSERT и UPDATE, OLD — при UPDATE и DELETE. BEFORE может менять NEW, AFTER подходит для записи результата в другую таблицу.", []QuizQuestion{
		quiz("new", "Где доступна NEW при DELETE?", []string{"В BEFORE всегда", "В AFTER всегда", "Новая строка при DELETE отсутствует"}, 2, "При DELETE используйте OLD."),
		quiz("each", "Как объявить выполнение триггера для каждой строки?", []string{"FOR EACH ROW", "FOR EACH STATEMENT", "FOR EACH TABLE"}, 0, "FOR EACH ROW запускает функцию для каждой затронутой строки."),
	}},
}

const MaxLabRound = 2

func MakeLabSheet(number, variant, round int) (LabSheet, bool) {
	if number < 1 || number > len(Labs) || variant < 1 || variant > len(LabVariants) || round < 1 || round > MaxLabRound {
		return LabSheet{}, false
	}
	sheet := LabSheet{Lab: Labs[number-1], Variant: LabVariants[variant-1], Round: round, Tasks: []LabTask{}}
	if number == 1 {
		sheet.Round = 1
		return sheet, true
	}
	v := sheet.Variant
	base := variant*10 + (round-1)*100
	child := base + 50
	limit := 10 + round*5
	setup := fmt.Sprintf(`CREATE TABLE @p(id integer PRIMARY KEY,name text NOT NULL,active boolean NOT NULL DEFAULT true);
CREATE TABLE @c(id integer PRIMARY KEY,parent_id integer NOT NULL REFERENCES @p(id),amount integer NOT NULL CHECK(amount>0));
INSERT INTO @p VALUES (%d,'Альфа',true),(%d,'Бета',false),(%d,'Гамма',true),(%d,'Дельта',true);
INSERT INTO @c VALUES (%d,%d,8),(%d,%d,%d),(%d,%d,%d),(%d,%d,4);`,
		base, base+1, base+2, base+3, child, base, child+1, base, limit, child+2, base+1, limit+2, child+3, base+2)
	replace := strings.NewReplacer("@cid2", fmt.Sprint(child+1), "@cid", fmt.Sprint(child), "@p", v.Parent,
		"@c", v.Child, "@base", fmt.Sprint(base), "@next", fmt.Sprint(base+1), "@other", fmt.Sprint(base+2),
		"@new", fmt.Sprint(base+9), "@limit", fmt.Sprint(limit), "@amount", fmt.Sprint(limit+7))
	setup = replace.Replace(setup)
	schema := replace.Replace("@p(id integer PK, name text NOT NULL, active boolean NOT NULL DEFAULT true)\n@c(id integer PK, parent_id integer NOT NULL FK → @p.id, amount integer NOT NULL CHECK > 0)\n" +
		fmt.Sprintf("Начальные id: %d–%d; дочерние id: %d–%d. Суммы по родителям: %d → [8, %d], %d → [%d], %d → [4], %d → []. Метки активны, кроме Беты.", base, base+3, child, child+3, base, limit, base+1, limit+2, base+2, base+3))
	add := func(id, title, prompt, answer, explanation string, probes ...labProbe) {
		task := LabTask{ID: id, Title: title, Prompt: replace.Replace(prompt), Schema: schema, lab: number, setup: setup, answer: replace.Replace(answer), explanation: explanation}
		task.alternate = replace.Replace("UPDATE @c SET amount=@limit WHERE id=@cid; UPDATE @c SET amount=@amount,parent_id=@other WHERE id=@cid2; DELETE FROM @c WHERE parent_id=@next;")
		for _, p := range probes {
			p.command = replace.Replace(p.command)
			task.probes = append(task.probes, p)
		}
		sheet.Tasks = append(sheet.Tasks, task)
	}
	boolProbe := func(command, message string) labProbe { return labProbe{command, "bool", message} }
	switch number {
	case 2:
		add("create", "Таблицы и внешний ключ",
			"В пустой схеме создайте @p(id integer PRIMARY KEY, name text NOT NULL) и @c(id integer PRIMARY KEY, parent_id integer NOT NULL REFERENCES @p(id), amount integer NOT NULL DEFAULT @limit CHECK (amount > 0)). Данные вставит проверщик.",
			"CREATE TABLE @p(id integer PRIMARY KEY, name text NOT NULL);\nCREATE TABLE @c(id integer PRIMARY KEY, parent_id integer NOT NULL REFERENCES @p(id),amount integer NOT NULL DEFAULT @limit CHECK(amount>0));",
			"Сначала создайте родительскую таблицу. Ограничения проверяются вставками, в том числе с ошибочными значениями.",
			boolProbe("SELECT count(*)=5 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name IN ('@p','@c') AND data_type IN ('integer','text')", "Проверьте имена и типы пяти столбцов."),
			boolProbe("SELECT count(*)=2 FROM information_schema.key_column_usage k JOIN information_schema.table_constraints t ON t.constraint_catalog=k.constraint_catalog AND t.constraint_schema=k.constraint_schema AND t.constraint_name=k.constraint_name AND t.table_name=k.table_name WHERE t.table_schema=current_schema() AND t.table_name IN ('@p','@c') AND t.constraint_type='PRIMARY KEY' AND k.column_name='id'", "Укажите id первичным ключом обеих таблиц."),
			labProbe{"INSERT INTO @p VALUES (1,'А'); INSERT INTO @c(id,parent_id) VALUES (10,1)", "", "Корректные записи должны добавляться."},
			boolProbe("SELECT amount=@limit FROM @c WHERE id=10", "Проверьте значение по умолчанию."),
			labProbe{"INSERT INTO @c VALUES (11,999,1)", "23503", "Внешний ключ должен запрещать несуществующего родителя."},
			labProbe{"INSERT INTO @c VALUES (12,1,0)", "23514", "CHECK должен запрещать нулевое количество."},
			labProbe{"INSERT INTO @c VALUES (10,1,2)", "23505", "Идентификатор дочерней записи должен быть уникальным."},
			labProbe{"INSERT INTO @p VALUES (1,'Б')", "23505", "Идентификатор родителя должен быть уникальным."},
			labProbe{"INSERT INTO @p VALUES (2,NULL)", "23502", "Имя должно быть обязательным."},
			labProbe{"INSERT INTO @c VALUES (15,NULL,5)", "23502", "Родитель должен быть обязательным."},
			labProbe{"INSERT INTO @c VALUES (15,1,NULL)", "23502", "Количество должно быть обязательным."})
		sheet.Tasks[0].setup = ""
		sheet.Tasks[0].Schema = "Начальное состояние: пустая схема."
		add("alter", "Новый столбец и ограничение", "Добавьте в @p поле rating типа integer, обязательное, со значением по умолчанию @limit и ограничением rating >= @limit.",
			"ALTER TABLE @p ADD COLUMN rating integer NOT NULL DEFAULT @limit CHECK(rating>=@limit);",
			"ALTER TABLE ADD COLUMN поддерживает тип, значение по умолчанию и ограничения.",
			boolProbe("SELECT count(*)=1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='@p' AND column_name='rating' AND data_type='integer'", "Проверьте имя и тип столбца rating."),
			labProbe{"INSERT INTO @p(id,name) VALUES (@new,'Новый')", "", "При пропуске rating вставка должна работать."},
			boolProbe("SELECT count(*)=5 AND bool_and(rating=@limit) FROM @p", "Проверьте значение rating для старых и новых строк."),
			labProbe{"INSERT INTO @p(id,name,rating) VALUES (990,'Проверка',1)", "23514", "CHECK должен отклонить низкое значение."},
			labProbe{"INSERT INTO @p(id,name,rating) VALUES (991,'Проверка',NULL)", "23502", "rating должен быть обязательным."})
	case 3:
		setup += " GRANT USAGE ON SCHEMA lab_case TO lab_reader;"
		add("change", "Добавление, изменение и удаление",
			"Добавьте в @p запись (@new, 'Новая', true). У родителя @next поменяйте только active на true. Удалите из @c только запись с id = @cid2.",
			"INSERT INTO @p VALUES (@new,'Новая',true);\nUPDATE @p SET active=true WHERE id=@next;\nDELETE FROM @c WHERE id=@cid2;",
			"Проверьте условия WHERE у UPDATE и DELETE. Остальные строки должны сохраниться.",
			boolProbe(fmt.Sprintf("SELECT count(*)=5 AND bool_and((id,name,active) IN ((@base,'Альфа',true),(@next,'Бета',true),(@other,'Гамма',true),(%d,'Дельта',true),(@new,'Новая',true))) FROM @p", base+3), "Родительские строки или их значения отличаются от задания."),
			boolProbe(fmt.Sprintf("SELECT count(*)=3 AND bool_and((id,parent_id,amount) IN ((@cid,@base,8),(%d,@next,%d),(%d,@other,4))) FROM @c", child+2, limit+2, child+3), "Удалите ровно указанную дочернюю строку, сохранив остальные."))
		add("grant", "Предоставление права чтения", "Дайте роли lab_reader право SELECT на @p. Право чтения @c ей предоставлять не нужно.",
			"GRANT SELECT ON TABLE @p TO lab_reader;", "Укажите объект и роль после TO.",
			boolProbe("SELECT has_table_privilege('lab_reader','@p','SELECT') AND NOT has_table_privilege('lab_reader','@c','SELECT')", "У роли должно быть право SELECT только на родительскую таблицу."))
		add("revoke", "Отзыв права чтения", "Право SELECT на @c уже выдано роли lab_reader. Отзовите его.",
			"REVOKE SELECT ON TABLE @c FROM lab_reader;", "REVOKE использует FROM, а GRANT — TO.",
			boolProbe("SELECT NOT has_table_privilege('lab_reader','@c','SELECT') AND count(*)=4 FROM @c", "Отзовите право и сохраните таблицу с её строками."))
		sheet.Tasks[len(sheet.Tasks)-1].setup += " GRANT SELECT ON @c TO lab_reader;"
		sheet.Tasks[len(sheet.Tasks)-1].setup = replace.Replace(sheet.Tasks[len(sheet.Tasks)-1].setup)
	case 4:
		add("select", "Выборка со строгой границей", "Из @c выберите id и amount, где amount строго больше @limit. Верните только два столбца в указанном порядке.",
			"SELECT id,amount FROM @c WHERE amount>@limit;", "Условие использует >, поэтому строка на границе исключается.")
		add("group", "Группировка заказов", "Из @c выведите parent_id и сумму amount по тем родителям, у которых сумма строго больше @limit. Верните два столбца.",
			"SELECT parent_id,SUM(amount) FROM @c GROUP BY parent_id HAVING SUM(amount)>@limit;", "Условие относится к сумме группы, поэтому используйте HAVING.")
		add("sort", "Первые три по количеству", "Из @c выведите id и amount трёх строк с наибольшим количеством. Сортируйте amount по убыванию, а при равенстве id по возрастанию.",
			"SELECT id,amount FROM @c ORDER BY amount DESC,id ASC LIMIT 3;", "Сначала задайте оба ключа сортировки, затем ограничьте число строк.")
		ranked := &sheet.Tasks[len(sheet.Tasks)-1]
		ranked.ordered = true
		ranked.alternate = replace.Replace("UPDATE @c SET amount=@limit;")
	case 5:
		add("outer", "Родители и число записей", "Выведите id каждого родителя из @p и количество его строк в @c. Включите родителей без дочерних строк с нулевым количеством.",
			"SELECT p.id,COUNT(c.id) FROM @p p LEFT JOIN @c c ON p.id=c.parent_id GROUP BY p.id;", "LEFT JOIN сохраняет всех родителей. COUNT(c.id) игнорирует NULL.")
		add("subquery", "Нет записей выше границы", "Выведите id родителей, для которых в @c отсутствует запись с amount >= @limit. Родители без записей также подходят.",
			"SELECT p.id FROM @p p WHERE NOT EXISTS (SELECT 1 FROM @c c WHERE c.parent_id=p.id AND c.amount>=@limit);", "Проверяйте отсутствие хотя бы одной строки, нарушающей условие.")
	case 6:
		add("view", "Обновляемое представление", "Создайте обновляемое представление active_items с полями id, name и active только для активных строк @p. Включите WITH CHECK OPTION.",
			"CREATE VIEW active_items AS SELECT id,name,active FROM @p WHERE active WITH CHECK OPTION;",
			"WITH CHECK OPTION защищает условие отбора при записи через представление.",
			boolProbe("SELECT count(*)=1 FROM information_schema.views WHERE table_schema=current_schema() AND table_name='active_items' AND is_updatable='YES'", "Создайте именно обновляемое представление active_items."),
			boolProbe("SELECT count(*)=3 AND bool_and(active) FROM active_items v WHERE EXISTS(SELECT 1 FROM @p p WHERE p.id=v.id AND p.name=v.name AND p.active)", "Проверьте поля и фильтр представления."),
			labProbe{"INSERT INTO active_items VALUES (@new,'Новая',true)", "", "Добавление активной строки через представление должно работать."},
			boolProbe("SELECT EXISTS(SELECT 1 FROM @p WHERE id=@new AND name='Новая' AND active)", "Запись через представление должна изменить исходную таблицу."),
			labProbe{"INSERT INTO active_items VALUES (991,'Невидимая',false)", "44000", "Отклоните невидимую строку через WITH CHECK OPTION."})
		add("view-write", "Запись через представление", "Через подготовленное представление active_items добавьте активную запись id = @new, name = 'Учебная'. Поле active можно пропустить.",
			"INSERT INTO active_items(id,name) VALUES (@new,'Учебная');", "Простое представление передаёт вставку в исходную таблицу. DEFAULT заполнит active.",
			boolProbe("SELECT count(*)=5 AND count(*) FILTER(WHERE id=@new AND name='Учебная' AND active)=1 FROM @p", "В исходной таблице должна появиться ровно одна активная строка."))
		sheet.Tasks[len(sheet.Tasks)-1].setup += replace.Replace(" CREATE VIEW active_items AS SELECT id,name,active FROM @p WHERE active WITH CHECK OPTION;")
		sheet.Tasks[len(sheet.Tasks)-1].Schema += replace.Replace("\nactive_items(id, name, active) — обновляемое представление активных строк @p.")
	case 7:
		add("insert-trigger", "Триггер на вставку", "При вставке строки в @p добавляйте ровно одну строку в @c с id = NEW.id + 1000, parent_id = NEW.id и amount = @limit. Удаление и обновление не должны вызывать вставку.",
			"CREATE FUNCTION add_child() RETURNS trigger LANGUAGE plpgsql AS $$\nBEGIN\n  INSERT INTO @c VALUES (NEW.id+1000,NEW.id,@limit);\n  RETURN NEW;\nEND;\n$$;\nCREATE TRIGGER add_child_row AFTER INSERT ON @p FOR EACH ROW EXECUTE FUNCTION add_child();",
			"POSTGRESQL вызывает функцию для каждой вставленной строки. NEW.id содержит идентификатор нового родителя.",
			boolProbe("SELECT count(*)=4 FROM @c", "Скрипт должен создавать триггер и сохранять исходные строки."),
			labProbe{"INSERT INTO @p(id,name) VALUES (@new,'Новая'),(993,'Вторая')", "", "Триггер должен работать при вставке нескольких строк."},
			labProbe{"UPDATE @p SET name='Обновлена' WHERE id=@new", "", "Обновление не должно повторно вставлять дочернюю запись."},
			boolProbe("SELECT count(*)=6 AND count(*) FILTER(WHERE amount=@limit AND id=parent_id+1000 AND parent_id IN (@new,993))=2 FROM @c", "Для каждого нового родителя нужна ровно одна соответствующая дочерняя строка."))
		add("update-trigger", "Триггер на изменение",
			"Если active в @p меняется с true на false, установите amount = @amount у всех связанных записей @c. При других изменениях amount должен оставаться прежним.",
			"CREATE FUNCTION inactive_amount() RETURNS trigger LANGUAGE plpgsql AS $$\nBEGIN\n  IF OLD.active AND NOT NEW.active THEN\n    UPDATE @c SET amount=@amount WHERE parent_id=NEW.id;\n  END IF;\n  RETURN NEW;\nEND;\n$$;\nCREATE TRIGGER inactive_row AFTER UPDATE OF active ON @p FOR EACH ROW EXECUTE FUNCTION inactive_amount();",
			"Сравните OLD и NEW, затем обновите только строки текущего родителя.",
			labProbe{"UPDATE @p SET active=false WHERE id=@base; UPDATE @p SET name='Другое' WHERE id=@other; UPDATE @p SET active=true WHERE id=@next", "", "Триггер должен поддерживать обычные обновления."},
			boolProbe("SELECT count(*)=4 AND count(*) FILTER(WHERE parent_id=@base AND amount=@amount)=2 AND count(*) FILTER(WHERE parent_id=@other AND amount=4)=1 AND count(*) FILTER(WHERE parent_id=@next AND amount<>@amount)=1 FROM @c", "Измените все связанные строки только при переходе из true в false."))
		add("delete-trigger", "Триггер на удаление", "При удалении родительской строки из @p удаляйте все её дочерние строки из @c. В учебной схеме ссылочное ограничение этой связи отключено.",
			"CREATE FUNCTION remove_children() RETURNS trigger LANGUAGE plpgsql AS $$\nBEGIN\n  DELETE FROM @c WHERE parent_id=OLD.id;\n  RETURN OLD;\nEND;\n$$;\nCREATE TRIGGER remove_child_rows AFTER DELETE ON @p FOR EACH ROW EXECUTE FUNCTION remove_children();",
			"OLD.id идентифицирует удалённого родителя. Условие WHERE сохраняет дочерние записи других родителей.",
			labProbe{"DELETE FROM @p WHERE id=@base", "", "Удаление родителя должно выполняться."},
			boolProbe("SELECT count(*)=2 AND count(*) FILTER(WHERE parent_id=@next)=1 AND count(*) FILTER(WHERE parent_id=@other)=1 FROM @c", "Удалите обе дочерние строки удалённого родителя и сохраните остальные."),
			labProbe{"DELETE FROM @p WHERE id IN (@next,@other)", "", "Триггер должен работать и при удалении нескольких родителей."},
			boolProbe("SELECT count(*)=0 FROM @c", "После удаления оставшихся родителей дочерних строк быть не должно."))
		deletion := &sheet.Tasks[len(sheet.Tasks)-1]
		deletion.setup += replace.Replace(" ALTER TABLE @c DROP CONSTRAINT @c_parent_id_fkey;")
		deletion.Schema = strings.Replace(deletion.Schema, " FK → "+v.Parent+".id", "", 1)
	}
	return sheet, true
}
