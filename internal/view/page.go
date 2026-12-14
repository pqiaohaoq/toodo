package view

import (
	"time"

	"github.com/qiaohao/td/internal/td"
)

// PageOpts is what the command line knows when it prints a whole view.
type PageOpts struct {
	Now   time.Time
	Width int // terminal width, 0 = no limit
	Zoom  Zoom
}

func withBar(th Theme, group int, l Line) string {
	return th.Render(append(Line{th.Bar(group)}, l...), "")
}

func indent(th Theme, l Line) string {
	if len(l) == 0 {
		return ""
	}
	return " " + th.Render(l, "")
}

func emptyNote(doc *td.Doc, q Query) Line {
	if doc.Len() == 0 {
		return T("还没有待办。用 td add <标题> 添加第一条", Dim)
	}
	return T("这个范围里没有待办 (全部 "+itoa(doc.Len())+" 项)", Dim)
}

// ListPage is everything `td ls` prints.
func ListPage(doc *td.Doc, q Query, th Theme, o PageOpts) []string {
	var out []string
	if label := Heading(q, o.Now); len(label) > 0 {
		out = append(out, indent(th, label))
	}
	rows := Rows(doc, q, o.Now)
	if len(rows) == 0 {
		return append(out, indent(th, emptyNote(doc, q)))
	}
	t := List(rows, th, ListOpts{Now: o.Now, Width: max(o.Width-1, 0)})
	out = append(out, indent(th, t.Header))
	for i, l := range t.Rows {
		out = append(out, withBar(th, rows[i].Group, l))
	}
	return append(out, "", indent(th, Summary(doc, q, o.Now)))
}

// GanttAxis is the stretch of days a window puts on the time axis. Zero
// values mean "fit the todos". The today window shows this week, so that
// there is something to look at.
func GanttAxis(w td.Window, now time.Time) (from, to time.Time) {
	if w.Kind == td.WinToday {
		week := td.MakeWindow(td.WinWeek, now)
		return week.From, week.To
	}
	return w.From, w.To
}

// GanttPage is everything `td gantt` prints.
func GanttPage(doc *td.Doc, q Query, th Theme, o PageOpts) []string {
	var out []string
	if label := Heading(q, o.Now); len(label) > 0 {
		out = append(out, indent(th, label))
	}
	rows := Rows(doc, q, o.Now)
	if len(rows) == 0 {
		return append(out, indent(th, emptyNote(doc, q)))
	}
	from, to := GanttAxis(q.Win, o.Now)
	c := Gantt(rows, th, GanttOpts{Now: o.Now, Width: max(o.Width-1, 0), From: from, To: to, Zoom: o.Zoom})
	out = append(out, indent(th, c.Header[0]), indent(th, c.Header[1]))
	for i, l := range c.Rows {
		out = append(out, withBar(th, rows[i].Group, l))
	}
	return append(out, "", indent(th, c.Legend))
}
