package td

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	dateLayout = "2006-01-02"
	timeLayout = "2006-01-02T15:04"
)

// Moment is a point on the calendar as written in a .td file: either a whole
// day (2026-12-25) or a day with a clock time (2026-12-25T18:00).
type Moment struct {
	T       time.Time // local time; midnight when HasTime is false
	HasTime bool
}

// ParseMoment reads the strict file format.
func ParseMoment(s string) (Moment, error) {
	if t, err := time.ParseInLocation(dateLayout, s, time.Local); err == nil {
		return Moment{T: t}, nil
	}
	if t, err := time.ParseInLocation(timeLayout, s, time.Local); err == nil {
		return Moment{T: t, HasTime: true}, nil
	}
	return Moment{}, fmt.Errorf("日期写法不对或这一天不存在: %s（要写成 2026-12-25 或 2026-12-25T18:00）", s)
}

// String is the canonical file format.
func (m Moment) String() string {
	if m.HasTime {
		return m.T.Format(timeLayout)
	}
	return m.T.Format(dateLayout)
}

// Short is the compact form used on screen: 12-25, 12-25 18:00, and the year
// is added only when it differs from the current one.
func (m Moment) Short(now time.Time) string {
	layout := "01-02"
	if m.T.Year() != now.Year() {
		layout = "2006-01-02"
	}
	if m.HasTime {
		layout += " 15:04"
	}
	return m.T.Format(layout)
}

// Day is midnight of the moment's day.
func (m Moment) Day() time.Time { return DayOf(m.T) }

// Lower is the instant the moment stands for when used as a start.
func (m Moment) Lower() time.Time { return m.T }

// Upper is the instant the moment stands for when used as a deadline: a whole
// day lasts until its very end.
func (m Moment) Upper() time.Time {
	if m.HasTime {
		return m.T
	}
	return DayOf(m.T).AddDate(0, 0, 1).Add(-time.Nanosecond)
}

// Equal reports whether two optional moments are the same.
func SameMoment(a, b *Moment) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.HasTime == b.HasTime && a.T.Equal(b.T)
}

// DayOf returns midnight (local) of t's day.
func DayOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// DayNum numbers days so that differences are exact regardless of DST.
func DayNum(t time.Time) int {
	y, m, d := t.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400)
}

// DaysBetween is b's day minus a's day.
func DaysBetween(a, b time.Time) int { return DayNum(b) - DayNum(a) }

var (
	reFull     = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})$`)
	reMonthDay = regexp.MustCompile(`^(\d{1,2})-(\d{1,2})$`)
	reClock    = regexp.MustCompile(`^(\d{1,2}):(\d{2})$`)
	reRelative = regexp.MustCompile(`^\+(\d+)([dw]?)$`)
)

// IsClear reports whether the user typed "no date".
func IsClear(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "-", "none", "无":
		return true
	}
	return false
}

// ParseInput reads a date the way people type it on the command line:
// 2026-12-25, 12-25, today, tomorrow, +3d, +2w, each optionally followed by a
// clock time (12-25T18:00 or "12-25 18:00").
func ParseInput(s string, now time.Time) (Moment, error) {
	orig := s
	s = strings.TrimSpace(s)
	bad := func() (Moment, error) {
		return Moment{}, fmt.Errorf("看不懂这个日期: %q（可以写 2026-12-25、12-25、today、+3d，钟点写 12-25T18:00）", orig)
	}
	if s == "" {
		return bad()
	}
	datePart, clockPart := s, ""
	if i := strings.IndexAny(s, "T "); i > 0 {
		datePart, clockPart = s[:i], strings.TrimSpace(s[i+1:])
	}
	var day time.Time
	today := DayOf(now)
	switch lower := strings.ToLower(datePart); {
	case lower == "today" || lower == "今天" || lower == "今日":
		day = today
	case lower == "tomorrow" || lower == "明天":
		day = today.AddDate(0, 0, 1)
	case lower == "后天":
		day = today.AddDate(0, 0, 2)
	case reRelative.MatchString(lower):
		m := reRelative.FindStringSubmatch(lower)
		n, _ := strconv.Atoi(m[1])
		if m[2] == "w" {
			n *= 7
		}
		day = today.AddDate(0, 0, n)
	case reFull.MatchString(datePart):
		m := reFull.FindStringSubmatch(datePart)
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		var ok bool
		if day, ok = makeDay(y, mo, d); !ok {
			return Moment{}, fmt.Errorf("这一天不存在: %s", datePart)
		}
	case reMonthDay.MatchString(datePart):
		m := reMonthDay.FindStringSubmatch(datePart)
		mo, _ := strconv.Atoi(m[1])
		d, _ := strconv.Atoi(m[2])
		var ok bool
		if day, ok = makeDay(now.Year(), mo, d); !ok {
			return Moment{}, fmt.Errorf("这一天不存在: %s", datePart)
		}
	default:
		return bad()
	}
	if clockPart == "" {
		return Moment{T: day}, nil
	}
	m := reClock.FindStringSubmatch(clockPart)
	if m == nil {
		return bad()
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	if h > 23 || mi > 59 {
		return Moment{}, fmt.Errorf("钟点不对: %s", clockPart)
	}
	return Moment{T: day.Add(time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute), HasTime: true}, nil
}

func makeDay(y, m, d int) (time.Time, bool) {
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.Local)
	if t.Year() != y || int(t.Month()) != m || t.Day() != d {
		return time.Time{}, false
	}
	return t, true
}

// SpanText describes how far apart two instants are, in the largest sensible
// unit: 3 天, 5 小时, 20 分钟.
func SpanText(d time.Duration) string {
	if d < 0 {
		d = -d
	}
	switch {
	case d >= 24*time.Hour:
		days := int(d / (24 * time.Hour))
		if d%(24*time.Hour) != 0 {
			days++
		}
		return fmt.Sprintf("%d 天", days)
	case d >= time.Hour:
		h := int(d / time.Hour)
		if d%time.Hour != 0 {
			h++
		}
		return fmt.Sprintf("%d 小时", h)
	default:
		m := int(d / time.Minute)
		if m < 1 {
			m = 1
		}
		return fmt.Sprintf("%d 分钟", m)
	}
}
