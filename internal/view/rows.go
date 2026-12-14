package view

import (
	"strconv"
	"strings"
	"time"

	"github.com/qiaohao/td/internal/td"
)

// Query says which todos to show.
type Query struct {
	Win    td.Window
	Tags   []string     // every tag must be carried, own or inherited
	Text   string       // search in titles and tags
	Folded map[int]bool // by Item.UID: children hidden
	Sort   td.Order     // among todos side by side; empty = as in the file
}

// Match reports whether a todo itself passes the filters.
func (q Query) Match(it *td.Item, now time.Time) bool {
	for _, t := range q.Tags {
		if !it.HasTag(t) {
			return false
		}
	}
	if !it.InWindow(q.Win, now) {
		return false
	}
	if q.Text != "" {
		needle := strings.ToLower(q.Text)
		hit := strings.Contains(strings.ToLower(it.Title), needle)
		for _, t := range it.Tags {
			if strings.Contains(strings.ToLower(t), strings.TrimPrefix(needle, "#")) {
				hit = true
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

// Filtered reports whether the query hides anything at all.
func (q Query) Filtered() bool {
	return q.Win.Kind != td.WinAll || len(q.Tags) > 0 || q.Text != ""
}

// Row is one todo as it appears on screen.
type Row struct {
	Item    *td.Item
	ID      string
	Prefix  string // tree lines in front of the title
	Context bool   // shown only because a descendant matches; drawn grey
	Group   int    // which top-level block on screen, for the bar colour
	Folded  bool   // has children that are hidden by folding
}

// Rows lists the todos that pass the query, each with the ancestors needed to
// keep the tree connected. They come in the order of the file unless the
// query sorts them; sorting happens among the todos of one parent, after the
// filtering, so the tree stays whole.
func Rows(doc *td.Doc, q Query, now time.Time) []Row {
	match := map[*td.Item]bool{}
	visible := map[*td.Item]bool{}
	var mark func(it *td.Item) bool
	mark = func(it *td.Item) bool {
		m := q.Match(it, now)
		v := m
		for _, c := range it.Children {
			if mark(c) {
				v = true
			}
		}
		match[it], visible[it] = m, v
		return v
	}
	for _, c := range doc.Root.Children {
		mark(c)
	}

	shown := func(items []*td.Item) []*td.Item {
		var out []*td.Item
		for _, c := range items {
			if visible[c] {
				out = append(out, c)
			}
		}
		q.Sort.Sort(out)
		return out
	}

	var rows []Row
	group := -1
	var emit func(it *td.Item, lead string, branch string)
	emit = func(it *td.Item, lead, branch string) {
		kids := shown(it.Children)
		folded := len(kids) > 0 && q.Folded[it.UID()] && q.Text == ""
		rows = append(rows, Row{
			Item: it, ID: it.ID(), Prefix: lead + branch,
			Context: !match[it], Group: group, Folded: folded,
		})
		if folded {
			return
		}
		next := lead
		switch branch {
		case "├─ ":
			next += "│  "
		case "└─ ":
			next += "   "
		}
		for i, c := range kids {
			b := "├─ "
			if i == len(kids)-1 {
				b = "└─ "
			}
			emit(c, next, b)
		}
	}
	for _, c := range shown(doc.Root.Children) {
		group++
		emit(c, "", "")
	}
	return rows
}

// Stats summarises the todos that match a query.
type Stats struct {
	Total, Done, Doing, Overdue int
}

// Tally counts the matching todos, folded or not.
func Tally(doc *td.Doc, q Query, now time.Time) Stats {
	var s Stats
	doc.Root.Walk(func(it *td.Item) {
		if !q.Match(it, now) {
			return
		}
		s.Total++
		switch it.Eff() {
		case td.Done:
			s.Done++
		case td.Doing:
			s.Doing++
		}
		if it.Overdue(now) {
			s.Overdue++
		}
	})
	return s
}

// ProgressBar draws a 10-cell bar.
func ProgressBar(th Theme, done, total, cells int) Line {
	fill := 0
	if total > 0 {
		fill = (done*cells*2 + total) / (2 * total)
		if fill >= cells && done < total {
			fill = cells - 1
		}
	}
	return Line{}.Add(strings.Repeat("█", fill), Green).Add(strings.Repeat("░", cells-fill), th.Tree())
}

// ProgressText is the bar followed by 2/6 33%.
func ProgressText(th Theme, it *td.Item) Line {
	done, total := it.Progress()
	l := ProgressBar(th, done, total, 10)
	return l.Add(" "+itoa(done)+"/"+itoa(total)+" "+itoa(td.Percent(done, total))+"%", Plain)
}

// RangeText is 12-07 ~ 12-25, or one-sided, or empty.
func RangeText(it *td.Item, now time.Time) string {
	switch {
	case it.Start != nil && it.Due != nil:
		return it.Start.Short(now) + " ~ " + it.Due.Short(now)
	case it.Start != nil:
		return it.Start.Short(now) + " ~"
	case it.Due != nil:
		return "~ " + it.Due.Short(now)
	}
	return ""
}

// StatusStyle is the colour of a checkbox.
func StatusStyle(s td.Status) Style {
	switch s {
	case td.Done:
		return Green
	case td.Doing:
		return Yellow
	}
	return Plain
}

func itoa(n int) string { return strconv.Itoa(n) }
