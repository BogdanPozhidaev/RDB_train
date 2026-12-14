package trainer

import (
	"fmt"
	"regexp"
	"strings"
)

type mask uint64
type dependency struct{ from, to mask }

var relationLine = regexp.MustCompile(`^(?:[\p{L}_][\p{L}\p{N}_]*\s*)?\(([^()]*)\)$`)

func closure(xs mask, fds []dependency) mask {
	for {
		prev := xs
		for _, fd := range fds {
			if xs&fd.from == fd.from {
				xs |= fd.to
			}
		}
		if prev == xs {
			return xs
		}
	}
}

func attrsText(set mask, attrs []string) string {
	var names []string
	for i, name := range attrs {
		if set&(1<<i) != 0 {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}

func checkBCNF(task Task, answer string) string {
	index := make(map[string]mask)
	for i, attr := range task.Attrs {
		index[strings.ToLower(attr)] = 1 << i
	}
	toMask := func(names []string) mask {
		var set mask
		for _, name := range names {
			set |= index[strings.ToLower(name)]
		}
		return set
	}
	full := (mask(1) << len(index)) - 1
	fds := make([]dependency, 0, len(task.FDs))
	for _, fd := range task.FDs {
		fds = append(fds, dependency{toMask(fd.From), toMask(fd.To)})
	}
	var fragments []mask
	seen := make(map[mask]bool)
	var covered mask
	for _, raw := range strings.FieldsFunc(answer, func(r rune) bool { return r == '\n' || r == ';' }) {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		parts := relationLine.FindStringSubmatch(line)
		if parts == nil {
			return "Запишите каждое отношение на отдельной строке в виде R1(a, b)."
		}
		var set mask
		for _, rawName := range strings.Split(parts[1], ",") {
			name := strings.TrimSpace(rawName)
			bit := index[strings.ToLower(name)]
			if bit == 0 {
				return fmt.Sprintf("Неизвестный или пустой атрибут: %q.", name)
			}
			if set&bit != 0 {
				return fmt.Sprintf("Атрибут %s повторяется в отношении.", name)
			}
			set |= bit
		}
		if seen[set] {
			return "Одинаковое отношение указано несколько раз."
		}
		seen[set] = true
		fragments = append(fragments, set)
		covered |= set
		if len(fragments) > 24 {
			return "Укажите не более 24 отношений."
		}
	}
	if covered != full {
		return "В декомпозиции отсутствуют атрибуты: " + attrsText(full&^covered, task.Attrs) + "."
	}

	// Compute F+ restricted to each fragment through attribute closures.
	var projected []dependency
	for _, fragment := range fragments {
		for xs := fragment; ; xs = (xs - 1) & fragment {
			ys := closure(xs, fds) & fragment
			if ys != xs {
				if ys != fragment {
					return fmt.Sprintf("В отношении (%s) зависимость {%s} → {%s} нарушает НФБК: её левая часть не является суперключом.",
						attrsText(fragment, task.Attrs), attrsText(xs, task.Attrs), attrsText(ys&^xs, task.Attrs))
				}
				projected = append(projected, dependency{xs, ys &^ xs})
			}
			if xs == 0 {
				break
			}
		}
	}
	if !lossless(fragments, len(index), fds) {
		return "Соединение с потерями: естественное соединение фрагментов может создать лишние строки."
	}
	if task.Preserve {
		for _, fd := range fds {
			if closure(fd.from, projected)&fd.to != fd.to {
				return fmt.Sprintf("Декомпозиция не сохраняет зависимость {%s} → {%s}.", attrsText(fd.from, task.Attrs), attrsText(fd.to, task.Attrs))
			}
		}
	}
	return ""
}

func lossless(fragments []mask, columns int, fds []dependency) bool {
	rows := make([][]int, len(fragments))
	for i, frag := range fragments {
		rows[i] = make([]int, columns)
		for col := range columns {
			if frag&(1<<col) != 0 {
				rows[i][col] = col
			} else {
				rows[i][col] = columns*(i+1) + col
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for i, a := range rows {
			for _, b := range rows[i+1:] {
				for _, fd := range fds {
					match := true
					for col := range columns {
						if fd.from&(1<<col) != 0 && a[col] != b[col] {
							match = false
							break
						}
					}
					if !match {
						continue
					}
					for col := range columns {
						if fd.to&(1<<col) == 0 || a[col] == b[col] {
							continue
						}
						small, large := min(a[col], b[col]), max(a[col], b[col])
						for _, row := range rows {
							if row[col] == large {
								row[col] = small
							}
						}
						changed = true
					}
				}
			}
		}
	}
	for _, row := range rows {
		distinguished := true
		for col, value := range row {
			if col != value {
				distinguished = false
				break
			}
		}
		if distinguished {
			return true
		}
	}
	return false
}
