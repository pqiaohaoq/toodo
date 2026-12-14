// Package tui is the full-screen interface, `td ui` (design section 6.3).
// It draws with the same package view as the command line and changes the
// file through the same core, so the two can never disagree.
package tui

import (
	"errors"
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/qiaohao/td/internal/editor"
	"github.com/qiaohao/td/internal/td"
	"github.com/qiaohao/td/internal/view"
)

const (
	focusTodos = iota
	focusTags
)

// The order of the time box, keys 1 to 5.
var winKinds = [...]td.WinKind{td.WinAll, td.WinToday, td.WinWeek, td.WinMonth, td.WinCustom}

type tickMsg time.Time

// ref remembers a todo. Reading the file again gives every todo a new
// identity; its number and title then find it again.
type ref struct {
	uid       int
	id, title string
}

func refOf(it *td.Item) ref {
	if it == nil {
		return ref{}
	}
	return ref{it.UID(), it.ID(), it.Title}
}

func (r ref) ok() bool { return r.uid != 0 }

// in finds the todo in a document, nil when it is not there.
func (r ref) in(doc *td.Doc) *td.Item {
	if !r.ok() {
		return nil
	}
	if it := doc.ByUID(r.uid); it != nil {
		return it
	}
	if it, err := doc.Find(r.id); err == nil && it.Title == r.title {
		return it
	}
	return nil
}

// descMsg comes back from the editor.
type descMsg struct {
	at   ref
	desc []string
	err  error
}

type model struct {
	clock func() time.Time
	now   time.Time
	th    view.Theme
	doc   *td.Doc
	w, h  int

	// what is shown
	winKind   td.WinKind
	custom    td.Window // the range typed with 5
	hasCustom bool
	tag       string // "" = all
	search    string
	order     td.Order // how todos side by side are sorted; empty = as in the file
	folded    map[int]bool
	gantt     bool
	zoom      view.Zoom
	axis      time.Time // first day on the gantt axis, zero = automatic

	// where the user is
	rows      []view.Row
	cur       int
	curUID    int
	top       int // first row on screen
	detailTop int
	focus     int
	tagTop    int

	pop     popup  // a box in front of everything, nil when none
	typing  *input // the search line, nil when not searching
	note    string // one message, gone with the next key
	noteBad bool
}

// Run opens the full-screen interface on a file, sorted the given way to
// begin with.
func Run(path string, clock func() time.Time, th view.Theme, order td.Order) error {
	doc, err := td.Load(path)
	if err != nil {
		return err
	}
	m := newModel(doc, clock, th)
	m.order = order
	m.refresh()
	_, err = tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}

func newModel(doc *td.Doc, clock func() time.Time, th view.Theme) *model {
	m := &model{clock: clock, now: clock(), th: th, doc: doc, folded: map[int]bool{}}
	m.refresh()
	if err := m.locked(); err != nil {
		m.fail(err.Error())
	}
	return m
}

func tick() tea.Cmd {
	return tea.Tick(2*time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *model) Init() tea.Cmd { return tick() }

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		if m.w > 0 && (m.w != msg.Width || m.h != msg.Height) {
			m.note = "" // it may be about the old size
		}
		m.w, m.h = msg.Width, msg.Height
		if m.layout().sideW == 0 {
			m.focus = focusTodos // the tag box is gone
		}
	case tickMsg:
		// The interface may stay open over midnight, and the file may be
		// edited elsewhere in the meantime.
		m.now = m.clock()
		if m.pop == nil && m.doc.ChangedOnDisk() {
			if err := m.reload(); err != nil {
				m.fail(err.Error())
			} else {
				m.say("文件在别处被改了，已重新读入")
			}
		} else {
			m.refresh()
		}
		return m, tick()
	case descMsg:
		m.wrote(msg)
	case tea.KeyMsg:
		return m, m.keys(msg)
	}
	return m, nil
}

// keys takes what the terminal read in one go. Letters that arrive together
// (a key held down on a slow line) come as one message, and each of them is
// a key of its own; what was pasted stays in one piece. A key that starts
// something outside, such as the editor, ends the batch.
func (m *model) keys(k tea.KeyMsg) tea.Cmd {
	if k.Type != tea.KeyRunes || k.Paste || len(k.Runes) < 2 {
		return m.key(k)
	}
	for _, r := range k.Runes {
		one := k
		one.Runes = []rune{r}
		if cmd := m.key(one); cmd != nil {
			return cmd
		}
	}
	return nil
}

func (m *model) say(s string)  { m.note, m.noteBad = s, false }
func (m *model) fail(s string) { m.note, m.noteBad = s, true }

// window is the time window in force. The built-in ones follow the clock.
func (m *model) window() td.Window {
	if m.winKind == td.WinCustom {
		return m.custom
	}
	return td.MakeWindow(m.winKind, m.now)
}

func (m *model) query() view.Query {
	q := view.Query{Win: m.window(), Text: m.search, Folded: m.folded, Sort: m.order}
	if m.tag != "" {
		q.Tags = []string{m.tag}
	}
	return q
}

// tags lists what the tag box offers: "" for all, then the index.
func (m *model) tags() []string {
	out := []string{""}
	for _, s := range m.doc.TagIndex() {
		out = append(out, s.Tag)
	}
	return out
}

// refresh works out the rows again and keeps the cursor on its todo.
func (m *model) refresh() {
	if m.tag != "" {
		// A tag that no todo carries any more cannot stay selected.
		found := false
		for _, t := range m.tags() {
			found = found || t == m.tag
		}
		if !found {
			m.tag = ""
		}
	}
	m.rows = view.Rows(m.doc, m.query(), m.now)
	for i, r := range m.rows {
		if r.Item.UID() == m.curUID {
			m.cur = i
		}
	}
	m.cur = max(0, min(m.cur, len(m.rows)-1))
	m.curUID = 0
	if len(m.rows) > 0 {
		m.curUID = m.rows[m.cur].Item.UID()
	}
}

// item is the todo under the cursor, nil when the list is empty.
func (m *model) item() *td.Item {
	if m.cur < 0 || m.cur >= len(m.rows) {
		return nil
	}
	return m.rows[m.cur].Item
}

func (m *model) moveTo(i int) {
	if len(m.rows) == 0 {
		return
	}
	i = max(0, min(i, len(m.rows)-1))
	if i != m.cur {
		m.detailTop = 0
	}
	m.cur = i
	m.curUID = m.rows[i].Item.UID()
}

// goTo puts the cursor on a todo; it reports whether the todo is on screen.
func (m *model) goTo(uid int) bool {
	for i, r := range m.rows {
		if r.Item.UID() == uid {
			m.moveTo(i)
			return true
		}
	}
	return false
}

// reload reads the file again. Everything gets a new identity, so the
// cursor and the folded todos are found again by their numbers.
func (m *model) reload() error {
	doc, err := td.Load(m.doc.Path)
	if err != nil {
		return err
	}
	folded := map[int]bool{}
	for uid := range m.folded {
		if old := m.doc.ByUID(uid); old != nil {
			if it, err := doc.Find(old.ID()); err == nil {
				folded[it.UID()] = true
			}
		}
	}
	cur := 0
	if old := m.item(); old != nil {
		if it, err := doc.Find(old.ID()); err == nil {
			cur = it.UID()
		}
	}
	m.doc, m.folded, m.curUID = doc, folded, cur
	m.refresh()
	return nil
}

// locked says why the file cannot be changed, nil when it can.
func (m *model) locked() error {
	if n := len(m.doc.SyntaxErrors()); n > 0 {
		return fmt.Errorf("文件里有 %d 处看不懂的地方，为了不弄坏文件，现在只能看不能改。请退出后运行 td check", n)
	}
	return nil
}

var errStale = errors.New("文件刚被别的程序改过，已重新读入；这次改动没有保存，请再做一次")

// try makes a change and saves it. Nothing happens when it breaks a rule
// (the violations are returned) or cannot be saved.
func (m *model) try(fn func(c *td.Doc) error) ([]td.Issue, error) {
	if err := m.locked(); err != nil {
		return nil, err
	}
	next, bad, err := m.doc.Apply(fn)
	if err != nil || len(bad) > 0 {
		return bad, err
	}
	if err := next.Save(); err != nil {
		if errors.Is(err, td.ErrChanged) {
			if rerr := m.reload(); rerr != nil {
				return nil, rerr
			}
			return nil, errStale
		}
		return nil, err
	}
	m.doc = next
	m.refresh()
	return nil, nil
}

// change is try for the actions that report in the message line.
func (m *model) change(fn func(c *td.Doc) error, done string) bool {
	bad, err := m.try(fn)
	switch {
	case err != nil:
		m.fail(err.Error())
	case len(bad) > 0:
		m.fail(explain(bad, m.now))
	default:
		m.say(done)
		return true
	}
	return false
}

// explain puts the first violation into one line.
func explain(bad []td.Issue, now time.Time) string {
	for _, is := range bad {
		if is.Sev != td.Fail {
			continue
		}
		if is.Item != nil && is.Bound != nil {
			return fmt.Sprintf("「%s」%s（它得落在 %s %s 的 %s 里面）",
				is.Item.Title, is.Note, is.Bound.ID(), is.Bound.Title, view.RangeText(is.Bound, now))
		}
		if lines := view.Violations([]td.Issue{is}, now, nil); len(lines) > 0 {
			return lines[0]
		}
		return is.Msg
	}
	return ""
}

func name(it *td.Item) string { return it.ID() + " " + it.Title }

// ---- keys ----

func (m *model) key(k tea.KeyMsg) tea.Cmd {
	if k.Type == tea.KeyCtrlC {
		return tea.Quit
	}
	m.note = ""
	if m.pop != nil {
		return m.pop.key(m, k)
	}
	if m.typing != nil {
		m.searchKey(k)
		return nil
	}
	lay := m.layout()
	s := k.String()
	switch s {
	case "q":
		return tea.Quit
	case "?":
		m.pop = &helpBox{}
	case "tab":
		m.gantt = !m.gantt
	case "1", "2", "3", "4":
		m.setWindow(winKinds[s[0]-'1'])
	case "5":
		m.pop = newRangeBox(m)
	case "/":
		in := newInput(m.search)
		m.typing = &in
	case "o":
		m.pop = newSortBox(m)
	case "t":
		switch {
		case m.focus == focusTags:
			m.focus = focusTodos
		case lay.sideW == 0:
			m.fail(fmt.Sprintf("窗口太窄，标签栏收起来了：把终端拉宽到 %d 列以上再按 t", sideMinW))
		default:
			m.focus = focusTags
		}
	case "r":
		if err := m.reload(); err != nil {
			m.fail(err.Error())
		} else {
			m.say("已重新读入 " + m.doc.Path)
		}
	case "esc":
		switch {
		case m.focus == focusTags:
			m.focus = focusTodos
		case m.search != "":
			m.search = ""
			m.refresh()
		}
	default:
		if m.focus == focusTags {
			m.tagKey(s)
			return nil
		}
		return m.todoKey(s, lay)
	}
	return nil
}

func (m *model) setWindow(kind td.WinKind) {
	m.winKind = kind
	// A new window starts with the chart laid out for it.
	m.axis, m.zoom = time.Time{}, view.ZoomAuto
	m.refresh()
}

func (m *model) searchKey(k tea.KeyMsg) {
	switch k.Type {
	case tea.KeyEnter:
		m.typing = nil
	case tea.KeyEsc:
		m.typing, m.search = nil, ""
	default:
		m.typing.key(k)
		m.search = m.typing.text()
	}
	m.refresh()
}

func (m *model) tagKey(s string) {
	tags := m.tags()
	at := 0
	for i, t := range tags {
		if t == m.tag {
			at = i
		}
	}
	switch s {
	case "j", "down":
		at++
	case "k", "up":
		at--
	case "g", "home":
		at = 0
	case "G", "end":
		at = len(tags) - 1
	case "enter", "h", "l", "left", "right":
		m.focus = focusTodos
		return
	default:
		return
	}
	m.tag = tags[max(0, min(at, len(tags)-1))]
	m.refresh()
}

func (m *model) todoKey(s string, lay layout) tea.Cmd {
	switch s {
	case "j", "down":
		m.moveTo(m.cur + 1)
	case "k", "up":
		m.moveTo(m.cur - 1)
	case "g", "home":
		m.moveTo(0)
	case "G", "end":
		m.moveTo(len(m.rows) - 1)
	case "pgdown", "ctrl+f":
		m.moveTo(m.cur + lay.rows)
	case "pgup", "ctrl+b":
		m.moveTo(m.cur - lay.rows)
	case "J":
		m.detailTop++
	case "K":
		m.detailTop = max(m.detailTop-1, 0)
	case "h":
		m.fold()
	case "l":
		m.unfold()
	case "left":
		if m.gantt {
			m.scrollAxis(-1, lay)
		} else {
			m.fold()
		}
	case "right":
		if m.gantt {
			m.scrollAxis(1, lay)
		} else {
			m.unfold()
		}
	case "+", "=":
		m.zoomBy(-1, lay)
	case "-", "_":
		m.zoomBy(1, lay)
	case " ":
		m.toggleDone()
	case "s":
		m.toggleDoing()
	case "a":
		m.startAdd(false)
	case "A":
		m.startAdd(true)
	case "e":
		m.startEdit()
	case "E":
		return m.startDesc()
	case "d":
		m.startDelete()
	}
	return nil
}

// childShown reports whether the row after the cursor is a child of the
// cursor's todo.
func (m *model) childShown() bool {
	return m.cur+1 < len(m.rows) && m.rows[m.cur+1].Item.Parent == m.rows[m.cur].Item
}

// fold hides the children; on a todo with nothing to hide it steps up to
// the parent instead, the way file trees do.
func (m *model) fold() {
	it := m.item()
	if it == nil {
		return
	}
	if m.childShown() && m.search == "" {
		m.folded[it.UID()] = true
		m.refresh()
		return
	}
	if p := it.Up(); p != nil {
		m.goTo(p.UID())
	}
}

func (m *model) unfold() {
	it := m.item()
	switch {
	case it == nil:
	case m.rows[m.cur].Folded:
		delete(m.folded, it.UID())
		m.refresh()
	case m.childShown():
		m.moveTo(m.cur + 1)
	}
}

// ---- the gantt axis ----

func (m *model) chart(width int) view.Chart {
	from, to := view.GanttAxis(m.window(), m.now)
	if !m.axis.IsZero() {
		from, to = m.axis, m.axis
	}
	return view.Gantt(m.rows, m.th, view.GanttOpts{
		Now: m.now, Width: width, From: from, To: to, Zoom: m.zoom, Fill: true,
	})
}

func (m *model) scrollAxis(dir int, lay layout) {
	if len(m.rows) == 0 {
		return
	}
	ch := m.chart(lay.lineW)
	step := 1
	switch ch.Zoom {
	case view.ZoomDay:
		step = 3
	case view.ZoomNarrow:
		step = 7
	case view.ZoomWeek:
		step = 28
	}
	m.axis, m.zoom = ch.From.AddDate(0, 0, dir*step), ch.Zoom
}

func (m *model) zoomBy(d int, lay layout) {
	if !m.gantt || len(m.rows) == 0 {
		return
	}
	ch := m.chart(lay.lineW)
	z := ch.Zoom + view.Zoom(d)
	if z < view.ZoomWide || z > view.ZoomWeek {
		return
	}
	m.axis, m.zoom = ch.From, z
}

// ---- changing todos ----

func (m *model) toggleDone() {
	it := m.item()
	if it == nil {
		return
	}
	target, verb := td.Done, "都标成已完成"
	if it.Eff() == td.Done {
		target, verb = td.Todo, "都改回未开始"
	}
	if err := m.locked(); err != nil {
		m.fail(err.Error())
		return
	}
	uid := it.UID()
	set := func() {
		m.change(func(c *td.Doc) error { return c.ByUID(uid).SetStatus(target) },
			name(it)+"  →  "+target.Box()+" "+target.Name())
	}
	if n := it.Count(); n > 0 {
		m.pop = &confirmBox{
			ask: fmt.Sprintf("把 %s 和它下面的 %d 条子待办%s?", name(it), n, verb),
			yes: set,
		}
		return
	}
	set()
}

func (m *model) toggleDoing() {
	it := m.item()
	if it == nil {
		return
	}
	target := td.Doing
	if it.Eff() == td.Doing && it.IsLeaf() {
		target = td.Todo
	}
	uid := it.UID()
	m.change(func(c *td.Doc) error { return c.ByUID(uid).SetStatus(target) },
		name(it)+"  →  "+target.Box()+" "+target.Name())
}

func (m *model) startDelete() {
	it := m.item()
	if it == nil {
		return
	}
	if err := m.locked(); err != nil {
		m.fail(err.Error())
		return
	}
	ask, done := "删除 "+name(it)+"?", "已删除 "+name(it)
	if n := it.Count(); n > 0 {
		ask = fmt.Sprintf("删除 %s 和它下面的 %d 条子待办?", name(it), n)
		done += fmt.Sprintf(" (连同 %d 条子待办)", n)
	}
	uid := it.UID()
	m.pop = &confirmBox{ask: ask, yes: func() {
		m.change(func(c *td.Doc) error { c.Remove(c.ByUID(uid)); return nil }, done)
	}}
}

func (m *model) startAdd(child bool) {
	if err := m.locked(); err != nil {
		m.fail(err.Error())
		return
	}
	f := &form{known: m.tags()[1:]}
	cur := m.item()
	var parent *td.Item
	switch {
	case cur == nil:
	case child:
		parent = cur
	default:
		// a sibling, right after the cursor
		parent, f.after = cur.Up(), refOf(cur)
	}
	f.title = "添加待办  顶层"
	if parent != nil {
		f.parent = refOf(parent)
		f.title = "添加子待办  父: " + name(parent)
	}
	m.pop = f
}

func (m *model) startEdit() {
	it := m.item()
	if it == nil {
		return
	}
	if err := m.locked(); err != nil {
		m.fail(err.Error())
		return
	}
	f := &form{title: "编辑 " + name(it), edit: refOf(it), known: m.tags()[1:]}
	f.in[fTitle].set(it.Title)
	if it.Start != nil {
		f.in[fStart].set(it.Start.Short(m.now))
	}
	if it.Due != nil {
		f.in[fDue].set(it.Due.Short(m.now))
	}
	f.in[fTags].set(joinTags(it.Tags))
	m.pop = f
}

// startDesc hands the screen to the user's editor to write the description.
func (m *model) startDesc() tea.Cmd {
	it := m.item()
	if it == nil {
		return nil
	}
	if err := m.locked(); err != nil {
		m.fail(err.Error())
		return nil
	}
	s, err := editor.Start(it.Desc)
	if err != nil {
		m.fail(err.Error())
		return nil
	}
	at := refOf(it)
	return tea.ExecProcess(s.Cmd, func(err error) tea.Msg {
		desc, err := s.Finish(err)
		return descMsg{at: at, desc: desc, err: err}
	})
}

// wrote takes the description back from the editor.
func (m *model) wrote(msg descMsg) {
	if msg.err != nil {
		m.fail(msg.err.Error())
		return
	}
	it := msg.at.in(m.doc)
	if it == nil {
		m.fail("这条待办已经不在了（文件被改过），描述没有保存")
		return
	}
	if sameLines(it.Desc, msg.desc) {
		m.say("描述没有改动")
		return
	}
	done := "已保存 " + name(it) + " 的描述"
	if len(msg.desc) == 0 {
		done = "已清空 " + name(it) + " 的描述"
	}
	m.change(func(c *td.Doc) error { msg.at.in(c).Desc = msg.desc; return nil }, done)
}

func sameLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
