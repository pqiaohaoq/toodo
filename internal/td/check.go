package td

import "fmt"

// Check looks for violations of the rules: a child's window must lie inside
// its parent's, and a start may not come after its own deadline. A parent
// checkbox that disagrees with the children is only a remark.
func (d *Doc) Check() []Issue {
	var out []Issue
	var walk func(it *Item, lo, hi *Moment, loBy, hiBy *Item)
	walk = func(it *Item, lo, hi *Moment, loBy, hiBy *Item) {
		add := func(kind string, bound *Item, note string) {
			out = append(out, Issue{
				Sev: Fail, Kind: kind, Line: it.Line, Item: it, Bound: bound, Note: note,
				Msg: fmt.Sprintf("「%s」%s", it.Title, note),
			})
		}
		if it.Start != nil && it.Due != nil && it.Start.Lower().After(it.Due.Upper()) {
			add(KindOrder, nil, "开始晚于截止")
		}
		if it.Start != nil {
			switch {
			case lo != nil && it.Start.Lower().Before(lo.Lower()):
				add(KindStartEarly, loBy, "开始早了 "+SpanText(lo.Lower().Sub(it.Start.Lower())))
			case hi != nil && it.Start.Lower().After(hi.Upper()):
				add(KindStartLate, hiBy, "开始比父待办的截止还晚")
			}
		}
		if it.Due != nil {
			switch {
			case hi != nil && it.Due.Upper().After(hi.Upper()):
				add(KindDueLate, hiBy, "截止晚了 "+SpanText(it.Due.Upper().Sub(hi.Upper())))
			case lo != nil && it.Due.Upper().Before(lo.Lower()):
				add(KindDueEarly, loBy, "截止比父待办的开始还早")
			}
		}
		if len(it.Children) > 0 && it.Status != it.Eff() {
			out = append(out, Issue{
				Sev: Warn, Kind: KindStatus, Line: it.Line, Item: it,
				Msg: fmt.Sprintf("「%s」的方框写的是 %s，按子待办算应该是 %s；下次保存时会自动改正",
					it.Title, it.Status.Box(), it.Eff().Box()),
			})
		}
		if it.Start != nil {
			lo, loBy = it.Start, it
		}
		if it.Due != nil {
			hi, hiBy = it.Due, it
		}
		for _, c := range it.Children {
			walk(c, lo, hi, loBy, hiBy)
		}
	}
	for _, c := range d.Root.Children {
		walk(c, nil, nil, nil, nil)
	}
	return out
}

// SyntaxErrors returns the parse problems that make the file unsafe to work
// with.
func (d *Doc) SyntaxErrors() []Issue {
	var out []Issue
	for _, i := range d.Issues {
		if i.Sev == Fail {
			out = append(out, i)
		}
	}
	return out
}
