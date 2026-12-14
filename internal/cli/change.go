package cli

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/qiaohao/td/internal/td"
	"github.com/qiaohao/td/internal/view"
)

// isTop reports whether a parent answer means "no parent".
func isTop(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "0", "-", "root", "top", "顶层", "无":
		return true
	}
	return false
}

// oneLine turns line breaks and tabs in a title into blanks: a todo is one
// line of the file.
func oneLine(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(s))
}

// refuse prints rule violations the way design section 4.3 shows them.
func (a *app) refuse(bad []td.Issue, fresh map[int]bool) error {
	label := a.paintErr(view.T("错误: ", view.Red))
	for _, l := range view.Violations(bad, a.now, fresh) {
		if strings.HasPrefix(l, " ") {
			fmt.Fprintln(a.err, l)
		} else {
			fmt.Fprintln(a.err, label+l)
		}
	}
	return errQuiet
}

// startFits and dueFits are the quick checks of the question-and-answer
// mode, so that a date that cannot work is asked again right away. The
// complete check happens in Doc.Apply either way.
func (a *app) startFits(m td.Moment, lo, hi *td.Moment) error {
	return td.StartFits(m, lo, hi, a.now)
}

func (a *app) dueFits(m td.Moment, start, lo, hi *td.Moment) error {
	return td.DueFits(m, start, lo, hi, a.now)
}

func hints(parts ...string) string {
	var keep []string
	for _, p := range parts {
		if p != "" {
			keep = append(keep, p)
		}
	}
	if len(keep) == 0 {
		return ""
	}
	return " (" + strings.Join(keep, "，") + ")"
}

func (a *app) tagHint(doc *td.Doc) string {
	if names := tagNames(doc); len(names) > 0 {
		return "已有: " + strings.Join(names, " ")
	}
	return ""
}

// headLine describes a todo in one line: 1.5  [ ] 压力测试  12-20 ~ 12-24  #测试
func (a *app) headLine(it *td.Item) view.Line {
	eff := it.Eff()
	l := view.T(it.ID(), view.Bold).Add("  ", view.Plain).
		Add(eff.Box(), view.StatusStyle(eff)).Add(" "+it.Title, view.Plain)
	if r := view.RangeText(it, a.now); r != "" {
		l = l.Add("  "+r, view.Plain)
	}
	if len(it.Tags) > 0 {
		l = l.Add("  #"+strings.Join(it.Tags, " #"), view.Cyan)
	}
	return l
}

// cmdAdd is `td add`.
func (a *app) cmdAdd(args []string) error {
	fs := a.flags()
	var parentID, start, due string
	var tags []string
	var editor bool
	fs.StringVarP(&parentID, "parent", "p", "", "")
	fs.StringVarP(&start, "start", "s", "", "")
	fs.StringVarP(&due, "due", "d", "", "")
	fs.StringArrayVarP(&tags, "tag", "t", nil, "")
	fs.BoolVarP(&editor, "edit", "e", false, "")
	rest, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	doc, err := a.load(true)
	if err != nil {
		return err
	}

	it := td.NewItem("")
	var parent *td.Item
	setTitle := func(s string) error {
		h, err := td.ParseHead(oneLine(s))
		if err != nil {
			return err
		}
		h.Apply(it)
		return nil
	}
	setParent := func(s string) error {
		parent = nil
		if isTop(s) {
			return nil
		}
		p, err := find(doc, s)
		parent = p
		return err
	}
	setTags := func(s string) error {
		list, err := td.SplitTags(s)
		for _, t := range list {
			it.AddTag(t)
		}
		return err
	}
	date := func(s string, into **td.Moment) (bool, error) {
		if td.IsClear(s) {
			return false, nil
		}
		m, err := td.ParseInput(s, a.now)
		if err != nil {
			return false, err
		}
		*into = &m
		return true, nil
	}

	// Without a title on the command line, ask. What an option already
	// answered is not asked again.
	asking := len(rest) == 0
	if asking {
		err = a.askUntil("标题: ", setTitle)
	} else {
		err = setTitle(strings.Join(rest, " "))
	}
	if err != nil {
		return err
	}
	switch {
	case fs.Changed("parent"):
		err = setParent(parentID)
	case asking && doc.Len() > 0:
		err = a.askUntil("父待办 (回车=顶层): ", setParent)
	}
	if err != nil {
		return err
	}
	lo, hi := td.Bounds(parent)

	switch {
	case fs.Changed("start"):
		_, err = date(start, &it.Start)
	case asking && it.Start == nil:
		early := ""
		if lo != nil {
			early = "最早 " + lo.Short(a.now)
		}
		err = a.askUntil("开始"+hints(early, "回车=不填")+": ", func(s string) error {
			var m *td.Moment
			if ok, err := date(s, &m); err != nil || !ok {
				return err
			}
			if err := a.startFits(*m, lo, hi); err != nil {
				return err
			}
			it.Start = m
			return nil
		})
	}
	if err != nil {
		return err
	}
	switch {
	case fs.Changed("due"):
		_, err = date(due, &it.Due)
	case asking && it.Due == nil:
		late := ""
		if hi != nil {
			late = "最晚 " + hi.Short(a.now)
		}
		err = a.askUntil("截止"+hints(late, "回车=不填")+": ", func(s string) error {
			var m *td.Moment
			if ok, err := date(s, &m); err != nil || !ok {
				return err
			}
			if err := a.dueFits(*m, it.Start, lo, hi); err != nil {
				return err
			}
			it.Due = m
			return nil
		})
	}
	if err != nil {
		return err
	}
	switch {
	case fs.Changed("tag"):
		for _, t := range tags {
			if err = setTags(t); err != nil {
				break
			}
		}
	case asking && len(it.Tags) == 0:
		hint := a.tagHint(doc)
		if hint == "" {
			hint = "回车=不填"
		}
		err = a.askUntil("标签"+hints(hint)+": ", setTags)
	}
	if err != nil {
		return err
	}

	next, bad, err := doc.Apply(func(c *td.Doc) error {
		var p *td.Item
		if parent != nil {
			p = c.ByUID(parent.UID())
		}
		c.Append(p, it)
		return nil
	})
	if err != nil {
		return err
	}
	if len(bad) > 0 {
		return a.refuse(bad, map[int]bool{it.UID(): true})
	}
	if editor {
		if it.Desc, err = a.editDesc(nil); err != nil {
			return err
		}
	}
	if err := a.save(next); err != nil {
		return err
	}
	l := append(view.T("已添加 ", view.Green), a.headLine(it)...)
	if p := it.Up(); p != nil {
		l = l.Add("   (父: "+p.ID()+" "+p.Title+")", view.Dim)
	}
	a.println(a.paint(l))
	if editor && len(it.Desc) == 0 {
		a.println(a.paint(view.T("  描述是空的，没有写入", view.Dim)))
	}
	return nil
}

// cmdEdit is `td edit <编号>`.
func (a *app) cmdEdit(args []string) error {
	const usage = "td edit <编号> [-m 新标题] [-s 开始] [-d 截止] [-t 加标签] [-T 去标签] [-p 换父亲] [-e]"
	fs := a.flags()
	var title, start, due, parentID string
	var addTags, delTags []string
	var editor bool
	fs.StringVarP(&title, "title", "m", "", "")
	fs.StringVarP(&start, "start", "s", "", "")
	fs.StringVarP(&due, "due", "d", "", "")
	fs.StringArrayVarP(&addTags, "tag", "t", nil, "")
	fs.StringArrayVarP(&delTags, "untag", "T", nil, "")
	fs.StringVarP(&parentID, "parent", "p", "", "")
	fs.BoolVarP(&editor, "edit", "e", false, "")
	rest, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	doc, err := a.load(true)
	if err != nil {
		return err
	}
	ids, err := a.needIDs(rest, usage)
	if err != nil {
		return err
	}
	if len(ids) != 1 {
		return errors.New("一次只能改一条。用法: " + usage)
	}
	old, err := find(doc, ids[0])
	if err != nil {
		return err
	}

	// Every option and every answer becomes one small change, tried on a
	// copy of the document.
	var edits []func(c *td.Doc, x *td.Item) error
	edit := func(fn func(c *td.Doc, x *td.Item) error) { edits = append(edits, fn) }

	retitle := func(s string) error {
		h, err := td.ParseHead(oneLine(s))
		if err != nil {
			return err
		}
		edit(func(_ *td.Doc, x *td.Item) error {
			x.Title = h.Title
			if h.Start != nil {
				x.Start = h.Start
			}
			if h.Due != nil {
				x.Due = h.Due
			}
			for _, t := range h.Tags {
				x.AddTag(t)
			}
			return nil
		})
		return nil
	}
	// moment reads a date answer: nil with ok means "clear".
	moment := func(s string) (*td.Moment, error) {
		if td.IsClear(s) {
			return nil, nil
		}
		m, err := td.ParseInput(s, a.now)
		if err != nil {
			return nil, err
		}
		return &m, nil
	}

	plain := !fs.Changed("title") && !fs.Changed("start") && !fs.Changed("due") &&
		!fs.Changed("tag") && !fs.Changed("untag") && !fs.Changed("parent") && !editor
	if plain {
		// No option at all: walk through the fields.
		fmt.Fprintln(a.err, a.paintErr(view.T("修改 "+old.ID()+" "+old.Title+"（回车=不改，-=清空）", view.Dim)))
		lo, hi := td.Bounds(old.Parent)
		newStart := old.Start
		err = a.askUntil("标题 ["+old.Title+"]: ", func(s string) error {
			if s == "" {
				return nil
			}
			return retitle(s)
		})
		if err != nil {
			return err
		}
		early := ""
		if lo != nil {
			early = "最早 " + lo.Short(a.now)
		}
		err = a.askUntil("开始 ["+a.short(old.Start)+"]"+hints(early)+": ", func(s string) error {
			if s == "" {
				return nil
			}
			m, err := moment(s)
			if err != nil {
				return err
			}
			if m != nil {
				if err := a.startFits(*m, lo, hi); err != nil {
					return err
				}
			}
			newStart = m
			edit(func(_ *td.Doc, x *td.Item) error { x.Start = m; return nil })
			return nil
		})
		if err != nil {
			return err
		}
		late := ""
		if hi != nil {
			late = "最晚 " + hi.Short(a.now)
		}
		err = a.askUntil("截止 ["+a.short(old.Due)+"]"+hints(late)+": ", func(s string) error {
			if s == "" {
				// Kept, but it still has to agree with a new start.
				if old.Due != nil {
					return a.dueFits(*old.Due, newStart, nil, nil)
				}
				return nil
			}
			m, err := moment(s)
			if err != nil {
				return err
			}
			if m != nil {
				if err := a.dueFits(*m, newStart, lo, hi); err != nil {
					return err
				}
			}
			edit(func(_ *td.Doc, x *td.Item) error { x.Due = m; return nil })
			return nil
		})
		if err != nil {
			return err
		}
		cur := "无"
		if len(old.Tags) > 0 {
			cur = strings.Join(old.Tags, " ")
		}
		err = a.askUntil("标签 ["+cur+"]"+hints(a.tagHint(doc))+": ", func(s string) error {
			if s == "" {
				return nil
			}
			var list []string
			if !td.IsClear(s) {
				var err error
				if list, err = td.SplitTags(s); err != nil {
					return err
				}
			}
			edit(func(_ *td.Doc, x *td.Item) error { x.Tags = list; return nil })
			return nil
		})
		if err != nil {
			return err
		}
	} else {
		if fs.Changed("title") {
			if err := retitle(title); err != nil {
				return err
			}
		}
		if fs.Changed("start") {
			m, err := moment(start)
			if err != nil {
				return err
			}
			edit(func(_ *td.Doc, x *td.Item) error { x.Start = m; return nil })
		}
		if fs.Changed("due") {
			m, err := moment(due)
			if err != nil {
				return err
			}
			edit(func(_ *td.Doc, x *td.Item) error { x.Due = m; return nil })
		}
		for _, raw := range delTags {
			list, err := td.SplitTags(raw)
			if err != nil {
				return err
			}
			for _, t := range list {
				if old.OwnTag(t) {
					edit(func(_ *td.Doc, x *td.Item) error { x.RemoveTag(t); return nil })
					continue
				}
				for p := old.Up(); p != nil; p = p.Up() {
					if p.OwnTag(t) {
						return fmt.Errorf("#%s 是从 %s %s 继承来的，要去掉得改那一条: td edit %s -T %s", t, p.ID(), p.Title, p.ID(), t)
					}
				}
				return fmt.Errorf("%s %s 没有 #%s 这个标签", old.ID(), old.Title, t)
			}
		}
		for _, raw := range addTags {
			list, err := td.SplitTags(raw)
			if err != nil {
				return err
			}
			for _, t := range list {
				edit(func(_ *td.Doc, x *td.Item) error { x.AddTag(t); return nil })
			}
		}
		if fs.Changed("parent") {
			var target *td.Item
			if !isTop(parentID) {
				if target, err = find(doc, parentID); err != nil {
					return err
				}
			}
			edit(func(c *td.Doc, x *td.Item) error {
				if target == nil {
					return c.Move(x, nil)
				}
				return c.Move(x, c.ByUID(target.UID()))
			})
		}
	}

	next, bad, err := doc.Apply(func(c *td.Doc) error {
		x := c.ByUID(old.UID())
		for _, fn := range edits {
			if err := fn(c, x); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(bad) > 0 {
		return a.refuse(bad, nil)
	}
	now := next.ByUID(old.UID())
	if editor {
		if now.Desc, err = a.editDesc(old.Desc); err != nil {
			return err
		}
	}

	// Say what changed, by comparing before and after.
	var diff []view.Line
	row := func(name string, l view.Line) {
		diff = append(diff, append(view.T("  "+name+"  ", view.Dim), l...))
	}
	arrow := func(from, to string) view.Line {
		return view.T(from, view.Dim).Add(" -> ", view.Dim).Add(to, view.Plain)
	}
	if old.Title != now.Title {
		row("标题", arrow(old.Title, now.Title))
	}
	if !td.SameMoment(old.Start, now.Start) {
		row("开始", arrow(a.short(old.Start), a.short(now.Start)))
	}
	if !td.SameMoment(old.Due, now.Due) {
		row("截止", arrow(a.short(old.Due), a.short(now.Due)))
	}
	var tagDiff view.Line
	for _, t := range now.Tags {
		if !old.OwnTag(t) {
			tagDiff = tagDiff.Add("+ #"+t+"  ", view.Cyan)
		}
	}
	for _, t := range old.Tags {
		if !now.OwnTag(t) {
			tagDiff = tagDiff.Add("- #"+t+"  ", view.Dim)
		}
	}
	if len(tagDiff) > 0 {
		row("标签", tagDiff.TrimRight())
	}
	if old.Parent.UID() != now.Parent.UID() {
		name := func(p *td.Item) string {
			if p == nil {
				return "顶层"
			}
			return p.ID() + " " + p.Title
		}
		row("父亲", arrow(name(old.Up()), name(now.Up())))
		row("编号", arrow(old.ID(), now.ID()))
	}
	if before, after := strings.Join(old.Desc, "\n"), strings.Join(now.Desc, "\n"); before != after {
		switch {
		case before == "":
			row("描述", view.T("已添加", view.Plain))
		case after == "":
			row("描述", view.T("已清空", view.Plain))
		default:
			row("描述", view.T("已更新", view.Plain))
		}
	}
	if len(diff) == 0 {
		a.println(a.paint(view.T("没有改动", view.Dim)))
		return nil
	}
	if err := a.save(next); err != nil {
		return err
	}
	a.println(a.paint(view.T("已修改 ", view.Green).Add(now.ID(), view.Bold).Add("  "+now.Title, view.Plain)))
	for _, l := range diff {
		a.println(a.paint(l))
	}
	return nil
}

// pick resolves todo numbers, each todo once, in the order given.
func pick(doc *td.Doc, ids []string) ([]*td.Item, error) {
	var out []*td.Item
	seen := map[int]bool{}
	for _, id := range ids {
		it, err := find(doc, id)
		if err != nil {
			return nil, err
		}
		if !seen[it.UID()] {
			seen[it.UID()] = true
			out = append(out, it)
		}
	}
	return out, nil
}

// cmdStatus is `td done`, `td doing` and `td todo`.
func (a *app) cmdStatus(s td.Status, args []string) error {
	verb := map[td.Status]string{td.Done: "done", td.Doing: "doing", td.Todo: "todo"}[s]
	fs := a.flags()
	fs.BoolVarP(&a.yes, "yes", "y", false, "")
	rest, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	doc, err := a.load(true)
	if err != nil {
		return err
	}
	ids, err := a.needIDs(rest, "td "+verb+" <编号>...")
	if err != nil {
		return err
	}
	items, err := pick(doc, ids)
	if err != nil {
		return err
	}

	var chosen []*td.Item
	below := map[int]int{} // by UID: how many todos underneath change along
	skipped := false
	for _, it := range items {
		if len(it.Children) > 0 && s == td.Doing {
			return doc.Clone().ByUID(it.UID()).SetStatus(s)
		}
		if it.Eff() == s {
			a.println(a.paint(view.T(it.ID()+" "+it.Title+" 已经是 "+s.Box()+" "+s.Name()+"，不用改", view.Dim)))
			continue
		}
		if n := it.Count(); n > 0 {
			q := fmt.Sprintf("把 %s %s 和它下面的 %d 条子待办都标成已完成?", it.ID(), it.Title, n)
			if s == td.Todo {
				q = fmt.Sprintf("把 %s %s 和它下面的 %d 条子待办都改回未开始?", it.ID(), it.Title, n)
			}
			ok, err := a.confirm(q)
			if err != nil {
				return err
			}
			if !ok {
				skipped = true
				continue
			}
			below[it.UID()] = n
		}
		chosen = append(chosen, it)
	}
	if len(chosen) == 0 {
		if skipped {
			a.println("已取消")
		}
		return nil
	}

	next, bad, err := doc.Apply(func(c *td.Doc) error {
		for _, it := range chosen {
			if err := c.ByUID(it.UID()).SetStatus(s); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(bad) > 0 {
		return a.refuse(bad, nil)
	}
	if err := a.save(next); err != nil {
		return err
	}
	for _, it := range chosen {
		a.statusBlock(next.ByUID(it.UID()), below[it.UID()])
	}
	return nil
}

// statusBlock shows a todo after a status change and what that did to the
// progress of everything above it:
//
//	[x] 1.2.2  列表视图
//	    1.2    实现命令行  ███████░░░ 2/3 67%
//	    1      发布 v1.0   █████░░░░░ 3/6 50%
func (a *app) statusBlock(it *td.Item, below int) {
	var chain []*td.Item
	for p := it.Up(); p != nil; p = p.Up() {
		chain = append(chain, p)
	}
	idW, titleW := view.W(it.ID()), 0
	for _, p := range chain {
		idW = max(idW, view.W(p.ID()))
		titleW = max(titleW, view.W(p.Title))
	}
	eff := it.Eff()
	l := view.T(eff.Box(), view.StatusStyle(eff)).
		Add(" "+view.PadR(it.ID(), idW)+"  ", view.Plain).Add(it.Title, view.Bold)
	if below > 0 {
		l = l.Add("  (连同下面 "+strconv.Itoa(below)+" 条)", view.Dim)
	}
	a.println(a.paint(l))
	for _, p := range chain {
		l := view.T("    "+view.PadR(p.ID(), idW)+"  "+view.PadR(p.Title, titleW)+"  ", view.Dim)
		a.println(a.paint(append(l, view.ProgressText(a.th, p)...)))
	}
}

// cmdRemove is `td rm`.
func (a *app) cmdRemove(args []string) error {
	fs := a.flags()
	fs.BoolVarP(&a.yes, "yes", "y", false, "")
	rest, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	doc, err := a.load(true)
	if err != nil {
		return err
	}
	ids, err := a.needIDs(rest, "td rm <编号>...")
	if err != nil {
		return err
	}
	items, err := pick(doc, ids)
	if err != nil {
		return err
	}

	type gone struct {
		uid   int
		label string
	}
	var chosen []gone
	skipped := false
	for _, it := range items {
		inside := false
		for _, other := range items {
			inside = inside || it.IsUnder(other)
		}
		if inside {
			continue // goes with its parent
		}
		q := "删除 " + it.ID() + " " + it.Title + "?"
		label := it.ID() + "  " + it.Title
		if n := it.Count(); n > 0 {
			q = fmt.Sprintf("删除 %s %s 和它下面的 %d 条子待办?", it.ID(), it.Title, n)
			label += fmt.Sprintf(" (连同 %d 条子待办)", n)
		}
		ok, err := a.confirm(q)
		if err != nil {
			return err
		}
		if !ok {
			skipped = true
			continue
		}
		chosen = append(chosen, gone{it.UID(), label})
	}
	if len(chosen) == 0 {
		if skipped {
			a.println("已取消")
		}
		return nil
	}
	next, _, err := doc.Apply(func(c *td.Doc) error {
		for _, g := range chosen {
			c.Remove(c.ByUID(g.uid))
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := a.save(next); err != nil {
		return err
	}
	for _, g := range chosen {
		a.println(a.paint(view.T("已删除 ", view.Red).Add(g.label, view.Plain)))
	}
	return nil
}
