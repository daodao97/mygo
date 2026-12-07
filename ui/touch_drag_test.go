package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A control that drags its own value, inside a row that is itself
// draggable along the same axis (a drawer around the page), keeps a finger
// that presses it: the control drags, and the row does not move.
func TestSliderInsideDraggableRowDragsItself(t *testing.T) {
	offset := NewSignal(Point{})
	value := NewSignal(0.0)
	tt := NewTester(func() {
		row := Row().Style(style.Width(300), style.Height(style.Fill))
		row.Draggable(offset, DraggableOptions{Axis: style.Horizontal, Bounds: &Rect{W: 300}, Rigid: true})
		row.Children(func() {
			SliderBase(value, 0, 100).Label("slider").Style(style.Width(200), style.Height(44))
		})
	}, 300, 200)
	tt.Frame()
	bar, ok := tt.Find("slider")
	if !ok {
		t.Fatal("no slider")
	}
	y := bar.Y + bar.H/2
	start := bar.X + 10
	tt.FingerDown(Point{start, y})
	tt.Advance(120 * time.Millisecond) // a press waits out pressDelay
	for x := start; x <= bar.X+bar.W-10; x += 8 {
		tt.FingerMove(Point{x, y})
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(Point{bar.X + bar.W - 10, y})
	tt.Frame()
	if value.Peek() < 60 {
		t.Errorf("the slider moved to %.1f, want about 80", value.Peek())
	}
	if offset.Peek().X != 0 {
		t.Errorf("the draggable row moved %.1f instead of the slider", offset.Peek().X)
	}
}

// The same control inside a scrolling column: a finger on it waits out the
// press delay before it presses, and a sideways drag starts before the press
// is delivered. The control still takes the drag, and the column does not
// scroll for it.
func TestSliderInsideScrollingColumnDragsItself(t *testing.T) {
	offset := NewSignal(Point{})
	value := NewSignal(0.0)
	scroll := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Height(200)).Children(func() {
			Column().Children(func() {
				Box().Style(style.Height(20))
				row := Row().Style(style.Width(300))
				row.Draggable(offset, DraggableOptions{Axis: style.Horizontal, Bounds: &Rect{W: 300}, Rigid: true})
				row.Children(func() {
					SliderBase(value, 0, 100).Label("slider").Style(style.Width(200), style.Height(44))
				})
				Box().Style(style.Height(600))
			})
		})
	}, 300, 200)
	tt.Frame()
	bar, ok := tt.Find("slider")
	if !ok {
		t.Fatal("no slider")
	}
	y := bar.Y + bar.H/2
	start := bar.X + 10
	tt.FingerDown(Point{start, y})
	for x := start; x <= bar.X+bar.W-10; x += 8 {
		tt.FingerMove(Point{x, y})
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(Point{bar.X + bar.W - 10, y})
	tt.Frame()
	if value.Peek() < 60 {
		t.Errorf("the slider moved to %.1f in a scrolling column, want about 80", value.Peek())
	}
	if offset.Peek().X != 0 || scroll.Y() != 0 {
		t.Errorf("the row moved %.1f or the column scrolled %.1f instead of the slider", offset.Peek().X, scroll.Y())
	}
}

// A sideways control does not take a drag across it: a finger that moves
// up or down over the slider scrolls the column it is in.
func TestSliderLetsVerticalDragScroll(t *testing.T) {
	value := NewSignal(0.0)
	scroll := NewScrollState()
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Height(200)).Children(func() {
			Column().Children(func() {
				Box().Style(style.Height(20))
				SliderBase(value, 0, 100).Label("slider").Style(style.Width(200), style.Height(44))
				Box().Style(style.Height(600))
			})
		})
	}, 300, 200)
	tt.Frame()
	bar, ok := tt.Find("slider")
	if !ok {
		t.Fatal("no slider")
	}
	x := bar.X + bar.W/2
	tt.FingerDown(Point{x, bar.Y + bar.H/2})
	tt.Frame()
	pressed := value.Peek() // a press sets the slider where the finger is
	for y := bar.Y + bar.H/2; y >= bar.Y-80; y -= 8 {
		tt.FingerMove(Point{x, y})
		tt.Advance(16 * time.Millisecond)
	}
	tt.FingerUp(Point{x, bar.Y - 80})
	tt.Frame()
	if scroll.Y() < 40 {
		t.Errorf("the column scrolled %.1f, want the drag to scroll it", scroll.Y())
	}
	if value.Peek() != pressed {
		t.Errorf("a vertical drag moved the slider from %.1f to %.1f", pressed, value.Peek())
	}
}
