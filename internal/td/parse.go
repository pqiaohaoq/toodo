package td

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Severity tells a rule violation from a remark.
type Severity int

const (
	Warn Severity = iota
	Fail
)

// Kinds of issues.
const (
	KindSyntax     = "syntax"      // a line the parser cannot place
	KindFence      = "fence"       // code block without an end
	KindMisplaced  = "misplaced"   // description written after the children
	KindOrder      = "order"       // start after due
	KindStartEarly = "start-early" // starts before the parent does
	KindStartLate  = "start-late"  // starts after the parent ends
	KindDueLate    = "due-late"    // ends after the parent does
	KindDueEarly   = "due-early"   // ends before the parent starts
	KindStatus     = "status"      // parent checkbox disagrees with children
)

// Issue is something wrong, or worth a remark, in a document.
type Issue struct {
	Sev   Severity
	Kind  string
	Line  int    // line in the file, 0 when unknown
	Item  *Item  // the todo concerned, nil for pure syntax problems
	Bound *Item  // the ancestor whose window is violated
	Msg   string // full sentence
	Note  string // short remark for the side of a table, e.g. 截止晚了 3 天
}

func (i Issue) key() string {
	a, b := 0, 0
	if i.Item != nil {
		a = i.Item.uid
	}
	if i.Bound != nil {
		b = i.Bound.uid
	}
	// The note is part of the identity: a violation that gets worse (or just
	// different) counts as a new one.
	return fmt.Sprintf("%s/%d/%d/%s", i.Kind, a, b, i.Note)
}

// HasErrors reports whether any issue is a real error.
func HasErrors(list []Issue) bool {
	for _, i := range list {
		if i.Sev == Fail {
			return true
		}
	}
	return false
}

// NewErrors returns the errors in after that are not in before, matching
// todos by identity. It is how a change is judged: old problems in the file
// do not block unrelated edits, new ones do.
func NewErrors(before, after []Issue) []Issue {
	old := map[string]bool{}
	for _, i := range before {
		if i.Sev == Fail {
			old[i.key()] = true
		}
	}
	var out []Issue
	for _, i := range after {
		if i.Sev == Fail && !old[i.key()] {
			out = append(out, i)
		}
	}
	return out
}

const datePat = `\d{4}-\d{2}-\d{2}(?:T\d{2}:\d{2})?`

var (
	todoRe       = regexp.MustCompile(`^\[([ xX\-])\](?:[ \t\x{3000}]+(.*))?$`)
	tagRe        = regexp.MustCompile(`^#[^\s#]+$`)
	rangeRe      = regexp.MustCompile(`^(` + datePat + `)?\.\.(` + datePat + `)?$`)
	looseRangeRe = regexp.MustCompile(`^[0-9T:/.\-]*\.\.[0-9T:/.\-]*$`)
)

// LooksLikeTodo reports whether a line, ignoring indentation, would be read
// as a todo line.
func LooksLikeTodo(line string) bool {
	return todoRe.MatchString(strings.TrimSpace(line))
}

// Head is what a todo line says after the checkbox.
type Head struct {
	Title string
	Start *Moment
	Due   *Moment
	Tags  []string
}

// ParseHead reads "标题 开始..截止 #标签 #标签". It works from the end of the
// line: tags and the time range are picked off, the rest is the title.
func ParseHead(s string) (Head, error) {
	var h Head
	seenRange := false
	end := len(s)
	for {
		rest := strings.TrimRightFunc(s[:end], unicode.IsSpace)
		end = len(rest)
		start := 0 // where the last word begins
		if i := strings.LastIndexFunc(rest, unicode.IsSpace); i >= 0 {
			_, size := utf8.DecodeRuneInString(rest[i:])
			start = i + size
		}
		tok := rest[start:]
		switch {
		case tagRe.MatchString(tok):
			// Reading backwards: an earlier copy of a tag wins over a later one.
			t := tok[1:]
			for i, x := range h.Tags {
				if x == t {
					h.Tags = append(h.Tags[:i:i], h.Tags[i+1:]...)
					break
				}
			}
			h.Tags = append([]string{t}, h.Tags...)
			end = start
			continue
		case tok != ".." && rangeRe.MatchString(tok):
			if seenRange {
				return h, fmt.Errorf("一条待办只能写一个时间段，这里写了两个")
			}
			seenRange = true
			m := rangeRe.FindStringSubmatch(tok)
			if m[1] != "" {
				v, err := ParseMoment(m[1])
				if err != nil {
					return h, err
				}
				h.Start = &v
			}
			if m[2] != "" {
				v, err := ParseMoment(m[2])
				if err != nil {
					return h, err
				}
				h.Due = &v
			}
			end = start
			continue
		case tok != ".." && looseRangeRe.MatchString(tok) && strings.ContainsAny(tok, "0123456789"):
			return h, fmt.Errorf("时间段写法不对: %s（要写成 2026-12-07..2026-12-25，月和日都是两位）", tok)
		}
		break
	}
	h.Title = strings.TrimSpace(s[:end])
	if h.Title == "" {
		return h, fmt.Errorf("待办没有标题")
	}
	return h, nil
}

// Apply copies a parsed head onto a todo.
func (h Head) Apply(it *Item) {
	it.Title, it.Start, it.Due, it.Tags = h.Title, h.Start, h.Due, h.Tags
}

// HeadText is the part of a todo line after the checkbox, in the canonical
// order.
func (it *Item) HeadText() string {
	var b strings.Builder
	b.WriteString(it.Title)
	if it.Start != nil || it.Due != nil {
		b.WriteByte(' ')
		if it.Start != nil {
			b.WriteString(it.Start.String())
		}
		b.WriteString("..")
		if it.Due != nil {
			b.WriteString(it.Due.String())
		}
	}
	for _, t := range it.Tags {
		b.WriteString(" #" + t)
	}
	return b.String()
}

const tabCols = 4

func indentCols(line string) int {
	n := 0
	for _, r := range line {
		switch r {
		case ' ':
			n++
		case '\t':
			n += tabCols
		default:
			return n
		}
	}
	return n
}

// stripCols removes up to n columns of leading blanks.
func stripCols(line string, n int) string {
	col := 0
	for i, r := range line {
		if col >= n {
			return strings.Repeat(" ", col-n) + line[i:]
		}
		switch r {
		case ' ':
			col++
		case '\t':
			col += tabCols
		default:
			return line[i:]
		}
	}
	return ""
}

// fenceOpen recognises the start of a Markdown code block.
func fenceOpen(body string) (ch byte, n int, ok bool) {
	if len(body) < 3 || (body[0] != '`' && body[0] != '~') {
		return 0, 0, false
	}
	ch = body[0]
	for n < len(body) && body[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.ContainsRune(body[n:], '`') {
		return 0, 0, false
	}
	return ch, n, true
}

func fenceClose(body string, ch byte, n int) bool {
	k := 0
	for k < len(body) && body[k] == ch {
		k++
	}
	return k >= n && strings.TrimSpace(body[k:]) == ""
}

type parser struct {
	doc    *Doc
	stack  []*Item
	blanks int

	fenceOn    bool
	fenceCh    byte
	fenceLen   int
	fenceLine  int
	fenceOwner *Item

	warnedMisplaced map[*Item]bool
}

// Parse reads the text of a .td file. It never fails: whatever cannot be
// understood is reported in Doc.Issues.
func Parse(data []byte) *Doc {
	d := NewDoc()
	text := strings.TrimPrefix(string(data), "\uFEFF")
	d.CRLF = strings.Contains(text, "\r\n")
	lines := strings.Split(text, "\n")
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	p := &parser{doc: d, warnedMisplaced: map[*Item]bool{}}
	for i, raw := range lines {
		p.line(i+1, strings.TrimSuffix(raw, "\r"))
	}
	if p.fenceOn {
		p.issue(Warn, KindFence, p.fenceLine, p.fenceOwner,
			"这里开始的代码块没有收尾，后面的内容全被当成了描述；在结尾补一行 "+strings.Repeat(string(p.fenceCh), p.fenceLen))
	}
	d.TrailingBlank = p.blanks
	d.Root.Walk(finalizeDesc)
	return d
}

func (p *parser) issue(sev Severity, kind string, line int, it *Item, msg string) {
	p.doc.Issues = append(p.doc.Issues, Issue{Sev: sev, Kind: kind, Line: line, Item: it, Msg: msg})
}

func (p *parser) line(no int, raw string) {
	if p.fenceOn {
		p.fenceOwner.rawDesc = append(p.fenceOwner.rawDesc, raw)
		if fenceClose(strings.TrimSpace(raw), p.fenceCh, p.fenceLen) {
			p.fenceOn = false
		}
		return
	}
	if strings.TrimSpace(raw) == "" {
		p.blanks++
		return
	}
	indent := indentCols(raw)
	body := strings.TrimSpace(raw)

	if m := todoRe.FindStringSubmatch(body); m != nil {
		for len(p.stack) > 0 && p.stack[len(p.stack)-1].indent >= indent {
			p.stack = p.stack[:len(p.stack)-1]
		}
		parent := p.doc.Root
		if len(p.stack) > 0 {
			parent = p.stack[len(p.stack)-1]
		}
		it := &Item{uid: nextUID(), Line: no, indent: indent, BlankBefore: p.blanks, Title: "?"}
		p.blanks = 0
		switch m[1] {
		case "x", "X":
			it.Status = Done
		case "-":
			it.Status = Doing
		}
		h, err := ParseHead(m[2])
		if err != nil {
			p.issue(Fail, KindSyntax, no, nil, err.Error())
			if h.Title == "" {
				h.Title = "?"
			}
		}
		h.Apply(it)
		it.Parent = parent
		parent.Children = append(parent.Children, it)
		p.stack = append(p.stack, it)
		return
	}

	// Not a todo line: it must be the description of the nearest todo that
	// is indented less.
	var owner *Item
	for j := len(p.stack) - 1; j >= 0; j-- {
		if p.stack[j].indent < indent {
			owner = p.stack[j]
			break
		}
	}
	if owner == nil {
		p.blanks = 0
		p.issue(Fail, KindSyntax, no, nil,
			"看不懂这一行：待办要以 [ ]、[-] 或 [x] 开头；描述要写在它的待办下面，并且多缩进一层")
		return
	}
	if len(owner.Children) > 0 && !p.warnedMisplaced[owner] {
		p.warnedMisplaced[owner] = true
		p.issue(Warn, KindMisplaced, no, owner,
			fmt.Sprintf("这段描述写在了子待办后面，会被算作「%s」的描述；下次保存时会挪到子待办前面", owner.Title))
	}
	for ; p.blanks > 0; p.blanks-- {
		owner.rawDesc = append(owner.rawDesc, "")
	}
	owner.rawDesc = append(owner.rawDesc, raw)
	if ch, n, ok := fenceOpen(body); ok {
		p.fenceOn, p.fenceCh, p.fenceLen, p.fenceLine, p.fenceOwner = true, ch, n, no, owner
	}
}

// finalizeDesc removes the file indentation from the collected description
// lines. The base is one level below the todo, or less when the text itself
// is indented less (files written by hand with 2 spaces).
func finalizeDesc(it *Item) {
	raw := it.rawDesc
	it.rawDesc = nil
	for len(raw) > 0 && strings.TrimSpace(raw[len(raw)-1]) == "" {
		raw = raw[:len(raw)-1]
	}
	if len(raw) == 0 {
		return
	}
	base := it.indent + tabCols
	for _, l := range raw {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if n := indentCols(l); n > it.indent && n < base {
			base = n
		}
	}
	it.Desc = make([]string, len(raw))
	for i, l := range raw {
		if strings.TrimSpace(l) != "" {
			it.Desc[i] = stripCols(l, base)
		}
	}
}

// CleanDesc prepares description text typed by a person for storage: blank
// edges are dropped, lines that would be mistaken for todos get a backslash,
// and an open code block is closed.
func CleanDesc(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return nil
	}
	out := make([]string, 0, len(lines)+1)
	fenceOn, fenceCh, fenceLen := false, byte(0), 0
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			out = append(out, "")
			continue
		}
		body := strings.TrimSpace(l)
		switch {
		case fenceOn:
			if fenceClose(body, fenceCh, fenceLen) {
				fenceOn = false
			}
		default:
			if ch, n, ok := fenceOpen(body); ok {
				fenceOn, fenceCh, fenceLen = true, ch, n
			} else if LooksLikeTodo(l) {
				i := strings.Index(l, "[")
				l = l[:i] + `\` + l[i:]
			}
		}
		out = append(out, l)
	}
	if fenceOn {
		out = append(out, strings.Repeat(string(fenceCh), fenceLen))
	}
	return out
}
