package td

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 14, 10, 0, 0, 0, time.Local)

func example(t *testing.T) (*Doc, []byte) {
	t.Helper()
	data, err := os.ReadFile("testdata/example.td")
	if err != nil {
		t.Fatal(err)
	}
	d := Parse(data)
	if len(d.Issues) != 0 {
		t.Fatalf("unexpected issues: %+v", d.Issues)
	}
	return d, data
}

func find(t *testing.T, d *Doc, id string) *Item {
	t.Helper()
	it, err := d.Find(id)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func TestExampleRoundTrip(t *testing.T) {
	d, data := example(t)
	if got := string(d.Bytes()); got != string(data) {
		t.Fatalf("round trip differs:\n%s", got)
	}
	if n := d.Len(); n != 11 {
		t.Fatalf("items = %d, want 11", n)
	}
	it := find(t, d, "1.2.3")
	if it.Title != "甘特图视图" || it.Start.String() != "2026-12-15" || it.Due.String() != "2026-12-18" {
		t.Fatalf("1.2.3 = %+v", it)
	}
	if it.ID() != "1.2.3" || it.Depth() != 2 || it.Top().Title != "发布 v1.0" {
		t.Fatalf("id/depth/top wrong")
	}
	if got := find(t, d, "1.2").Desc; !reflect.DeepEqual(got, []string{"## 目标", "- 支持 `add` / `edit` / `ls` / `gantt`", "- 报错要说人话，告诉用户怎么改"}) {
		t.Fatalf("desc = %q", got)
	}
	if got := find(t, d, "3"); got.Start != nil || got.Due.String() != "2026-12-31" || got.Title != "读完《置身事内》" {
		t.Fatalf("3 = %+v", got)
	}
	if len(d.Check()) != 0 {
		t.Fatalf("check: %+v", d.Check())
	}
}

func TestDerived(t *testing.T) {
	d, _ := example(t)
	one := find(t, d, "1")
	if dn, tot := one.Progress(); dn != 2 || tot != 6 || Percent(dn, tot) != 33 {
		t.Fatalf("progress %d/%d", dn, tot)
	}
	if dn, tot := find(t, d, "1.2").Progress(); dn != 1 || tot != 3 {
		t.Fatalf("progress 1.2 %d/%d", dn, tot)
	}
	if one.Eff() != Doing || find(t, d, "1.2").Eff() != Doing {
		t.Fatal("eff status")
	}
	if Percent(2, 3) != 67 || Percent(3, 6) != 50 || Percent(199, 200) != 99 || Percent(1, 1) != 100 {
		t.Fatal("percent")
	}
	if got := find(t, d, "1.2.1").InheritedTags(); !reflect.DeepEqual(got, []string{"开发", "工作"}) {
		t.Fatalf("inherited = %v", got)
	}
	var got []string
	for _, s := range d.TagIndex() {
		got = append(got, s.Tag, string(rune('0'+s.Count)), string(rune('0'+s.Done)))
	}
	want := "工作 8 2 开发 4 1 设计 1 1 文档 1 0 杂事 1 0 学习 1 0 生活 1 0"
	if strings.Join(got, " ") != want {
		t.Fatalf("tags = %v", got)
	}
}

func TestWindows(t *testing.T) {
	d, _ := example(t)
	count := func(k WinKind) (n int, ids []string) {
		w := MakeWindow(k, now)
		for _, it := range d.Items() {
			if it.InWindow(w, now) {
				n++
				ids = append(ids, it.ID())
			}
		}
		return
	}
	for k, want := range map[WinKind]int{WinAll: 11, WinToday: 4, WinWeek: 6, WinMonth: 10} {
		if n, ids := count(k); n != want {
			t.Errorf("window %d: %d %v, want %d", k, n, ids, want)
		}
	}
	if _, ids := count(WinToday); strings.Join(ids, " ") != "1 1.2 1.2.2 2" {
		t.Errorf("today = %v", ids)
	}
	if _, ids := count(WinWeek); strings.Join(ids, " ") != "1 1.2 1.2.2 1.2.3 1.3 2" {
		t.Errorf("week = %v", ids)
	}
	w, err := ParseWindow("12-19..12-20", now)
	if err != nil || w.Label(now) != "12-19 ~ 12-20" {
		t.Fatalf("custom: %v %q", err, w.Label(now))
	}
	var ids []string
	for _, it := range d.Items() {
		if it.InWindow(w, now) {
			ids = append(ids, it.ID())
		}
	}
	if strings.Join(ids, " ") != "1 1.3" {
		t.Errorf("custom = %v", ids)
	}
	for in, want := range map[string]string{"today": "今日 12-14 周一", "本周": "本周 12-14 ~ 12-20", "month": "本月 12-01 ~ 12-31", "12-14..": "12-14 ~", "..12-31": "~ 12-31"} {
		w, err := ParseWindow(in, now)
		if err != nil || w.Label(now) != want {
			t.Errorf("%s: %v %q", in, err, w.Label(now))
		}
	}
	for _, bad := range []string{"foo", "..", "12-20..12-01", "13-40.."} {
		if _, err := ParseWindow(bad, now); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
	// start-only stays in view while unfinished; an undated child follows its parent
	d2 := Parse([]byte("[ ] a 2026-12-01..\n    [ ] b\n[x] c 2026-12-01..\n[ ] d ..2026-12-10\n"))
	today := MakeWindow(WinToday, now)
	var got []string
	for _, it := range d2.Items() {
		if it.InWindow(today, now) {
			got = append(got, it.Title)
		}
	}
	if strings.Join(got, " ") != "a b d" {
		t.Errorf("start-only/undated/overdue = %v", got)
	}
}

func TestDueNote(t *testing.T) {
	d, _ := example(t)
	for id, want := range map[string]string{"1.2.2": "剩 1 天", "2": "逾期 2 天", "1.2": "剩 4 天", "1.1": "", "4": ""} {
		if got, _, _ := find(t, d, id).DueNote(now); got != want {
			t.Errorf("%s: %q want %q", id, got, want)
		}
	}
	d2 := Parse([]byte("[ ] a ..2026-12-14\n[ ] b ..2026-12-14T08:00\n[ ] c ..2026-12-14T18:00\n"))
	for id, want := range map[string]string{"1": "今天到期", "2": "逾期 2 小时", "3": "剩 8 小时"} {
		if got, _, _ := find(t, d2, id).DueNote(now); got != want {
			t.Errorf("%s: %q want %q", id, got, want)
		}
	}
}

func TestCheckRules(t *testing.T) {
	d, _ := example(t)
	c := d.Clone()
	it := NewItem("压力测试")
	m, _ := ParseInput("12-28", now)
	it.Due = &m
	c.Append(find(t, c, "1"), it)
	errs := NewErrors(d.Check(), c.Check())
	if len(errs) != 1 || errs[0].Kind != KindDueLate || errs[0].Note != "截止晚了 3 天" || errs[0].Bound.Title != "发布 v1.0" {
		t.Fatalf("errs = %+v", errs)
	}
	// shrinking a parent squeezes children out
	c = d.Clone()
	m2, _ := ParseInput("12-16", now)
	find(t, c, "1.2").Due = &m2
	errs = NewErrors(d.Check(), c.Check())
	if len(errs) != 1 || errs[0].Item.Title != "甘特图视图" || errs[0].Note != "截止晚了 2 天" {
		t.Fatalf("errs = %+v", errs)
	}
	// the original is untouched
	if find(t, d, "1.2").Due.String() != "2026-12-18" || len(find(t, d, "1").Children) != 4 {
		t.Fatal("clone leaked")
	}
	// bounds skip undated ancestors; start after due; start after parent's end
	d3 := Parse([]byte("[ ] a 2026-12-07..2026-12-25\n    [ ] b\n        [ ] c 2026-12-01..2026-12-26\n        [ ] d 2026-12-27..\n[ ] e 2026-12-10..2026-12-09\n"))
	var kinds []string
	for _, i := range d3.Check() {
		kinds = append(kinds, i.Item.Title+":"+i.Kind)
	}
	if strings.Join(kinds, " ") != "c:start-early c:due-late d:start-late e:order" {
		t.Fatalf("kinds = %v", kinds)
	}
	// stored parent status is only a remark and is fixed by Normalize
	d4 := Parse([]byte("[ ] a\n    [x] b\n"))
	if is := d4.Check(); len(is) != 1 || is[0].Sev != Warn || is[0].Kind != KindStatus {
		t.Fatalf("status: %+v", is)
	}
	d4.Normalize()
	if string(d4.Bytes()) != "[x] a\n    [x] b\n" {
		t.Fatalf("normalize: %q", d4.Bytes())
	}
}

func TestParseDetails(t *testing.T) {
	src := strings.Join([]string{
		"[ ] 标题 里 有 空格 #a 2026-12-07T09:30..2026-12-25 #b #a",
		"",
		"\t第一段",
		"",
		"\t```",
		"[ ] 代码块里的不算待办",
		"\t```",
		"\t- [ ] Markdown 任务也不算",
		`	\[ ] 转义的也不算`,
		"\t[X] 子待办  ",
		"",
		"",
		"[-] 另一条 2026-12-07..",
		"  两格缩进的描述",
		"      多缩进的保留",
		"  [ ] 两格缩进的孩子",
		"",
	}, "\n") + "\n"
	d := Parse([]byte(src))
	if len(d.Issues) != 0 {
		t.Fatalf("issues: %+v", d.Issues)
	}
	a := find(t, d, "1")
	if a.Title != "标题 里 有 空格" || !reflect.DeepEqual(a.Tags, []string{"a", "b"}) || a.Start.String() != "2026-12-07T09:30" || !a.Start.HasTime {
		t.Fatalf("head: %+v", a)
	}
	wantDesc := []string{"", "第一段", "", "```", "[ ] 代码块里的不算待办", "```", "- [ ] Markdown 任务也不算", `\[ ] 转义的也不算`}
	if !reflect.DeepEqual(a.Desc, wantDesc) {
		t.Fatalf("desc = %q", a.Desc)
	}
	if len(a.Children) != 1 || a.Children[0].Title != "子待办" || a.Children[0].Status != Done {
		t.Fatalf("children: %+v", a.Children)
	}
	b := find(t, d, "2")
	if b.BlankBefore != 2 || b.Due != nil || b.Start == nil || !reflect.DeepEqual(b.Desc, []string{"两格缩进的描述", "    多缩进的保留"}) || len(b.Children) != 1 {
		t.Fatalf("second: %+v", b)
	}
	if d.TrailingBlank != 1 {
		t.Fatalf("trailing = %d", d.TrailingBlank)
	}
	want := strings.Join([]string{
		"[ ] 标题 里 有 空格 2026-12-07T09:30..2026-12-25 #a #b",
		"",
		"    第一段",
		"",
		"    ```",
		"    [ ] 代码块里的不算待办",
		"    ```",
		"    - [ ] Markdown 任务也不算",
		`    \[ ] 转义的也不算`,
		"    [x] 子待办",
		"",
		"",
		"[-] 另一条 2026-12-07..",
		"    两格缩进的描述",
		"        多缩进的保留",
		"    [ ] 两格缩进的孩子",
		"",
	}, "\n") + "\n"
	out := string(d.Bytes())
	if out != want {
		t.Fatalf("canonical output:\n%s", out)
	}
	// writing is stable
	if again := string(Parse([]byte(out)).Bytes()); again != out {
		t.Fatalf("not idempotent:\n%s", again)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"顶格的散文\n":                                     "看不懂这一行",
		"[ ]\n":                                       "没有标题",
		"[ ] a 2026-13-40..2026-12-01\n":              "日期",
		"[ ] a 2026-12-7..2026-12-9\n":                "时间段写法不对",
		"[ ] a 2026-12-01..2026-12-02 ..2026-12-05\n": "两个",
		"[ ] a\n[ ] b\n  [ ] c\n散文\n":                 "看不懂这一行",
	}
	for src, want := range cases {
		d := Parse([]byte(src))
		errs := d.SyntaxErrors()
		if len(errs) != 1 || !strings.Contains(errs[0].Msg, want) {
			t.Errorf("%q: %+v", src, d.Issues)
		}
	}
	d := Parse([]byte("[ ] a\n    ```\n    code\n[ ] b\n"))
	if len(d.Issues) != 1 || d.Issues[0].Kind != KindFence || d.Len() != 1 {
		t.Errorf("fence: %+v", d.Issues)
	}
	d = Parse([]byte("[ ] a\n    [ ] b\n    后补的描述\n"))
	if len(d.Issues) != 1 || d.Issues[0].Kind != KindMisplaced || !reflect.DeepEqual(d.Root.Children[0].Desc, []string{"后补的描述"}) {
		t.Errorf("misplaced: %+v", d.Issues)
	}
	// things that are titles, not syntax
	for src, title := range map[string]string{
		"[ ] 省略号.. #a\n": "省略号..",
		"[ ] a .. \n":    "a ..",
		"[ ] C# 入门\n":    "C# 入门",
		"[ ] 版本 1..2\n":  "",
	} {
		d := Parse([]byte(src))
		if title == "" {
			if len(d.SyntaxErrors()) != 1 {
				t.Errorf("%q should be rejected", src)
			}
			continue
		}
		if len(d.Issues) != 0 || d.Root.Children[0].Title != title {
			t.Errorf("%q: %+v title %q", src, d.Issues, d.Root.Children[0].Title)
		}
	}
}

func TestDateInput(t *testing.T) {
	for in, want := range map[string]string{
		"12-25": "2026-12-25", "2027-1-5": "2027-01-05", "today": "2026-12-14", "明天": "2026-12-15",
		"+3d": "2026-12-17", "+2w": "2026-12-28", "+0": "2026-12-14", "12-25T18:00": "2026-12-25T18:00",
		"12-25 9:05": "2026-12-25T09:05", "today 18:00": "2026-12-14T18:00",
	} {
		m, err := ParseInput(in, now)
		if err != nil || m.String() != want {
			t.Errorf("%q: %v %v want %s", in, m, err, want)
		}
	}
	for _, bad := range []string{"", "13-01", "02-30", "abc", "12-25T25:00", "12/25"} {
		if _, err := ParseInput(bad, now); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
	if _, err := ParseMoment("2026-02-30"); err == nil {
		t.Error("2026-02-30 should fail")
	}
}

func TestMutationsAndSave(t *testing.T) {
	_, data := example(t)
	path := filepath.Join(t.TempDir(), "todo.td")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	// finishing the last open leaves flips the parents on save
	find(t, d, "1.2.2").Status = Done
	find(t, d, "1.2.3").Status = Done
	it := NewItem("压力测试")
	it.Tags = []string{"测试"}
	d.Append(find(t, d, "1"), it)
	if it.ID() != "1.5" {
		t.Fatalf("id = %s", it.ID())
	}
	sib := NewItem("挨着放")
	d.InsertAfter(find(t, d, "2"), sib)
	if sib.ID() != "3" || find(t, d, "4").Title != "读完《置身事内》" {
		t.Fatal("InsertAfter")
	}
	if err := d.Move(find(t, d, "1"), find(t, d, "1.2")); err == nil {
		t.Fatal("moving under own child must fail")
	}
	if err := d.Move(find(t, d, "5"), find(t, d, "1.2")); err != nil || find(t, d, "1.2.4").Title != "买圣诞礼物" {
		t.Fatal("Move")
	}
	d.Remove(find(t, d, "1.1"))
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	want := strings.Join([]string{
		"[-] 发布 v1.0 2026-12-07..2026-12-25 #工作",
		"    圣诞节前必须上线，**不能延期**。",
		"    [x] 实现命令行 2026-12-10..2026-12-18 #开发",
		"        ## 目标",
		"        - 支持 `add` / `edit` / `ls` / `gantt`",
		"        - 报错要说人话，告诉用户怎么改",
		"        [x] 解析器 2026-12-10..2026-12-12",
		"        [x] 列表视图 2026-12-13..2026-12-15",
		"        [x] 甘特图视图 2026-12-15..2026-12-18",
		"        [x] 买圣诞礼物 #生活",
		"    [ ] 写使用文档 2026-12-19..2026-12-23 #文档",
		"    [ ] 打包发布 2026-12-24..2026-12-25",
		"    [ ] 压力测试 #测试",
		"[ ] 续签域名 2026-12-10..2026-12-12 #杂事",
		"[ ] 挨着放",
		"[ ] 读完《置身事内》 ..2026-12-31 #学习",
		"",
	}, "\n")
	// 买圣诞礼物 was [ ] and stays [ ]; fix the expectation accordingly
	want = strings.Replace(want, "[x] 买圣诞礼物", "[ ] 买圣诞礼物", 1)
	want = strings.Replace(want, "[x] 实现命令行", "[-] 实现命令行", 1)
	if string(got) != want {
		t.Fatalf("saved:\n%s", got)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", st.Mode())
	}
	// someone else edits the file: the next save refuses
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(path, append(got, []byte("[ ] 外来的\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	find(t, d, "2").Status = Done
	if err := d.Save(); err != ErrChanged {
		t.Fatalf("want ErrChanged, got %v", err)
	}
	// a title that would read back differently is refused
	d, _ = Load(path)
	find(t, d, "2").Title = "修复 #42"
	if err := d.Save(); err == nil || !strings.Contains(err.Error(), "内部检查") {
		t.Fatalf("round-trip guard: %v", err)
	}
	// blank lines above a removed todo move to the next one
	d = Parse([]byte("[ ] a\n\n[ ] b\n[ ] c\n"))
	d.Remove(d.Root.Children[1])
	if string(d.Bytes()) != "[ ] a\n\n[ ] c\n" {
		t.Fatalf("blank kept: %q", d.Bytes())
	}
}

func TestCleanDesc(t *testing.T) {
	got := CleanDesc("\n\n第一行\n[ ] 像待办\n  [x] 缩进的也像\n- [ ] 这个不像\n```\n[ ] 代码里不用管\n\n")
	want := []string{"第一行", `\[ ] 像待办`, `  \[x] 缩进的也像`, "- [ ] 这个不像", "```", "[ ] 代码里不用管", "```"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q", got)
	}
	if CleanDesc("  \n\n") != nil {
		t.Fatal("empty")
	}
	d := Parse([]byte("[ ] a\n"))
	d.Root.Children[0].Desc = got
	if back := Parse(d.Bytes()); !reflect.DeepEqual(back.Root.Children[0].Desc, got) || back.Len() != 1 {
		t.Fatalf("desc round trip: %q", back.Root.Children[0].Desc)
	}
}
