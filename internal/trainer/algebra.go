package trainer

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var raToken = regexp.MustCompile(`^(?:\s+|[\p{L}_][\p{L}\p{N}_]*|'(?:[^']|'')*'|[0-9]+(?:\.[0-9]+)?|:=|<=|>=|<>|!=|[(),;\[\]πσρ⋈×∪∩÷−\\∧∨¬≠≤≥=<>+\-])`)
var identifier = regexp.MustCompile(`^[\p{L}_][\p{L}\p{N}_]*$`)
var numberToken = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?$`)

type relation struct {
	name string
	cols []string
}

type raParser struct {
	tokens    []string
	pos       int
	relations map[string]relation
	ctes      []string
}

func quote(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }
func quoted(names []string) string {
	values := make([]string, len(names))
	for i, name := range names {
		values[i] = quote(name)
	}
	return strings.Join(values, ", ")
}

func compileRA(answer string, ds Dataset, output []string) (string, error) {
	// Operators that are also Unicode letters need to be isolated from names.
	var tokens []string
	for rest := strings.TrimSpace(answer); rest != ""; {
		var tok string
		first, _ := utf8.DecodeRuneInString(rest)
		if strings.ContainsRune("πσρ", first) {
			tok = string(first)
		} else {
			tok = raToken.FindString(rest)
		}
		if tok == "" {
			return "", fmt.Errorf("Не удалось прочитать выражение рядом с %q.", first)
		}
		rest = rest[len(tok):]
		if strings.TrimSpace(tok) != "" {
			tokens = append(tokens, tok)
		}
		if len(tokens) > 450 {
			return "", fmt.Errorf("Выражение слишком длинное.")
		}
	}
	p := raParser{tokens: tokens, relations: make(map[string]relation)}
	for _, t := range ds.Tables {
		cols := make([]string, len(t.Columns))
		for i, c := range t.Columns {
			cols[i] = c.Name
		}
		p.relations[t.Name] = relation{quote(t.Name), cols}
	}
	for p.pos+1 < len(tokens) && tokens[p.pos+1] == ":=" {
		name := p.take()
		if !identifier.MatchString(name) || p.relations[strings.ToLower(name)].name != "" {
			return "", fmt.Errorf("Имя промежуточного отношения %q недопустимо или занято.", name)
		}
		p.take()
		r, err := p.expr(0)
		if err != nil {
			return "", err
		}
		if err := p.need(";"); err != nil {
			return "", err
		}
		p.relations[strings.ToLower(name)] = r
	}
	r, err := p.expr(0)
	if err != nil {
		return "", err
	}
	p.accept(";")
	if p.peek() != "" {
		return "", fmt.Errorf("Лишний символ или слово: %q.", p.peek())
	}
	if !sameColumns(r.cols, output) {
		return "", fmt.Errorf("Результат должен содержать атрибуты %s. Получены: %s.", strings.Join(output, ", "), strings.Join(r.cols, ", "))
	}
	prefix := ""
	if len(p.ctes) > 0 {
		prefix = "WITH " + strings.Join(p.ctes, ", ") + " "
	}
	return prefix + "SELECT DISTINCT " + quoted(output) + " FROM " + r.name, nil
}

func (p *raParser) peek() string {
	if p.pos >= len(p.tokens) {
		return ""
	}
	return p.tokens[p.pos]
}
func (p *raParser) take() string {
	r := p.peek()
	if r != "" {
		p.pos++
	}
	return r
}
func (p *raParser) accept(tok string) bool {
	if p.peek() != tok {
		return false
	}
	p.pos++
	return true
}
func (p *raParser) need(tok string) error {
	if p.accept(tok) {
		return nil
	}
	if p.peek() == "" {
		return fmt.Errorf("Ожидался символ %q в конце выражения.", tok)
	}
	return fmt.Errorf("Ожидался символ %q, получено %q.", tok, p.peek())
}
func (p *raParser) add(cols []string, sql string) relation {
	// Catalog relation names use a different namespace from generated CTEs.
	name := fmt.Sprintf("ra_step_%d", len(p.ctes))
	p.ctes = append(p.ctes, name+" AS ("+sql+")")
	return relation{name, cols}
}

var opPriority = map[string]int{"∪": 1, "−": 1, "-": 1, "\\": 1, "∩": 2, "⋈": 3, "×": 3, "÷": 3}

func (p *raParser) expr(priority int) (relation, error) {
	left, err := p.atom()
	if err != nil {
		return relation{}, err
	}
	for opPriority[p.peek()] > priority {
		op := p.take()
		right, err := p.expr(opPriority[op])
		if err != nil {
			return relation{}, err
		}
		left, err = p.binary(op, left, right)
		if err != nil {
			return relation{}, err
		}
	}
	return left, nil
}

func (p *raParser) atom() (relation, error) {
	op := p.take()
	switch op {
	case "(":
		r, err := p.expr(0)
		if err != nil {
			return relation{}, err
		}
		return r, p.need(")")
	case "π", "σ", "ρ":
		if err := p.need("["); err != nil {
			return relation{}, err
		}
		start := p.pos
		for p.peek() != "" && p.peek() != "]" {
			p.take()
		}
		args := p.tokens[start:p.pos]
		for _, token := range []string{"]", "("} {
			if err := p.need(token); err != nil {
				return relation{}, err
			}
		}
		r, err := p.expr(0)
		if err != nil {
			return relation{}, err
		}
		if err := p.need(")"); err != nil {
			return relation{}, err
		}
		return p.unary(op, r, args)
	default:
		if r, ok := p.relations[strings.ToLower(op)]; ok {
			return r, nil
		}
		if op == "" {
			return relation{}, fmt.Errorf("Ожидалось имя отношения или операция.")
		}
		return relation{}, fmt.Errorf("Неизвестное отношение или операция: %q.", op)
	}
}

func (p *raParser) unary(op string, r relation, args []string) (relation, error) {
	a := raParser{tokens: args}
	if op == "σ" {
		where, err := a.predicate(r.cols, 0)
		if err != nil {
			return relation{}, err
		}
		if a.peek() != "" {
			return relation{}, fmt.Errorf("Лишняя часть условия: %q.", a.peek())
		}
		return p.add(r.cols, "SELECT DISTINCT * FROM "+r.name+" WHERE "+where), nil
	}
	if op == "π" {
		var cols []string
		for {
			col := strings.ToLower(a.take())
			if !slices.Contains(r.cols, col) || slices.Contains(cols, col) {
				return relation{}, fmt.Errorf("Неизвестный или повторяющийся атрибут проекции %q.", col)
			}
			cols = append(cols, col)
			if !a.accept(",") {
				break
			}
		}
		if a.peek() != "" {
			return relation{}, fmt.Errorf("Разделите атрибуты проекции запятыми.")
		}
		return p.add(cols, "SELECT DISTINCT "+quoted(cols)+" FROM "+r.name), nil
	}
	renames := make(map[string]string)
	for {
		name := strings.ToLower(a.take())
		if !identifier.MatchString(name) {
			return relation{}, fmt.Errorf("Ожидается имя нового атрибута.")
		}
		if err := a.need("="); err != nil {
			return relation{}, err
		}
		old := strings.ToLower(a.take())
		if !slices.Contains(r.cols, old) || renames[old] != "" {
			return relation{}, fmt.Errorf("Неизвестный или повторяющийся исходный атрибут %q.", old)
		}
		renames[old] = name
		if !a.accept(",") {
			break
		}
	}
	if a.peek() != "" {
		return relation{}, fmt.Errorf("Разделите переименования запятыми.")
	}
	cols := make([]string, 0, len(r.cols))
	selectCols := make([]string, 0, len(r.cols))
	for _, old := range r.cols {
		name := renames[old]
		if name == "" {
			name = old
		}
		if slices.Contains(cols, name) {
			return relation{}, fmt.Errorf("Переименование создаёт два атрибута %q.", name)
		}
		cols = append(cols, name)
		selectCols = append(selectCols, quote(old)+" AS "+quote(name))
	}
	return p.add(cols, "SELECT DISTINCT "+strings.Join(selectCols, ", ")+" FROM "+r.name), nil
}

func sameColumns(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, col := range a {
		if !slices.Contains(b, col) {
			return false
		}
	}
	return true
}

func (p *raParser) binary(op string, a, b relation) (relation, error) {
	switch op {
	case "∪", "∩", "-", "−", "\\":
		if !sameColumns(a.cols, b.cols) {
			return relation{}, fmt.Errorf("Для %s наборы имён атрибутов должны совпадать.", op)
		}
		sqlOp := map[string]string{"∪": "UNION", "∩": "INTERSECT", "-": "EXCEPT", "−": "EXCEPT", "\\": "EXCEPT"}[op]
		selectCols := "SELECT " + quoted(a.cols) + " FROM "
		return p.add(a.cols, selectCols+a.name+" "+sqlOp+" "+selectCols+b.name), nil
	case "÷":
		var cols []string
		for _, col := range b.cols {
			if !slices.Contains(a.cols, col) {
				return relation{}, fmt.Errorf("Атрибут %s делителя отсутствует слева.", col)
			}
		}
		for _, col := range a.cols {
			if !slices.Contains(b.cols, col) {
				cols = append(cols, col)
			}
		}
		if len(cols) == 0 {
			return relation{}, fmt.Errorf("Делитель должен иметь меньше атрибутов, чем делимое.")
		}
		conditions := make([]string, 0, len(a.cols))
		for _, col := range a.cols {
			alias := "l"
			if slices.Contains(b.cols, col) {
				alias = "r"
			}
			q := quote(col)
			conditions = append(conditions, "candidate."+q+" IS NOT DISTINCT FROM "+alias+"."+q)
		}
		return p.add(cols, "SELECT DISTINCT "+quoted(cols)+" FROM "+a.name+" l WHERE NOT EXISTS (SELECT 1 FROM "+b.name+
			" r WHERE NOT EXISTS (SELECT 1 FROM "+a.name+" candidate WHERE "+strings.Join(conditions, " AND ")+"))"), nil
	default:
		cols := slices.Clone(a.cols)
		for _, col := range b.cols {
			if slices.Contains(cols, col) {
				if op == "×" {
					return relation{}, fmt.Errorf("Для произведения сначала переименуйте общий атрибут %s.", col)
				}
			} else {
				cols = append(cols, col)
			}
		}
		join := " NATURAL JOIN "
		if op == "×" {
			join = " CROSS JOIN "
		}
		return p.add(cols, "SELECT DISTINCT "+quoted(cols)+" FROM "+a.name+" AS l"+join+b.name+" AS r"), nil
	}
}

var booleanPriority = map[string]int{"or": 1, "∨": 1, "and": 2, "∧": 2}
var comparisons = map[string]string{"=": "=", "!=": "<>", "≠": "<>", "<>": "<>", ">": ">", "<": "<", ">=": ">=", "<=": "<=", "≥": ">=", "≤": "<="}

func (p *raParser) predicate(cols []string, priority int) (string, error) {
	var left string
	switch strings.ToLower(p.peek()) {
	case "(":
		p.take()
		inner, err := p.predicate(cols, 0)
		if err != nil {
			return "", err
		}
		if err := p.need(")"); err != nil {
			return "", err
		}
		left = "(" + inner + ")"
	case "¬", "not":
		p.take()
		inner, err := p.predicate(cols, 2)
		if err != nil {
			return "", err
		}
		left = "NOT (" + inner + ")"
	default:
		a, err := p.operand(cols)
		if err != nil {
			return "", err
		}
		op := comparisons[p.take()]
		if op == "" {
			return "", fmt.Errorf("В условии ожидался оператор сравнения.")
		}
		b, err := p.operand(cols)
		if err != nil {
			return "", err
		}
		left = a + " " + op + " " + b
	}
	for booleanPriority[strings.ToLower(p.peek())] > priority {
		next := booleanPriority[strings.ToLower(p.take())]
		right, err := p.predicate(cols, next)
		if err != nil {
			return "", err
		}
		op := " OR "
		if next == 2 {
			op = " AND "
		}
		left = "(" + left + op + right + ")"
	}
	return left, nil
}

func (p *raParser) operand(cols []string) (string, error) {
	tok := p.take()
	if slices.Contains(cols, strings.ToLower(tok)) {
		return quote(strings.ToLower(tok)), nil
	}
	if strings.HasPrefix(tok, "'") || numberToken.MatchString(tok) {
		return tok, nil
	}
	if tok == "-" && numberToken.MatchString(p.peek()) {
		return "-" + p.take(), nil
	}
	return "", fmt.Errorf("Ожидался атрибут, число или строка в одинарных кавычках, получено %q.", tok)
}
