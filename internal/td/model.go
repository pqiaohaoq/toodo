// Package td is the core of the tool: it reads and writes .td files, keeps the
// todo tree in memory and enforces the rules described in docs/design.md.
package td

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Status is what the checkbox at the start of a todo line says.
type Status int

const (
	Todo Status = iota
	Doing
	Done
)

// Box is the checkbox as written in the file.
func (s Status) Box() string {
	switch s {
	case Doing:
		return "[-]"
	case Done:
		return "[x]"
	}
	return "[ ]"
}

// Name is the human name of the status.
func (s Status) Name() string {
	switch s {
	case Doing:
		return "进行中"
	case Done:
		return "已完成"
	}
	return "未开始"
}

var uidSeq int

func nextUID() int {
	uidSeq++
	return uidSeq
}

// Item is one todo. Top-level todos hang off Doc.Root, a nameless item that is
// never shown.
type Item struct {
	Status   Status // as stored in the file; use Eff for the real status
	Title    string
	Start    *Moment
	Due      *Moment
	Tags     []string
	Desc     []string // Markdown lines, without the file indentation
	Children []*Item
	Parent   *Item

	BlankBefore int // hand-written blank lines above this todo, kept on save
	Line        int // line number in the file, 0 for todos created in memory

	uid     int
	indent  int      // parse-time: columns of indentation
	rawDesc []string // parse-time: description lines before dedenting
}

// NewItem creates a detached todo.
func NewItem(title string) *Item { return &Item{Title: title, uid: nextUID()} }

// UID identifies a todo across Clone; it is not stored in the file.
func (it *Item) UID() int { return it.uid }

// IsRoot reports whether it is the invisible root of a document.
func (it *Item) IsRoot() bool { return it.Parent == nil && it.Title == "" }

// Up is the parent todo, or nil for a top-level one.
func (it *Item) Up() *Item {
	if it.Parent == nil || it.Parent.Parent == nil {
		return nil
	}
	return it.Parent
}

// Top is the top-level ancestor (or the todo itself).
func (it *Item) Top() *Item {
	for it.Up() != nil {
		it = it.Up()
	}
	return it
}

// Depth is 0 for top-level todos.
func (it *Item) Depth() int {
	n := 0
	for p := it.Up(); p != nil; p = p.Up() {
		n++
	}
	return n
}

// Index is the position among the siblings, -1 when detached.
func (it *Item) Index() int {
	if it.Parent == nil {
		return -1
	}
	for i, c := range it.Parent.Children {
		if c == it {
			return i
		}
	}
	return -1
}

// ID is the chapter-style number (1, 1.2, 1.2.3) computed from the position.
func (it *Item) ID() string {
	if it.Parent == nil {
		return ""
	}
	n := strconv.Itoa(it.Index() + 1)
	if it.Parent.Parent == nil {
		return n
	}
	return it.Parent.ID() + "." + n
}

// IsLeaf reports whether the todo has no children.
func (it *Item) IsLeaf() bool { return len(it.Children) == 0 }

// Eff is the status that counts: a todo with children derives it from them.
func (it *Item) Eff() Status {
	if len(it.Children) == 0 {
		return it.Status
	}
	all, any := true, false
	for _, c := range it.Children {
		s := c.Eff()
		if s != Done {
			all = false
		}
		if s != Todo {
			any = true
		}
	}
	switch {
	case all:
		return Done
	case any:
		return Doing
	}
	return Todo
}

// Progress counts finished and total leaf todos below it. A leaf counts
// itself.
func (it *Item) Progress() (done, total int) {
	if len(it.Children) == 0 {
		if it.Status == Done {
			return 1, 1
		}
		return 0, 1
	}
	for _, c := range it.Children {
		d, t := c.Progress()
		done += d
		total += t
	}
	return
}

// Percent is the rounded progress, never 100 unless everything is done.
func Percent(done, total int) int {
	if total == 0 {
		return 0
	}
	p := (done*200 + total) / (2 * total)
	if p >= 100 && done < total {
		p = 99
	}
	return p
}

// HasDesc reports whether there is any description text.
func (it *Item) HasDesc() bool {
	for _, l := range it.Desc {
		if strings.TrimSpace(l) != "" {
			return true
		}
	}
	return false
}

// Count is the number of descendants.
func (it *Item) Count() int {
	n := len(it.Children)
	for _, c := range it.Children {
		n += c.Count()
	}
	return n
}

// Walk visits every descendant in file order.
func (it *Item) Walk(fn func(*Item)) {
	for _, c := range it.Children {
		fn(c)
		c.Walk(fn)
	}
}

// IsUnder reports whether it is a (possibly indirect) child of a.
func (it *Item) IsUnder(a *Item) bool {
	for p := it.Parent; p != nil; p = p.Parent {
		if p == a {
			return true
		}
	}
	return false
}

// OwnTag reports whether the tag is written on this very todo.
func (it *Item) OwnTag(tag string) bool {
	for _, t := range it.Tags {
		if t == tag {
			return true
		}
	}
	return false
}

// HasTag reports whether the todo carries the tag, itself or by inheritance.
func (it *Item) HasTag(tag string) bool {
	for p := it; p != nil; p = p.Parent {
		if p.OwnTag(tag) {
			return true
		}
	}
	return false
}

// InheritedTags lists the tags that come from ancestors, nearest first.
func (it *Item) InheritedTags() []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range it.Tags {
		seen[t] = true
	}
	for p := it.Up(); p != nil; p = p.Up() {
		for _, t := range p.Tags {
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

// AddTag adds a tag; it reports false when the tag was already there.
func (it *Item) AddTag(tag string) bool {
	if tag == "" || it.OwnTag(tag) {
		return false
	}
	it.Tags = append(it.Tags, tag)
	return true
}

// RemoveTag removes a tag written on this todo.
func (it *Item) RemoveTag(tag string) bool {
	for i, t := range it.Tags {
		if t == tag {
			it.Tags = append(it.Tags[:i:i], it.Tags[i+1:]...)
			return true
		}
	}
	return false
}

// EffStart is the start that applies to the todo: its own, or the nearest
// ancestor's. The second value says whose it is.
func (it *Item) EffStart() (*Moment, *Item) {
	for p := it; p != nil; p = p.Parent {
		if p.Start != nil {
			return p.Start, p
		}
	}
	return nil, nil
}

// EffDue is the deadline that applies to the todo, see EffStart.
func (it *Item) EffDue() (*Moment, *Item) {
	for p := it; p != nil; p = p.Parent {
		if p.Due != nil {
			return p.Due, p
		}
	}
	return nil, nil
}

// InnerSpan is the earliest and the latest date written on any descendant:
// the todo's own window may not shrink past them.
func (it *Item) InnerSpan() (earliest, latest *Moment) {
	it.Walk(func(c *Item) {
		for _, m := range []*Moment{c.Start, c.Due} {
			if m == nil {
				continue
			}
			if earliest == nil || m.Lower().Before(earliest.Lower()) {
				earliest = m
			}
			if latest == nil || m.Upper().After(latest.Upper()) {
				latest = m
			}
		}
	})
	return
}

// Overdue reports whether the deadline has passed while the todo is not done.
// The deadline day itself does not count.
func (it *Item) Overdue(now time.Time) bool {
	return it.Due != nil && it.Eff() != Done && now.After(it.Due.Upper())
}

// SetStatusDeep sets the status of the todo and everything below it.
func (it *Item) SetStatusDeep(s Status) {
	it.Status = s
	it.Walk(func(c *Item) { c.Status = s })
}

// Doc is one .td file in memory.
type Doc struct {
	Path          string
	Root          *Item
	TrailingBlank int     // blank lines at the end of the file
	CRLF          bool    // the file uses Windows line endings
	Issues        []Issue // what the parser could not understand
	Exists        bool    // the file was on disk when loaded

	stamp fileStamp
}

// NewDoc creates an empty document.
func NewDoc() *Doc { return &Doc{Root: &Item{uid: nextUID()}} }

// Items lists every todo in file order.
func (d *Doc) Items() []*Item {
	var out []*Item
	d.Root.Walk(func(it *Item) { out = append(out, it) })
	return out
}

// Len is the number of todos.
func (d *Doc) Len() int { return d.Root.Count() }

// Find looks a todo up by its number.
func (d *Doc) Find(id string) (*Item, error) {
	id = strings.TrimSuffix(strings.TrimSpace(id), ".")
	parts := strings.Split(id, ".")
	cur := d.Root
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("编号写法不对: %q（要写成 1 或 1.2.3）", id)
		}
		if n > len(cur.Children) {
			want := strings.Join(parts[:i+1], ".")
			switch {
			case cur == d.Root && len(cur.Children) == 0:
				return nil, fmt.Errorf("没有编号为 %s 的待办（清单还是空的）", want)
			case cur == d.Root:
				return nil, fmt.Errorf("没有编号为 %s 的待办（顶层只有 %d 条）", want, len(cur.Children))
			case len(cur.Children) == 0:
				return nil, fmt.Errorf("没有编号为 %s 的待办（%s %s 没有子待办）", want, cur.ID(), cur.Title)
			default:
				return nil, fmt.Errorf("没有编号为 %s 的待办（%s %s 下面只有 %d 条）", want, cur.ID(), cur.Title, len(cur.Children))
			}
		}
		cur = cur.Children[n-1]
	}
	return cur, nil
}

// ByUID finds a todo by its in-memory identity, nil when gone.
func (d *Doc) ByUID(uid int) *Item {
	var found *Item
	d.Root.Walk(func(it *Item) {
		if it.uid == uid {
			found = it
		}
	})
	return found
}

// Append adds a todo as the last child of parent (nil means top level).
func (d *Doc) Append(parent, it *Item) {
	if parent == nil {
		parent = d.Root
	}
	it.Parent = parent
	parent.Children = append(parent.Children, it)
}

// InsertAfter adds a todo right after a sibling.
func (d *Doc) InsertAfter(sib, it *Item) {
	p := sib.Parent
	i := sib.Index() + 1
	it.Parent = p
	p.Children = append(p.Children, nil)
	copy(p.Children[i+1:], p.Children[i:])
	p.Children[i] = it
}

// Remove deletes a todo together with its children. Blank lines written above
// it are handed to the next sibling so that the spacing of the file survives.
func (d *Doc) Remove(it *Item) {
	p := it.Parent
	if p == nil {
		return
	}
	i := it.Index()
	if i+1 < len(p.Children) && p.Children[i+1].BlankBefore < it.BlankBefore {
		p.Children[i+1].BlankBefore = it.BlankBefore
	}
	p.Children = append(p.Children[:i:i], p.Children[i+1:]...)
	it.Parent = nil
}

// Move re-parents a todo; it becomes the last child of the new parent (nil
// means top level).
func (d *Doc) Move(it, parent *Item) error {
	if parent == nil {
		parent = d.Root
	}
	if parent == it || parent.IsUnder(it) {
		return fmt.Errorf("不能把 %s %s 挪到它自己或它的子待办下面", it.ID(), it.Title)
	}
	if it.Parent == parent {
		return nil
	}
	d.Remove(it)
	it.BlankBefore = 0
	d.Append(parent, it)
	return nil
}

// Normalize makes the stored checkbox of every parent agree with its
// children. It runs before every save.
func (d *Doc) Normalize() {
	d.Root.Walk(func(it *Item) {
		if len(it.Children) > 0 {
			it.Status = it.Eff()
		}
	})
}

// Clone makes a deep copy that keeps the UIDs, so that a change can be tried
// out and thrown away.
func (d *Doc) Clone() *Doc {
	c := *d
	c.Issues = append([]Issue(nil), d.Issues...)
	c.Root = cloneItem(d.Root, nil)
	return &c
}

func cloneItem(it, parent *Item) *Item {
	c := *it
	c.Parent = parent
	if it.Start != nil {
		s := *it.Start
		c.Start = &s
	}
	if it.Due != nil {
		e := *it.Due
		c.Due = &e
	}
	c.Tags = append([]string(nil), it.Tags...)
	c.Desc = append([]string(nil), it.Desc...)
	c.Children = make([]*Item, len(it.Children))
	for i, ch := range it.Children {
		c.Children[i] = cloneItem(ch, &c)
	}
	return &c
}

// TagStat is one line of the tag index.
type TagStat struct {
	Tag   string
	Count int // todos carrying the tag, inherited ones included
	Done  int
}

// TagIndex gathers the tags from the todos: most used first, ties in order of
// first appearance.
func (d *Doc) TagIndex() []TagStat {
	var order []string
	stats := map[string]*TagStat{}
	d.Root.Walk(func(it *Item) {
		for _, t := range it.Tags {
			if stats[t] == nil {
				stats[t] = &TagStat{Tag: t}
				order = append(order, t)
			}
		}
	})
	d.Root.Walk(func(it *Item) {
		done := it.Eff() == Done
		seen := map[string]bool{}
		for p := it; p != nil; p = p.Parent {
			for _, t := range p.Tags {
				if seen[t] {
					continue
				}
				seen[t] = true
				stats[t].Count++
				if done {
					stats[t].Done++
				}
			}
		}
	})
	out := make([]TagStat, 0, len(order))
	for _, t := range order {
		out = append(out, *stats[t])
	}
	// stable insertion sort by count, descending
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Count > out[j-1].Count; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// CleanTag strips the leading # and surrounding blanks; it returns "" for
// something that cannot be a tag.
func CleanTag(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "#＃")
	if s == "" || strings.ContainsAny(s, " \t#　") {
		return ""
	}
	return s
}

// SplitTags reads "工作, #开发 紧急" into separate tags.
func SplitTags(s string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == ' ' || r == '\t' || r == '　'
	}) {
		t := CleanTag(f)
		if t == "" {
			return nil, fmt.Errorf("标签写法不对: %q（标签里不能有空格和 #）", f)
		}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out, nil
}
