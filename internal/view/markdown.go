package view

import (
	"regexp"
	"strings"
	"unicode"
)

// A small Markdown renderer for descriptions. It covers what people write in
// notes: headings, lists, task lists, quotes, code blocks, tables, rules and
// the usual inline marks. Line breaks are kept as written, and anything it
// does not know is shown as it is, which Markdown is designed to survive.

var (
	mdHeadingRe  = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)[ \t]*#*[ \t]*$`)
	mdQuoteRe    = regexp.MustCompile(`^ {0,3}>[ \t]?(.*)$`)
	mdItemRe     = regexp.MustCompile(`^([ \t]*)([-*+]|\d{1,9}[.)])[ \t]+(.*)$`)
	mdTaskRe     = regexp.MustCompile(`^\[([ xX])\][ \t]+(.*)$`)
	mdTableSepRe = regexp.MustCompile(`^[ \t]*\|?[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)
)

func mdIndent(s string) int {
	n := 0
	for _, r := range s {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4 - n%4
		default:
			return n
		}
	}
	return n
}

func mdFence(s string) (mark string, ok bool) {
	t := strings.TrimLeft(s, " \t")
	for _, ch := range []string{"`", "~"} {
		n := len(t) - len(strings.TrimLeft(t, ch))
		if n >= 3 {
			return strings.Repeat(ch, n), true
		}
	}
	return "", false
}

func mdRule(s string) bool {
	t := strings.Join(strings.Fields(s), "")
	if len(t) < 3 || !strings.ContainsRune("-*_", rune(t[0])) {
		return false
	}
	return strings.Trim(t, t[:1]) == ""
}

func mdCells(s string) []string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "|")
	if strings.HasSuffix(s, "|") && !strings.HasSuffix(s, `\|`) {
		s = s[:len(s)-1]
	}
	var cells []string
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		switch {
		case rs[i] == '\\' && i+1 < len(rs) && rs[i+1] == '|':
			b.WriteRune('|')
			i++
		case rs[i] == '|':
			cells = append(cells, strings.TrimSpace(b.String()))
			b.Reset()
		default:
			b.WriteRune(rs[i])
		}
	}
	return append(cells, strings.TrimSpace(b.String()))
}

// Markdown renders description lines. width is the room available, 0 means
// do not wrap.
func Markdown(desc []string, th Theme, width int) []Line {
	var out []Line
	blank := func() {
		if len(out) > 0 && len(out[len(out)-1]) > 0 {
			out = append(out, Line{})
		}
	}
	put := func(l Line, hang Line) {
		out = append(out, wrap(l, width, hang)...)
	}
	spaces := func(n int) Line {
		if n <= 0 {
			return nil
		}
		return T(strings.Repeat(" ", n), Plain)
	}

	var lists []int // marker indents of the open list levels
	textIndent := 0 // where the text of the current list item starts on screen

	for i := 0; i < len(desc); i++ {
		line := strings.TrimRight(desc[i], " \t\r")
		if line == "" {
			blank()
			continue
		}

		// code block
		if mark, ok := mdFence(line); ok {
			base := mdIndent(line)
			pad := 2
			if len(lists) > 0 {
				pad = textIndent
			}
			j := i + 1
			for ; j < len(desc); j++ {
				body := strings.TrimRight(desc[j], " \t\r")
				t := strings.TrimLeft(body, " \t")
				if strings.HasPrefix(t, mark) && strings.Trim(t, mark[:1]) == "" {
					break
				}
				// drop the indentation the fence itself has
				k := 0
				for k < len(body) && mdIndent(body[:k]) < base && (body[k] == ' ' || body[k] == '\t') {
					k++
				}
				code := strings.ReplaceAll(body[k:], "\t", "    ")
				put(append(spaces(pad), Seg{code, th.Code()}), spaces(pad))
			}
			i = j
			continue
		}

		ind := mdIndent(line)

		// table: a row of cells followed by |---|---|
		if strings.Contains(line, "|") && i+1 < len(desc) && strings.Contains(desc[i+1], "-") &&
			strings.Contains(desc[i+1], "|") && mdTableSepRe.MatchString(desc[i+1]) {
			rows := [][]string{mdCells(line)}
			j := i + 2
			for ; j < len(desc) && strings.Contains(desc[j], "|") && strings.TrimSpace(desc[j]) != ""; j++ {
				rows = append(rows, mdCells(desc[j]))
			}
			if t := mdTable(rows, th); width <= 0 || tableWidth(t) <= width {
				out = append(out, t...)
				i = j - 1
				lists = nil
				continue
			}
			// too wide: fall through and show the lines as they are
		}

		if len(lists) == 0 || ind <= lists[0] {
			if m := mdHeadingRe.FindStringSubmatch(line); m != nil {
				lists = nil
				st := th.Head()
				put(append(T(m[1]+" ", st), inline(m[2], st, th)...), nil)
				continue
			}
			if mdRule(line) {
				lists = nil
				n := 40
				if width > 0 && width < n {
					n = width
				}
				out = append(out, T(strings.Repeat("─", n), th.Tree()))
				continue
			}
			if m := mdQuoteRe.FindStringSubmatch(line); m != nil {
				lists = nil
				bar := T("│ ", th.Tree())
				st := Dim
				st.Italic = true
				put(append(append(Line{}, bar...), inline(m[1], st, th)...), bar)
				continue
			}
		}

		if m := mdItemRe.FindStringSubmatch(line); m != nil {
			for len(lists) > 0 && lists[len(lists)-1] > ind {
				lists = lists[:len(lists)-1]
			}
			if len(lists) == 0 || lists[len(lists)-1] < ind {
				lists = append(lists, ind)
			}
			level := len(lists) - 1
			lead := 2 + 2*level
			body := m[3]
			var l Line
			if t := mdTaskRe.FindStringSubmatch(body); t != nil {
				box, st := "[ ] ", Plain
				if t[1] != " " {
					box, st = "[x] ", Green
				}
				l = append(spaces(lead), Seg{box, st})
				body = t[2]
			} else if strings.ContainsAny(m[2], "-*+") {
				l = append(spaces(lead), Seg{"• ", Dim})
			} else {
				l = append(spaces(lead), Seg{m[2] + " ", Dim})
			}
			textIndent = l.Width()
			put(append(l, inline(body, Plain, th)...), spaces(textIndent))
			continue
		}

		// plain text: part of a list item when indented under one
		if len(lists) > 0 && ind > lists[0] {
			put(append(spaces(textIndent), inline(strings.TrimLeft(line, " \t"), Plain, th)...), spaces(textIndent))
			continue
		}
		lists = nil
		put(inline(strings.TrimLeft(line, " \t"), Plain, th), nil)
	}
	for len(out) > 0 && len(out[len(out)-1]) == 0 {
		out = out[:len(out)-1]
	}
	return out
}

func tableWidth(rows []Line) int {
	n := 0
	for _, r := range rows {
		n = max(n, r.Width())
	}
	return n
}

func mdTable(rows [][]string, th Theme) []Line {
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	cells := make([][]Line, len(rows))
	widths := make([]int, cols)
	for i, r := range rows {
		cells[i] = make([]Line, cols)
		for j := 0; j < cols; j++ {
			st := Plain
			if i == 0 {
				st = Bold
			}
			if j < len(r) {
				cells[i][j] = inline(r[j], st, th)
			}
			widths[j] = max(widths[j], cells[i][j].Width())
		}
	}
	var out []Line
	for i := range cells {
		l := T("  ", Plain)
		for j := 0; j < cols; j++ {
			if j > 0 {
				l = l.Add(" │ ", th.Tree())
			}
			l = append(l, cells[i][j].Fit(widths[j])...)
		}
		out = append(out, l.TrimRight())
		if i == 0 {
			var parts []string
			for j := 0; j < cols; j++ {
				parts = append(parts, strings.Repeat("─", widths[j]))
			}
			out = append(out, T("  "+strings.Join(parts, "─┼─"), th.Tree()))
		}
	}
	return out
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// inline handles **bold**, *italic*, ~~strike~~, `code`, [text](url) and
// backslash escapes inside one line.
func inline(s string, base Style, th Theme) Line {
	rs := []rune(s)
	var out Line
	var buf []rune
	bold, ital, strike := "", "", ""
	cur := func() Style {
		st := base
		if bold != "" {
			st.Bold = true
		}
		if ital != "" {
			st.Italic = true
		}
		if strike != "" {
			st.Strike = true
		}
		return st
	}
	flush := func() {
		if len(buf) > 0 {
			out = append(out, Seg{string(buf), cur()})
			buf = buf[:0]
		}
	}
	at := func(i int) rune {
		if i < 0 || i >= len(rs) {
			return ' '
		}
		return rs[i]
	}
	// closes reports whether mark, opened before from, has an end later on.
	closes := func(from int, mark string) bool {
		m := []rune(mark)
		for j := from + 1; j+len(m) <= len(rs); j++ {
			if string(rs[j:j+len(m)]) == mark && !unicode.IsSpace(rs[j-1]) {
				if m[0] == '_' && isWordRune(at(j+len(m))) {
					continue
				}
				return true
			}
		}
		return false
	}
	// toggle handles an emphasis mark at i; it returns how many runes it used.
	toggle := func(i int, mark string, state *string) int {
		n := len([]rune(mark))
		switch {
		case *state == mark && !unicode.IsSpace(at(i-1)) && !(mark[0] == '_' && isWordRune(at(i+n))):
			flush()
			*state = ""
			return n
		case *state == "" && !unicode.IsSpace(at(i+n)) && !(mark[0] == '_' && isWordRune(at(i-1))) && closes(i+n, mark):
			flush()
			*state = mark
			return n
		}
		return 0
	}

	for i := 0; i < len(rs); {
		c := rs[i]
		switch {
		case c == '\\' && i+1 < len(rs) && (unicode.IsPunct(rs[i+1]) || unicode.IsSymbol(rs[i+1])):
			buf = append(buf, rs[i+1])
			i += 2
			continue
		case c == '`':
			n := 1
			for at(i+n) == '`' && i+n < len(rs) {
				n++
			}
			end := -1
			for j := i + n; j+n <= len(rs); j++ {
				if rs[j] == '`' {
					k := 1
					for j+k < len(rs) && rs[j+k] == '`' {
						k++
					}
					if k == n {
						end = j
						break
					}
					j += k - 1
				}
			}
			if end >= 0 {
				flush()
				code := string(rs[i+n : end])
				if len(code) > 2 && strings.HasPrefix(code, " ") && strings.HasSuffix(code, " ") {
					code = code[1 : len(code)-1]
				}
				st := th.Code()
				st.Bold = base.Bold
				out = append(out, Seg{code, st})
				i = end + n
				continue
			}
			buf = append(buf, rs[i:i+n]...)
			i += n
			continue
		case c == '*' || c == '_':
			used := 0
			if at(i+1) == c && i+1 < len(rs) {
				used = toggle(i, string([]rune{c, c}), &bold)
			}
			if used == 0 {
				used = toggle(i, string(c), &ital)
			}
			if used > 0 {
				i += used
				continue
			}
		case c == '~' && at(i+1) == '~' && i+1 < len(rs):
			if used := toggle(i, "~~", &strike); used > 0 {
				i += used
				continue
			}
		case c == '[':
			// [text](url)
			depth, close := 0, -1
			for j := i; j < len(rs); j++ {
				if rs[j] == '[' {
					depth++
				} else if rs[j] == ']' {
					depth--
					if depth == 0 {
						close = j
						break
					}
				}
			}
			if close > i+1 && at(close+1) == '(' {
				end := -1
				for j := close + 2; j < len(rs); j++ {
					if rs[j] == ')' {
						end = j
						break
					}
				}
				if end > close+2 {
					flush()
					text, url := string(rs[i+1:close]), strings.TrimSpace(string(rs[close+2:end]))
					if k := strings.IndexAny(url, " \t"); k > 0 {
						url = url[:k] // drop the "title" part
					}
					st := cur()
					st.Under = true
					out = append(out, inline(text, st, th)...)
					if url != text {
						out = append(out, Seg{" (" + url + ")", Dim})
					}
					i = end + 1
					continue
				}
			}
		}
		buf = append(buf, c)
		i++
	}
	flush()
	return out
}

type mdCell struct {
	r  rune
	w  int
	st Style
}

// Characters that must not begin a row.
const noLineStart = "，。、；：？！）》」』】〉”’,.;:?!)]}"

// Wrap breaks a line into rows of at most width columns, at blanks and
// between CJK characters where it can.
func Wrap(l Line, width int) []Line { return wrap(l, width, nil) }

// wrap breaks a line into rows of at most width columns. Rows after the
// first begin with hang. It prefers to break at blanks and between CJK
// characters, and cuts a long word only when there is no other way.
func wrap(l Line, width int, hang Line) []Line {
	if width <= 0 || l.Width() <= width {
		return []Line{l}
	}
	hw := hang.Width()
	if width-hw < 8 {
		hang, hw = nil, 0
	}
	var cells []mdCell
	for _, s := range l {
		for _, r := range s.Text {
			cells = append(cells, mdCell{r, cond.RuneWidth(r), s.St})
		}
	}
	build := func(part []mdCell, first bool) Line {
		for len(part) > 0 && part[len(part)-1].r == ' ' {
			part = part[:len(part)-1]
		}
		var row Line
		if !first {
			row = append(row, hang...)
		}
		for i := 0; i < len(part); {
			j := i
			var b strings.Builder
			for j < len(part) && part[j].st == part[i].st {
				b.WriteRune(part[j].r)
				j++
			}
			row = append(row, Seg{b.String(), part[i].st})
			i = j
		}
		return row
	}

	var out []Line
	start, col := 0, 0
	for i := 0; i < len(cells); i++ {
		if col+cells[i].w <= width {
			col += cells[i].w
			continue
		}
		// cells[i] does not fit: find where the next row starts
		p := i
		for j := i; j > start; j-- {
			a, b := cells[j-1], cells[j]
			if strings.ContainsRune(noLineStart, b.r) {
				// A row never starts with a closing mark: it takes the
				// word before it along.
				continue
			}
			if b.r == ' ' || a.r == ' ' || a.w == 2 || b.w == 2 {
				p = j
				break
			}
		}
		if p > start+1 && strings.ContainsRune(noLineStart, cells[p].r) {
			p--
		}
		// leading blanks of the first row are indentation, never a place to break
		if len(out) == 0 && strings.TrimLeft(string(cellRunes(cells[start:p])), " ") == "" {
			p = i
		}
		if p <= start {
			p = max(i, start+1)
		}
		out = append(out, build(cells[start:p], len(out) == 0))
		start = p
		for start < len(cells) && cells[start].r == ' ' {
			start++
		}
		i, col = start-1, hw
	}
	if start < len(cells) {
		out = append(out, build(cells[start:], len(out) == 0))
	}
	return out
}

func cellRunes(cs []mdCell) []rune {
	rs := make([]rune, len(cs))
	for i, c := range cs {
		rs[i] = c.r
	}
	return rs
}
