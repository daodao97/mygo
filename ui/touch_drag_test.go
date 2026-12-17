package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A TouchPointer surface keeps a finger moving across a draggable row
// and up a scroll view alike.
func TestTouchPointerKeepsDrag(t *testing.T) {
	offset := NewSignal(Point{})
	scroll := NewScrollState()
	var moved, released Point
	tt := NewTester(func() {
		ScrollView().TrackScroll(scroll).Style(style.Height(200)).Children(func() {
			Row().Draggable(offset, DraggableOptions{Axis: style.Horizontal}).Children(func() {
				Box().Style(style.Width(200), style.Height(80)).TouchPointer().OnPointer(func(ev PointerEvent) {
					switch ev.Kind {
					case PointerMove:
						moved = ev.Window
					case PointerRelease:
						released = ev.Window
					}
				})
			})
			Box().Style(tall)
		})
	}, 200, 200)
	defer tt.Close()
	for _, end := range []Point{{150, 60}, {50, 10}} {
		tt.FingerDown(Point{50, 60})
		tt.FingerMove(Point{(50 + end.X) / 2, (60 + end.Y) / 2})
		tt.FingerMove(end)
		tt.FingerUp(end)
		if moved != end || released != end || offset.Peek().X != 0 || scroll.Y() != 0 {
			t.Errorf("drag to %v: move %v release %v row %v scroll %v", end, moved, released, offset.Peek().X, scroll.Y())
		}
	}
}
