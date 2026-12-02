package ui

import (
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/text"
)

func TestTextRangeBox(t *testing.T) {
	const src = "to @Scout now"
	const start, end, pad = 3, 9, 8
	fill, border := RGB(172, 207, 251), RGB(14, 61, 108)
	for _, kind := range []struct {
		name      string
		multiline bool
	}{{"input", false}, {"area", true}} {
		t.Run(kind.name, func(t *testing.T) {
			draft := src
			styled, masked := false, false
			var input *node
			tt := coreNewTester(func(c *context) {
				input = textInputBase(c, &draft, kind.multiline).Size(280, 80).Padding(10)
				if styled {
					input.TextRanges(TextRange{
						Start: start, End: end, Background: fill, Radius: 4, PaddingX: pad,
						BorderWidth: 1, BorderColor: border,
					})
				}
				if masked {
					input.Password()
				}
			}, 320, 120)
			defer tt.rt.close()
			layout := func() *text.Layout {
				ed := input.st.editor
				if kind.multiline {
					return ed.area.paraLayout(ed, 0)
				}
				return ed.layout
			}
			boxes := func() int {
				n := 0
				for _, op := range tt.h.last.Ops {
					if op.Color == fill.scene() && op.BorderColor == border.scene() && op.Border[0] > 0 && op.Radii[0] > 0 {
						n++
					}
				}
				return n
			}
			plain := layout()
			styled = true
			tt.Frame()
			padded := layout()
			x0, y, h := padded.Caret(start)
			x1, _, _ := padded.Caret(end)
			wantStart, _, _ := plain.Caret(start)
			wantEnd, _, _ := plain.Caret(end)
			if abs32(x0-wantStart) > 0.01 || abs32(x1-wantEnd-2*pad) > 0.01 || abs32(padded.Width-plain.Width-2*pad) > 0.01 {
				t.Fatalf("caret edges %.2f to %.2f and width %.2f, want %.2f to %.2f and %.2f",
					x0, x1, padded.Width, wantStart, wantEnd+2*pad, plain.Width+2*pad)
			}
			if rects := padded.Selection(start, end); len(rects) != 1 || abs32(rects[0].X-x0) > 0.01 || abs32(rects[0].W-(x1-x0)) > 0.01 {
				t.Errorf("selection %v does not cover the box from %.2f to %.2f", rects, x0, x1)
			}
			if n := boxes(); n != 1 {
				t.Fatalf("drew %d styled boxes, want 1", n)
			}

			ed := input.st.editor
			x, y := input.x+ed.originX, input.y+ed.originY+y+h/2
			tt.Press(x+x0+1, y)
			tt.Move(x+x1-1, y)
			tt.Release(x+x1-1, y)
			tt.Command("copy")
			if got := tt.Clipboard(); got != "@Scout" {
				t.Errorf("drag copied %q, want @Scout", got)
			}
			input.SetTextSelection(start, start)
			tt.Frame()
			tt.Key(0, KeyRight)
			if _, got := input.TextAnchorCaret(); got != start+1 {
				t.Errorf("Right landed at %d, want %d", got, start+1)
			}
			tt.Compose("かな", 2)
			if got := boxes(); got != 1 || draft != src {
				t.Errorf("composing drew %d boxes with value %q, want the composition in the one box and the original value", got, draft)
			}
			tt.Compose("", 0)
			if !kind.multiline {
				masked = true
				tt.Frame()
				if got := boxes(); got != 0 || layout().Params.Spans != "" {
					t.Errorf("password drew %d boxes with layout spans %q", got, layout().Params.Spans)
				}
				masked = false
			}
			styled = false
			tt.Frame()
			if boxes() != 0 || layout().Width != plain.Width {
				t.Errorf("removing ranges left %d boxes and width %.2f, want width %.2f", boxes(), layout().Width, plain.Width)
			}
		})
	}
}

func TestTextRangeBoxWrap(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("the canvas-free text engine used by Node.js does not wrap")
	}
	for _, name := range []string{"string", "buffer"} {
		t.Run(name, func(t *testing.T) {
			draft := "See a command"
			buf := NewTextBuffer(draft)
			var input *node
			width, styled := float32(300), false
			tt := coreNewTester(func(c *context) {
				if name == "buffer" {
					input = coreTextAreaBufferBase(c, buf)
				} else {
					input = coreTextAreaBase(c, &draft)
				}
				input.Lines(1, 4).Width(width)
				if styled {
					input.TextRanges(TextRange{Start: 6, End: 13, PaddingX: 8})
				}
			}, 320, 220)
			defer tt.rt.close()
			ed := input.st.editor
			width = ed.area.paraLayout(ed, 0).Width + 2
			tt.Frame()
			height := input.h
			styled = true
			tt.Frame()
			wrapped := ed.area.paraLayout(ed, 0)
			if len(wrapped.Lines) <= 1 || input.h <= height {
				t.Fatalf("padded text has %d lines and height %.2f, plain height %.2f", len(wrapped.Lines), input.h, height)
			}
			styled = false
			tt.Frame()
			if input.h != height {
				t.Errorf("height after removing padding is %.2f, want %.2f", input.h, height)
			}
		})
	}
}

// rangeBoxes returns the fills of the last frame in the color of the
// ranges' boxes, from the top left.
func rangeBoxes(tt *Tester, fill Color) []scene.Op {
	var ops []scene.Op
	for _, op := range tt.h.last.Ops {
		if op.Kind == scene.OpFill && op.Color == fill.scene() {
			ops = append(ops, op)
		}
	}
	slices.SortFunc(ops, func(a, b scene.Op) int {
		if a.Rect.Y != b.Rect.Y {
			return int(a.Rect.Y - b.Rect.Y)
		}
		return int(a.Rect.X - b.Rect.X)
	})
	return ops
}

// TestTextRangeOneBox checks that a range draws its box as one, as CSS's
// box-decoration-break: slice draws an inline box: other ranges coloring
// or weighting its runes, and the runs of scripts it holds, neither split
// it nor pad it inside, its carets and hit testing go through it, and
// ranges side by side keep a box each.
func TestTextRangeOneBox(t *testing.T) {
	fill, border, ink := RGB(172, 207, 251), RGB(14, 61, 108), RGB(220, 20, 20)
	const pad = 8
	box := func(start, end int) TextRange {
		return TextRange{Start: start, End: end, Background: fill, Radius: 4, PaddingX: pad, BorderWidth: 1, BorderColor: border}
	}
	for _, c := range []struct {
		name, text string
		ranges     []TextRange
		boxes      int
		// edges are carets at the boxes' ends, inner those where the runs
		// of one box meet.
		edges, inner []int
		// Right steps rune by rune up to arrows, short of right-to-left
		// runes, which it crosses as they show.
		arrows int
	}{
		{"span", "to @Scout now", []TextRange{box(3, 9), {Start: 5, End: 7, Color: ink}}, 1, []int{3, 9}, []int{5, 7}, 10},
		{"scripts", "to @Scout日本سلام now", []TextRange{box(3, 15), {Start: 9, End: 11, Color: ink, Weight: 700}}, 1, []int{3, 15}, []int{9, 11}, 11},
		{"apart", "to @Scout now", []TextRange{box(3, 6), box(6, 9), {Start: 3, End: 9, Color: ink}}, 2, []int{3, 6, 9}, nil, 10},
	} {
		t.Run(c.name, func(t *testing.T) {
			draft := c.text
			styled := false
			var input *node
			tt := coreNewTester(func(cx *context) {
				input = textInputBase(cx, &draft, false).Size(360, 60).Padding(10)
				if styled {
					input.TextRanges(c.ranges...)
				}
			}, 400, 100)
			defer tt.rt.close()
			plain := input.st.editor.layout
			styled = true
			tt.Frame()
			ed := input.st.editor
			l := ed.layout
			if d := l.Width - plain.Width; abs32(d-2*pad*float32(c.boxes)) > 0.01 {
				t.Errorf("the boxes widen the text %.2f, want %v", d, 2*pad*c.boxes)
			}
			ops := rangeBoxes(tt, fill)
			if len(ops) != c.boxes {
				t.Fatalf("drew %d boxes, want %d", len(ops), c.boxes)
			}
			for _, op := range ops {
				if slices.Contains(op.Radii[:], 0) || slices.Contains(op.Border[:], 0) || op.BorderColor != border.scene() {
					t.Errorf("a whole box with radii %v and border %v", op.Radii, op.Border)
				}
			}
			ox, oy := input.x+ed.originX, input.y+ed.originY
			if c.boxes == 1 {
				x0, _, _ := l.Caret(c.edges[0])
				x1, _, _ := l.Caret(c.edges[1])
				if r := ops[0].Rect; abs32(r.X-(ox+x0)) > 1 || abs32(r.X+r.W-(ox+x1)) > 1 {
					t.Errorf("the box from %.2f to %.2f, its ends' carets at %.2f and %.2f", r.X, r.X+r.W, ox+x0, ox+x1)
				}
			}
			// Inside a box, carets move by its start's padding only.
			for _, i := range c.inner {
				got, _, _ := l.Caret(i)
				want, _, _ := plain.Caret(i)
				if abs32(got-want-pad) > 0.01 {
					t.Errorf("caret %d moves %.2f, want %v", i, got-want, pad)
				}
			}
			// Clicks at the boxes' ends and inside them land there.
			for _, i := range append(slices.Clone(c.edges), c.inner...) {
				x, y, h := l.Caret(i)
				tt.ClickAt(ox+x, oy+y+h/2)
				if _, got := input.TextAnchorCaret(); got != i {
					t.Errorf("a click at caret %d landed at %d", i, got)
				}
			}
			// Arrows step through the box, rune by rune.
			first, last := c.edges[0], c.edges[len(c.edges)-1]
			input.SetTextSelection(first-1, first-1)
			tt.Frame()
			for i := first; i <= c.arrows; i++ {
				tt.Key(0, KeyRight)
				if _, got := input.TextAnchorCaret(); got != i {
					t.Fatalf("Right landed at %d, want %d", got, i)
				}
			}
			// A selection over the boxes goes from caret to caret, in one
			// piece but where a box ends with a right-to-left word, whose
			// glyphs a browser's selection hugs too, not the padding after.
			x0, _, _ := l.Caret(first - 1)
			x1, _, _ := l.Caret(last + 1)
			r := l.Selection(first-1, last+1)
			pieces := 1
			if c.name == "scripts" {
				pieces = 2
			}
			if len(r) != pieces || abs32(r[0].X-x0) > 0.01 || abs32(r[len(r)-1].X+r[len(r)-1].W-x1) > 0.01 {
				t.Errorf("selection %v, want %d pieces from %.2f to %.2f", r, pieces, x0, x1)
			}
		})
	}
}

// TestTextRangeBoxWraps checks a range's box broken across lines, as
// CSS's box-decoration-break: slice: padded, rounded and bordered at its
// start on the first line and its end on the last, open where the line
// breaks, and one box on each line, though another range splits its runs.
func TestTextRangeBoxWraps(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("the canvas-free text engine used by Node.js does not wrap")
	}
	fill, border, ink := RGB(172, 207, 251), RGB(14, 61, 108), RGB(220, 20, 20)
	const pad = 8
	draft := "See a command here"
	styled, width := false, float32(60)
	var input *node
	tt := coreNewTester(func(c *context) {
		input = coreTextAreaBase(c, &draft).Lines(1, 4).Width(width)
		if styled {
			input.TextRanges(TextRange{Start: 4, End: 18, Background: fill, Radius: 4, PaddingX: pad, BorderWidth: 1, BorderColor: border},
				TextRange{Start: 6, End: 9, Color: ink})
		}
	}, 400, 220)
	defer tt.rt.close()
	ed := input.st.editor
	layout := func() *text.Layout { return ed.area.paraLayout(ed, 0) }
	// The narrowest width "See a command " fits on a line at, with room
	// for the box's padding: not enough for "here".
	for ; width < 400; width += 2 {
		tt.Frame()
		if l := layout(); len(l.Lines) == 2 && l.Lines[0].End == 14 {
			break
		}
	}
	width += pad + 2
	tt.Frame()
	plain := layout()
	styled = true
	tt.Frame()
	l := layout()
	if len(plain.Lines) != 2 || len(l.Lines) != 2 || plain.Lines[0].End != 14 || l.Lines[0].End != 14 {
		t.Fatalf("lines %d and %d, the first to %d and %d", len(plain.Lines), len(l.Lines), plain.Lines[0].End, l.Lines[0].End)
	}
	for i := range l.Lines {
		if d := l.Lines[i].Width - plain.Lines[i].Width; abs32(d-pad) > 0.01 {
			t.Errorf("line %d is %.2f wider, want %v", i, d, pad)
		}
	}
	for _, c := range []struct{ i, by int }{{4, 0}, {7, pad}, {9, pad}, {15, 0}, {17, 0}, {18, pad}} {
		got, _, _ := l.Caret(c.i)
		want, _, _ := plain.Caret(c.i)
		if abs32(got-want-float32(c.by)) > 0.01 {
			t.Errorf("caret %d moves %.2f, want %d", c.i, got-want, c.by)
		}
	}
	ops := rangeBoxes(tt, fill)
	if len(ops) != 2 {
		t.Fatalf("drew %d boxes, want one on each line", len(ops))
	}
	first, second := ops[0], ops[1]
	if first.Radii[0] == 0 || first.Radii[3] == 0 || first.Border[3] == 0 || first.Radii[1] != 0 || first.Radii[2] != 0 || first.Border[1] != 0 {
		t.Errorf("the first line's box, open on the right: radii %v, border %v", first.Radii, first.Border)
	}
	if second.Radii[1] == 0 || second.Radii[2] == 0 || second.Border[1] == 0 || second.Radii[0] != 0 || second.Radii[3] != 0 || second.Border[3] != 0 {
		t.Errorf("the second line's box, open on the left: radii %v, border %v", second.Radii, second.Border)
	}
	// Clicks at the line's start and end land at the runes there.
	ox, oy := input.x+ed.originX, input.y+ed.originY
	for _, i := range []int{15, 18} {
		x, y, h := l.Caret(i)
		tt.ClickAt(ox+x, oy+y+h/2)
		if _, got := input.TextAnchorCaret(); got != i {
			t.Errorf("a click at caret %d landed at %d", i, got)
		}
	}
	if r := l.Selection(4, 18); len(r) != 2 {
		t.Errorf("the box selected is %v, want a piece on each line", r)
	}
}

// TestTextRangeBoxAcrossParagraphs checks a range's box going on past a
// newline, as past a line's break: open at the end of the first
// paragraph's piece and at the start of the next's.
func TestTextRangeBoxAcrossParagraphs(t *testing.T) {
	fill := RGB(172, 207, 251)
	const pad = 8
	for _, name := range []string{"string", "buffer"} {
		t.Run(name, func(t *testing.T) {
			draft := "ab @Sc\nout cd"
			buf := NewTextBuffer(draft)
			var input *node
			tt := coreNewTester(func(c *context) {
				if name == "buffer" {
					input = coreTextAreaBufferBase(c, buf)
				} else {
					input = coreTextAreaBase(c, &draft)
				}
				input.Lines(2, 4).Width(300).TextRanges(TextRange{Start: 3, End: 10, Background: fill, Radius: 4, PaddingX: pad})
			}, 320, 220)
			defer tt.rt.close()
			ops := rangeBoxes(tt, fill)
			if len(ops) != 2 {
				t.Fatalf("drew %d boxes, want one in each paragraph", len(ops))
			}
			if r := ops[0].Radii; r[0] == 0 || r[3] == 0 || r[1] != 0 || r[2] != 0 {
				t.Errorf("the first paragraph's box, open on the right: radii %v", r)
			}
			if r := ops[1].Radii; r[1] == 0 || r[2] == 0 || r[0] != 0 || r[3] != 0 {
				t.Errorf("the second paragraph's box, open on the left: radii %v", r)
			}
			ed := input.st.editor
			for p, want := range []float32{pad, pad} {
				l := ed.area.paraLayout(ed, p)
				plain := ed.sys.Shape(text.Params{Text: string(l.Runes), Style: l.Params.Style})
				if d := l.Width - plain.Width; abs32(d-want) > 0.01 {
					t.Errorf("paragraph %d is %.2f wider, want %v", p, d, want)
				}
			}
		})
	}
}
