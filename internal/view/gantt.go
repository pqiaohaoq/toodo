package view

import (
	"fmt"
	"strings"
	"time"

	"github.com/qiaohao/td/internal/td"
)

// Zoom is how much room one day gets on the time axis.
type Zoom int

const (
	ZoomAuto   Zoom = iota
	ZoomWide        // 6 columns a day
	ZoomDay         // 2 columns a day
	ZoomNarrow      // 1 column a day
	ZoomWeek        // 1 column a week
)

// GanttOpts controls the chart.
type GanttOpts struct {
	Now      time.Time
	Width    int       // columns available for one row, 0 = no limit
	From, To time.Time // the days on the axis; zero values = fit the rows
	Zoom     Zoom      // ZoomAuto picks the widest that fits
	// Fill makes the axis exactly as wide as the room that is left: it is
	// cut short or runs on past To. The full-screen UI draws this way.
	Fill bool
}

// Chart is a rendered gantt chart. As with Table, the lines do not include
// the coloured bar at the very left.
type Chart struct {
	Header   [2]Line
	Rows     []Line
	Legend   Line
	From, To time.Time
	Zoom     Zoom
}

type axis struct {
	from time.Time
	days int
	zoom Zoom
	cols int
}

func newAxis(from, to time.Time, zoom Zoom) axis {
	a := axis{from: td.DayOf(from), zoom: zoom}
	if zoom == ZoomWeek {
		a.from = td.WeekStart(from)
	}
	a.days = td.DaysBetween(a.from, to) + 1
	if a.days < 1 {
		a.days = 1
	}
	switch zoom {
	case ZoomWide:
		a.cols = a.days * 6
	case ZoomDay:
		a.cols = a.days * 2
	case ZoomNarrow:
		a.cols = a.days
	default:
		a.cols = (a.days + 6) / 7
	}
	return a
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// col is the first column of a day, end the column after its last one. Both
// may lie outside the axis.
func (a axis) col(day time.Time) int {
	i := td.DaysBetween(a.from, day)
	switch a.zoom {
	case ZoomWide:
		return i * 6
	case ZoomDay:
		return i * 2
	case ZoomNarrow:
		return i
	}
	return floorDiv(i, 7)
}

func (a axis) end(day time.Time) int {
	switch a.zoom {
	case ZoomWide:
		return a.col(day) + 6
	case ZoomDay:
		return a.col(day) + 2
	}
	return a.col(day) + 1
}

func (a axis) day(i int) time.Time { return a.from.AddDate(0, 0, i) }

var weekdayChars = [...]string{"日", "一", "二", "三", "四", "五", "六"}

// header draws the two lines above the chart.
// With clip set a date that would stick out past the last column is left out
// (the full-screen UI cuts the line there and would show half a date).
func (a axis) header(now time.Time, clip bool) (Line, Line) {
	today := td.DayOf(now)
	// place writes labels onto a row of blanks when they do not collide
	type label struct {
		col  int
		text string
	}
	place := func(labels []label, minGap int) string {
		var b strings.Builder
		at := 0
		for _, l := range labels {
			if l.col < at || (at > 0 && l.col < at+minGap) {
				continue
			}
			if clip && l.col > 0 && l.col+W(l.text) > a.cols {
				continue
			}
			b.WriteString(strings.Repeat(" ", l.col-at))
			b.WriteString(l.text)
			at = l.col + W(l.text)
		}
		return b.String()
	}
	mondays := func() []label {
		var ls []label
		first := -1
		for i := 0; i < a.days; i++ {
			if d := a.day(i); d.Weekday() == time.Monday {
				if first < 0 {
					first = a.col(d)
				}
				ls = append(ls, label{a.col(d), td.ShortDay(d, now)})
			}
		}
		// The first day gets a label too when there is room before Monday.
		head := td.ShortDay(a.from, now)
		if first < 0 || first >= W(head)+1 {
			ls = append([]label{{0, head}}, ls...)
		}
		return ls
	}

	var top, bottom Line
	switch a.zoom {
	case ZoomWide:
		for i := 0; i < a.days; i++ {
			d := a.day(i)
			if d.Equal(today) {
				top = top.Add(PadR(d.Format("01-02"), 6), Today)
				bottom = bottom.Add(PadR("今天", 6), Today)
			} else {
				top = top.Add(PadR(d.Format("01-02"), 6), Dim)
				bottom = bottom.Add(PadR(td.WeekdayName(d), 6), Dim)
			}
		}
	case ZoomDay:
		top = T(place(mondays(), 1), Dim)
		for i := 0; i < a.days; i++ {
			d := a.day(i)
			if d.Equal(today) {
				bottom = bottom.Add("今", Today)
			} else {
				bottom = bottom.Add(weekdayChars[d.Weekday()], Dim)
			}
		}
	case ZoomNarrow:
		top = T(place(mondays(), 1), Dim)
		for i := 0; i < a.days; i++ {
			d := a.day(i)
			switch {
			case d.Equal(today):
				bottom = bottom.Add("▼", Today)
			case d.Weekday() == time.Monday:
				bottom = bottom.Add("|", Dim)
			case d.Weekday() == time.Saturday || d.Weekday() == time.Sunday:
				bottom = bottom.Add(" ", Dim)
			default:
				bottom = bottom.Add("·", Dim)
			}
		}
	default:
		var ls []label
		for i := 0; i < a.days; i++ {
			d := a.day(i)
			if d.Day() == 1 || i == 0 {
				text := fmt.Sprintf("%d月", int(d.Month()))
				if d.Month() == time.January || i == 0 {
					text = d.Format("2006-01")
				}
				ls = append(ls, label{a.col(d), text})
			}
		}
		top = T(place(ls, 1), Dim)
		for c := 0; c < a.cols; c++ {
			if c == a.col(today) {
				bottom = bottom.Add("▼", Today)
			} else {
				bottom = bottom.Add("·", Dim)
			}
		}
	}
	return top.TrimRight(), bottom.TrimRight()
}

// canvas is one row of the chart being painted.
type canvas struct {
	ch []string
	st []Style
}

func newCanvas(n int) *canvas {
	c := &canvas{ch: make([]string, n), st: make([]Style, n)}
	for i := range c.ch {
		c.ch[i] = " "
	}
	return c
}

func (c *canvas) set(i int, ch string, st Style) {
	if i >= 0 && i < len(c.ch) {
		c.ch[i], c.st[i] = ch, st
	}
}

func (c *canvas) line() Line {
	var l Line
	for i := 0; i < len(c.ch); {
		j := i
		var b strings.Builder
		for j < len(c.ch) && c.st[j] == c.st[i] {
			b.WriteString(c.ch[j])
			j++
		}
		l = append(l, Seg{b.String(), c.st[i]})
		i = j
	}
	return l
}

type ganttMarks struct {
	clipped, diamond, open, today bool
}

// Gantt renders the rows as the chart of design section 6.2.
func Gantt(rows []Row, th Theme, o GanttOpts) Chart {
	today := td.DayOf(o.Now)

	// The label columns: ID, title, progress.
	idW, titleW := minIDW, minTitleW
	maxPrefix := 0
	for _, r := range rows {
		idW = max(idW, W(r.ID))
		titleW = max(titleW, titleWidth(r))
		maxPrefix = max(maxPrefix, W(r.Prefix))
	}
	const pctW = 5 // " 33% " right-aligned percentage and a blank
	if o.Width > 0 {
		// Keep at least a third of the row for the chart itself.
		if room := o.Width*2/3 - (idW + 2 + 2 + pctW); titleW > room {
			titleW = max(minTitleW, maxPrefix+6, room)
		}
	}
	labelW := idW + 2 + titleW + 2 + pctW

	// The axis.
	from, to := o.From, o.To
	if from.IsZero() || to.IsZero() {
		var lo, hi time.Time
		see := func(d time.Time) {
			if lo.IsZero() || d.Before(lo) {
				lo = d
			}
			if hi.IsZero() || d.After(hi) {
				hi = d
			}
		}
		for _, r := range rows {
			if r.Item.Start != nil {
				see(r.Item.Start.Day())
			}
			if r.Item.Due != nil {
				see(r.Item.Due.Day())
			}
			if r.Item.Overdue(o.Now) || (r.Item.Start != nil && r.Item.Due == nil && r.Item.Eff() != td.Done && !r.Item.Start.Day().After(today)) {
				see(today)
			}
		}
		if lo.IsZero() {
			lo = td.WeekStart(today)
			hi = lo.AddDate(0, 0, 6)
		}
		if from.IsZero() {
			from = lo
		}
		if to.IsZero() {
			to = hi
		}
		if to.Before(from) {
			to = from
		}
	}
	zoom := o.Zoom
	if zoom == ZoomAuto {
		zoom = ZoomDay
		if td.DaysBetween(from, to) < 7 {
			zoom = ZoomWide
		}
		if o.Width > 0 {
			for zoom < ZoomWeek && labelW+newAxis(from, to, zoom).cols > o.Width {
				zoom++
			}
		}
	}
	if room := o.Width - labelW; o.Fill && room > 0 {
		days := room
		switch zoom {
		case ZoomWide:
			days = room / 6
		case ZoomDay:
			days = room / 2
		case ZoomWeek:
			from = td.WeekStart(from)
			days = room * 7
		}
		to = td.DayOf(from).AddDate(0, 0, max(days, 1)-1)
	}
	a := newAxis(from, to, zoom)

	ch := Chart{From: a.from, To: a.day(a.days - 1), Zoom: zoom}
	top, bottom := a.header(o.Now, o.Fill)
	lead := Line{}.Add(PadR("ID", idW)+gap, Dim).Add(PadR("事项", titleW)+gap, Dim).Add("进度 ", Dim)
	ch.Header[0] = append(lead, top...)
	ch.Header[1] = append(T(strings.Repeat(" ", labelW), Plain), bottom...).TrimRight()

	var marks ganttMarks
	todayCol := -1
	if !today.Before(a.from) && !today.After(a.day(a.days-1)) {
		todayCol = a.col(today)
		marks.today = true
	}

	for _, r := range rows {
		it := r.Item
		eff := it.Eff()
		l := Line{}.Add(PadR(r.ID, idW)+gap, Dim)
		l = append(l, titleCell(r, th, titleW)...)
		pct := ""
		if len(it.Children) > 0 {
			d, t := it.Progress()
			pct = itoa(td.Percent(d, t)) + "%"
		}
		pctSt := Plain
		if r.Context {
			pctSt = Dim
		}
		l = l.Add(gap, Plain).Add(PadL(pct, pctW-1)+" ", pctSt)

		cv := newCanvas(a.cols)
		if todayCol >= 0 {
			cv.set(todayCol, "│", Today)
		}
		paint := func(st Style) Style {
			if r.Context {
				return Dim
			}
			return st
		}
		// span draws columns [c0,c1) and marks where the axis cuts it.
		span := func(c0, c1 int, cell func(j int) (string, Style)) {
			for c := max(c0, 0); c < min(c1, a.cols); c++ {
				s, st := cell(c - c0)
				cv.set(c, s, paint(st))
			}
		}
		cutL, cutR := false, false
		tailEnd := -1 // column after everything drawn, for the overdue note

		switch {
		case it.Start != nil && it.Due != nil && !it.Due.Day().Before(it.Start.Day()):
			c0, c1 := a.col(it.Start.Day()), a.end(it.Due.Day())
			fill := c1 - c0
			glyph, gst := "░", Plain
			switch {
			case len(it.Children) > 0:
				d, t := it.Progress()
				days := td.DaysBetween(it.Start.T, it.Due.T) + 1
				half := 0
				if t > 0 {
					half = 2 * days * d / t
				}
				switch zoom {
				case ZoomWide:
					fill = half * 3
				case ZoomDay:
					fill = half
				case ZoomNarrow:
					fill = half / 2
				default:
					fill = (c1 - c0) * d / max(t, 1)
				}
				if d == t {
					fill = c1 - c0
				}
			case eff == td.Done:
				glyph, gst = "█", Green
			case eff == td.Doing:
				glyph, gst, fill = "▒", Yellow, 0
			default:
				fill = 0
			}
			span(c0, c1, func(j int) (string, Style) {
				if len(it.Children) > 0 || eff == td.Done {
					if j < fill {
						return "█", Green
					}
					return "░", Plain
				}
				return glyph, gst
			})
			cutL, cutR = c0 < 0 && c1 > 0, c1 > a.cols && c0 < a.cols
			tailEnd = c1
		case it.Due != nil && it.Start == nil:
			c := a.col(it.Due.Day())
			st := Plain
			if eff == td.Done {
				st = Green
			}
			if c >= 0 && c < a.cols {
				cv.set(c, "◆", paint(st))
				marks.diamond = true
			}
			tailEnd = a.end(it.Due.Day())
		case it.Start != nil && it.Due == nil:
			// No deadline: the bar runs from the start to today and stays open.
			last := it.Start.Day()
			glyph, gst := "░", Plain
			switch eff {
			case td.Done:
				glyph, gst = "█", Green
			case td.Doing:
				glyph, gst = "▒", Yellow
			}
			if eff != td.Done && today.After(last) {
				last = today
			}
			c0, c1 := a.col(it.Start.Day()), a.end(last)
			span(c0, c1, func(int) (string, Style) { return glyph, gst })
			cutL = c0 < 0 && c1 > 0
			if eff != td.Done && c0 < a.cols {
				if c1 < a.cols {
					cv.set(c1, ">", paint(Dim))
					marks.open = true
				} else {
					cutR = true
				}
			}
		}

		note := ""
		if it.Overdue(o.Now) && !r.Context {
			note, _, _ = it.DueNote(o.Now)
			if due := it.Due.Day(); due.Before(today) {
				c0, c1 := a.col(due.AddDate(0, 0, 1)), a.end(today)
				span(c0, c1, func(int) (string, Style) { return "!", Red })
				if c0 < 0 && c1 > 0 {
					cutL = true
				}
				if c1 > a.cols && c0 < a.cols {
					cutR = true
				}
				tailEnd = c1
			}
		}
		if cutL {
			cv.set(0, "<", paint(Dim))
			marks.clipped = true
		}
		if cutR {
			cv.set(a.cols-1, ">", paint(Dim))
			marks.clipped = true
		}
		row := cv.line()
		if note != "" && tailEnd >= 0 && tailEnd <= a.cols {
			row = row.Cut(tailEnd).Fit(tailEnd).Add(" "+note, Red)
		}
		l = append(l, row...)
		ch.Rows = append(ch.Rows, l.TrimRight())
	}

	leg := Line{}.
		Add("█", Green).Add(" 已完成  ", Dim).
		Add("▒", Yellow).Add(" 进行中  ", Dim).
		Add("░", Plain).Add(" 未开始  ", Dim).
		Add("!", Red).Add(" 逾期", Dim)
	if marks.diamond {
		leg = leg.Add("  ◆", Plain).Add(" 只有截止日", Dim)
	}
	if marks.clipped {
		leg = leg.Add("  < >", Plain).Add(" 伸出窗口外", Dim)
	}
	if marks.open {
		leg = leg.Add("  >", Plain).Add(" 没写截止", Dim)
	}
	if marks.today {
		leg = leg.Add("  │", Today).Add(" 今天", Dim)
	}
	ch.Legend = leg
	return ch
}
