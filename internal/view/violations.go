package view

import (
	"strings"
	"time"

	"github.com/qiaohao/td/internal/td"
)

// Violations explains rule violations the way design section 4.3 shows them:
// the parent on one row, the children that stick out below it. Todos whose
// UID is in fresh are new and have no number yet.
func Violations(issues []td.Issue, now time.Time, fresh map[int]bool) []string {
	var out []string
	type group struct {
		bound *td.Item
		kids  []*td.Item
		notes map[*td.Item][]string
	}
	var groups []*group
	byBound := map[*td.Item]*group{}
	for _, is := range issues {
		if is.Sev != td.Fail {
			continue
		}
		if is.Bound == nil || is.Item == nil {
			msg := is.Msg
			if is.Item != nil && is.Kind == td.KindOrder {
				msg = "「" + is.Item.Title + "」的开始比截止还晚: " + RangeText(is.Item, now)
			}
			out = append(out, msg)
			continue
		}
		g := byBound[is.Bound]
		if g == nil {
			g = &group{bound: is.Bound, notes: map[*td.Item][]string{}}
			byBound[is.Bound] = g
			groups = append(groups, g)
		}
		if _, seen := g.notes[is.Item]; !seen {
			g.kids = append(g.kids, is.Item)
		}
		g.notes[is.Item] = append(g.notes[is.Item], is.Note)
	}
	for _, g := range groups {
		out = append(out, "子待办的时间必须落在父待办里面")
		id := func(it *td.Item) string {
			if fresh[it.UID()] {
				return ""
			}
			return it.ID()
		}
		all := append([]*td.Item{g.bound}, g.kids...)
		idW, titleW, startW, dueW := 0, 0, 0, 0
		for _, it := range all {
			idW = max(idW, W(id(it)))
			titleW = max(titleW, W(it.Title))
			if it.Start != nil {
				startW = max(startW, W(it.Start.Short(now)))
			}
			if it.Due != nil {
				dueW = max(dueW, W(it.Due.Short(now)))
			}
		}
		for i, it := range all {
			role := "子"
			if i == 0 {
				role = "父"
			}
			start, due := "", ""
			if it.Start != nil {
				start = it.Start.Short(now)
			}
			if it.Due != nil {
				due = it.Due.Short(now)
			}
			l := "  " + role + "  " + PadR(id(it), idW) + "  " + PadR(it.Title, titleW) + "   "
			if start != "" || due != "" {
				l += PadL(start, startW) + " ~ " + PadR(due, dueW)
			} else {
				l += strings.Repeat(" ", startW+3+dueW)
			}
			if i > 0 {
				l += "   <- " + strings.Join(g.notes[it], "，")
			}
			out = append(out, strings.TrimRight(l, " "))
		}
	}
	return out
}
