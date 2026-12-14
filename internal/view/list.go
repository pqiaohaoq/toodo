package view

import (
	"strings"
	"time"

	"github.com/qiaohao/td/internal/td"
)

// ListOpts controls the list.
type ListOpts struct {
	Now   time.Time
	Width int // columns available for one row, 0 = no limit
}

// Table is a rendered list or chart body. The lines do not include the
// coloured bar at the very left; the caller puts it in front.
type Table struct {
	Header Line
	Rows   []Line
}

const (
	minIDW    = 5
	minTitleW = 16
	gap       = "  "
)

// titleCell draws the tree lines, the title and the ≡ mark into w columns.
func titleCell(r Row, th Theme, w int) Line {
	it := r.Item
	st := Plain
	switch {
	case r.Context || it.Eff() == td.Done:
		st = Dim
	case len(it.Children) > 0:
		st = th.Parent()
	}
	mark := ""
	if it.HasDesc() {
		mark = " ≡"
	}
	if r.Folded {
		mark += " +" + itoa(it.Count())
	}
	room := w - W(r.Prefix) - W(mark)
	if room < 1 {
		room = 1
	}
	l := Line{}.Add(r.Prefix, th.Tree()).Add(Ellipsis(it.Title, room), st).Add(mark, Dim)
	return l.Fit(w)
}

func titleWidth(r Row) int {
	n := W(r.Prefix) + W(r.Item.Title)
	if r.Item.HasDesc() {
		n += 2
	}
	if r.Folded {
		n += 2 + len(itoa(r.Item.Count()))
	}
	return n
}

// progressCell is what the 进度 column says: a bar for parents, a reminder
// for leaves that are overdue or due within three days.
func progressCell(r Row, th Theme, now time.Time) Line {
	it := r.Item
	var l Line
	if len(it.Children) > 0 {
		l = ProgressText(th, it)
	} else if text, kind, days := it.DueNote(now); kind < 0 {
		l = T(text, Red)
	} else if kind > 0 && days <= 3 {
		l = T(text, Yellow)
	}
	if r.Context {
		l = T(l.Plain(), Dim)
	}
	return l
}

// List renders the rows as the table of design section 6.1.
func List(rows []Row, th Theme, o ListOpts) Table {
	idW, titleW, startW, dueW, progW, tagsW := minIDW, minTitleW, 0, 0, W("进度"), 0
	hasRange := false
	progs := make([]Line, len(rows))
	tags := make([]string, len(rows))
	maxPrefix := 0
	for i, r := range rows {
		it := r.Item
		idW = max(idW, W(r.ID))
		titleW = max(titleW, titleWidth(r))
		maxPrefix = max(maxPrefix, W(r.Prefix))
		if it.Start != nil {
			startW = max(startW, W(it.Start.Short(o.Now)))
			hasRange = true
		}
		if it.Due != nil {
			dueW = max(dueW, W(it.Due.Short(o.Now)))
			hasRange = true
		}
		progs[i] = progressCell(r, th, o.Now)
		progW = max(progW, progs[i].Width())
		if len(it.Tags) > 0 {
			tags[i] = "#" + strings.Join(it.Tags, " #")
		}
		tagsW = max(tagsW, W(tags[i]))
	}
	rangeW := W("起止")
	if hasRange {
		rangeW = max(rangeW, startW+3+dueW)
	}
	showTags := true

	// Too wide for the terminal: first squeeze the title, then give up the
	// tag column, then squeeze the title some more.
	if o.Width > 0 {
		fixed := idW + 2 + 5 + 2 + rangeW + 2 + progW + 2
		total := func() int {
			n := fixed + titleW
			if showTags {
				n += tagsW
			}
			return n
		}
		natural := titleW
		if over := total() - o.Width; over > 0 {
			titleW = max(minTitleW, titleW-over)
		}
		if total() > o.Width {
			// Without the tags the title gets its room back first.
			showTags = false
			fixed -= 2
			titleW = natural
			if over := total() - o.Width; over > 0 {
				titleW = max(maxPrefix+6, titleW-over)
			}
		}
	}

	head := Line{}.
		Add(PadR("ID", idW)+gap, Dim).
		Add("状态 ", Dim).
		Add(PadR("事项", titleW)+gap, Dim).
		Add(PadR("起止", rangeW)+gap, Dim).
		Add(PadR("进度", progW), Dim)
	if showTags {
		head = head.Add(gap+"标签", Dim)
	}
	t := Table{Header: head.TrimRight()}

	for i, r := range rows {
		it := r.Item
		eff := it.Eff()
		faded := r.Context || eff == td.Done
		base := Plain
		if faded {
			base = Dim
		}
		boxSt := StatusStyle(eff)
		if r.Context {
			boxSt = Dim
		}
		l := Line{}.
			Add(PadR(r.ID, idW)+gap, Dim).
			Add(eff.Box(), boxSt).Add(gap, Plain)
		l = append(l, titleCell(r, th, titleW)...)
		l = l.Add(gap, Plain)

		// start, right-aligned ~ due
		start, due := "", ""
		if it.Start != nil {
			start = it.Start.Short(o.Now)
		}
		if it.Due != nil {
			due = it.Due.Short(o.Now)
		}
		switch {
		case start == "" && due == "":
			l = l.Add(strings.Repeat(" ", rangeW), Plain)
		default:
			dueSt := base
			if !r.Context && it.Overdue(o.Now) {
				dueSt = Red
			}
			used := startW + 3 + dueW
			l = l.Add(PadL(start, startW)+" ~ ", base).Add(PadR(due, dueW), dueSt).
				Add(strings.Repeat(" ", rangeW-used), Plain)
		}
		l = l.Add(gap, Plain)
		l = append(l, progs[i].Fit(progW)...)
		if showTags && tags[i] != "" {
			tagSt := Cyan
			if r.Context {
				tagSt = Dim
			}
			l = l.Add(gap, Plain).Add(tags[i], tagSt)
		}
		t.Rows = append(t.Rows, l.TrimRight())
	}
	return t
}

// Summary is the line under the list: 11 项 | 已完成 2 | …
func Summary(doc *td.Doc, q Query, now time.Time) Line {
	s := Tally(doc, q, now)
	var parts []string
	if q.Filtered() {
		name := FilterName(q)
		parts = append(parts, name+" "+itoa(s.Total)+" 项 (全部 "+itoa(doc.Len())+" 项)")
	} else {
		parts = append(parts, itoa(s.Total)+" 项")
	}
	if s.Done > 0 {
		parts = append(parts, "已完成 "+itoa(s.Done))
	}
	if s.Doing > 0 {
		parts = append(parts, "进行中 "+itoa(s.Doing))
	}
	l := T(strings.Join(parts, " | "), Dim)
	if s.Overdue > 0 {
		l = l.Add(" | ", Dim).Add("逾期 "+itoa(s.Overdue), Red)
	}
	if !q.Filtered() {
		l = l.Add(" | 今天 "+now.Format("2006-01-02"), Dim)
	}
	return l
}

// FilterName names the active filters briefly: 今日, 本周 #开发, 窗口内 …
func FilterName(q Query) string {
	var parts []string
	switch q.Win.Kind {
	case td.WinAll:
	case td.WinCustom:
		parts = append(parts, "窗口内")
	default:
		parts = append(parts, q.Win.Name())
	}
	for _, t := range q.Tags {
		parts = append(parts, "#"+t)
	}
	if q.Text != "" {
		parts = append(parts, "含“"+q.Text+"”")
	}
	return strings.Join(parts, " ")
}

// SortLabel says how the todos are sorted: 排序: 状态, 截止↓
func SortLabel(o td.Order) Line {
	if len(o) == 0 {
		return nil
	}
	return T("排序: "+o.Label(), Dim)
}

// Heading is the line above a view that is filtered or sorted, empty when
// it is neither: 本周 12-14 ~ 12-20  #开发  排序: 状态, 截止↓
func Heading(q Query, now time.Time) Line {
	l := FilterLabel(q, now)
	if s := SortLabel(q.Sort); len(s) > 0 {
		if len(l) > 0 {
			l = l.Add("  ", Plain)
		}
		l = append(l, s...)
	}
	return l
}

// FilterLabel is the heading above a filtered view: 本周 12-14 ~ 12-20  #开发
func FilterLabel(q Query, now time.Time) Line {
	var l Line
	if q.Win.Kind != td.WinAll {
		l = l.Add(q.Win.Label(now), Bold)
	}
	for _, t := range q.Tags {
		if len(l) > 0 {
			l = l.Add("  ", Plain)
		}
		l = l.Add("#"+t, Cyan)
	}
	return l
}
