package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/qiaohao/td/internal/td"
	"github.com/qiaohao/td/internal/view"
)

const (
	minW, minH = 50, 10
	sideMinW   = 72 // narrower terminals get no left column
	timeBoxH   = 7  // five windows and the frame
)

// layout is where everything goes on a screen of the current size.
type layout struct {
	ok      bool // the terminal is big enough to draw at all
	bodyH   int  // rows above the two lines of key hints
	sideW   int  // width of the left column, 0 when it is hidden
	mainW   int  // width of the right column
	todoH   int  // height of the todo pane with its frame
	detailH int  // height of the detail pane, 0 when it is hidden
	rows    int  // todos that fit into the todo pane
	lineW   int  // columns for one todo, without bar and cursor mark
}

func (m *model) layout() layout {
	lay := layout{ok: m.w >= minW && m.h >= minH}
	if !lay.ok {
		return lay
	}
	lay.bodyH = m.h - 2
	lay.mainW = m.w
	if m.w >= sideMinW && lay.bodyH >= timeBoxH+4 {
		lay.sideW = m.sideWidth()
		lay.mainW = m.w - lay.sideW
	}
	lay.todoH = lay.bodyH
	if lay.bodyH >= 16 {
		lay.detailH = max(7, lay.bodyH*45/100)
		lay.todoH = lay.bodyH - lay.detailH
	}
	head := 1
	if m.gantt {
		head = 3 // two lines of time axis, and the legend at the bottom
	}
	lay.rows = max(lay.todoH-2-head, 1)
	lay.lineW = lay.mainW - 2 - 4
	return lay
}

// countW is the width of the numbers in the left column.
func (m *model) countW() int { return max(len(strconv.Itoa(m.doc.Len())), 2) }

func (m *model) sideWidth() int {
	nameW := view.W("自定义")
	for _, s := range m.doc.TagIndex() {
		nameW = max(nameW, view.W(s.Tag)+1)
	}
	return max(12, 1+min(nameW, 16)+1+m.countW()+1) + 2
}

// clampTop scrolls a list just far enough to keep the cursor in sight.
func clampTop(top, cur, room, total int) int {
	if cur < top {
		top = cur
	}
	if cur >= top+room {
		top = cur - room + 1
	}
	return max(0, min(top, total-room))
}

// frame draws a box of w columns and h rows around the body. The title
// stands in the upper edge, right at its other end, foot in the lower edge.
func frame(w, h int, edge view.Style, title, right, foot view.Line, body []view.Line) []view.Line {
	inner := max(w-2, 0)
	dashes := func(n int) string { return strings.Repeat("─", max(n, 0)) }
	// tail is a label at the right end of an edge: " label ─".
	tail := func(label view.Line, room int) view.Line {
		if label.Width() == 0 || label.Width()+4 > room {
			return nil
		}
		return append(view.T(" ", edge), label...).Add(" ─", edge)
	}

	top := view.T("┌", edge)
	room := inner
	if title.Width() > 0 && room > 2 {
		if title.Width() > room-2 {
			title = title.Cut(room-3).Add("…", edge)
		}
		top = append(top.Add(" ", edge), title...).Add(" ", edge)
		room -= title.Width() + 2
	}
	end := tail(right, room)
	top = append(top.Add(dashes(room-end.Width()), edge), end...).Add("┐", edge)

	out := make([]view.Line, 0, h)
	out = append(out, top.Fit(w))
	for i := 0; i < h-2; i++ {
		var l view.Line
		if i < len(body) {
			l = body[i]
		}
		out = append(out, append(append(view.T("│", edge), l.Fit(inner)...), view.Seg{Text: "│", St: edge}).Fit(w))
	}
	end = tail(foot, inner)
	bottom := append(view.T("└"+dashes(inner-end.Width()), edge), end...).Add("┘", edge)
	return append(out, bottom.Fit(w))
}

// keys draws key hints: the key bright, what it does grey.
func keys(pairs ...string) view.Line {
	l := view.T(" ", view.Plain)
	for i := 0; i+1 < len(pairs); i += 2 {
		if i > 0 {
			l = l.Add("  ", view.Plain)
		}
		l = l.Add(pairs[i], view.Bold).Add(" "+pairs[i+1], view.Dim)
	}
	return l
}

// keysIn is keys for a line of w columns: the pairs that do not fit are left
// out from the end, so the most useful ones come first. Everything is in the
// help anyway.
func keysIn(w int, pairs ...string) view.Line {
	for n := len(pairs); n >= 2; n -= 2 {
		if l := keys(pairs[:n]...); l.Width() <= w {
			return l
		}
	}
	return nil
}

// View draws the whole screen.
func (m *model) View() string {
	if m.w <= 0 || m.h <= 0 {
		return ""
	}
	lay := m.layout()
	if !lay.ok {
		var rows []string
		for _, l := range view.Wrap(view.T(fmt.Sprintf("窗口太小了，请把终端拉大一些（至少 %d 列 × %d 行）", minW, minH), view.Plain), m.w) {
			rows = append(rows, l.Plain())
		}
		return strings.Join(rows[:min(len(rows), m.h)], "\n")
	}
	screen := m.screen(lay)
	if m.pop != nil {
		overlay(screen, shrink(m.pop.box(m), len(screen)), m.w)
	}
	var b strings.Builder
	for i, l := range screen {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(m.th.Render(l.Fit(m.w), ""))
	}
	return b.String()
}

func (m *model) screen(lay layout) []view.Line {
	right := m.todoPane(lay)
	if lay.detailH > 0 {
		right = append(right, m.detailPane(lay)...)
	}
	var left []view.Line
	if lay.sideW > 0 {
		left = append(m.timeBox(lay), m.tagBox(lay, lay.bodyH-timeBoxH)...)
	}
	out := make([]view.Line, 0, m.h)
	for i, r := range right {
		if i < len(left) {
			r = append(append(view.Line{}, left[i]...), r...)
		}
		out = append(out, r)
	}
	a, b := m.hints()
	return append(out, a, b)
}

// shrink takes the empty rows out of a box that is higher than the screen,
// so that what matters (the fields, the error, the keys) stays in sight.
func shrink(box []view.Line, h int) []view.Line {
	for i := 1; len(box) > h && i < len(box)-1; {
		if strings.Trim(box[i].Plain(), "│ ") == "" {
			box = append(box[:i:i], box[i+1:]...)
		} else {
			i++
		}
	}
	return box
}

// overlay draws a box over the middle of the screen.
func overlay(screen, box []view.Line, w int) {
	if len(box) == 0 {
		return
	}
	bw := box[0].Width()
	x := max((w-bw)/2, 0)
	y := max((len(screen)-len(box))/2, 0)
	for i, b := range box {
		if y+i >= len(screen) {
			break
		}
		under := screen[y+i]
		l := append(under.Fit(x), b...)
		screen[y+i] = append(l, under.Skip(x+bw)...)
	}
}

// ---- the left column ----

// sideRow is one choice in the time box or the tag box.
func sideRow(name, count string, st view.Style, picked bool, inner, countW int) view.Line {
	mark := " "
	if picked {
		mark = ">"
		st.Bold = true
	}
	room := max(inner-2-countW, 1)
	return view.T(mark, view.Bold).
		Add(view.PadR(view.Ellipsis(name, room), room), st).
		Add(view.PadL(count, countW), view.Dim).
		Add(" ", view.Plain).Fit(inner)
}

func (m *model) timeBox(lay layout) []view.Line {
	inner := lay.sideW - 2
	var body []view.Line
	for _, kind := range winKinds {
		win, has := td.MakeWindow(kind, m.now), true
		if kind == td.WinCustom {
			win, has = m.custom, m.hasCustom
		}
		count := ""
		if has {
			count = strconv.Itoa(view.Tally(m.doc, view.Query{Win: win}, m.now).Total)
		}
		body = append(body, sideRow(td.Window{Kind: kind}.Name(), count, view.Plain, kind == m.winKind, inner, m.countW()))
	}
	return frame(lay.sideW, timeBoxH, view.Dim, view.T("时间", view.Plain), nil, nil, body)
}

func (m *model) tagBox(lay layout, h int) []view.Line {
	inner := lay.sideW - 2
	stats := m.doc.TagIndex()
	at := 0
	for i, s := range stats {
		if s.Tag == m.tag {
			at = i + 1
		}
	}
	room := max(h-2, 1)
	total := len(stats) + 1
	m.tagTop = clampTop(m.tagTop, at, room, total)
	var body []view.Line
	for i := m.tagTop; i < min(total, m.tagTop+room); i++ {
		name, count, st := "全部", m.doc.Len(), view.Plain
		if i > 0 {
			name, count, st = "#"+stats[i-1].Tag, stats[i-1].Count, view.Cyan
		}
		l := sideRow(name, strconv.Itoa(count), st, i == at, inner, m.countW())
		if i == at && m.focus == focusTags {
			l = l.On(m.th.CursorBG())
		}
		body = append(body, l)
	}
	title, edge := view.T("标签", view.Plain), view.Dim
	if m.focus == focusTags {
		title, edge = view.T("标签", view.Bold), view.Plain
	}
	var foot view.Line
	if total > room {
		foot = view.T(fmt.Sprintf("%d/%d", at+1, total), view.Dim)
	}
	return frame(lay.sideW, h, edge, title, nil, foot, body)
}

// ---- the todos ----

// indent3 moves a line under the todo rows, past bar and cursor mark.
func indent3(l view.Line) view.Line { return append(view.T("   ", view.Plain), l...) }

func (m *model) emptyNote() view.Line {
	switch {
	case m.doc.Len() == 0:
		return view.T("还没有待办。按 a 添加第一条", view.Dim)
	case m.search != "":
		return view.T("没有找到含“"+m.search+"”的待办。按 Esc 清除搜索", view.Dim)
	}
	return view.T(fmt.Sprintf("这个范围里没有待办 (全部 %d 项)。按 1 看全部", m.doc.Len()), view.Dim)
}

// filterLabel says in the upper edge what is being shown.
func (m *model) filterLabel() view.Line {
	l := view.T(m.window().Label(m.now), view.Plain)
	if m.tag != "" {
		l = l.Add("  #"+m.tag, view.Cyan)
	}
	if m.search != "" {
		l = l.Add("  含“"+m.search+"”", view.Yellow)
	}
	return l
}

// paneLabel stands at the right end of the upper edge: how the todos are
// sorted, then what is being shown. In a narrow pane the sorting is cut
// short before the rest is.
func (m *model) paneLabel(edge view.Style, room int) view.Line {
	label := m.filterLabel()
	if len(m.order) == 0 {
		return label
	}
	for _, s := range []string{"排序: " + m.order.Label(), "已排序"} {
		l := append(view.T(s, view.Dim).Add(" ── ", edge), label...)
		if l.Width()+4 <= room {
			return l
		}
	}
	return label
}

func (m *model) todoPane(lay layout) []view.Line {
	inner := lay.mainW - 2
	title := view.T("[列表]", view.Bold).Add("  甘特图", view.Dim)
	if m.gantt {
		title = view.T(" 列表  ", view.Dim).Add("[甘特图]", view.Bold)
	}
	edge := view.Dim
	if m.focus == focusTodos {
		edge = view.Plain
	}
	label := m.paneLabel(edge, inner-title.Width()-2)
	if len(m.rows) == 0 {
		body := []view.Line{{}, indent3(m.emptyNote())}
		return frame(lay.mainW, lay.todoH, edge, title, label, nil, body)
	}

	var head, rows []view.Line
	var legend view.Line
	if m.gantt {
		ch := m.chart(lay.lineW)
		head, rows, legend = ch.Header[:], ch.Rows, ch.Legend
	} else {
		t := view.List(m.rows, m.th, view.ListOpts{Now: m.now, Width: lay.lineW})
		head, rows = []view.Line{t.Header}, t.Rows
	}
	var body []view.Line
	for _, l := range head {
		body = append(body, indent3(l))
	}
	m.top = clampTop(m.top, m.cur, lay.rows, len(m.rows))
	for i := m.top; i < min(len(m.rows), m.top+lay.rows); i++ {
		mark := " "
		if i == m.cur {
			mark = ">"
		}
		l := view.Line{{Text: " "}, m.th.Bar(m.rows[i].Group)}.Add(mark, view.Bold)
		l = append(l, rows[i]...)
		if i == m.cur && m.focus == focusTodos {
			l = l.Fit(inner).On(m.th.CursorBG())
		}
		body = append(body, l)
	}
	if m.gantt {
		// The legend stands on the last row of the pane.
		for len(body) < lay.todoH-3 {
			body = append(body, view.Line{})
		}
		body = append(body, indent3(legend))
	}
	var foot view.Line
	if len(m.rows) > lay.rows {
		foot = view.T(fmt.Sprintf("%d/%d", m.cur+1, len(m.rows)), view.Dim)
	}
	return frame(lay.mainW, lay.todoH, edge, title, label, foot, body)
}

// ---- the detail pane ----

func (m *model) detailPane(lay layout) []view.Line {
	inner := lay.mainW - 2
	it := m.item()
	if it == nil {
		return frame(lay.mainW, lay.detailH, view.Dim, view.T("详情", view.Dim), nil, nil, nil)
	}
	lines := append(view.Brief(it, m.th, m.now), view.Line{})
	if it.HasDesc() {
		lines = append(lines, view.Markdown(it.Desc, m.th, inner-2)...)
	} else {
		lines = append(lines, view.T("没有描述。按 E 用编辑器写", view.Dim))
	}
	room := max(lay.detailH-2, 1)
	m.detailTop = max(0, min(m.detailTop, len(lines)-room))
	last := min(len(lines), m.detailTop+room)
	var body []view.Line
	for _, l := range lines[m.detailTop:last] {
		body = append(body, append(view.T(" ", view.Plain), l...))
	}
	var foot view.Line
	if len(lines) > room {
		foot = view.T(fmt.Sprintf("%d-%d/%d 行  J/K 滚动", m.detailTop+1, last, len(lines)), view.Dim)
	}
	title := view.T(it.ID()+" ", view.Dim).Add(it.Title, view.Bold)
	return frame(lay.mainW, lay.detailH, view.Dim, title, nil, foot, body)
}

// ---- the two lines at the bottom ----

func (m *model) hints() (view.Line, view.Line) {
	var a view.Line
	switch {
	case m.focus == focusTags:
		a = keys("j/k", "选标签", "Enter", "回到待办")
	case m.gantt:
		a = keysIn(m.w, "j/k", "上下", "←/→", "滚动", "+/-", "缩放", "空格", "完成", "a", "添加", "A", "加子项", "e", "编辑", "E", "写描述")
	default:
		a = keysIn(m.w, "j/k", "上下", "h/l", "折叠/展开", "空格", "完成", "a", "添加", "A", "加子项", "e", "编辑", "E", "写描述")
	}
	// Help and quit stay in sight however narrow the window is.
	b := keysIn(m.w, "?", "帮助", "q", "退出", "Tab", "列表/甘特图", "/", "搜索", "1-5", "选时间", "o", "排序")
	if full := keys("Tab", "列表/甘特图", "1-5", "选时间", "t", "选标签", "o", "排序", "/", "搜索", "?", "帮助", "q", "退出"); full.Width() <= m.w {
		b = full
	}
	switch {
	case m.typing != nil:
		a = view.T(" 搜索: ", view.Bold)
		a = append(a, m.typing.draw(m.th, max(min(40, m.w-34), 8), true)...)
		a = append(a, keys("Enter", "确定", "Esc", "清除")...)
	case m.note != "":
		st := view.Green
		if m.noteBad {
			st = view.Red
		}
		// A long message may take the second line as well.
		rows := view.Wrap(view.T(m.note, st), m.w-2)
		a = append(view.T(" ", view.Plain), rows[0]...)
		if len(rows) > 1 {
			b = append(view.T(" ", view.Plain), rows[1]...)
		}
	}
	return a, b
}
