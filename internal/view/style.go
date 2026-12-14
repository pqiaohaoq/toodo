// Package view turns the todo tree into rows of text: the list, the gantt
// chart and the detail of one todo. The command line and the full-screen UI
// both draw with it.
package view

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// Width rules are fixed here instead of following the locale: box-drawing and
// block characters take one column, CJK characters two.
var cond = func() *runewidth.Condition {
	c := runewidth.NewCondition()
	c.EastAsianWidth = false
	c.StrictEmojiNeutral = true
	return c
}()

// W is the number of terminal columns a string takes.
func W(s string) int { return cond.StringWidth(s) }

// Cut keeps at most w columns of s.
func Cut(s string, w int) string {
	if w <= 0 {
		return ""
	}
	n := 0
	for i, r := range s {
		rw := cond.RuneWidth(r)
		if n+rw > w {
			return s[:i]
		}
		n += rw
	}
	return s
}

// Ellipsis shortens s to w columns, ending in … when something was cut.
func Ellipsis(s string, w int) string {
	if W(s) <= w {
		return s
	}
	if w <= 1 {
		return Cut("…", w)
	}
	return Cut(s, w-1) + "…"
}

// PadR pads on the right to w columns.
func PadR(s string, w int) string {
	if n := w - W(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// PadL pads on the left to w columns.
func PadL(s string, w int) string {
	if n := w - W(s); n > 0 {
		return strings.Repeat(" ", n) + s
	}
	return s
}

// Style is how a piece of text is painted.
type Style struct {
	FG     string // SGR parameters of the colour, "" for the default
	BG     string // SGR parameters of the background, "" for none
	Bold   bool
	Italic bool
	Under  bool
	Strike bool
	Rev    bool // swap foreground and background (the text cursor)
}

// Seg is a run of text in one style.
type Seg struct {
	Text string
	St   Style
}

// Line is one row of output.
type Line []Seg

// T makes a one-segment line.
func T(text string, st Style) Line { return Line{{text, st}} }

// Add appends text in a style.
func (l Line) Add(text string, st Style) Line {
	if text == "" {
		return l
	}
	return append(l, Seg{text, st})
}

// Plain is the text without any colour.
func (l Line) Plain() string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.Text)
	}
	return b.String()
}

// Width is the number of columns the line takes.
func (l Line) Width() int {
	n := 0
	for _, s := range l {
		n += W(s.Text)
	}
	return n
}

// Cut keeps at most w columns.
func (l Line) Cut(w int) Line {
	out := make(Line, 0, len(l))
	for _, s := range l {
		sw := W(s.Text)
		if sw <= w {
			out = append(out, s)
			w -= sw
			continue
		}
		if c := Cut(s.Text, w); c != "" {
			out = append(out, Seg{c, s.St})
		}
		break
	}
	return out
}

// Skip drops the first w columns. A wide character cut in half leaves a
// blank, so that what follows keeps its place.
func (l Line) Skip(w int) Line {
	var out Line
	for _, s := range l {
		if w <= 0 {
			out = append(out, s)
			continue
		}
		sw := W(s.Text)
		if sw <= w {
			w -= sw
			continue
		}
		// The cut falls inside this segment.
		n, rest := 0, ""
		for j, r := range s.Text {
			if n >= w {
				rest = s.Text[j:]
				break
			}
			n += cond.RuneWidth(r)
		}
		out = append(out, Seg{strings.Repeat(" ", n-w) + rest, s.St})
		w = 0
	}
	return out
}

// On puts a background under every part of the line that has none.
func (l Line) On(bg string) Line {
	out := make(Line, len(l))
	for i, s := range l {
		if s.St.BG == "" {
			s.St.BG = bg
		}
		out[i] = s
	}
	return out
}

// Fit makes the line exactly w columns wide.
func (l Line) Fit(w int) Line {
	out := l.Cut(w)
	if n := w - out.Width(); n > 0 {
		out = append(out, Seg{strings.Repeat(" ", n), Style{}})
	}
	return out
}

// TrimRight drops trailing blanks.
func (l Line) TrimRight() Line {
	out := append(Line(nil), l...)
	for len(out) > 0 {
		last := &out[len(out)-1]
		last.Text = strings.TrimRight(last.Text, " ")
		if last.Text != "" {
			break
		}
		out = out[:len(out)-1]
	}
	return out
}

// Theme decides whether and how to colour.
type Theme struct {
	Color bool
	Dark  bool
}

// Render turns a line into terminal text. bg, when not empty, is an SGR
// background that is kept under the whole line (used for the cursor row).
func (th Theme) Render(l Line, bg string) string {
	if !th.Color {
		return l.Plain()
	}
	var b strings.Builder
	for _, s := range l {
		var codes []string
		if s.St.Bold {
			codes = append(codes, "1")
		}
		if s.St.Italic {
			codes = append(codes, "3")
		}
		if s.St.Under {
			codes = append(codes, "4")
		}
		if s.St.Strike {
			codes = append(codes, "9")
		}
		if s.St.Rev {
			codes = append(codes, "7")
		}
		if s.St.FG != "" {
			codes = append(codes, s.St.FG)
		}
		if s.St.BG != "" {
			codes = append(codes, s.St.BG)
		} else if bg != "" {
			codes = append(codes, bg)
		}
		if len(codes) == 0 {
			b.WriteString(s.Text)
			continue
		}
		b.WriteString("\x1b[" + strings.Join(codes, ";") + "m" + s.Text + "\x1b[0m")
	}
	return b.String()
}

// The palette. Colour numbers come from the approved preview.
var (
	Plain  = Style{}
	Dim    = Style{FG: "38;5;245"}
	Green  = Style{FG: "32"}
	Yellow = Style{FG: "33"}
	Red    = Style{FG: "31"}
	Cyan   = Style{FG: "36"}
	Today  = Style{FG: "38;5;203"}
	Bold   = Style{Bold: true}
)

// Tree is the colour of the tree lines and of the empty part of bars.
func (th Theme) Tree() Style {
	if th.Dark {
		return Style{FG: "38;5;240"}
	}
	return Style{FG: "38;5;250"}
}

// Parent is the style of the title of a todo that has children.
func (th Theme) Parent() Style {
	if th.Dark {
		return Style{FG: "97", Bold: true}
	}
	return Style{Bold: true}
}

// Head is the style of a Markdown heading.
func (th Theme) Head() Style {
	if th.Dark {
		return Style{FG: "38;5;39", Bold: true}
	}
	return Style{FG: "38;5;26", Bold: true}
}

// Code is the style of code in a description.
func (th Theme) Code() Style {
	if th.Dark {
		return Style{FG: "38;5;180"}
	}
	return Style{FG: "38;5;94"}
}

// CursorBG is the background of the selected row in the full-screen UI.
func (th Theme) CursorBG() string {
	if th.Dark {
		return "48;5;237"
	}
	return "48;5;254"
}

// Bar is the coloured strip at the very left of a row. Rows of the same
// top-level todo share a colour, neighbouring blocks alternate. Without
// colour it is a plain blank.
func (th Theme) Bar(group int) Seg {
	if !th.Color {
		return Seg{" ", Plain}
	}
	if group%2 == 0 {
		return Seg{"▌", Style{FG: "38;5;39"}}
	}
	return Seg{"▌", Style{FG: "38;5;245"}}
}
