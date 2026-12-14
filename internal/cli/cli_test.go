package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type result struct {
	out, err string
	code     int
}

// do runs one command the way main does, with stdin coming from a pipe.
func do(stdin string, args ...string) result {
	var out, errb bytes.Buffer
	code := Run(args, strings.NewReader(stdin), &out, &errb, nil)
	return result{out.String(), errb.String(), code}
}

// setup makes a private copy of the example from the design document and
// freezes the clock at the day the document's sketches were drawn.
func setup(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	data, err := os.ReadFile("../td/testdata/example.td")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "todo.td")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("TD_FILE", path)
	t.Setenv("TD_NOW", "2026-12-14")
	t.Setenv("TD_THEME", "")
	t.Setenv("TD_SORT", "")
	t.Setenv("COLUMNS", "")
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// same compares with text copied from docs/design.md.
func same(t *testing.T, what, got, want string) {
	t.Helper()
	want = strings.TrimPrefix(want, "\n")
	if got != want {
		t.Errorf("%s differs\n--- got\n%s--- want\n%s", what, got, want)
	}
}

// The examples of design section 4.3, each on a fresh copy of the file.

func TestAdd(t *testing.T) {
	path := setup(t)
	r := do("", "add", "压力测试", "-p", "1", "-s", "12-20", "-d", "12-24", "-t", "测试")
	same(t, "output", r.out, `
已添加 1.5  [ ] 压力测试  12-20 ~ 12-24  #测试   (父: 1 发布 v1.0)
`)
	if r.code != 0 || r.err != "" {
		t.Errorf("code %d, stderr %q", r.code, r.err)
	}
	// After the parent's last child, before the next top-level todo.
	if !strings.Contains(read(t, path), "    [ ] 打包发布 2026-12-24..2026-12-25\n    [ ] 压力测试 2026-12-20..2026-12-24 #测试\n[ ] 续签域名") {
		t.Errorf("not where it belongs:\n%s", read(t, path))
	}
}

func TestAddOutsideParent(t *testing.T) {
	path := setup(t)
	before := read(t, path)
	r := do("", "add", "压力测试", "-p", "1", "-d", "12-28")
	same(t, "stderr", r.err, `
错误: 子待办的时间必须落在父待办里面
  父  1  发布 v1.0   12-07 ~ 12-25
  子     压力测试          ~ 12-28   <- 截止晚了 3 天
`)
	if r.code != 1 || r.out != "" {
		t.Errorf("code %d, stdout %q", r.code, r.out)
	}
	if read(t, path) != before {
		t.Error("file changed although the command was refused")
	}
}

func TestAddByQuestions(t *testing.T) {
	path := setup(t)
	r := do("压力测试\n1\n12-20\n12-24\n测试\n", "add")
	same(t, "dialogue", r.err, `
标题: 压力测试
父待办 (回车=顶层): 1
开始 (最早 12-07，回车=不填): 12-20
截止 (最晚 12-25，回车=不填): 12-24
标签 (已有: 工作 开发 设计 文档 杂事 学习 生活): 测试
`)
	same(t, "output", r.out, `
已添加 1.5  [ ] 压力测试  12-20 ~ 12-24  #测试   (父: 1 发布 v1.0)
`)
	if !strings.Contains(read(t, path), "    [ ] 压力测试 2026-12-20..2026-12-24 #测试\n") {
		t.Error("not saved")
	}

	// An option answers its question in advance.
	r = do("小事\n\n", "add", "-p", "0", "-d", "12-20", "-t", "杂事")
	same(t, "dialogue", r.err, `
标题: 小事
开始 (回车=不填): 
`)
	same(t, "output", r.out, `
已添加 5  [ ] 小事  ~ 12-20  #杂事
`)

	// A date that cannot work is refused on the spot.
	r = do("晚了\n1\n\n12-28\n", "add")
	if r.code != 1 || !strings.Contains(r.err, "错误: 截止 12-28 比父待办的截止 12-25 还晚") {
		t.Errorf("code %d, stderr %q", r.code, r.err)
	}
	// Giving up half way changes nothing.
	before := read(t, path)
	r = do("半途\n", "add")
	if r.code != 1 || !strings.HasSuffix(r.err, "已取消\n") || read(t, path) != before {
		t.Errorf("code %d, stderr %q", r.code, r.err)
	}
}

func TestEdit(t *testing.T) {
	path := setup(t)
	r := do("", "edit", "1.2.3", "-d", "12-17", "-t", "紧急")
	same(t, "output", r.out, `
已修改 1.2.3  甘特图视图
  截止  12-18 -> 12-17
  标签  + #紧急
`)
	if !strings.Contains(read(t, path), "        [ ] 甘特图视图 2026-12-15..2026-12-17 #紧急\n") {
		t.Error("not saved")
	}

	r = do("", "edit", "1.2.3", "-d", "12-17")
	same(t, "no change", r.out, "没有改动\n")

	r = do("", "edit", "1.2.3", "-m", "画甘特图", "-s", "-", "-T", "紧急")
	same(t, "output", r.out, `
已修改 1.2.3  画甘特图
  标题  甘特图视图 -> 画甘特图
  开始  12-15 -> 无
  标签  - #紧急
`)

	// Shrinking a parent below its children is refused, with the children named.
	before := read(t, path)
	r = do("", "edit", "1", "-d", "12-20")
	same(t, "stderr", r.err, `
错误: 子待办的时间必须落在父待办里面
  父  1    发布 v1.0    12-07 ~ 12-20
  子  1.3  写使用文档   12-19 ~ 12-23   <- 截止晚了 3 天
  子  1.4  打包发布     12-24 ~ 12-25   <- 开始比父待办的截止还晚，截止晚了 5 天
`)
	if r.code != 1 || read(t, path) != before {
		t.Error("refused edit must not save")
	}

	// Another parent: the number changes with the place.
	r = do("", "edit", "4", "-p", "1.2")
	same(t, "move", r.out, `
已修改 1.2.4  买圣诞礼物
  父亲  顶层 -> 1.2 实现命令行
  编号  4 -> 1.2.4
`)
	r = do("", "edit", "1.2", "-p", "1.2.1")
	if r.code != 1 || !strings.Contains(r.err, "不能把 1.2 实现命令行 挪到它自己或它的子待办下面") {
		t.Errorf("moving under itself: %q", r.err)
	}
	// A dated todo cannot move under a parent whose window it does not fit.
	r = do("", "edit", "2", "-p", "1.3")
	if r.code != 1 || !strings.Contains(r.err, "子待办的时间必须落在父待办里面") {
		t.Errorf("moving outside the window: %q", r.err)
	}
	r = do("", "edit", "1.2.1", "-T", "工作")
	if r.code != 1 || !strings.Contains(r.err, "#工作 是从 1 发布 v1.0 继承来的") {
		t.Errorf("inherited tag: %q", r.err)
	}
}

func TestEditByQuestions(t *testing.T) {
	setup(t)
	r := do("\n\n12-17\n紧急\n", "edit", "1.2.3")
	same(t, "dialogue", r.err, `
修改 1.2.3 甘特图视图（回车=不改，-=清空）
标题 [甘特图视图]: 
开始 [12-15] (最早 12-10): 
截止 [12-18] (最晚 12-18): 12-17
标签 [无] (已有: 工作 开发 设计 文档 杂事 学习 生活): 紧急
`)
	same(t, "output", r.out, `
已修改 1.2.3  甘特图视图
  截止  12-18 -> 12-17
  标签  + #紧急
`)
	r = do("\n-\n-\n-\n", "edit", "1.2.3")
	same(t, "output", r.out, `
已修改 1.2.3  甘特图视图
  开始  12-15 -> 无
  截止  12-17 -> 无
  标签  - #紧急
`)
}

func TestDone(t *testing.T) {
	path := setup(t)
	r := do("", "done", "1.2.2")
	same(t, "output", r.out, `
[x] 1.2.2  列表视图
    1.2    实现命令行  ███████░░░ 2/3 67%
    1      发布 v1.0   █████░░░░░ 3/6 50%
`)
	if !strings.Contains(read(t, path), "        [x] 列表视图 2026-12-13..2026-12-15\n") {
		t.Error("not saved")
	}
	r = do("", "done", "1.2.2")
	same(t, "again", r.out, "1.2.2 列表视图 已经是 [x] 已完成，不用改\n")

	r = do("", "doing", "1.2.3", "2")
	same(t, "two at once", r.out, `
[-] 1.2.3  甘特图视图
    1.2    实现命令行  ███████░░░ 2/3 67%
    1      发布 v1.0   █████░░░░░ 3/6 50%
[-] 2  续签域名
`)
}

func TestStatusOfParent(t *testing.T) {
	path := setup(t)
	before := read(t, path)

	// "Doing" is decided by the children.
	r := do("", "doing", "1.2")
	if r.code != 1 || !strings.Contains(r.err, "由子待办决定") || read(t, path) != before {
		t.Errorf("doing on a parent: code %d, %q", r.code, r.err)
	}
	// Done on a parent asks first; no answer means no.
	r = do("", "done", "1.2")
	if r.code != 0 || r.out != "已取消\n" || read(t, path) != before ||
		!strings.Contains(r.err, "把 1.2 实现命令行 和它下面的 3 条子待办都标成已完成? [y/N]") {
		t.Errorf("unanswered: code %d, out %q, err %q", r.code, r.out, r.err)
	}
	r = do("n\n", "done", "1.2")
	if r.out != "已取消\n" || read(t, path) != before {
		t.Errorf("declined: %q", r.out)
	}
	r = do("y\n", "done", "1.2")
	same(t, "confirmed", r.out, `
[x] 1.2  实现命令行  (连同下面 3 条)
    1    发布 v1.0  ███████░░░ 4/6 67%
`)
	if !strings.Contains(read(t, path), "    [x] 实现命令行") || strings.Contains(read(t, path), "[ ] 甘特图视图") {
		t.Error("children not marked")
	}
	r = do("", "todo", "1", "-y")
	same(t, "revert", r.out, "[ ] 1  发布 v1.0  (连同下面 7 条)\n")
	if strings.Contains(read(t, path), "[x]") || strings.Contains(read(t, path), "[-]") {
		t.Errorf("not everything reverted:\n%s", read(t, path))
	}
}

func TestTags(t *testing.T) {
	setup(t)
	r := do("", "tags")
	same(t, "output", r.out, `
 #工作  8 项  完成 2
 #开发  4 项  完成 1
 #设计  1 项  完成 1
 #文档  1 项  完成 0
 #杂事  1 项  完成 0
 #学习  1 项  完成 0
 #生活  1 项  完成 0
`)
}

func TestRemove(t *testing.T) {
	path := setup(t)
	before := read(t, path)
	r := do("n\n", "rm", "1.2")
	if r.out != "已取消\n" || read(t, path) != before ||
		!strings.Contains(r.err, "删除 1.2 实现命令行 和它下面的 3 条子待办? [y/N]") {
		t.Errorf("declined: out %q err %q", r.out, r.err)
	}
	// A child named together with its parent goes with the parent.
	r = do("y\ny\n", "rm", "1.2", "1.2.1", "3")
	same(t, "output", r.out, `
已删除 1.2  实现命令行 (连同 3 条子待办)
已删除 3  读完《置身事内》
`)
	got := read(t, path)
	if strings.Contains(got, "解析器") || strings.Contains(got, "置身事内") || strings.Contains(got, "目标") {
		t.Errorf("still there:\n%s", got)
	}
	r = do("", "ls")
	if !strings.Contains(r.out, " 1.2    [ ]  ├─ 写使用文档") || !strings.Contains(r.out, " 3      [ ]  买圣诞礼物") {
		t.Errorf("numbers not recomputed:\n%s", r.out)
	}
}

func TestViews(t *testing.T) {
	setup(t)
	// Bare td is td ls; into a pipe there is no colour and no bar.
	bare, ls := do(""), do("", "ls")
	if bare.out != ls.out || bare.code != 0 {
		t.Error("bare td should be td ls")
	}
	if strings.ContainsAny(ls.out, "\x1b▌") {
		t.Error("piped output must be plain")
	}
	if !strings.Contains(ls.out, " 1.2.2  [-]  │  ├─ 列表视图    12-13 ~ 12-15  剩 1 天\n") ||
		!strings.HasSuffix(ls.out, "\n 11 项 | 已完成 2 | 进行中 3 | 逾期 1 | 今天 2026-12-14\n") {
		t.Errorf("list:\n%s", ls.out)
	}
	for _, w := range [][2]string{{"today", "今日"}, {"week", "本周"}, {"month", "本月"}} {
		en, zh := do("", "ls", w[0]), do("", "ls", w[1])
		if en.out != zh.out || en.code != 0 || !strings.Contains(en.out, w[1]) {
			t.Errorf("window %s:\n%s", w[0], en.out)
		}
	}
	r := do("", "ls", "today")
	if !strings.HasPrefix(r.out, " 今日 12-14 周一\n") || !strings.HasSuffix(r.out, " 今日 4 项 (全部 11 项) | 进行中 3 | 逾期 1\n") {
		t.Errorf("today:\n%s", r.out)
	}
	r = do("", "ls", "12-19..12-31")
	if r.code != 0 || strings.Contains(r.out, "续签域名") || !strings.Contains(r.out, "写使用文档") || !strings.Contains(r.out, "置身事内") {
		t.Errorf("custom window:\n%s", r.out)
	}
	// A tag filter keeps the ancestors so the tree stays connected.
	r = do("", "ls", "-t", "开发")
	if !strings.HasPrefix(r.out, " #开发\n") || !strings.Contains(r.out, " 1      [-]  发布 v1.0") ||
		strings.Contains(r.out, "写使用文档") || !strings.Contains(r.out, "#开发 4 项 (全部 11 项)") {
		t.Errorf("tag filter:\n%s", r.out)
	}
	if r2 := do("", "-t", "开发"); r2.out != r.out {
		t.Errorf("td -t should be td ls -t:\n%s%s", r2.out, r2.err)
	}
	r = do("", "ls", "-t", "没这个")
	if r.code != 1 || !strings.Contains(r.err, "没有 #没这个 这个标签。已有: #工作 #开发") {
		t.Errorf("unknown tag: %q", r.err)
	}

	g := do("", "gantt")
	if !strings.Contains(g.out, " 1.2.2  │  ├─ 列表视图                     ▒▒▒▒▒▒\n") ||
		!strings.Contains(g.out, " 2      续签域名                     ░░░░░░!!!! 逾期 2 天\n") ||
		!strings.HasSuffix(g.out, " █ 已完成  ▒ 进行中  ░ 未开始  ! 逾期  ◆ 只有截止日  │ 今天\n") {
		t.Errorf("gantt:\n%s", g.out)
	}
	g = do("", "gantt", "week", "-t", "工作")
	if !strings.HasPrefix(g.out, " 本周 12-14 ~ 12-20  #工作\n") || strings.Contains(g.out, "续签域名") {
		t.Errorf("gantt week:\n%s", g.out)
	}

	s := do("", "show", "1.2")
	same(t, "show", s.out, `
1.2  [-] 实现命令行
时间  12-10 ~ 12-18  剩 4 天
进度  ███░░░░░░░ 1/3 33%
标签  #开发  #工作(继承)

## 目标
  • 支持 add / edit / ls / gantt
  • 报错要说人话，告诉用户怎么改
`)
	c := do("", "--color", "always", "ls")
	if !strings.Contains(c.out, "\x1b[38;5;39m▌\x1b[0m") || !strings.Contains(c.out, "\x1b[38;5;245m▌\x1b[0m") {
		t.Error("--color always should colour the bars of neighbouring blocks differently")
	}
	for _, bad := range [][]string{{"ls", "foo"}, {"frob"}, {"show", "9"}, {"ls", "-x"}, {"show"}, {"--color", "pink", "ls"}} {
		if r := do("", bad...); r.code != 1 || !strings.HasPrefix(r.err, "错误: ") || r.out != "" {
			t.Errorf("td %v: code %d, out %q, err %q", bad, r.code, r.out, r.err)
		}
	}
	if r := do("", "help"); r.code != 0 || !strings.Contains(r.out, "td gantt [窗口] [-t 标签]") {
		t.Error("help")
	}
	if r := do("", "add", "-h"); r.code != 0 || !strings.Contains(r.out, "用法: td [命令] [参数]") {
		t.Error("-h after a command")
	}
}

// Which file: -f, then $TD_FILE, then todo.td here, then todo.td at home.
func TestFileLookup(t *testing.T) {
	home, work := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TD_FILE", "")
	t.Setenv("TD_NOW", "2026-12-14")
	t.Chdir(work)

	if r := do("", "ls"); r.code != 0 || !strings.Contains(r.out, "还没有待办。用 td add <标题> 添加第一条") {
		t.Errorf("nothing anywhere: %q %q", r.out, r.err)
	}
	r := do("", "add", "在家")
	same(t, "first add", r.out, "新建了文件 ~/todo.td\n已添加 1  [ ] 在家\n")
	if read(t, filepath.Join(home, "todo.td")) != "[ ] 在家\n" {
		t.Error("~/todo.td not written")
	}

	os.WriteFile(filepath.Join(work, "todo.td"), []byte("[ ] 在这\n"), 0o644)
	if r := do("", "ls"); !strings.Contains(r.out, "在这") || strings.Contains(r.out, "在家") {
		t.Errorf("./todo.td should win over ~/todo.td:\n%s", r.out)
	}
	env := filepath.Join(work, "env.td")
	os.WriteFile(env, []byte("[ ] 环境变量\n"), 0o644)
	t.Setenv("TD_FILE", env)
	if r := do("", "ls"); !strings.Contains(r.out, "环境变量") {
		t.Errorf("$TD_FILE should win over ./todo.td:\n%s", r.out)
	}
	flag := filepath.Join(work, "flag.td")
	os.WriteFile(flag, []byte("[ ] 选项\n"), 0o644)
	for _, args := range [][]string{{"-f", flag, "ls"}, {"ls", "-f", flag}, {"--file=" + flag}} {
		if r := do("", args...); !strings.Contains(r.out, "选项") {
			t.Errorf("td %v should read the -f file:\n%s%s", args, r.out, r.err)
		}
	}
	if r := do("", "-f", filepath.Join(work, "nope.td"), "ls"); r.code != 1 || !strings.Contains(r.err, "文件不存在") {
		t.Errorf("missing -f file: %q", r.err)
	}
	fresh := filepath.Join(work, "sub", "new.td")
	if r := do("", "-f", fresh, "add", "第一条"); r.code != 0 || read(t, fresh) != "[ ] 第一条\n" {
		t.Errorf("add should create the -f file: %q", r.err)
	}
}

// A file with lines td cannot place is shown as far as possible, but never
// rewritten.
func TestBrokenFile(t *testing.T) {
	path := setup(t)
	const text = "[ ] 好的\n乱写的一行\n    [ ] 孩子 2026-13-40..\n[x] 父 2026-12-01..2026-12-10\n    [ ] 子 2026-12-05..2026-12-20\n"
	os.WriteFile(path, []byte(text), 0o644)

	r := do("", "ls")
	if r.code != 0 || !strings.Contains(r.out, "好的") || !strings.Contains(r.err, "有 2 处看不懂的地方，运行 td check 查看") {
		t.Errorf("ls: code %d, err %q", r.code, r.err)
	}
	for _, args := range [][]string{{"add", "新的"}, {"done", "1"}, {"rm", "1", "-y"}, {"edit", "1", "-m", "改"}} {
		r := do("", args...)
		if r.code != 1 || !strings.Contains(r.err, "现在不能修改") || !strings.Contains(r.err, "第 2 行") || read(t, path) != text {
			t.Errorf("td %v must be refused: code %d, err %q", args, r.code, r.err)
		}
	}
	r = do("", "check")
	want := `
错误: 第 2 行: 看不懂这一行：待办要以 [ ]、[-] 或 [x] 开头；描述要写在它的待办下面，并且多缩进一层
错误: 第 3 行: 日期写法不对或这一天不存在: 2026-13-40（要写成 2026-12-25 或 2026-12-25T18:00）
错误: 子待办的时间必须落在父待办里面
  父  2    父   12-01 ~ 12-10
  子  2.1  子   12-05 ~ 12-20   <- 截止晚了 10 天
提醒: 第 4 行: 「父」的方框写的是 [x]，按子待办算应该是 [ ]；下次保存时会自动改正
`
	if r.code != 1 || !strings.HasPrefix(r.out, strings.TrimPrefix(want, "\n")) || !strings.HasSuffix(r.out, "todo.td: 4 条待办，3 个错误，1 个提醒\n") {
		t.Errorf("check: code %d\n%s", r.code, r.out)
	}

	// Old rule violations do not block unrelated changes, new ones do.
	os.WriteFile(path, []byte("[x] 父 2026-12-01..2026-12-10\n    [ ] 子 2026-12-05..2026-12-20\n[ ] 别的\n"), 0o644)
	if r := do("", "done", "2"); r.code != 0 {
		t.Errorf("unrelated change refused: %q", r.err)
	}
	if got := read(t, path); !strings.HasPrefix(got, "[ ] 父 ") || !strings.Contains(got, "[x] 别的") {
		t.Errorf("parent box should be corrected on save:\n%s", got)
	}
	if r := do("", "edit", "1.1", "-d", "12-25"); r.code != 1 || !strings.Contains(r.err, "截止晚了 15 天") {
		t.Errorf("making it worse must be refused: %q", r.err)
	}
	if r := do("", "edit", "1.1", "-d", "12-08"); r.code != 0 {
		t.Errorf("repairing must work: %q", r.err)
	}
	if r := do("", "check"); r.code != 0 || !strings.HasSuffix(r.out, "3 条待办，没有发现问题\n") {
		t.Errorf("check after repair: %q", r.out)
	}
}

// -e hands the description to $EDITOR.
func TestEditor(t *testing.T) {
	path := setup(t)
	script := filepath.Join(t.TempDir(), "ed.sh")
	write := func(body string) {
		os.WriteFile(script, []byte("#!/bin/sh\n"+body+"\n"), 0o755)
	}
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", script)

	write(`printf '## 步骤\n- 列提纲\n[ ] 像待办的一行\n\n' > "$1"`)
	r := do("", "add", "写总结", "-p", "1.3", "-e")
	if r.code != 0 || !strings.Contains(r.out, "已添加 1.3.1  [ ] 写总结") {
		t.Fatalf("add -e: %q %q", r.out, r.err)
	}
	// Indented under its todo; the line that looks like a todo is escaped.
	if !strings.Contains(read(t, path), "        [ ] 写总结\n            ## 步骤\n            - 列提纲\n            \\[ ] 像待办的一行\n    [ ] 打包发布") {
		t.Errorf("description not stored as expected:\n%s", read(t, path))
	}
	// The editor is given the current description.
	write(`grep -q 列提纲 "$1" && echo 追加 >> "$1"`)
	r = do("", "edit", "1.3.1", "-e")
	same(t, "edit -e", r.out, "已修改 1.3.1  写总结\n  描述  已更新\n")
	if !strings.Contains(read(t, path), "            追加\n") {
		t.Error("appended line missing")
	}
	write(`: > "$1"`)
	r = do("", "edit", "1.3.1", "-e")
	same(t, "emptied", r.out, "已修改 1.3.1  写总结\n  描述  已清空\n")
	// A failing editor changes nothing.
	before := read(t, path)
	write(`echo 半截 > "$1"; exit 3`)
	r = do("", "edit", "1.3.1", "-e")
	if r.code != 1 || !strings.Contains(r.err, "没有正常结束") || read(t, path) != before {
		t.Errorf("failing editor: code %d, %q", r.code, r.err)
	}
}

// Saving keeps what td did not touch exactly as it was written.
func TestFileKeptAsWritten(t *testing.T) {
	path := setup(t)
	before := read(t, path)
	do("", "doing", "4")
	want := strings.Replace(before, "[ ] 买圣诞礼物", "[-] 买圣诞礼物", 1)
	if got := read(t, path); got != want {
		t.Errorf("only one box should differ\n--- got\n%s--- want\n%s", got, want)
	}
}

// numbers lists the todo numbers of a printed list, top to bottom.
func numbers(out string) string {
	var ids []string
	for _, l := range strings.Split(out, "\n") {
		// "11 项 | …" is the line that counts them, not a todo.
		if f := strings.Fields(l); len(f) > 1 && f[1] != "项" && strings.Trim(f[0], "0123456789.") == "" {
			ids = append(ids, f[0])
		}
	}
	return strings.Join(ids, " ")
}

func TestSort(t *testing.T) {
	path := setup(t)
	before := read(t, path)

	// The sketch of the design document.
	r := do("", "ls", "--sort", "status,due")
	same(t, "sorted list", r.out, `
 排序: 状态, 截止
 ID     状态 事项              起止           进度                标签
 1      [-]  发布 v1.0 ≡       12-07 ~ 12-25  ███░░░░░░░ 2/6 33%  #工作
 1.2    [-]  ├─ 实现命令行 ≡   12-10 ~ 12-18  ███░░░░░░░ 1/3 33%  #开发
 1.2.2  [-]  │  ├─ 列表视图    12-13 ~ 12-15  剩 1 天
 1.2.3  [ ]  │  ├─ 甘特图视图  12-15 ~ 12-18
 1.2.1  [x]  │  └─ 解析器      12-10 ~ 12-12
 1.3    [ ]  ├─ 写使用文档     12-19 ~ 12-23                      #文档
 1.4    [ ]  ├─ 打包发布       12-24 ~ 12-25
 1.1    [x]  └─ 设计 td 语法   12-07 ~ 12-09                      #设计
 2      [ ]  续签域名          12-10 ~ 12-12  逾期 2 天           #杂事
 3      [ ]  读完《置身事内》        ~ 12-31                      #学习
 4      [ ]  买圣诞礼物                                           #生活

 11 项 | 已完成 2 | 进行中 3 | 逾期 1 | 今天 2026-12-14
`)

	// The value may begin with a minus; names may be Chinese; -S is short
	// for --sort; a bare td takes the option too.
	for _, c := range []struct {
		args []string
		ids  string
		head string
	}{
		{[]string{"ls", "--sort", "-due"}, "3 1 1.4 1.3 1.2 1.2.3 1.2.2 1.2.1 1.1 2 4", " 排序: 截止↓\n"},
		{[]string{"ls", "-S", "状态,-截止"}, "1 1.2 1.2.2 1.2.3 1.2.1 1.4 1.3 1.1 3 2 4", " 排序: 状态, 截止↓\n"},
		{[]string{"--sort=-progress"}, "1 1.1 1.2 1.2.1 1.2.2 1.2.3 1.3 1.4 2 3 4", " 排序: 进度↓\n"},
		{[]string{"ls", "week", "-t", "工作", "--sort", "-due"}, "1 1.3 1.2 1.2.3 1.2.2", " 本周 12-14 ~ 12-20  #工作  排序: 截止↓\n"},
		{[]string{"ls", "--sort", "none"}, "1 1.1 1.2 1.2.1 1.2.2 1.2.3 1.3 1.4 2 3 4", " ID "},
	} {
		r := do("", c.args...)
		if r.code != 0 || numbers(r.out) != c.ids || !strings.HasPrefix(r.out, c.head) {
			t.Errorf("td %s: exit %d, order %s\n%s%s", strings.Join(c.args, " "), r.code, numbers(r.out), r.out, r.err)
		}
	}

	// The chart follows the same order.
	g := do("", "gantt", "--sort", "due")
	if g.code != 0 || !strings.HasPrefix(g.out, " 排序: 截止\n") || numbers(g.out) != "2 1 1.1 1.2 1.2.1 1.2.2 1.2.3 1.3 1.4 3 4" {
		t.Errorf("sorted chart: exit %d, order %s\n%s%s", g.code, numbers(g.out), g.out, g.err)
	}

	// TD_SORT is the order when none is asked for; --sort wins over it.
	t.Setenv("TD_SORT", "-due")
	if r := do("", "ls"); numbers(r.out) != "3 1 1.4 1.3 1.2 1.2.3 1.2.2 1.2.1 1.1 2 4" || !strings.HasPrefix(r.out, " 排序: 截止↓\n") {
		t.Errorf("TD_SORT=-due:\n%s%s", r.out, r.err)
	}
	if r := do("", "gantt", "week"); !strings.HasPrefix(r.out, " 本周 12-14 ~ 12-20  排序: 截止↓\n") {
		t.Errorf("TD_SORT=-due, chart:\n%s%s", r.out, r.err)
	}
	if r := do("", "ls", "--sort", "start"); !strings.HasPrefix(r.out, " 排序: 开始\n") {
		t.Errorf("--sort should win over TD_SORT:\n%s", r.out)
	}
	if r := do("", "ls", "--sort", "none"); strings.Contains(r.out, "排序") || numbers(r.out) != "1 1.1 1.2 1.2.1 1.2.2 1.2.3 1.3 1.4 2 3 4" {
		t.Errorf("--sort none should switch TD_SORT off:\n%s", r.out)
	}
	// Other commands do not look at it.
	if r := do("", "show", "1.2"); r.code != 0 || strings.Contains(r.out, "排序") {
		t.Errorf("show with TD_SORT: exit %d\n%s%s", r.code, r.out, r.err)
	}
	t.Setenv("TD_SORT", "deadline")
	if r := do("", "ls"); r.code != 1 || r.out != "" || !strings.Contains(r.err, "环境变量 TD_SORT 写法不对") || !strings.Contains(r.err, `"deadline"`) {
		t.Errorf("bad TD_SORT: exit %d\n%s%s", r.code, r.out, r.err)
	}
	if r := do("", "ls", "--sort", "due"); r.code != 0 {
		t.Errorf("--sort should not care about a bad TD_SORT: exit %d\n%s", r.code, r.err)
	}
	t.Setenv("TD_SORT", "")

	// Mistakes are explained.
	for args, want := range map[string]string{
		"ls --sort deadline":   `不认识的排序条件 "deadline"`,
		"ls --sort due,-due":   "排序条件“截止”写了两次",
		"ls --sort":            "这个选项后面要跟一个值: --sort",
		"ls --sort status due": "几个排序条件要用逗号连起来，中间不能有空格: --sort status,due",
		"gantt -S 截止 状态 week":  "几个排序条件要用逗号连起来，中间不能有空格: --sort 截止,状态",
		"ui --sort deadline":   `不认识的排序条件 "deadline"`,
	} {
		r := do("", strings.Fields(args)...)
		if r.code != 1 || r.out != "" || !strings.Contains(r.err, want) {
			t.Errorf("td %s: exit %d\n%s%s", args, r.code, r.out, r.err)
		}
	}

	// The help tells about it, and nothing of all this touched the file.
	if h := do("", "help"); !strings.Contains(h.out, "--sort status,-due") || !strings.Contains(h.out, "TD_SORT") {
		t.Errorf("help:\n%s", h.out)
	}
	if read(t, path) != before {
		t.Error("sorting changed the file")
	}
}
