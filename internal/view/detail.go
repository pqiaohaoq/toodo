package view

import (
	"time"

	"github.com/qiaohao/td/internal/td"
)

// Detail is the head of the detail view: title, time, progress and tags.
// The description is rendered separately with Markdown.
func Detail(it *td.Item, th Theme, now time.Time) []Line {
	eff := it.Eff()
	titleSt := Bold
	if len(it.Children) > 0 {
		titleSt = th.Parent()
	}
	out := []Line{
		Line{}.Add(it.ID()+"  ", Dim).Add(eff.Box(), StatusStyle(eff)).Add(" "+it.Title, titleSt),
	}

	when := append(T("时间  ", Dim), whenText(it, now, "没写")...)
	out = append(out, when)

	if len(it.Children) > 0 {
		out = append(out, append(T("进度  ", Dim), ProgressText(th, it)...))
	} else {
		out = append(out, T("状态  ", Dim).Add(eff.Name(), StatusStyle(eff)))
	}

	inherited := it.InheritedTags()
	if len(it.Tags)+len(inherited) > 0 {
		l := T("标签", Dim)
		for _, t := range it.Tags {
			l = l.Add("  #"+t, Cyan)
		}
		for _, t := range inherited {
			l = l.Add("  #"+t, Cyan).Add("(继承)", Dim)
		}
		out = append(out, l)
	}
	return out
}

// whenText says when a todo happens: its dates and how the deadline stands.
// A todo without dates of its own gets none and the ancestor whose time it
// goes by.
func whenText(it *td.Item, now time.Time, none string) Line {
	var when Line
	if rng := RangeText(it, now); rng != "" {
		when = when.Add(rng, Plain)
		if note, kind, days := it.DueNote(now); note != "" {
			st := Dim
			switch {
			case kind < 0:
				st = Red
			case days <= 3:
				st = Yellow
			}
			when = when.Add("  "+note, st)
		}
		return when
	}
	when = when.Add(none, Dim)
	s, so := it.EffStart()
	d, do := it.EffDue()
	if s != nil || d != nil {
		owner := so
		if owner == nil {
			owner = do
		}
		rng := ""
		switch {
		case s != nil && d != nil:
			rng = s.Short(now) + " ~ " + d.Short(now)
		case s != nil:
			rng = s.Short(now) + " ~"
		default:
			rng = "~ " + d.Short(now)
		}
		when = when.Add("  (跟着 "+owner.ID()+" "+owner.Title+": "+rng+")", Dim)
	}
	return when
}

// Brief is the head of the detail pane of the full-screen UI (design section
// 6.3): status, time and progress on one line, the tags on the next.
func Brief(it *td.Item, th Theme, now time.Time) []Line {
	eff := it.Eff()
	l := Line{}.Add(eff.Box()+" "+eff.Name(), StatusStyle(eff)).Add("  ", Plain)
	l = append(l, whenText(it, now, "没写时间")...)
	if len(it.Children) > 0 {
		l = append(l.Add("  ", Plain), ProgressText(th, it)...)
	}
	out := []Line{l}
	var tags Line
	for _, t := range it.Tags {
		tags = tags.Add("#"+t, Cyan).Add("  ", Plain)
	}
	for _, t := range it.InheritedTags() {
		tags = tags.Add("#"+t, Cyan).Add("(继承)", Dim).Add("  ", Plain)
	}
	if len(tags) > 0 {
		out = append(out, tags.TrimRight())
	}
	return out
}

// DetailPage is everything `td show` prints.
func DetailPage(it *td.Item, th Theme, now time.Time, width int) []string {
	var out []string
	for _, l := range Detail(it, th, now) {
		out = append(out, th.Render(l, ""))
	}
	if it.HasDesc() {
		out = append(out, "")
		for _, l := range Markdown(it.Desc, th, width) {
			out = append(out, th.Render(l, ""))
		}
	}
	return out
}
