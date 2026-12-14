package tui

import (
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/qiaohao/td/internal/view"
)

// input is a one-line text field.
type input struct {
	r   []rune
	pos int // the cursor stands before r[pos]
}

func newInput(s string) input {
	r := []rune(s)
	return input{r: r, pos: len(r)}
}

func (in *input) text() string { return string(in.r) }

func (in *input) set(s string) {
	in.r = []rune(s)
	in.pos = len(in.r)
}

func (in *input) insert(rs []rune) {
	var add []rune
	for _, r := range rs {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			// A todo is one line: pasted line breaks become blanks.
			add = append(add, ' ')
		case unicode.IsControl(r):
		default:
			add = append(add, r)
		}
	}
	out := make([]rune, 0, len(in.r)+len(add))
	out = append(out, in.r[:in.pos]...)
	out = append(out, add...)
	out = append(out, in.r[in.pos:]...)
	in.r = out
	in.pos += len(add)
}

func (in *input) remove(from, to int) {
	out := make([]rune, 0, len(in.r))
	out = append(out, in.r[:from]...)
	out = append(out, in.r[to:]...)
	in.r = out
	in.pos = from
}

// key edits the text. It reports whether the key meant something here.
func (in *input) key(k tea.KeyMsg) bool {
	switch k.Type {
	case tea.KeyRunes:
		in.insert(k.Runes)
	case tea.KeySpace:
		in.insert([]rune{' '})
	case tea.KeyBackspace, tea.KeyCtrlH:
		if in.pos > 0 {
			in.remove(in.pos-1, in.pos)
		}
	case tea.KeyDelete, tea.KeyCtrlD:
		if in.pos < len(in.r) {
			in.remove(in.pos, in.pos+1)
		}
	case tea.KeyLeft, tea.KeyCtrlB:
		if in.pos > 0 {
			in.pos--
		}
	case tea.KeyRight, tea.KeyCtrlF:
		if in.pos < len(in.r) {
			in.pos++
		}
	case tea.KeyHome, tea.KeyCtrlA:
		in.pos = 0
	case tea.KeyEnd, tea.KeyCtrlE:
		in.pos = len(in.r)
	case tea.KeyCtrlU:
		in.remove(0, in.pos)
	case tea.KeyCtrlK:
		in.remove(in.pos, len(in.r))
		in.pos = len(in.r)
	case tea.KeyCtrlW:
		// the word before the cursor
		i := in.pos
		for i > 0 && in.r[i-1] == ' ' {
			i--
		}
		for i > 0 && in.r[i-1] != ' ' {
			i--
		}
		in.remove(i, in.pos)
	default:
		return false
	}
	return true
}

// draw shows the field in exactly w columns. With the focus on it the
// cursor is drawn and kept in sight.
func (in *input) draw(th view.Theme, w int, focus bool) view.Line {
	if w <= 0 {
		return nil
	}
	if !focus {
		return view.T(view.Ellipsis(in.text(), w), view.Plain).Fit(w)
	}
	start := 0
	for start < in.pos && view.W(string(in.r[start:in.pos]))+1 > w {
		start++
	}
	l := view.Line{}.Add(string(in.r[start:in.pos]), view.Plain)
	switch {
	case th.Color && in.pos < len(in.r):
		l = l.Add(string(in.r[in.pos]), view.Style{Rev: true}).Add(string(in.r[in.pos+1:]), view.Plain)
	case th.Color:
		l = l.Add(" ", view.Style{Rev: true})
	case in.pos < len(in.r):
		// Without colour there is no block to show: a thin bar stands in.
		l = l.Add("▏", view.Plain).Add(string(in.r[in.pos:]), view.Plain)
	default:
		l = l.Add("_", view.Plain)
	}
	return l.Fit(w)
}
