package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/qiaohao/td/internal/td"
	"github.com/qiaohao/td/internal/view"
)

// The example of the design document, section 2.1.
const sample = `[-] 发布 v1.0 2026-12-07..2026-12-25 #工作
    圣诞节前必须上线，**不能延期**。
    [x] 设计 td 语法 2026-12-07..2026-12-09 #设计
    [-] 实现命令行 2026-12-10..2026-12-18 #开发
        ## 目标
        - 支持 ` + "`add`" + ` / ` + "`edit`" + `
        [x] 解析器 2026-12-10..2026-12-12
        [-] 列表视图 2026-12-13..2026-12-15
        [ ] 甘特图视图 2026-12-15..2026-12-18
    [ ] 写使用文档 2026-12-19..2026-12-23 #文档
    [ ] 打包发布 2026-12-24..2026-12-25
[ ] 续签域名 2026-12-10..2026-12-12 #杂事
[ ] 读完《置身事内》 ..2026-12-31 #学习
[ ] 买圣诞礼物 #生活
`

var monday = time.Date(2026, 12, 14, 10, 0, 0, 0, time.Local)

// ui is a model on a file of its own, driven the way the terminal would.
type ui struct {
	t    *testing.T
	m    *model
	path string
}

func open(t *testing.T, content string) *ui {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todo.td")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := td.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	u := &ui{t: t, path: path}
	u.m = newModel(doc, func() time.Time { return monday }, view.Theme{})
	u.size(86, 21)
	return u
}

func (u *ui) size(w, h int) { u.m.Update(tea.WindowSizeMsg{Width: w, Height: h}) }

func keyOf(s string) tea.KeyMsg {
	named := map[string]tea.KeyType{
		"enter": tea.KeyEnter, "esc": tea.KeyEsc, "tab": tea.KeyTab, "shift+tab": tea.KeyShiftTab,
		"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
		"backspace": tea.KeyBackspace, "ctrl+u": tea.KeyCtrlU, "ctrl+c": tea.KeyCtrlC,
		"pgdown": tea.KeyPgDown, "pgup": tea.KeyPgUp,
	}
	if s == "space" {
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	}
	if t, ok := named[s]; ok {
		return tea.KeyMsg{Type: t}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

// press sends keys one by one and returns what the last one asked for.
func (u *ui) press(keys ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, k := range keys {
		_, cmd = u.m.Update(keyOf(k))
	}
	return cmd
}

// write types text, one key per character.
func (u *ui) write(s string) {
	for _, r := range s {
		if r == ' ' {
			u.press("space")
		} else {
			u.press(string(r))
		}
	}
}

func (u *ui) screen() string { return u.m.View() }

func (u *ui) file() string {
	u.t.Helper()
	b, err := os.ReadFile(u.path)
	if err != nil {
		u.t.Fatal(err)
	}
	return string(b)
}

// at is the number of the todo under the cursor.
func (u *ui) at() string {
	if it := u.m.item(); it != nil {
		return it.ID()
	}
	return ""
}

// goTo moves the cursor to a todo with j/k.
func (u *ui) goTo(id string) {
	u.t.Helper()
	u.press("g")
	for i := 0; i < len(u.m.rows) && u.at() != id; i++ {
		u.press("j")
	}
	if u.at() != id {
		u.t.Fatalf("no row %s on screen", id)
	}
}

func (u *ui) ids() string {
	var ids []string
	for _, r := range u.m.rows {
		ids = append(ids, r.ID)
	}
	return strings.Join(ids, " ")
}

func (u *ui) has(parts ...string) {
	u.t.Helper()
	s := u.screen()
	for _, p := range parts {
		if !strings.Contains(s, p) {
			u.t.Errorf("screen lacks %q:\n%s", p, s)
		}
	}
}

func (u *ui) lacks(parts ...string) {
	u.t.Helper()
	s := u.screen()
	for _, p := range parts {
		if strings.Contains(s, p) {
			u.t.Errorf("screen should not show %q:\n%s", p, s)
		}
	}
}

// filled checks that the screen is exactly as large as the terminal.
func (u *ui) filled() {
	u.t.Helper()
	lines := strings.Split(u.screen(), "\n")
	if len(lines) != u.m.h {
		u.t.Errorf("%d lines on a terminal of %d:\n%s", len(lines), u.m.h, u.screen())
	}
	for i, l := range lines {
		if w := view.W(l); w != u.m.w {
			u.t.Errorf("line %d is %d columns wide, the terminal %d: %q", i+1, w, u.m.w, l)
		}
	}
}

func (u *ui) note(want string, bad bool) {
	u.t.Helper()
	if !strings.Contains(u.m.note, want) || u.m.noteBad != bad {
		u.t.Errorf("message %q (bad=%v), want one with %q (bad=%v)", u.m.note, u.m.noteBad, want, bad)
	}
}

func TestFirstScreen(t *testing.T) {
	u := open(t, sample)
	u.filled()
	u.has("┌ 时间 ", "┌ 标签 ", "[列表]  甘特图", ">全部    11", "#工作    8",
		">1      [-]  发布 v1.0 ≡", "███░░░░░░░ 2/6 33%", "1/11",
		"┌ 1 发布 v1.0 ", "[-] 进行中  12-07 ~ 12-25  剩 11 天", "圣诞节前必须上线，不能延期。",
		"j/k 上下", "? 帮助  q 退出")
	// Without colours there are no group bars and the cursor is the ">".
	u.lacks("▌", "\x1b")

	// The sketch of the design document: this week, cursor on 1.2.
	u.press("3", "j")
	u.filled()
	u.has("本周 12-14 ~ 12-20", ">本周     6", ">1.2    [-]  ├─ 实现命令行 ≡",
		"┌ 1.2 实现命令行 ", "███░░░░░░░ 1/3 33%", "#开发  #工作(继承)", "## 目标")
	if got := u.ids(); got != "1 1.2 1.2.2 1.2.3 1.3 2" {
		t.Errorf("this week shows %s", got)
	}
}

func TestMoveAndFold(t *testing.T) {
	u := open(t, sample)
	u.press("G")
	if u.at() != "4" {
		t.Errorf("G went to %s", u.at())
	}
	u.press("g", "j", "j")
	if u.at() != "1.2" {
		t.Errorf("at %s, want 1.2", u.at())
	}
	u.press("pgdown")
	if u.at() == "1.2" {
		t.Error("PgDn did not move")
	}
	u.press("pgup", "k", "k", "k", "k")
	if u.at() != "1" {
		t.Errorf("at %s, want 1", u.at())
	}

	u.goTo("1.2")
	u.press("h")
	if got := u.ids(); got != "1 1.1 1.2 1.3 1.4 2 3 4" {
		t.Errorf("folded 1.2, rows %s", got)
	}
	u.has("实现命令行 ≡ +3")
	// Nothing left to fold here: h steps up to the parent.
	u.press("h")
	if u.at() != "1" {
		t.Errorf("h went to %s, want the parent 1", u.at())
	}
	u.press("h")
	if got := u.ids(); got != "1 2 3 4" {
		t.Errorf("folded 1, rows %s", got)
	}
	u.has("发布 v1.0 ≡ +7")
	// l opens, then steps into the first child.
	u.press("l", "l")
	if u.at() != "1.1" {
		t.Errorf("l went to %s, want 1.1", u.at())
	}
	u.press("j", "right")
	if got := u.ids(); got != "1 1.1 1.2 1.2.1 1.2.2 1.2.3 1.3 1.4 2 3 4" {
		t.Errorf("all open again, rows %s", got)
	}
	u.filled()
}

func TestFilters(t *testing.T) {
	u := open(t, sample)

	// the tag box
	u.press("t")
	if u.m.focus != focusTags {
		t.Fatal("t did not go to the tag box")
	}
	u.has("j/k 选标签")
	u.press("j", "j")
	if u.m.tag != "开发" {
		t.Errorf("tag %q, want 开发", u.m.tag)
	}
	if got := u.ids(); got != "1 1.2 1.2.1 1.2.2 1.2.3" {
		t.Errorf("#开发 shows %s", got)
	}
	u.has(">#开发    4", "全部  #开发")
	u.press("enter")
	if u.m.focus != focusTodos {
		t.Error("Enter did not come back to the todos")
	}
	u.press("t", "g", "esc")
	if u.m.tag != "" || u.m.focus != focusTodos {
		t.Errorf("tag %q focus %d after g and Esc", u.m.tag, u.m.focus)
	}

	// searching filters while typing
	u.press("/")
	u.write("视图")
	u.has("搜索: 视图", "含“视图”")
	if got := u.ids(); got != "1 1.2 1.2.2 1.2.3" {
		t.Errorf("search shows %s", got)
	}
	u.press("enter")
	u.has("j/k 上下")
	u.press("esc")
	if u.m.search != "" || len(u.m.rows) != 11 {
		t.Errorf("Esc left search %q and %d rows", u.m.search, len(u.m.rows))
	}
	u.press("/")
	u.write("没有这种事")
	u.press("enter")
	u.has("没有找到含“没有这种事”的待办。按 Esc 清除搜索")
	u.press("esc")

	// time windows
	u.press("2")
	u.has(">今日     4")
	u.press("4")
	u.has(">本月    10")
	u.press("1")
	if len(u.m.rows) != 11 {
		t.Errorf("window 全部 shows %d rows", len(u.m.rows))
	}
	u.filled()
}

func TestCustomRange(t *testing.T) {
	u := open(t, sample)
	u.press("5")
	u.has("自定义时间范围", "例: 12-01..12-20")
	u.press("enter")
	u.has("还没写范围")
	u.write("abc")
	u.press("enter")
	u.has("看不懂")
	if u.m.pop == nil {
		t.Fatal("a wrong range closed the box")
	}
	u.press("ctrl+u")
	u.write("12-19..12-25")
	u.press("enter")
	if u.m.pop != nil || u.m.winKind != td.WinCustom {
		t.Fatalf("range not taken: pop=%v kind=%v", u.m.pop, u.m.winKind)
	}
	u.has("12-19 ~ 12-25", ">自定义   3")
	if got := u.ids(); got != "1 1.3 1.4" {
		t.Errorf("12-19..12-25 shows %s", got)
	}
	// One date alone is that one day; the box remembers the last range.
	u.press("5")
	u.has("12-19..12-25")
	u.press("ctrl+u")
	u.write("12-20")
	u.press("enter")
	u.has("12-20 ~ 12-20")
	// A window name works here too.
	u.press("5", "ctrl+u")
	u.write("week")
	u.press("enter")
	if u.m.winKind != td.WinWeek {
		t.Errorf("week gave window %v", u.m.winKind)
	}
	u.press("5", "esc")
	if u.m.pop != nil || u.m.winKind != td.WinWeek {
		t.Error("Esc should close the box and change nothing")
	}
}

func TestGantt(t *testing.T) {
	u := open(t, sample)
	u.press("3", "tab")
	u.filled()
	u.has(" 列表  [甘特图]", "12-14", "今二三四五六日", "█ 已完成  ▒ 进行中  ░ 未开始", "│ 今天",
		"←/→ 滚动  +/- 缩放", "<! 逾期 2 天")
	lay := u.m.layout()
	from := u.m.chart(lay.lineW).From
	u.press("right")
	if got := u.m.chart(lay.lineW).From; !got.After(from) {
		t.Errorf("→ did not move the axis: %v", got)
	}
	u.press("left", "left")
	if got := u.m.chart(lay.lineW).From; !got.Before(from) {
		t.Errorf("← did not move the axis back: %v", got)
	}
	zoom := u.m.chart(lay.lineW).Zoom
	u.press("-")
	if got := u.m.chart(lay.lineW).Zoom; got != zoom+1 {
		t.Errorf("- gave zoom %v after %v", got, zoom)
	}
	u.press("+", "+")
	if got := u.m.chart(lay.lineW).Zoom; got != zoom-1 {
		t.Errorf("+ + gave zoom %v after %v", got, zoom)
	}
	u.filled()
	// A new window lays the chart out afresh.
	u.press("1")
	if !u.m.axis.IsZero() || u.m.zoom != view.ZoomAuto {
		t.Error("choosing a window should reset the axis")
	}
	u.filled()
	// No date is cut in half at the right edge.
	for _, l := range strings.Split(u.screen(), "\n")[:2] {
		if strings.Contains(l, "2027-01-0│") || strings.Contains(l, "2027-01│") {
			t.Errorf("half a date at the edge: %s", l)
		}
	}
	u.press("tab")
	u.has("[列表]  甘特图")
}

func TestDone(t *testing.T) {
	u := open(t, sample)
	u.goTo("1.2.3")
	u.press("space")
	if !strings.Contains(u.file(), "[x] 甘特图视图 2026-12-15..2026-12-18") {
		t.Errorf("not marked done:\n%s", u.file())
	}
	u.note("1.2.3 甘特图视图  →  [x] 已完成", false)
	u.has("█████░░░░░ 3/6 50%")
	// space on a done todo puts it back
	u.press("space")
	if !strings.Contains(u.file(), "[ ] 甘特图视图") {
		t.Errorf("not put back:\n%s", u.file())
	}

	// A parent asks first.
	u.goTo("1.2")
	before := u.file()
	u.press("space")
	u.has("请确认", "把 1.2 实现命令行 和它下面的 3 条子待办都标成已完成?")
	u.filled()
	u.press("n")
	u.note("已取消", false)
	if u.file() != before {
		t.Error("the file changed although the answer was no")
	}
	u.press("space", "y")
	for _, s := range []string{"[x] 实现命令行", "[x] 解析器", "[x] 列表视图", "[x] 甘特图视图"} {
		if !strings.Contains(u.file(), s) {
			t.Errorf("file lacks %q:\n%s", s, u.file())
		}
	}
	u.press("space")
	u.has("都改回未开始?")
	u.press("y")
	for _, s := range []string{"[ ] 实现命令行", "[ ] 解析器", "[ ] 列表视图", "[ ] 甘特图视图"} {
		if !strings.Contains(u.file(), s) {
			t.Errorf("file lacks %q:\n%s", s, u.file())
		}
	}

	// in progress: only for todos without children
	before = u.file()
	u.press("s")
	u.note("有子待办", true)
	if u.file() != before {
		t.Error("s on a parent changed the file")
	}
	u.goTo("1.2.1")
	u.press("s")
	if !strings.Contains(u.file(), "[-] 解析器") {
		t.Errorf("s did not mark 1.2.1 in progress:\n%s", u.file())
	}
	u.press("s")
	if !strings.Contains(u.file(), "[ ] 解析器") {
		t.Errorf("a second s did not put 1.2.1 back:\n%s", u.file())
	}
}

func TestAddChild(t *testing.T) {
	u := open(t, sample)
	u.goTo("1.2")
	before := u.file()
	u.press("A")
	u.filled()
	u.has("添加子待办  父: 1.2 实现命令行", "可选 12-10 ~ 12-18", "已有: 工作 开发", "Tab 下一格  Enter 保存  Esc 取消")
	f := u.m.pop.(*form)

	// an empty title does not get past
	u.press("tab")
	u.has("标题不能空着")
	if f.at != fTitle {
		t.Errorf("left the empty title, at field %d", f.at)
	}
	u.write("写测试")
	u.press("tab")

	// a start before the parent's is stopped on the spot
	u.write("12-09")
	u.press("tab")
	u.has("开始 12-09 比父待办的开始 12-10 还早")
	if f.at != fStart {
		t.Errorf("left the wrong start, at field %d", f.at)
	}
	u.press("ctrl+u")
	u.write("12-16")
	u.press("tab")
	u.has("可选 12-16 ~ 12-18") // the deadline now has to come after the start

	u.write("12-20")
	u.press("enter")
	u.has("截止 12-20 比父待办的截止 12-18 还晚")
	if u.file() != before {
		t.Error("the file changed although the form was wrong")
	}
	u.press("ctrl+u")
	u.write("12-18")
	u.press("tab")
	u.write("测试")
	u.press("enter")

	if u.m.pop != nil {
		t.Fatalf("form still open: %s", f.err)
	}
	want := "        [ ] 甘特图视图 2026-12-15..2026-12-18\n        [ ] 写测试 2026-12-16..2026-12-18 #测试\n    [ ] 写使用文档"
	if !strings.Contains(u.file(), want) {
		t.Errorf("new child not where it belongs:\n%s", u.file())
	}
	if u.at() != "1.2.4" {
		t.Errorf("cursor at %s, want the new 1.2.4", u.at())
	}
	u.note("已添加 1.2.4 写测试", false)
	u.has("┌ 1.2.4 写测试 ", "#测试  #开发(继承)  #工作(继承)", "没有描述。按 E 用编辑器写")
}

func TestAddSibling(t *testing.T) {
	u := open(t, sample)
	u.goTo("2")
	u.press("a")
	u.has("添加待办  顶层", "可不填")
	// A range and tags typed after the title go to their own fields.
	u.write("交水电费 2026-12-15..2026-12-16 #生活 #杂事")
	u.press("tab")
	f := u.m.pop.(*form)
	if f.in[fTitle].text() != "交水电费" || f.in[fStart].text() != "12-15" ||
		f.in[fDue].text() != "12-16" || f.in[fTags].text() != "生活 杂事" {
		t.Errorf("fields: %q %q %q %q", f.in[fTitle].text(), f.in[fStart].text(), f.in[fDue].text(), f.in[fTags].text())
	}
	// Shift+Tab goes back
	u.press("shift+tab")
	if f.at != fTitle {
		t.Errorf("Shift+Tab went to field %d", f.at)
	}
	u.press("enter")
	// right after the cursor's todo, not at the end
	want := "[ ] 续签域名 2026-12-10..2026-12-12 #杂事\n[ ] 交水电费 2026-12-15..2026-12-16 #生活 #杂事\n[ ] 读完"
	if !strings.Contains(u.file(), want) {
		t.Errorf("sibling not after the cursor:\n%s", u.file())
	}
	if u.at() != "3" {
		t.Errorf("cursor at %s, want the new 3", u.at())
	}

	// Esc throws the form away
	before := u.file()
	u.press("a")
	u.write("不要了")
	u.press("esc")
	if u.m.pop != nil || u.file() != before {
		t.Error("Esc should close the form and change nothing")
	}

	// A new todo outside the filter is saved and the user is told.
	u.press("2", "a")
	u.write("明年再说")
	u.press("tab")
	u.write("2027-03-01")
	u.press("enter")
	u.note("它不在现在筛选的范围里", false)
	if !strings.Contains(u.file(), "[ ] 明年再说 2027-03-01..") {
		t.Errorf("not saved:\n%s", u.file())
	}
}

func TestAddToEmptyFile(t *testing.T) {
	u := open(t, "")
	u.filled()
	u.has("还没有待办。按 a 添加第一条")
	u.press("space", "e", "d", "s", "h", "l", "j", "G") // nothing to act on
	if u.m.pop != nil {
		t.Fatal("a popup on an empty list")
	}
	u.press("a")
	u.write("第一条")
	u.press("enter")
	if u.file() != "[ ] 第一条\n" {
		t.Errorf("file: %q", u.file())
	}
	if u.at() != "1" {
		t.Errorf("cursor at %q", u.at())
	}
}

func TestEdit(t *testing.T) {
	u := open(t, sample)
	u.goTo("1.2")
	before := u.file()
	u.press("e")
	u.has("编辑 1.2 实现命令行", "可选 12-07 ~ 12-25")
	f := u.m.pop.(*form)
	if f.in[fTitle].text() != "实现命令行" || f.in[fStart].text() != "12-10" ||
		f.in[fDue].text() != "12-18" || f.in[fTags].text() != "开发" {
		t.Errorf("form not filled in: %q %q %q %q", f.in[fTitle].text(), f.in[fStart].text(), f.in[fDue].text(), f.in[fTags].text())
	}
	u.press("enter")
	u.note("没有改动", false)
	if u.file() != before {
		t.Error("the file was written without a change")
	}

	// A deadline that would leave a child outside is refused and explained.
	u.press("e", "tab", "tab", "ctrl+u")
	u.write("12-16")
	u.press("enter")
	if u.m.pop == nil {
		t.Fatal("the form closed on a change that breaks the rules")
	}
	u.has("「甘特图视图」", "它得落在 1.2 实现命令行 的")
	if u.file() != before {
		t.Error("the file changed although the rules were broken")
	}
	u.press("ctrl+u")
	u.write("12-19")
	u.press("enter")
	if !strings.Contains(u.file(), "    [-] 实现命令行 2026-12-10..2026-12-19 #开发\n        ## 目标") {
		t.Errorf("deadline not changed, or the description lost:\n%s", u.file())
	}
	u.note("已修改 1.2 实现命令行", false)

	// title and tags; clearing the dates
	u.press("e")
	u.write("（重写）")
	u.press("tab", "ctrl+u", "tab", "ctrl+u", "tab", "ctrl+u")
	u.write("开发, 重构")
	u.press("enter")
	if !strings.Contains(u.file(), "    [-] 实现命令行（重写） #开发 #重构\n") {
		t.Errorf("title, dates or tags wrong:\n%s", u.file())
	}
	u.has("#重构")
}

func TestDelete(t *testing.T) {
	u := open(t, sample)
	u.goTo("4")
	before := u.file()
	u.press("d")
	u.has("删除 4 买圣诞礼物?", "y 确定  其它键 取消")
	u.press("enter") // only y deletes
	if u.file() != before {
		t.Fatal("deleted without a y")
	}
	u.press("d", "y")
	if strings.Contains(u.file(), "买圣诞礼物") {
		t.Errorf("not deleted:\n%s", u.file())
	}
	if u.at() != "3" {
		t.Errorf("cursor at %s after deleting the last row", u.at())
	}
	u.goTo("1.2")
	u.press("d")
	u.has("删除 1.2 实现命令行 和它下面的 3 条子待办?")
	u.press("y")
	for _, s := range []string{"实现命令行", "解析器", "## 目标"} {
		if strings.Contains(u.file(), s) {
			t.Errorf("%q survived:\n%s", s, u.file())
		}
	}
	u.note("已删除 1.2 实现命令行 (连同 3 条子待办)", false)
	u.has("#工作    4")
}

func TestDescription(t *testing.T) {
	u := open(t, sample)
	u.goTo("2")
	at := refOf(u.m.item())
	u.m.Update(descMsg{at: at, desc: []string{"找财务报销", "", "- 发票"}})
	if !strings.Contains(u.file(), "[ ] 续签域名 2026-12-10..2026-12-12 #杂事\n    找财务报销\n\n    - 发票\n[ ] 读完") {
		t.Errorf("description not written:\n%s", u.file())
	}
	u.note("已保存 2 续签域名 的描述", false)
	u.has("续签域名 ≡", "找财务报销", "• 发票")

	u.m.Update(descMsg{at: at, desc: []string{"找财务报销", "", "- 发票"}})
	u.note("描述没有改动", false)

	// The file was read again while the editor was open: the todo is found
	// by its number and title.
	if err := u.m.reload(); err != nil {
		t.Fatal(err)
	}
	u.m.Update(descMsg{at: at, desc: nil})
	u.note("已清空 2 续签域名 的描述", false)
	if strings.Contains(u.file(), "找财务报销") {
		t.Errorf("description not cleared:\n%s", u.file())
	}

	// It is gone: nothing is written anywhere else.
	u.press("d", "y")
	before := u.file()
	u.m.Update(descMsg{at: at, desc: []string{"写给谁?"}})
	u.note("已经不在了", true)
	if u.file() != before {
		t.Error("a description was written to another todo")
	}
}

func TestDetailScroll(t *testing.T) {
	long := "[ ] 长描述\n"
	for i := 0; i < 30; i++ {
		long += "    第 " + strings.Repeat("一", i%5+1) + " 段\n\n"
	}
	u := open(t, long)
	u.has("J/K 滚动")
	first := u.screen()
	u.press("J", "J", "J")
	if u.screen() == first {
		t.Error("J did not scroll the description")
	}
	for i := 0; i < 200; i++ {
		u.press("J")
	}
	u.filled() // scrolling stops at the end
	for i := 0; i < 300; i++ {
		u.press("K")
	}
	if u.screen() != first {
		t.Error("K did not come back to the top")
	}
}

func TestHelpAndQuit(t *testing.T) {
	u := open(t, sample)
	u.press("?")
	u.filled()
	u.has("┌ 按键 ", "上下移动", "自定义时间范围")
	// q closes the help; it does not leave the program
	if cmd := u.press("q"); cmd != nil || u.m.pop != nil {
		t.Error("q in the help should only close it")
	}
	u.size(120, 40)
	u.press("?")
	u.filled()
	u.has("用编辑器写描述", "重新读入文件", "任意键 关闭")
	u.press("esc")

	quits := func(cmd tea.Cmd) bool {
		if cmd == nil {
			return false
		}
		_, ok := cmd().(tea.QuitMsg)
		return ok
	}
	if !quits(u.press("q")) {
		t.Error("q does not quit")
	}
	u.press("a")
	if quits(u.press("q")) {
		t.Error("q quits while a title is being typed")
	}
	if !quits(u.press("ctrl+c")) {
		t.Error("Ctrl+C does not quit from a form")
	}
}

func TestBrokenFileIsReadOnly(t *testing.T) {
	u := open(t, sample+"[?] 看不懂的一行\n")
	u.note("只能看不能改", true)
	before := u.file()
	for _, k := range []string{"space", "s", "a", "A", "e", "d"} {
		u.goTo("1")
		u.press(k)
		if u.m.pop != nil {
			t.Errorf("%q opened a popup on a read-only file", k)
			u.press("esc")
		}
		u.note("只能看不能改", true)
	}
	if cmd := u.press("E"); cmd != nil {
		t.Error("E started the editor on a read-only file")
	}
	if u.file() != before {
		t.Error("a read-only file was written")
	}
	// looking still works
	u.press("tab", "3", "j")
	u.filled()
}

func TestSizes(t *testing.T) {
	u := open(t, sample)
	for _, s := range [][2]int{{200, 60}, {120, 34}, {86, 21}, {80, 24}, {72, 18}, {71, 18}, {60, 13}, {50, 10}} {
		u.size(s[0], s[1])
		for _, k := range []string{"", "tab", "?", "esc", "A", "esc", "5", "esc", "tab"} {
			if k != "" {
				u.press(k)
			}
			u.filled()
		}
	}

	u.size(120, 34)
	u.has("┌ 时间 ", "┌ 标签 ", "#设计")
	u.size(71, 21) // too narrow for the side column
	u.lacks("┌ 时间 ")
	u.has("┌ 1 发布 v1.0 ")
	u.press("t")
	u.note("窗口太窄", true)
	if u.m.focus != focusTodos {
		t.Error("the focus went to a tag box that is not shown")
	}
	u.size(86, 21)
	if u.m.note != "" {
		t.Error("the message about the narrow window stayed after resizing")
	}
	u.press("t")
	u.size(60, 13) // the tag box goes away with the focus on it
	if u.m.focus != focusTodos {
		t.Error("the focus stayed on a tag box that is gone")
	}
	u.lacks("┌ 1 发布 v1.0 ") // too low for the detail pane
	u.has("? 帮助  q 退出")

	u.size(49, 20)
	u.has("窗口太小了")
	u.size(20, 3)
	for _, l := range strings.Split(u.screen(), "\n") {
		if view.W(l) > 20 {
			t.Errorf("line wider than the terminal: %q", l)
		}
	}
	// Before the terminal has said how large it is nothing is drawn.
	fresh := newModel(u.m.doc, u.m.clock, view.Theme{})
	if fresh.View() != "" {
		t.Error("drew without knowing the size")
	}
}

func TestTightPlaces(t *testing.T) {
	long := strings.Repeat("标题很长", 30)
	u := open(t, "[ ] "+long+"\n")
	u.filled()
	u.has("标题很长…") // cut with a mark, in the list and in the frame of the detail pane
	u.has("标题很长… ─┐")

	// The smallest terminal: a form with an error is higher than the screen
	// and gives up its empty rows instead of its last ones.
	u.size(50, 10)
	u.press("e", "tab")
	u.write("xx")
	u.press("enter")
	u.filled()
	u.has("编辑 1 标题很长", "看不懂这个日期", "Enter 保存", "┘")
	if u.file() != "[ ] "+long+"\n" {
		t.Error("the file changed")
	}
	u.press("esc", "?")
	u.filled()
	u.has("j/k 滚动  其它键 关闭")
	first := u.screen()
	u.press("j", "j")
	if u.screen() == first {
		t.Error("the help did not scroll")
	}
}

func TestLongList(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 60; i++ {
		b.WriteString("[ ] 第 " + strings.Repeat("万", i%7+1) + " 件事\n")
	}
	u := open(t, b.String())
	u.has("1/60")
	u.press("G")
	u.filled()
	u.has(">60 ", "60/60")
	u.lacks(" 1      [ ]")
	u.press("g")
	u.has(">1 ", "1/60")
	for i := 0; i < 30; i++ {
		u.press("j")
	}
	u.has(">31 ", "31/60")
	u.filled()
}

func TestColours(t *testing.T) {
	u := open(t, sample)
	u.m.th = view.Theme{Color: true, Dark: true}
	u.press("G") // the groups of 1 and of 2 are both on screen
	s := u.screen()
	for _, want := range []string{"\x1b[48;5;237m", "\x1b[38;5;39m▌", "\x1b[38;5;245m▌"} {
		if !strings.Contains(s, want) {
			t.Errorf("dark screen lacks %q", want)
		}
	}
	u.m.th = view.Theme{Color: true}
	if s := u.screen(); !strings.Contains(s, "\x1b[48;5;254m") {
		t.Error("light screen lacks the light cursor background")
	}
	// With the focus on the tags the todo cursor loses its background.
	u.press("t")
	lines := strings.Split(u.screen(), "\n")
	if strings.Contains(lines[2], "\x1b[48;5;254m") {
		t.Errorf("todo cursor still highlighted: %q", lines[2])
	}
}

func TestReloadsWhenTheFileChanges(t *testing.T) {
	u := open(t, sample)
	u.goTo("3")
	u.press("g", "j", "j", "h") // fold 1.2
	u.goTo("3")

	other := strings.Replace(sample, "[ ] 买圣诞礼物 #生活\n", "[ ] 买圣诞礼物 #生活\n[ ] 别处加的 #杂事\n", 1)
	if err := os.WriteFile(u.path, []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	u.m.Update(tickMsg(monday))
	u.note("已重新读入", false)
	if got := u.ids(); got != "1 1.1 1.2 1.3 1.4 2 3 4 5" {
		t.Errorf("rows after reload: %s (the fold should be kept)", got)
	}
	if u.at() != "3" {
		t.Errorf("cursor at %s after reload, want 3", u.at())
	}
	u.has("#杂事    2")

	// An open form is left alone; saving it then notices the change.
	u.goTo("5")
	u.press("e")
	u.write("!")
	again := strings.Replace(other, "[ ] 别处加的 #杂事\n", "[ ] 别处加的 #杂事\n[ ] 又加一条\n", 1)
	if err := os.WriteFile(u.path, []byte(again), 0o644); err != nil {
		t.Fatal(err)
	}
	u.m.Update(tickMsg(monday))
	if u.m.pop == nil {
		t.Fatal("the form was closed by a reload")
	}
	u.press("enter")
	u.has("文件刚被别的程序改过")
	if u.file() != again {
		t.Errorf("the other program's change was overwritten:\n%s", u.file())
	}
	// Doing it once more works: the todo is found again.
	u.press("enter")
	if u.m.pop != nil {
		t.Fatalf("second save failed: %s", u.m.pop.(*form).err)
	}
	if !strings.Contains(u.file(), "[ ] 别处加的! #杂事\n[ ] 又加一条\n") {
		t.Errorf("edit lost or the other change lost:\n%s", u.file())
	}

	// The same for a plain key.
	u.goTo("6")
	if err := os.WriteFile(u.path, []byte(u.file()+"[ ] 第三次\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	u.press("space")
	u.note("请再做一次", true)
	if strings.Contains(u.file(), "[x] 又加一条") || !strings.Contains(u.file(), "[ ] 第三次") {
		t.Errorf("stale save went through:\n%s", u.file())
	}
	u.press("space")
	if !strings.Contains(u.file(), "[x] 又加一条\n[ ] 第三次\n") {
		t.Errorf("second try did not save:\n%s", u.file())
	}

	u.press("r")
	u.note("已重新读入", false)
}

func TestClockMoves(t *testing.T) {
	u := open(t, sample)
	now := monday
	u.m.clock = func() time.Time { return now }
	u.press("2")
	u.has("今日 12-14")
	now = now.AddDate(0, 0, 5)
	u.m.Update(tickMsg(now))
	u.has("今日 12-19")
}

func TestInput(t *testing.T) {
	in := newInput("ab")
	th := view.Theme{}
	for _, k := range []string{"left", "X", "space"} {
		in.key(keyOf(k))
	}
	if in.text() != "aX b" {
		t.Errorf("text %q", in.text())
	}
	in.key(keyOf("backspace"))
	in.key(tea.KeyMsg{Type: tea.KeyCtrlE})
	in.key(tea.KeyMsg{Type: tea.KeyCtrlW})
	if in.text() != "" {
		t.Errorf("after Ctrl+W %q", in.text())
	}
	// pasted line breaks become blanks: a todo is one line
	in.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("一\n二\t三")})
	if in.text() != "一 二 三" {
		t.Errorf("pasted %q", in.text())
	}
	// The cursor stays in sight in a field that is too short.
	in.set(strings.Repeat("长", 30))
	if l := in.draw(th, 10, true); l.Width() != 10 || !strings.HasSuffix(l.Plain(), "长_ ") {
		t.Errorf("drawn %q", l.Plain())
	}
	if l := in.draw(th, 10, false); l.Width() != 10 || !strings.Contains(l.Plain(), "…") {
		t.Errorf("drawn without focus %q", l.Plain())
	}
}

func (u *ui) sortedBy(want string) {
	u.t.Helper()
	if got := u.m.order.String(); got != want {
		u.t.Errorf("sorted by %q, want %q", got, want)
	}
}

func (u *ui) rows(want string) {
	u.t.Helper()
	if got := u.ids(); got != want {
		u.t.Errorf("rows %s\n     want %s", got, want)
	}
}

const fileOrder = "1 1.1 1.2 1.2.1 1.2.2 1.2.3 1.3 1.4 2 3 4"

func TestSortBox(t *testing.T) {
	u := open(t, sample)
	before := u.file()
	u.has("o 排序")
	u.lacks("排序:")
	u.goTo("1.2")

	u.press("o")
	u.filled()
	u.has("┌ 排序 ", ">   状态    进行中 → 未开始 → 已完成", "    开始    早 → 晚（没写的在最后）",
		"    截止    早 → 晚（没写的在最后）", "    进度    低 → 高",
		"空格 选上/去掉  - 倒过来  0 全部去掉", "Enter 确定  Esc 取消")
	u.rows(fileOrder) // opening it changes nothing yet

	// The list behind follows at once, and the cursor stays on its todo.
	u.press("space")
	u.has(">1  状态    进行中", "排序: 状态 ── 全部")
	u.rows("1 1.2 1.2.2 1.2.3 1.2.1 1.3 1.4 1.1 2 3 4")
	if u.at() != "1.2" {
		t.Errorf("cursor went to %s", u.at())
	}

	// What is picked second only decides among todos alike in the first.
	u.press("j", "j", "-")
	u.has(" 1  状态    进行中", ">2  截止 ↓  晚 → 早（没写的在最后）", "排序: 状态, 截止↓ ── 全部")
	u.rows("1 1.2 1.2.2 1.2.3 1.2.1 1.4 1.3 1.1 3 2 4")
	u.press("k", "x")
	u.has(">3  开始    早 → 晚", "排序: 状态, 截止↓, 开始 ── 全部")
	u.sortedBy("status,-due,start")

	// Taking one out moves the later ones up.
	u.press("k", "space")
	u.has(">   状态    进行中", " 1  截止 ↓", " 2  开始 ")
	u.rows("3 1 1.4 1.3 1.2 1.2.3 1.2.2 1.2.1 1.1 2 4")
	if u.at() != "1.2" {
		t.Errorf("cursor went to %s", u.at())
	}
	// "-" on one that is not picked picks it the other way round.
	u.press("-")
	u.has(">3  状态 ↓  已完成 → 未开始 → 进行中")
	u.sortedBy("-due,start,-status")
	u.press("-")
	u.has(">3  状态    进行中 → 未开始 → 已完成")
	u.filled()

	// Esc: as it was before the box was opened.
	u.press("esc")
	if u.m.pop != nil {
		t.Fatal("Esc did not close the box")
	}
	u.sortedBy("")
	u.rows(fileOrder)
	u.lacks("排序:")
	if u.at() != "1.2" {
		t.Errorf("cursor went to %s", u.at())
	}

	// Enter keeps it.
	u.press("o", "j", "j", "j", "space", "enter")
	if u.m.pop != nil {
		t.Fatal("Enter did not close the box")
	}
	u.note("排序: 进度", false)
	u.has("排序: 进度 ── 全部")
	u.rows("2 3 4 1 1.3 1.4 1.2 1.2.2 1.2.3 1.2.1 1.1")

	// Opened again the cursor is on what is sorted by; Esc goes back to
	// that, not to no sorting.
	u.press("o")
	u.has(">1  进度    低 → 高")
	u.press("-")
	u.has(">1  进度 ↓  高 → 低", "排序: 进度↓ ── 全部")
	u.press("k", "space", "esc")
	u.sortedBy("progress")

	// The chart shows the same rows, and the filters come first.
	u.press("tab")
	u.has("[甘特图]", "排序: 进度 ── 全部")
	u.rows("2 3 4 1 1.3 1.4 1.2 1.2.2 1.2.3 1.2.1 1.1")
	u.filled()
	u.press("tab", "3")
	u.has("排序: 进度 ── 本周 12-14 ~ 12-20")
	u.rows("2 1 1.3 1.2 1.2.2 1.2.3")

	// 0 takes all away; o closes the box like Enter.
	u.press("o", "0")
	u.rows("1 1.2 1.2.2 1.2.3 1.3 2")
	u.has(">   进度    低 → 高")
	u.press("o")
	if u.m.pop != nil {
		t.Fatal("o did not close the box")
	}
	u.note("不排序，按文件里的先后显示", false)
	u.lacks("排序:")

	if u.file() != before {
		t.Error("sorting wrote to the file")
	}
}

func TestChangesWhileSorted(t *testing.T) {
	u := open(t, sample)
	u.press("o", "space", "j", "j", "space", "enter")
	u.sortedBy("status,due")
	u.rows("1 1.2 1.2.2 1.2.3 1.2.1 1.3 1.4 1.1 2 3 4")

	// j and k walk the rows as they are shown.
	u.press("g", "j", "j")
	if u.at() != "1.2.2" {
		t.Errorf("two rows down is %s", u.at())
	}
	u.press("h", "h") // to the parent, then fold it
	u.rows("1 1.2 1.3 1.4 1.1 2 3 4")
	u.press("l")

	// A todo that is finished moves to the finished ones, the cursor with it.
	u.goTo("1.3")
	u.press("space")
	u.rows("1 1.2 1.2.2 1.2.3 1.2.1 1.4 1.1 1.3 2 3 4")
	if u.at() != "1.3" {
		t.Errorf("cursor at %s, want it to follow 1.3", u.at())
	}

	// A new todo goes into the file after the cursor's, and on screen to
	// where the order puts it: without a deadline that is the end.
	u.goTo("2")
	u.press("a")
	u.write("交水电费")
	u.press("enter")
	if !strings.Contains(u.file(), "[ ] 续签域名 2026-12-10..2026-12-12 #杂事\n[ ] 交水电费\n[ ] 读完") {
		t.Errorf("new todo not after the cursor's in the file:\n%s", u.file())
	}
	u.rows("1 1.2 1.2.2 1.2.3 1.2.1 1.4 1.1 1.3 2 4 3 5")
	if u.at() != "3" {
		t.Errorf("cursor at %s, want the new 3", u.at())
	}
	// Given the earliest deadline it moves up.
	u.press("e", "tab", "tab")
	u.write("12-11")
	u.press("enter")
	if u.m.pop != nil {
		t.Fatalf("form still open: %s", u.m.pop.(*form).err)
	}
	u.rows("1 1.2 1.2.2 1.2.3 1.2.1 1.4 1.1 1.3 3 2 4 5")
	if u.at() != "3" {
		t.Errorf("cursor at %s, want it to follow 3", u.at())
	}
	u.press("d", "y")
	u.rows("1 1.2 1.2.2 1.2.3 1.2.1 1.4 1.1 1.3 2 3 4")
	if u.at() == "" {
		t.Error("no cursor after deleting")
	}
	u.filled()

	// Reading the file again keeps the order.
	if err := os.WriteFile(u.path, []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	u.m.Update(tickMsg(monday))
	u.note("已重新读入", false)
	u.sortedBy("status,due")
	u.rows("1 1.2 1.2.2 1.2.3 1.2.1 1.3 1.4 1.1 2 3 4")
	u.has("排序: 状态, 截止 ── 全部")
}

func TestSortInTightPlaces(t *testing.T) {
	u := open(t, sample)
	u.press("o", "space", "j", "j", "-", "k", "space", "enter")
	u.sortedBy("status,-due,start")
	for _, s := range [][2]int{{200, 60}, {86, 21}, {72, 18}, {60, 13}, {50, 10}} {
		u.size(s[0], s[1])
		for _, k := range []string{"", "o", "j", "enter", "tab", "o", "esc", "tab"} {
			if k != "" {
				u.press(k)
			}
			u.filled()
		}
	}
	// The frame says as much as there is room for.
	u.size(60, 13)
	u.has("排序: 状态, 截止↓, 开始 ── 全部 ─┐")
	u.size(50, 10)
	u.has("已排序 ── 全部 ─┐")
	u.lacks("排序: 状态")
	u.press("3")
	u.has("本周 12-14 ~ 12-20 ─┐")
	u.filled()

	// The help knows the key, and in colour the row of the box is marked.
	u.size(120, 40)
	u.press("1", "?")
	u.has("筛选和排序", "排序 (可以选几个条件)")
	u.press("esc")
	u.m.th = view.Theme{Color: true, Dark: true}
	u.press("o")
	if s := u.screen(); !strings.Contains(s, "\x1b[48;5;237m") || !strings.Contains(s, "状态") {
		t.Error("the row under the cursor is not marked in the sort box")
	}
}

// What the terminal reads in one go comes as one message.
func TestKeysThatArriveTogether(t *testing.T) {
	u := open(t, sample)
	batch := func(s string) tea.Cmd {
		_, cmd := u.m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
		return cmd
	}
	// a key held down on a slow line
	batch("jjj")
	if u.at() != "1.2.1" {
		t.Errorf("jjj went to %s, want three rows down", u.at())
	}
	batch("kG")
	if u.at() != "4" {
		t.Errorf("kG went to %s", u.at())
	}
	// each key goes to whatever the one before it opened
	batch("oj-")
	u.sortedBy("-start")
	u.press("esc")
	u.sortedBy("")

	// Text is still text: several letters at once, as an input method sends them.
	u.press("/")
	batch("实现")
	if u.m.search != "实现" {
		t.Errorf("searching for %q", u.m.search)
	}
	u.press("esc", "g", "a")
	batch("买菜")
	if got := u.m.pop.(*form).in[fTitle].text(); got != "买菜" {
		t.Errorf("title %q", got)
	}
	u.press("esc")

	// What is pasted is never taken for keys.
	before, at := u.file(), u.at()
	if _, cmd := u.m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("jdyq"), Paste: true}); cmd != nil {
		t.Error("pasted text ran a command")
	}
	if u.file() != before || u.at() != at || u.m.pop != nil {
		t.Error("pasted text was taken for keys")
	}
	// Leaving ends the batch.
	if cmd := batch("jqd"); cmd == nil {
		t.Error("q in a batch does not quit")
	} else if _, ok := cmd().(tea.QuitMsg); !ok || u.m.pop != nil {
		t.Error("the keys after q were still carried out")
	}
}
