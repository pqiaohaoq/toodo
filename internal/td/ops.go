package td

import (
	"fmt"
	"time"
)

// Apply tries a change on a copy of the document. When the change breaks no
// rule that was not already broken, the changed copy is returned and can be
// saved. Otherwise the new violations are returned and nothing has changed.
func (d *Doc) Apply(fn func(c *Doc) error) (*Doc, []Issue, error) {
	c := d.Clone()
	if err := fn(c); err != nil {
		return nil, nil, err
	}
	if bad := NewErrors(d.Check(), c.Check()); len(bad) > 0 {
		return nil, bad, nil
	}
	return c, nil, nil
}

// SetStatus changes the status the way the commands do. A todo with children
// takes its status from them: marking it done or not started marks everything
// below it, and "doing" cannot be set by hand.
func (it *Item) SetStatus(s Status) error {
	if len(it.Children) == 0 {
		it.Status = s
		return nil
	}
	if s == Doing {
		return fmt.Errorf("%s %s 有子待办，它是不是“进行中”由子待办决定，不能直接标；请去标它下面的某一条", it.ID(), it.Title)
	}
	it.SetStatusDeep(s)
	return nil
}

// Bounds is the window a child of parent has to stay inside; either side may
// be nil. A nil parent means top level: no limits.
func Bounds(parent *Item) (lo, hi *Moment) {
	if parent == nil || parent.IsRoot() {
		return nil, nil
	}
	lo, _ = parent.EffStart()
	hi, _ = parent.EffDue()
	return lo, hi
}

// StartFits and DueFits tell right away whether a date typed for a todo can
// work inside the window [lo, hi] of its parent; either bound may be nil.
// They are for giving an early answer while the user is still typing: the
// complete check is Doc.Check.
func StartFits(m Moment, lo, hi *Moment, now time.Time) error {
	switch {
	case lo != nil && m.Lower().Before(lo.Lower()):
		return fmt.Errorf("开始 %s 比父待办的开始 %s 还早", m.Short(now), lo.Short(now))
	case hi != nil && m.Lower().After(hi.Upper()):
		return fmt.Errorf("开始 %s 比父待办的截止 %s 还晚", m.Short(now), hi.Short(now))
	}
	return nil
}

// DueFits also checks the deadline against the start of the same todo.
func DueFits(m Moment, start, lo, hi *Moment, now time.Time) error {
	switch {
	case hi != nil && m.Upper().After(hi.Upper()):
		return fmt.Errorf("截止 %s 比父待办的截止 %s 还晚", m.Short(now), hi.Short(now))
	case lo != nil && m.Upper().Before(lo.Lower()):
		return fmt.Errorf("截止 %s 比父待办的开始 %s 还早", m.Short(now), lo.Short(now))
	case start != nil && start.Lower().After(m.Upper()):
		return fmt.Errorf("截止 %s 比开始 %s 还早", m.Short(now), start.Short(now))
	}
	return nil
}
