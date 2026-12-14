package cli

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/qiaohao/td/internal/td"
	"github.com/qiaohao/td/internal/view"
)

// tagNames lists the tags in use, most used first.
func tagNames(doc *td.Doc) []string {
	var out []string
	for _, s := range doc.TagIndex() {
		out = append(out, s.Tag)
	}
	return out
}

// tagFilter reads the -t options of ls and gantt. A tag nobody uses is most
// likely a typo, so it is refused with the list of real ones.
func tagFilter(doc *td.Doc, raw []string) ([]string, error) {
	names := tagNames(doc)
	known := map[string]bool{}
	for _, n := range names {
		known[n] = true
	}
	var out []string
	seen := map[string]bool{}
	for _, r := range raw {
		tags, err := td.SplitTags(r)
		if err != nil {
			return nil, err
		}
		for _, t := range tags {
			switch {
			case !known[t] && len(names) == 0:
				return nil, fmt.Errorf("没有 #%s 这个标签（清单里还没有任何标签）", t)
			case !known[t]:
				return nil, fmt.Errorf("没有 #%s 这个标签。已有: #%s", t, strings.Join(names, " #"))
			case !seen[t]:
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out, nil
}

// cmdView is `td ls` and `td gantt`.
func (a *app) cmdView(gantt bool, args []string) error {
	fs := a.flags()
	var tags []string
	fs.StringArrayVarP(&tags, "tag", "t", nil, "")
	by := sortFlag(fs)
	rest, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	var q view.Query
	if q.Sort, err = order(fs, *by); err != nil {
		return err
	}
	if fs.Changed("sort") {
		// `--sort status due`: the blank ends the value, and "due" would be
		// taken for a time window.
		joined := []string{*by}
		for _, w := range rest {
			if o, err := td.ParseOrder(w); err == nil && len(o) > 0 {
				joined = append(joined, w)
			}
		}
		if len(joined) > 1 {
			return fmt.Errorf("几个排序条件要用逗号连起来，中间不能有空格: --sort %s", strings.Join(joined, ","))
		}
	}
	if len(rest) > 1 {
		return fmt.Errorf("时间窗口只能写一个，多出来的: %s（按标签筛选用 -t）", strings.Join(rest[1:], " "))
	}
	doc, err := a.load(false)
	if err != nil {
		return err
	}
	if len(rest) == 1 {
		if q.Win, err = td.ParseWindow(rest[0], a.now); err != nil {
			return err
		}
	}
	if q.Tags, err = tagFilter(doc, tags); err != nil {
		return err
	}
	o := view.PageOpts{Now: a.now, Width: a.width}
	if gantt {
		if !a.outTTY {
			// Into a pipe or a file: do not let a long plan run off to
			// hundreds of columns.
			o.Width = 160
			if n, err := strconv.Atoi(os.Getenv("COLUMNS")); err == nil && n >= 40 {
				o.Width = n
			}
		}
		a.println(view.GanttPage(doc, q, a.th, o)...)
		return nil
	}
	a.println(view.ListPage(doc, q, a.th, o)...)
	return nil
}

// cmdShow is `td show <编号>`.
func (a *app) cmdShow(args []string) error {
	rest, err := a.parse(a.flags(), args)
	if err != nil {
		return err
	}
	doc, err := a.load(false)
	if err != nil {
		return err
	}
	ids, err := a.needIDs(rest, "td show <编号>")
	if err != nil {
		return err
	}
	width := 0
	if a.outTTY {
		width = min(a.width, 100)
	}
	for i, id := range ids {
		it, err := find(doc, id)
		if err != nil {
			return err
		}
		if i > 0 {
			a.println("")
		}
		a.println(view.DetailPage(it, a.th, a.now, width)...)
	}
	return nil
}

// cmdTags is `td tags`: the index gathered from the todos.
func (a *app) cmdTags(args []string) error {
	rest, err := a.parse(a.flags(), args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return errors.New("td tags 不带参数（想看某个标签下的待办，用 td ls -t 标签）")
	}
	doc, err := a.load(false)
	if err != nil {
		return err
	}
	stats := doc.TagIndex()
	if len(stats) == 0 {
		a.println(a.paint(view.T(" 还没有标签。添加待办时用 -t 标签 就有了", view.Dim)))
		return nil
	}
	tagW, countW, doneW := 0, 0, 0
	for _, s := range stats {
		tagW = max(tagW, view.W(s.Tag)+1)
		countW = max(countW, len(strconv.Itoa(s.Count)))
		doneW = max(doneW, len(strconv.Itoa(s.Done)))
	}
	for _, s := range stats {
		l := view.T(" ", view.Plain).
			Add(view.PadR("#"+s.Tag, tagW), view.Cyan).
			Add("  "+view.PadL(strconv.Itoa(s.Count), countW)+" 项", view.Plain).
			Add("  完成 "+view.PadL(strconv.Itoa(s.Done), doneW), view.Dim)
		a.println(a.paint(l))
	}
	return nil
}

// cmdCheck is `td check`: everything in the file that breaks a rule or that
// the parser could not place.
func (a *app) cmdCheck(args []string) error {
	rest, err := a.parse(a.flags(), args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return errors.New("td check 不带参数（要检查别的文件，用 -f 文件）")
	}
	path, _ := a.path()
	doc, err := td.Load(path)
	if err != nil {
		return err
	}
	if !doc.Exists {
		return fmt.Errorf("还没有待办文件: %s（用 td add 添加第一条待办时会自动新建）", tilde(path))
	}
	bad := a.paint(view.T("错误: ", view.Red))
	hint := a.paint(view.T("提醒: ", view.Yellow))
	errs, warns := 0, 0
	where := func(line int) string {
		if line > 0 {
			return "第 " + strconv.Itoa(line) + " 行: "
		}
		return ""
	}
	for _, is := range doc.Issues {
		if is.Sev == td.Fail {
			errs++
			a.println(bad + where(is.Line) + is.Msg)
		}
	}
	rules := doc.Check()
	for _, l := range view.Violations(rules, a.now, nil) {
		if strings.HasPrefix(l, " ") {
			a.println(l)
		} else {
			a.println(bad + l)
		}
	}
	var notes []td.Issue
	for _, is := range rules {
		if is.Sev == td.Fail {
			errs++
		}
	}
	for _, is := range append(append(notes, doc.Issues...), rules...) {
		if is.Sev != td.Fail {
			warns++
			a.println(hint + where(is.Line) + is.Msg)
		}
	}
	head := tilde(path) + ": " + strconv.Itoa(doc.Len()) + " 条待办，"
	switch {
	case errs == 0 && warns == 0:
		a.println(head + a.paint(view.T("没有发现问题", view.Green)))
	case errs == 0:
		a.println(head + strconv.Itoa(warns) + " 个提醒（不影响使用）")
	default:
		tail := strconv.Itoa(errs) + " 个错误"
		if warns > 0 {
			tail += "，" + strconv.Itoa(warns) + " 个提醒"
		}
		a.println(head + tail)
		return errQuiet
	}
	return nil
}

// cmdUI is `td ui`, the full-screen interface.
func (a *app) cmdUI(args []string) error {
	fs := a.flags()
	by := sortFlag(fs)
	rest, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return errors.New("td ui 不带参数")
	}
	sorted, err := order(fs, *by)
	if err != nil {
		return err
	}
	if a.ui == nil {
		return errors.New("全屏界面在这个版本里还没有")
	}
	if !a.inTTY || !a.outTTY {
		return errors.New("td ui 是全屏界面，要直接在终端里运行（不能接管道或重定向）")
	}
	path, _ := a.path()
	clock := time.Now
	if a.fixedNow {
		now := a.now
		clock = func() time.Time { return now }
	}
	return a.ui(path, clock, a.th, sorted)
}
