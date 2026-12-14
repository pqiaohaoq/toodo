package td

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// SortField is one thing todos can be put in order by.
type SortField int

const (
	ByStatus SortField = iota
	ByStart
	ByDue
	ByProgress
)

// SortFields lists the fields in the order they are offered.
var SortFields = [...]SortField{ByStatus, ByStart, ByDue, ByProgress}

// The word for the command line and the name on screen.
var sortWords = [...][2]string{
	ByStatus:   {"status", "状态"},
	ByStart:    {"start", "开始"},
	ByDue:      {"due", "截止"},
	ByProgress: {"progress", "进度"},
}

// Word is the field as typed on the command line.
func (f SortField) Word() string { return sortWords[f][0] }

// Name is the field as shown on screen.
func (f SortField) Name() string { return sortWords[f][1] }

// SortKey is a field with its direction.
type SortKey struct {
	Field SortField
	Desc  bool
}

// Explain says in words what comes first.
func (k SortKey) Explain() string {
	switch k.Field {
	case ByStatus:
		if k.Desc {
			return "已完成 → 未开始 → 进行中"
		}
		return "进行中 → 未开始 → 已完成"
	case ByProgress:
		if k.Desc {
			return "高 → 低"
		}
		return "低 → 高"
	}
	if k.Desc {
		return "晚 → 早（没写的在最后）"
	}
	return "早 → 晚（没写的在最后）"
}

// Order is what to sort by, the most important key first. The empty order
// is the order of the file.
//
// Sorting only changes what is shown: it never moves a todo to another
// parent, and it does not touch the file or the numbers.
type Order []SortKey

// ParseOrder reads "status,-due": names in English or Chinese, separated by
// commas or blanks, a minus in front for the other way round. The words for
// "no date" (none, 无, -) mean the order of the file.
func ParseOrder(s string) (Order, error) {
	if IsClear(s) {
		return nil, nil
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '，' || r == ' ' || r == '\t' })
	var o Order
	for _, p := range parts {
		k := SortKey{}
		name := p
		if strings.HasPrefix(name, "-") {
			k.Desc, name = true, name[1:]
		}
		found := false
		for _, f := range SortFields {
			if strings.EqualFold(name, f.Word()) || name == f.Name() {
				k.Field, found = f, true
			}
		}
		if !found {
			return nil, fmt.Errorf("不认识的排序条件 %q。可以用: status 状态、start 开始、due 截止、progress 进度；前面加 - 表示倒过来，几个条件用逗号隔开，例如 status,-due", p)
		}
		if o.Index(k.Field) >= 0 {
			return nil, fmt.Errorf("排序条件“%s”写了两次", k.Field.Name())
		}
		o = append(o, k)
	}
	return o, nil
}

// Index is the place of a field in the order, -1 when it is not used.
func (o Order) Index(f SortField) int {
	for i, k := range o {
		if k.Field == f {
			return i
		}
	}
	return -1
}

// String is the order as typed on the command line: status,-due
func (o Order) String() string {
	parts := make([]string, len(o))
	for i, k := range o {
		parts[i] = k.Field.Word()
		if k.Desc {
			parts[i] = "-" + parts[i]
		}
	}
	return strings.Join(parts, ",")
}

// Label is the order as shown on screen: 状态, 截止↓
func (o Order) Label() string {
	parts := make([]string, len(o))
	for i, k := range o {
		parts[i] = k.Field.Name()
		if k.Desc {
			parts[i] += "↓"
		}
	}
	return strings.Join(parts, ", ")
}

// Sort puts todos that stand side by side into the order. Todos that are
// alike in every key keep the order of the file.
func (o Order) Sort(items []*Item) {
	if len(o) == 0 {
		return
	}
	sort.SliceStable(items, func(i, j int) bool {
		for _, k := range o {
			if c := k.compare(items[i], items[j]); c != 0 {
				return c < 0
			}
		}
		return false
	})
}

// statusRank puts what is being worked on first and what is finished last.
func statusRank(s Status) int {
	switch s {
	case Doing:
		return 0
	case Todo:
		return 1
	}
	return 2
}

func (k SortKey) compare(a, b *Item) int {
	c := 0
	switch k.Field {
	case ByStatus:
		c = statusRank(a.Eff()) - statusRank(b.Eff())
	case ByStart:
		var fixed bool
		if c, fixed = compareMoments(a.Start, b.Start, Moment.Lower); fixed {
			return c
		}
	case ByDue:
		var fixed bool
		if c, fixed = compareMoments(a.Due, b.Due, Moment.Upper); fixed {
			return c
		}
	case ByProgress:
		da, ta := a.Progress()
		db, tb := b.Progress()
		c = da*tb - db*ta // da/ta against db/tb
	}
	if k.Desc {
		c = -c
	}
	return c
}

// compareMoments compares two optional dates. A todo without the date goes
// behind the ones that have it whichever way the sorting runs; fixed says
// that this is what decided.
func compareMoments(a, b *Moment, at func(Moment) time.Time) (c int, fixed bool) {
	switch {
	case a == nil && b == nil:
		return 0, true
	case a == nil:
		return 1, true
	case b == nil:
		return -1, true
	}
	return at(*a).Compare(at(*b)), false
}
