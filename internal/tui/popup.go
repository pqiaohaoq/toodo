package tui

import (
	"errors"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/qiaohao/td/internal/td"
	"github.com/qiaohao/td/internal/view"
)

// popup is a box in front of the screen. While it is open every key goes
// to it.
type popup interface {
	key(m *model, k tea.KeyMsg) tea.Cmd
	// box draws the popup with its frame; all lines are equally wide.
	box(m *model) []view.Line
}

// popupWidth is the width of a box that would like to be want columns wide.
func popupWidth(m *model, want int) int { return max(min(want, m.w-2), 20) }

// popupFrame puts the frame of a popup around its body.
func popupFrame(w int, title string, body []view.Line) []view.Line {
	return frame(w, len(body)+2, view.Plain, view.T(view.Ellipsis(title, w-6), view.Bold), nil, nil, body)
}

// wrapped breaks a message into rows that fit a popup w columns wide.
func wrapped(s string, st view.Style, w int) []view.Line {
	var out []view.Line
	for _, l := range view.Wrap(view.T(s, st), w-6) {
		out = append(out, append(view.T("  ", view.Plain), l...))
	}
	return out
}

// ---- yes or no ----

type confirmBox struct {
	ask string
	yes func()
}

func (c *confirmBox) key(m *model, k tea.KeyMsg) tea.Cmd {
	m.pop = nil
	switch k.String() {
	case "y", "Y":
		c.yes()
	default:
		m.say("已取消")
	}
	return nil
}

func (c *confirmBox) box(m *model) []view.Line {
	w := popupWidth(m, max(view.W(c.ask)+6, 34))
	body := []view.Line{{}}
	body = append(body, wrapped(c.ask, view.Plain, w)...)
	body = append(body, view.Line{}, append(view.T(" ", view.Plain), keys("y", "确定", "其它键", "取消")...))
	return popupFrame(w, "请确认", body)
}

// ---- the custom time range ----

type rangeBox struct {
	in  input
	err string
}

func newRangeBox(m *model) *rangeBox {
	b := &rangeBox{}
	if m.hasCustom {
		b.in.set(m.custom.Text(m.now))
	}
	return b
}

func (b *rangeBox) key(m *model, k tea.KeyMsg) tea.Cmd {
	switch k.Type {
	case tea.KeyEsc:
		m.pop = nil
	case tea.KeyEnter:
		s := strings.TrimSpace(b.in.text())
		if s == "" {
			b.err = "还没写范围"
			return nil
		}
		win, err := td.ParseWindow(s, m.now)
		if err != nil && !strings.Contains(s, "..") {
			// One date alone means that one day.
			if _, e := td.ParseInput(s, m.now); e == nil {
				win, err = td.ParseWindow(s+".."+s, m.now)
			}
		}
		if err != nil {
			b.err = err.Error()
			return nil
		}
		m.pop = nil
		if win.Kind == td.WinCustom {
			m.custom, m.hasCustom = win, true
		}
		m.setWindow(win.Kind)
	default:
		if b.in.key(k) {
			b.err = ""
		}
	}
	return nil
}

func (b *rangeBox) box(m *model) []view.Line {
	w := popupWidth(m, 52)
	body := []view.Line{
		{},
		append(view.T("  范围  ", view.Bold), b.in.draw(m.th, w-12, true)...),
		{},
		view.T("  例: 12-01..12-20   12-14..   ..12-31   12-20", view.Dim),
	}
	if b.err != "" {
		body = append(body, view.Line{})
		body = append(body, wrapped(b.err, view.Red, w)...)
	}
	body = append(body, view.Line{}, append(view.T(" ", view.Plain), keys("Enter", "确定", "Esc", "取消")...))
	return popupFrame(w, "自定义时间范围", body)
}

// ---- sorting ----

// sortBox picks what to sort by. The order of picking is the order of the
// keys, and the list behind the box follows at once.
type sortBox struct {
	before td.Order // what Esc goes back to
	cur    int      // the row under the cursor, an index into td.SortFields
	desc   [len(td.SortFields)]bool
}

func newSortBox(m *model) *sortBox {
	b := &sortBox{before: append(td.Order(nil), m.order...)}
	for _, k := range m.order {
		b.desc[k.Field] = k.Desc
	}
	if len(m.order) > 0 {
		b.cur = int(m.order[0].Field)
	}
	return b
}

// set puts a new order in force.
func (b *sortBox) set(m *model, o td.Order) {
	m.order = o
	m.refresh()
}

// without is the order with one field taken out; the later ones move up.
func without(o td.Order, f td.SortField) td.Order {
	var out td.Order
	for _, k := range o {
		if k.Field != f {
			out = append(out, k)
		}
	}
	return out
}

func (b *sortBox) key(m *model, k tea.KeyMsg) tea.Cmd {
	f := td.SortFields[b.cur]
	at := m.order.Index(f)
	switch k.String() {
	case "j", "down":
		b.cur = min(b.cur+1, len(td.SortFields)-1)
	case "k", "up":
		b.cur = max(b.cur-1, 0)
	case " ", "x":
		if at >= 0 {
			b.set(m, without(m.order, f))
		} else {
			b.set(m, append(without(m.order, f), td.SortKey{Field: f, Desc: b.desc[f]}))
		}
	case "-", "_":
		// The other way round; a field not picked yet is picked with it.
		b.desc[f] = !b.desc[f]
		o := append(td.Order(nil), m.order...)
		if at >= 0 {
			o[at].Desc = b.desc[f]
		} else {
			o = append(o, td.SortKey{Field: f, Desc: b.desc[f]})
		}
		b.set(m, o)
	case "0":
		b.desc = [len(td.SortFields)]bool{}
		b.set(m, nil)
	case "enter", "o":
		m.pop = nil
		if len(m.order) == 0 {
			m.say("不排序，按文件里的先后显示")
		} else {
			m.say("排序: " + m.order.Label())
		}
	case "esc":
		m.pop = nil
		b.set(m, b.before)
	}
	return nil
}

func (b *sortBox) box(m *model) []view.Line {
	w := popupWidth(m, 50)
	body := []view.Line{{}}
	for i, f := range td.SortFields {
		at := m.order.Index(f)
		mark, num := " ", " "
		name, nameSt, explainSt := f.Name(), view.Plain, view.Dim
		if i == b.cur {
			mark = ">"
		}
		if at >= 0 {
			num = strconv.Itoa(at + 1)
			nameSt, explainSt = view.Bold, view.Plain
		}
		if b.desc[f] {
			name += " ↓"
		}
		l := view.T(" "+mark, view.Bold).Add(num, view.Cyan).
			Add("  "+view.PadR(name, 8), nameSt).
			Add(td.SortKey{Field: f, Desc: b.desc[f]}.Explain(), explainSt)
		if i == b.cur {
			l = l.Fit(w - 2).On(m.th.CursorBG())
		}
		body = append(body, l)
	}
	body = append(body, view.Line{},
		append(view.T(" ", view.Plain), keys("空格", "选上/去掉", "-", "倒过来", "0", "全部去掉")...),
		append(view.T(" ", view.Plain), keys("Enter", "确定", "Esc", "取消")...))
	return popupFrame(w, "排序", body)
}

// ---- help ----

type helpBox struct{ top int }

// A row with only a name is a heading, an empty row a gap.
var helpLeft = [][2]string{
	{"看", ""},
	{"j k  ↑ ↓", "上下移动"},
	{"g G", "第一条 / 最后一条"},
	{"PgUp PgDn", "翻页"},
	{"h l", "折叠 / 展开"},
	{"Tab", "列表 / 甘特图"},
	{"← →", "甘特图: 滚动时间轴"},
	{"+ -", "甘特图: 放大 / 缩小"},
	{"J K", "滚动下面的描述"},
	{"", ""},
	{"筛选和排序", ""},
	{"1 2 3 4", "全部 / 今日 / 本周 / 本月"},
	{"5", "自定义时间范围"},
	{"t", "选标签 (j/k 选, Enter 回来)"},
	{"/", "搜索, Esc 清除"},
	{"o", "排序 (可以选几个条件)"},
}

var helpRight = [][2]string{
	{"改", ""},
	{"空格", "完成 (已完成的改回未开始)"},
	{"s", "进行中 (再按一次改回未开始)"},
	{"a", "在光标下面添加一条"},
	{"A", "给光标这条添加子待办"},
	{"e", "编辑标题、时间、标签"},
	{"E", "用编辑器写描述"},
	{"d", "删除"},
	{"", ""},
	{"其它", ""},
	{"r", "重新读入文件"},
	{"?", "这个帮助"},
	{"q", "退出"},
}

func helpColumn(rows [][2]string) (lines []view.Line, width int) {
	const keyW = 11
	for _, r := range rows {
		var l view.Line
		switch {
		case r[0] == "":
		case r[1] == "":
			l = view.T(" "+r[0], view.Bold)
		default:
			l = view.T("   "+view.PadR(r[0], keyW), view.Cyan).Add(r[1], view.Plain)
		}
		lines = append(lines, l)
		width = max(width, l.Width())
	}
	return lines, width
}

func (b *helpBox) lines(m *model) (lines []view.Line, width int) {
	left, lw := helpColumn(helpLeft)
	right, rw := helpColumn(helpRight)
	if lw+3+rw+4 > m.w-2 {
		// Too narrow for two columns: one under the other.
		return append(append(left, view.Line{}), right...), max(lw, rw)
	}
	for i := 0; i < max(len(left), len(right)); i++ {
		var l view.Line
		if i < len(left) {
			l = left[i]
		}
		l = l.Fit(lw + 3)
		if i < len(right) {
			l = append(l, right[i]...)
		}
		lines = append(lines, l)
	}
	return lines, lw + 3 + rw
}

func (b *helpBox) room(m *model) int { return max(m.h-5, 3) }

func (b *helpBox) key(m *model, k tea.KeyMsg) tea.Cmd {
	lines, _ := b.lines(m)
	if over := len(lines) - b.room(m); over > 0 {
		// Too long for the screen: these two keys scroll instead of closing.
		switch k.String() {
		case "j", "down":
			b.top = min(b.top+1, over)
			return nil
		case "k", "up":
			b.top = max(b.top-1, 0)
			return nil
		}
	}
	m.pop = nil
	return nil
}

func (b *helpBox) box(m *model) []view.Line {
	lines, width := b.lines(m)
	w := popupWidth(m, width+4)
	room := b.room(m)
	foot := keys("任意键", "关闭")
	if over := len(lines) - room; over > 0 {
		b.top = max(0, min(b.top, over))
		lines = lines[b.top : b.top+room]
		foot = keys("j/k", "滚动", "其它键", "关闭")
	}
	body := []view.Line{{}}
	for _, l := range lines {
		body = append(body, append(view.T(" ", view.Plain), l...))
	}
	body = append(body, view.Line{}, append(view.T(" ", view.Plain), foot...))
	return popupFrame(w, "按键", body)
}

// ---- the form for adding and editing ----

const (
	fTitle = iota
	fStart
	fDue
	fTags
	fCount
)

var fieldNames = [fCount]string{"标题", "开始", "截止", "标签"}

var errGone = errors.New("这条待办已经不在了（文件被改过），请按 Esc 关掉重来")

type form struct {
	title  string // of the box
	edit   ref    // the todo being changed; unset when adding
	parent ref    // a new todo goes under this one (unset = top level) ...
	after  ref    // ... right after this one (unset = at the end)
	known  []string
	in     [fCount]input
	at     int
	err    string
}

// entry is what the fields of the form say.
type entry struct {
	title      string
	start, due *td.Moment
	tags       []string
}

// bounds is the time window the todo has to stay inside.
func (f *form) bounds(m *model) (lo, hi *td.Moment) {
	if f.edit.ok() {
		if it := f.edit.in(m.doc); it != nil {
			return td.Bounds(it.Parent)
		}
		return nil, nil
	}
	if f.after.ok() {
		if sib := f.after.in(m.doc); sib != nil {
			return td.Bounds(sib.Parent)
		}
		return nil, nil
	}
	return td.Bounds(f.parent.in(m.doc))
}

// read takes field i into e and says what is wrong with it.
func (f *form) read(m *model, i int, e *entry) error {
	s := strings.TrimSpace(f.in[i].text())
	lo, hi := f.bounds(m)
	switch i {
	case fTitle:
		if s == "" {
			return errors.New("标题不能空着")
		}
		h, err := td.ParseHead(s)
		if err != nil {
			return err
		}
		// A time range or tags typed after the title mean the same as in the
		// file: they move to the fields of their own.
		f.in[fTitle].set(h.Title)
		if h.Start != nil {
			f.in[fStart].set(h.Start.Short(m.now))
		}
		if h.Due != nil {
			f.in[fDue].set(h.Due.Short(m.now))
		}
		if len(h.Tags) > 0 {
			f.in[fTags].set(strings.TrimSpace(f.in[fTags].text() + " " + joinTags(h.Tags)))
		}
		e.title = h.Title
	case fStart:
		e.start = nil
		if td.IsClear(s) {
			return nil
		}
		v, err := td.ParseInput(s, m.now)
		if err != nil {
			return err
		}
		if err := td.StartFits(v, lo, hi, m.now); err != nil {
			return err
		}
		e.start = &v
	case fDue:
		e.due = nil
		if td.IsClear(s) {
			return nil
		}
		v, err := td.ParseInput(s, m.now)
		if err != nil {
			return err
		}
		if err := td.DueFits(v, e.start, lo, hi, m.now); err != nil {
			return err
		}
		e.due = &v
	case fTags:
		e.tags = nil
		if td.IsClear(s) {
			return nil
		}
		tags, err := td.SplitTags(s)
		if err != nil {
			return err
		}
		e.tags = tags
	}
	return nil
}

// leave checks the field the cursor is in; with a mistake in it the cursor
// stays.
func (f *form) leave(m *model) bool {
	var e entry
	if f.at == fDue {
		// the deadline is measured against the start
		f.read(m, fStart, &e)
	}
	if err := f.read(m, f.at, &e); err != nil {
		f.err = err.Error()
		return false
	}
	f.err = ""
	return true
}

func (f *form) key(m *model, k tea.KeyMsg) tea.Cmd {
	switch k.Type {
	case tea.KeyEsc:
		m.pop = nil
	case tea.KeyTab, tea.KeyDown:
		if f.leave(m) {
			f.at = (f.at + 1) % fCount
		}
	case tea.KeyShiftTab, tea.KeyUp:
		// Going back is always allowed.
		f.err = ""
		f.at = (f.at + fCount - 1) % fCount
	case tea.KeyEnter:
		f.save(m)
	default:
		if f.in[f.at].key(k) {
			f.err = ""
		}
	}
	return nil
}

func (f *form) save(m *model) {
	var e entry
	for i := 0; i < fCount; i++ {
		if err := f.read(m, i, &e); err != nil {
			f.at, f.err = i, err.Error()
			return
		}
	}
	if old := f.edit.in(m.doc); f.edit.ok() && old != nil && old.Title == e.title &&
		td.SameMoment(old.Start, e.start) && td.SameMoment(old.Due, e.due) && sameLines(old.Tags, e.tags) {
		m.pop = nil
		m.say("没有改动")
		return
	}

	var fresh *td.Item
	bad, err := m.try(func(c *td.Doc) error {
		if f.edit.ok() {
			x := f.edit.in(c)
			if x == nil {
				return errGone
			}
			x.Title, x.Start, x.Due, x.Tags = e.title, e.start, e.due, e.tags
			return nil
		}
		fresh = td.NewItem(e.title)
		fresh.Start, fresh.Due, fresh.Tags = e.start, e.due, e.tags
		if f.after.ok() {
			sib := f.after.in(c)
			if sib == nil {
				return errGone
			}
			c.InsertAfter(sib, fresh)
			return nil
		}
		var parent *td.Item
		if f.parent.ok() {
			if parent = f.parent.in(c); parent == nil {
				return errGone
			}
		}
		c.Append(parent, fresh)
		return nil
	})
	switch {
	case err != nil:
		f.err = err.Error()
		return
	case len(bad) > 0:
		f.err = explain(bad, m.now)
		return
	}
	m.pop = nil
	if fresh == nil {
		if it := f.edit.in(m.doc); it != nil {
			m.say("已修改 " + name(it))
		}
		return
	}
	// Show the new todo: open what hides it and go there.
	for p := fresh.Up(); p != nil; p = p.Up() {
		delete(m.folded, p.UID())
	}
	m.refresh()
	if m.goTo(fresh.UID()) {
		m.say("已添加 " + name(fresh))
	} else {
		m.say("已添加 " + name(fresh) + "（它不在现在筛选的范围里，所以这里看不到）")
	}
}

// hint is the grey remark behind a field.
func (f *form) hint(m *model, i int) string {
	lo, hi := f.bounds(m)
	between := func(lo, hi *td.Moment, none string) string {
		switch {
		case lo != nil && hi != nil:
			return "可选 " + lo.Short(m.now) + " ~ " + hi.Short(m.now)
		case lo != nil:
			return "最早 " + lo.Short(m.now)
		case hi != nil:
			return "最晚 " + hi.Short(m.now)
		}
		return none
	}
	switch i {
	case fStart:
		return between(lo, hi, "可不填  例: 12-20  today  +3d")
	case fDue:
		var e entry
		if f.read(m, fStart, &e) == nil && e.start != nil {
			lo = e.start
		}
		return between(lo, hi, "可不填  例: 12-25  +1w")
	case fTags:
		if len(f.known) > 0 {
			return "已有: " + strings.Join(f.known, " ")
		}
		return "可不填  多个用空格隔开"
	}
	return ""
}

func (f *form) box(m *model) []view.Line {
	const lead = 8 // two blanks, the name of the field, two blanks
	w := popupWidth(m, 66)
	room := w - 2 - lead - 2
	body := []view.Line{{}}
	for i := range f.in {
		st := view.Dim
		if i == f.at {
			st = view.Bold
		}
		l := view.T("  "+fieldNames[i]+"  ", st)
		if i == fTitle {
			l = append(l, f.in[i].draw(m.th, room, i == f.at)...)
		} else {
			inW := min(17, room)
			l = append(l, f.in[i].draw(m.th, inW, i == f.at)...)
			l = l.Add(" "+view.Ellipsis(f.hint(m, i), max(room-inW-1, 0)), view.Dim)
		}
		body = append(body, l)
	}
	body = append(body, view.Line{})
	if f.err != "" {
		body = append(body, wrapped(f.err, view.Red, w)...)
		body = append(body, view.Line{})
	}
	body = append(body, append(view.T(" ", view.Plain), keys("Tab", "下一格", "Enter", "保存", "Esc", "取消")...))
	return popupFrame(w, f.title, body)
}

func joinTags(tags []string) string { return strings.Join(tags, " ") }
