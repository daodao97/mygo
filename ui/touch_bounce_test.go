package ui

import (
	"testing"
	"time"
)

// AlwaysBounce has a finger pull content that fits its container past the
// top, which springs back once the finger lifts; without it, nothing moves.
func TestAlwaysBounceShortContent(t *testing.T) {
	defer func(k overscroll) { overscrollKind = k }(overscrollKind)
	overscrollKind = overscrollBounce
	for _, always := range []bool{false, true} {
		var id uint64
		tt := coreNewTester(func(c *context) {
			list := coreScroll(c).Fill()
			if always {
				list.AlwaysBounce()
			}
			id = list.id
			list.Children(func() {
				coreBox(c).Height(50).Shrink(0)
			})
		}, 200, 200)
		tt.Frame()
		tt.FingerDown(100, 50)
		tt.Advance(time.Millisecond)
		tt.FingerMove(100, 60)
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(100, 140)
		tt.Frame()
		over := tt.rt.states[id].over[1]
		if pulled := over < 0; pulled != always {
			t.Fatalf("always %v: pulled to %v", always, over)
		}
		tt.FingerUp(100, 140)
		for range 120 {
			tt.Advance(16 * time.Millisecond)
		}
		if s := tt.rt.states[id]; s.over[1] != 0 || s.scrollY != 0 {
			t.Errorf("always %v: rests at over %v, scroll %v", always, s.over[1], s.scrollY)
		}
	}
}
