package td

import (
	"fmt"
	"strings"
	"time"
)

// WinKind names the built-in time windows.
type WinKind int

const (
	WinAll WinKind = iota
	WinToday
	WinWeek
	WinMonth
	WinCustom
)

// Window is a stretch of days used to filter todos. From and To are whole
// days, both included; a zero value means that side is open.
type Window struct {
	Kind     WinKind
	From, To time.Time
}

// MakeWindow builds one of the built-in windows around now.
func MakeWindow(kind WinKind, now time.Time) Window {
	today := DayOf(now)
	switch kind {
	case WinToday:
		return Window{Kind: WinToday, From: today, To: today}
	case WinWeek:
		mon := WeekStart(today)
		return Window{Kind: WinWeek, From: mon, To: mon.AddDate(0, 0, 6)}
	case WinMonth:
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
		return Window{Kind: WinMonth, From: first, To: first.AddDate(0, 1, -1)}
	}
	return Window{Kind: WinAll}
}

// WeekStart is the Monday of t's week.
func WeekStart(t time.Time) time.Time {
	d := DayOf(t)
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

// ParseWindow reads today / week / month / all, their Chinese names, or a
// custom range like 12-01..12-20, 12-14.. and ..12-31.
func ParseWindow(s string, now time.Time) (Window, error) {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "", "all", "全部":
		return MakeWindow(WinAll, now), nil
	case "today", "今日", "今天":
		return MakeWindow(WinToday, now), nil
	case "week", "本周":
		return MakeWindow(WinWeek, now), nil
	case "month", "本月":
		return MakeWindow(WinMonth, now), nil
	}
	i := strings.Index(s, "..")
	if i < 0 {
		return Window{}, fmt.Errorf("看不懂这个时间窗口: %q（可以写 today、week、month，或 12-01..12-20 这样的范围）", s)
	}
	w := Window{Kind: WinCustom}
	a, b := strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2:])
	if a == "" && b == "" {
		return Window{}, fmt.Errorf("时间窗口两头都没写: %q", s)
	}
	if a != "" {
		m, err := ParseInput(a, now)
		if err != nil {
			return Window{}, err
		}
		w.From = m.Day()
	}
	if b != "" {
		m, err := ParseInput(b, now)
		if err != nil {
			return Window{}, err
		}
		w.To = m.Day()
	}
	if a != "" && b != "" && w.From.After(w.To) {
		return Window{}, fmt.Errorf("时间窗口的开始比结束还晚: %s", s)
	}
	return w, nil
}

var weekdayNames = [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}

// WeekdayName is 周一 … 周日.
func WeekdayName(t time.Time) string { return weekdayNames[t.Weekday()] }

// ShortDay is 12-25, with the year when it is not the current one.
func ShortDay(t, now time.Time) string {
	if t.Year() != now.Year() {
		return t.Format("2006-01-02")
	}
	return t.Format("01-02")
}

// Name is the short name of the window.
func (w Window) Name() string {
	switch w.Kind {
	case WinToday:
		return "今日"
	case WinWeek:
		return "本周"
	case WinMonth:
		return "本月"
	case WinCustom:
		return "自定义"
	}
	return "全部"
}

// Label describes the window with its dates, e.g. 本周 12-14 ~ 12-20.
func (w Window) Label(now time.Time) string {
	rng := ""
	switch {
	case !w.From.IsZero() && !w.To.IsZero():
		rng = ShortDay(w.From, now) + " ~ " + ShortDay(w.To, now)
	case !w.From.IsZero():
		rng = ShortDay(w.From, now) + " ~"
	case !w.To.IsZero():
		rng = "~ " + ShortDay(w.To, now)
	}
	switch w.Kind {
	case WinAll:
		return "全部"
	case WinToday:
		return "今日 " + ShortDay(w.From, now) + " " + WeekdayName(w.From)
	case WinCustom:
		return rng
	}
	return w.Name() + " " + rng
}

// Text is the window written the way ParseWindow reads it.
func (w Window) Text(now time.Time) string {
	switch w.Kind {
	case WinAll:
		return ""
	case WinToday:
		return "today"
	case WinWeek:
		return "week"
	case WinMonth:
		return "month"
	}
	a, b := "", ""
	if !w.From.IsZero() {
		a = ShortDay(w.From, now)
	}
	if !w.To.IsZero() {
		b = ShortDay(w.To, now)
	}
	return a + ".." + b
}

// Span is the stretch of days a todo occupies when deciding whether it shows
// in a window. open means it has no end yet; ok is false when neither the
// todo nor any ancestor has a date.
func (it *Item) Span(now time.Time) (from, to time.Time, open, ok bool) {
	today := DayOf(now)
	unfinished := it.Eff() != Done
	switch {
	case it.Start != nil && it.Due != nil:
		from, to = it.Start.Day(), it.Due.Day()
	case it.Due != nil:
		from, to = it.Due.Day(), it.Due.Day()
	case it.Start != nil:
		// From its start on, for as long as it is not finished.
		from, to = it.Start.Day(), it.Start.Day()
		return from, to, unfinished, true
	default:
		if up := it.Up(); up != nil {
			return up.Span(now)
		}
		return from, to, false, false
	}
	// Overdue and unfinished: it drags on until today.
	if unfinished && to.Before(today) {
		to = today
	}
	return from, to, false, true
}

// InWindow reports whether the todo belongs in the window.
func (it *Item) InWindow(w Window, now time.Time) bool {
	if w.Kind == WinAll || (w.From.IsZero() && w.To.IsZero()) {
		return true
	}
	from, to, open, ok := it.Span(now)
	if !ok {
		return false
	}
	if !w.To.IsZero() && from.After(w.To) {
		return false
	}
	if !open && !w.From.IsZero() && to.Before(w.From) {
		return false
	}
	return true
}

// DueNote says how a deadline stands: 逾期 2 天, 今天到期, 剩 4 天. kind is -1
// when overdue, +1 when still ahead, 0 when there is nothing to say (no
// deadline, or already done). days is the number of days left.
func (it *Item) DueNote(now time.Time) (text string, kind, days int) {
	if it.Due == nil || it.Eff() == Done {
		return "", 0, 0
	}
	if it.Overdue(now) {
		n := DaysBetween(it.Due.T, now)
		if n >= 1 {
			return fmt.Sprintf("逾期 %d 天", n), -1, -n
		}
		return "逾期 " + SpanText(now.Sub(it.Due.Upper())), -1, 0
	}
	n := DaysBetween(now, it.Due.T)
	switch {
	case n >= 1:
		return fmt.Sprintf("剩 %d 天", n), 1, n
	case it.Due.HasTime:
		return "剩 " + SpanText(it.Due.T.Sub(now)), 1, 0
	}
	return "今天到期", 1, 0
}
