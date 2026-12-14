package view

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/qiaohao/td/internal/td"
)

var now = time.Date(2026, 12, 14, 10, 0, 0, 0, time.Local)

func example(t *testing.T) *td.Doc {
	t.Helper()
	data, err := os.ReadFile("../td/testdata/example.td")
	if err != nil {
		t.Fatal(err)
	}
	d := td.Parse(data)
	if td.HasErrors(d.Issues) {
		t.Fatalf("example has errors: %v", d.Issues)
	}
	return d
}

// golden compares with a sketch from docs/design.md. Without colour the bar
// at the left is a blank, so ▌ in the sketch is replaced.
func golden(t *testing.T, got []string, want string) {
	t.Helper()
	want = strings.ReplaceAll(strings.Trim(want, "\n"), "▌", " ")
	g := strings.Join(got, "\n")
	if g != want {
		t.Errorf("output differs\n--- got\n%s\n--- want\n%s", g, want)
		gl, wl := strings.Split(g, "\n"), strings.Split(want, "\n")
		for i := 0; i < len(gl) && i < len(wl); i++ {
			if gl[i] != wl[i] {
				t.Errorf("first difference at line %d\n got %q\nwant %q", i+1, gl[i], wl[i])
				break
			}
		}
	}
}

func win(t *testing.T, s string) td.Window {
	t.Helper()
	w, err := td.ParseWindow(s, now)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestListAll(t *testing.T) {
	got := ListPage(example(t), Query{}, Theme{}, PageOpts{Now: now})
	golden(t, got, `
 ID     状态 事项              起止           进度                标签
▌1      [-]  发布 v1.0 ≡       12-07 ~ 12-25  ███░░░░░░░ 2/6 33%  #工作
▌1.1    [x]  ├─ 设计 td 语法   12-07 ~ 12-09                      #设计
▌1.2    [-]  ├─ 实现命令行 ≡   12-10 ~ 12-18  ███░░░░░░░ 1/3 33%  #开发
▌1.2.1  [x]  │  ├─ 解析器      12-10 ~ 12-12
▌1.2.2  [-]  │  ├─ 列表视图    12-13 ~ 12-15  剩 1 天
▌1.2.3  [ ]  │  └─ 甘特图视图  12-15 ~ 12-18
▌1.3    [ ]  ├─ 写使用文档     12-19 ~ 12-23                      #文档
▌1.4    [ ]  └─ 打包发布       12-24 ~ 12-25
▌2      [ ]  续签域名          12-10 ~ 12-12  逾期 2 天           #杂事
▌3      [ ]  读完《置身事内》        ~ 12-31                      #学习
▌4      [ ]  买圣诞礼物                                           #生活

 11 项 | 已完成 2 | 进行中 3 | 逾期 1 | 今天 2026-12-14`)
}

func TestListToday(t *testing.T) {
	got := ListPage(example(t), Query{Win: win(t, "today")}, Theme{}, PageOpts{Now: now})
	golden(t, got, `
 今日 12-14 周一
 ID     状态 事项              起止           进度                标签
▌1      [-]  发布 v1.0 ≡       12-07 ~ 12-25  ███░░░░░░░ 2/6 33%  #工作
▌1.2    [-]  └─ 实现命令行 ≡   12-10 ~ 12-18  ███░░░░░░░ 1/3 33%  #开发
▌1.2.2  [-]     └─ 列表视图    12-13 ~ 12-15  剩 1 天
▌2      [ ]  续签域名          12-10 ~ 12-12  逾期 2 天           #杂事

 今日 4 项 (全部 11 项) | 进行中 3 | 逾期 1`)
}

func TestGanttAll(t *testing.T) {
	got := GanttPage(example(t), Query{}, Theme{}, PageOpts{Now: now})
	golden(t, got, `
 ID     事项              进度 12-07         12-14         12-21         12-28
                               一二三四五六日今二三四五六日一二三四五六日一二三四
▌1      发布 v1.0 ≡        33% ████████████░░░░░░░░░░░░░░░░░░░░░░░░░░
▌1.1    ├─ 设计 td 语法        ██████        │
▌1.2    ├─ 实现命令行 ≡    33%       ██████░░░░░░░░░░░░
▌1.2.1  │  ├─ 解析器                 ██████  │
▌1.2.2  │  ├─ 列表视图                     ▒▒▒▒▒▒
▌1.2.3  │  └─ 甘特图视图                     │ ░░░░░░░░
▌1.3    ├─ 写使用文档                        │         ░░░░░░░░░░
▌1.4    └─ 打包发布                          │                   ░░░░
▌2      续签域名                     ░░░░░░!!!! 逾期 2 天
▌3      读完《置身事内》                     │                                 ◆
▌4      买圣诞礼物                           │

 █ 已完成  ▒ 进行中  ░ 未开始  ! 逾期  ◆ 只有截止日  │ 今天`)
}

func TestGanttWeek(t *testing.T) {
	got := GanttPage(example(t), Query{Win: win(t, "week")}, Theme{}, PageOpts{Now: now})
	golden(t, got, `
 本周 12-14 ~ 12-20
 ID     事项              进度 12-14 12-15 12-16 12-17 12-18 12-19 12-20
                               今天  周二  周三  周四  周五  周六  周日
▌1      发布 v1.0 ≡        33% <░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░>
▌1.2    ├─ 实现命令行 ≡    33% <░░░░░░░░░░░░░░░░░░░░░░░░░░░░░
▌1.2.2  │  ├─ 列表视图         <▒▒▒▒▒▒▒▒▒▒▒
▌1.2.3  │  └─ 甘特图视图       │     ░░░░░░░░░░░░░░░░░░░░░░░░
▌1.3    └─ 写使用文档          │                             ░░░░░░░░░░░>
▌2      续签域名               <!!!!! 逾期 2 天

 █ 已完成  ▒ 进行中  ░ 未开始  ! 逾期  < > 伸出窗口外  │ 今天`)
}

func TestShow(t *testing.T) {
	d := example(t)
	it, err := d.Find("1.2")
	if err != nil {
		t.Fatal(err)
	}
	golden(t, DetailPage(it, Theme{}, now, 0), `
1.2  [-] 实现命令行
时间  12-10 ~ 12-18  剩 4 天
进度  ███░░░░░░░ 1/3 33%
标签  #开发  #工作(继承)

## 目标
  • 支持 add / edit / ls / gantt
  • 报错要说人话，告诉用户怎么改`)
}

func plainLines(ls []Line) string {
	var out []string
	for _, l := range ls {
		out = append(out, l.Plain())
	}
	return strings.Join(out, "\n")
}

func TestMarkdown(t *testing.T) {
	src := strings.Split(strings.Trim(`
# 标题 #
普通一段，有 **粗体**、*斜体*、~~删掉~~ 和 `+"`代码`"+`，snake_case_name 不变。
第二行，[链接](https://example.com "t") 和 2 * 3 * 4。

- 一
  接着写
- 二
    - 嵌套
1. 第一
2) 第二
- [ ] 任务
- [x] 完成

> 引用的话

`+"```go"+`
fmt.Println("**hi**")
	[ ] 不是待办
`+"```"+`

| 名字 | 数 |
|---|--:|
| 甲 | 1 |
| 乙乙 | 22 |

---
\[ ] 转义
`, "\n"), "\n")
	got := plainLines(Markdown(src, Theme{Color: true, Dark: true}, 0))
	want := strings.Trim(`
# 标题
普通一段，有 粗体、斜体、删掉 和 代码，snake_case_name 不变。
第二行，链接 (https://example.com) 和 2 * 3 * 4。

  • 一
    接着写
  • 二
    • 嵌套
  1. 第一
  2) 第二
  [ ] 任务
  [x] 完成

│ 引用的话

  fmt.Println("**hi**")
      [ ] 不是待办

  名字 │ 数
  ─────┼───
  甲   │ 1
  乙乙 │ 22

────────────────────────────────────────
[ ] 转义`, "\n")
	if got != want {
		t.Errorf("markdown\n--- got\n%s\n--- want\n%s", got, want)
	}

	// styles
	l := Markdown([]string{"a **b** `c`"}, Theme{Color: true, Dark: true}, 0)[0]
	if len(l) != 4 || !l[1].St.Bold || l[1].Text != "b" || l[3].Text != "c" {
		t.Errorf("inline styles: %#v", l)
	}
}

func TestWrap(t *testing.T) {
	got := plainLines(Markdown([]string{
		"- 一个很长很长很长很长的句子，没有空格也要能换行。",
		"hello wonderful world of terminals",
		"abcdefghijklmnopqrstuvwxyz",
	}, Theme{}, 20))
	want := strings.Trim(`
  • 一个很长很长很长
    很长的句子，没有
    空格也要能换行。
hello wonderful
world of terminals
abcdefghijklmnopqrst
uvwxyz`, "\n")
	if got != want {
		t.Errorf("wrap\n--- got\n%s\n--- want\n%s", got, want)
	}
	for _, l := range strings.Split(got, "\n") {
		if W(l) > 20 {
			t.Errorf("too wide: %q", l)
		}
	}
}

func order(t *testing.T, s string) td.Order {
	t.Helper()
	o, err := td.ParseOrder(s)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// Sorting keeps every child below its parent: only todos side by side trade
// places, and the tree lines follow what is shown.
func TestListSorted(t *testing.T) {
	got := ListPage(example(t), Query{Sort: order(t, "status,due")}, Theme{}, PageOpts{Now: now})
	golden(t, got, `
 排序: 状态, 截止
 ID     状态 事项              起止           进度                标签
▌1      [-]  发布 v1.0 ≡       12-07 ~ 12-25  ███░░░░░░░ 2/6 33%  #工作
▌1.2    [-]  ├─ 实现命令行 ≡   12-10 ~ 12-18  ███░░░░░░░ 1/3 33%  #开发
▌1.2.2  [-]  │  ├─ 列表视图    12-13 ~ 12-15  剩 1 天
▌1.2.3  [ ]  │  ├─ 甘特图视图  12-15 ~ 12-18
▌1.2.1  [x]  │  └─ 解析器      12-10 ~ 12-12
▌1.3    [ ]  ├─ 写使用文档     12-19 ~ 12-23                      #文档
▌1.4    [ ]  ├─ 打包发布       12-24 ~ 12-25
▌1.1    [x]  └─ 设计 td 语法   12-07 ~ 12-09                      #设计
▌2      [ ]  续签域名          12-10 ~ 12-12  逾期 2 天           #杂事
▌3      [ ]  读完《置身事内》        ~ 12-31                      #学习
▌4      [ ]  买圣诞礼物                                           #生活

 11 项 | 已完成 2 | 进行中 3 | 逾期 1 | 今天 2026-12-14`)

	// The window and the tag pick the todos first, then they are put in order.
	q := Query{Win: win(t, "week"), Tags: []string{"工作"}, Sort: order(t, "-due")}
	got = ListPage(example(t), q, Theme{}, PageOpts{Now: now})
	golden(t, got, `
 本周 12-14 ~ 12-20  #工作  排序: 截止↓
 ID     状态 事项              起止           进度                标签
▌1      [-]  发布 v1.0 ≡       12-07 ~ 12-25  ███░░░░░░░ 2/6 33%  #工作
▌1.3    [ ]  ├─ 写使用文档     12-19 ~ 12-23                      #文档
▌1.2    [-]  └─ 实现命令行 ≡   12-10 ~ 12-18  ███░░░░░░░ 1/3 33%  #开发
▌1.2.3  [ ]     ├─ 甘特图视图  12-15 ~ 12-18
▌1.2.2  [-]     └─ 列表视图    12-13 ~ 12-15  剩 1 天

 本周 #工作 5 项 (全部 11 项) | 进行中 3`)
}

func TestGanttSorted(t *testing.T) {
	d := example(t)
	rows := Rows(d, Query{Sort: order(t, "-progress,-due")}, now)
	var ids []string
	groups := map[int]bool{}
	for _, r := range rows {
		ids = append(ids, r.ID)
		groups[r.Group] = true
	}
	if got := strings.Join(ids, " "); got != "1 1.1 1.2 1.2.1 1.2.3 1.2.2 1.4 1.3 3 2 4" {
		t.Errorf("rows: %s", got)
	}
	if len(groups) != 4 {
		t.Errorf("%d groups, want one per top-level todo", len(groups))
	}
	got := GanttPage(d, Query{Sort: order(t, "-progress,-due")}, Theme{}, PageOpts{Now: now, Width: 100})
	page := strings.Join(got, "\n")
	if !strings.HasPrefix(page, " 排序: 进度↓, 截止↓\n") {
		t.Errorf("heading:\n%s", page)
	}
	if a, b := strings.Index(page, "读完《置身事内》"), strings.Index(page, "续签域名"); a < 0 || b < 0 || a > b {
		t.Errorf("3 should stand above 2:\n%s", page)
	}
	// Without a sort the page begins as before.
	if plain := GanttPage(d, Query{}, Theme{}, PageOpts{Now: now, Width: 100}); strings.Contains(strings.Join(plain, "\n"), "排序") {
		t.Error("an unsorted chart should not mention sorting")
	}
}
