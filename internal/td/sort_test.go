package td

import (
	"strings"
	"testing"
)

func TestParseOrder(t *testing.T) {
	for in, want := range map[string]string{
		"status,due":           "status,due",
		"状态，-截止":               "status,-due",
		" Start  -PROGRESS\t":  "start,-progress",
		"进度,开始,截止,状态":          "progress,start,due,status",
		"due,":                 "due",
		"":                     "",
		"none":                 "",
		"无":                    "",
		"-":                    "",
		"status,-due,progress": "status,-due,progress",
	} {
		o, err := ParseOrder(in)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if o.String() != want {
			t.Errorf("%q read as %q, want %q", in, o.String(), want)
		}
		// What String writes reads back as the same order.
		if back, err := ParseOrder(o.String()); err != nil || back.String() != want {
			t.Errorf("%q does not survive a round trip: %q, %v", in, back.String(), err)
		}
	}
	for in, want := range map[string]string{
		"deadline":  `不认识的排序条件 "deadline"`,
		"status,-":  `不认识的排序条件 "-"`,
		"--due":     `不认识的排序条件 "--due"`,
		"due,-截止":   "排序条件“截止”写了两次",
		"状态 status": "排序条件“状态”写了两次",
	} {
		if _, err := ParseOrder(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want one with %q", in, err, want)
		}
	}

	o, _ := ParseOrder("status,-due")
	if o.Label() != "状态, 截止↓" || o.Index(ByDue) != 1 || o.Index(ByStart) != -1 {
		t.Errorf("label %q, due at %d, start at %d", o.Label(), o.Index(ByDue), o.Index(ByStart))
	}
	if (Order{}).Label() != "" || (Order{}).String() != "" {
		t.Error("the empty order has no name")
	}
	for _, f := range SortFields {
		up, down := SortKey{Field: f}.Explain(), SortKey{Field: f, Desc: true}.Explain()
		if up == "" || up == down {
			t.Errorf("%s: explained as %q and %q", f.Word(), up, down)
		}
	}
}

// sorted lists the numbers of some todos side by side, put in an order.
func sorted(t *testing.T, items []*Item, order string) string {
	t.Helper()
	o, err := ParseOrder(order)
	if err != nil {
		t.Fatal(err)
	}
	items = append([]*Item(nil), items...)
	o.Sort(items)
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ID()
	}
	return strings.Join(ids, " ")
}

func TestSort(t *testing.T) {
	d, before := example(t)
	// 1 is being worked on (12-07 ~ 12-25, a third done), 2 (12-10 ~ 12-12)
	// and 3 (~ 12-31) have not begun, 4 has no dates at all.
	for order, want := range map[string]string{
		"":             "1 2 3 4",
		"status":       "1 2 3 4",
		"-status":      "2 3 4 1",
		"start":        "1 2 3 4",
		"-start":       "2 1 3 4", // 3 and 4 have no start: last either way
		"due":          "2 1 3 4",
		"-due":         "3 1 2 4", // 4 has no deadline: last either way
		"progress":     "2 3 4 1",
		"-progress":    "1 2 3 4",
		"status,due":   "1 2 3 4",
		"status,-due":  "1 3 2 4",
		"-status,-due": "3 2 4 1",
		"start,-due":   "1 2 3 4", // without a start, the later deadline first; 4 still last
	} {
		if got := sorted(t, d.Root.Children, order); got != want {
			t.Errorf("top level by %q: %s, want %s", order, got, want)
		}
	}
	// Below 1: 1.1 is done, 1.2 under way with a third done, 1.3 and 1.4 open.
	one := find(t, d, "1")
	for order, want := range map[string]string{
		"status":         "1.2 1.3 1.4 1.1",
		"status,-due":    "1.2 1.4 1.3 1.1",
		"-status,-start": "1.1 1.4 1.3 1.2",
		"progress":       "1.3 1.4 1.2 1.1",
		"-progress,due":  "1.1 1.2 1.3 1.4",
	} {
		if got := sorted(t, one.Children, order); got != want {
			t.Errorf("below 1 by %q: %s, want %s", order, got, want)
		}
	}
	// A parent counts with what its children add up to, not with its own box.
	if got := sorted(t, find(t, d, "1.2").Children, "status"); got != "1.2.2 1.2.3 1.2.1" {
		t.Errorf("below 1.2 by status: %s", got)
	}
	// Sorting is for showing only.
	if string(d.Bytes()) != string(before) || one.Children[0].ID() != "1.1" {
		t.Error("sorting changed the document")
	}

	// A clock time counts: a day without one starts at midnight and is due
	// when the day is over.
	c := Parse([]byte("[ ] a 2026-12-15..2026-12-15\n" +
		"[ ] b 2026-12-15T09:00..2026-12-15T18:00\n" +
		"[ ] c 2026-12-14T23:00..2026-12-16T08:00\n" +
		"[ ] d ..2026-12-15T18:00\n" +
		"[ ] e 2026-12-15T10:00..2026-12-15T18:00\n"))
	if len(c.Issues) != 0 {
		t.Fatalf("issues: %+v", c.Issues)
	}
	for order, want := range map[string]string{
		"start":      "3 1 2 5 4",
		"-start":     "5 2 1 3 4",
		"due":        "2 4 5 1 3", // 2, 4 and 5 are due at the same moment: as in the file
		"-due":       "3 1 2 4 5",
		"due,start":  "2 5 4 1 3",
		"due,-start": "5 2 4 1 3",
		"-due,start": "3 1 2 5 4",
	} {
		if got := sorted(t, c.Root.Children, order); got != want {
			t.Errorf("clock times by %q: %s, want %s", order, got, want)
		}
	}
}
