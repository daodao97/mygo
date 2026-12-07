package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// AlwaysBounce has a finger pull content that fits its container past the
// top, which springs back once the finger lifts; without it, nothing moves.
func TestAlwaysBounceShortContent(t *testing.T) {
	defer func(k overscroll) { overscrollKind = k }(overscrollKind)
	overscrollKind = overscrollBounce
	for _, always := range []bool{false, true} {
		var list Element
		tt := NewTester(func() {
			list = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill))
			if always {
				list.AlwaysBounce()
			}
			list.Children(func() {
				Box().Style(style.Height(50), style.NoShrink(true))
			})
		}, 200, 200)
		tt.Frame()
		tt.FingerDown(Point{100, 50})
		tt.Advance(time.Millisecond)
		tt.FingerMove(Point{100, 60})
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{100, 140})
		tt.Frame()
		var over float32
		if f, ok := tt.e.touch.(*fingers); ok {
			if o := f.overOf(list.id); o != nil {
				over = o.over[1]
			}
		}
		if pulled := over < 0; pulled != always {
			t.Fatalf("always %v: pulled to %v", always, over)
		}
		tt.FingerUp(Point{100, 140})
		for range 120 {
			tt.Advance(16 * time.Millisecond)
		}
		var overAfter float32
		if f, ok := tt.e.touch.(*fingers); ok {
			if o := f.overOf(list.id); o != nil {
				overAfter = o.over[1]
			}
		}
		if overAfter != 0 || tt.e.x(list.id).scrollY != 0 {
			t.Errorf("always %v: rests at over %v, scroll %v", always, overAfter, tt.e.x(list.id).scrollY)
		}
	}
}
