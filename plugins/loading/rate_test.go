package loading

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// hz is the refresh rate of the display the tests stand for, a ProMotion
// one's.
const hz = 120

// many shows every indicator copies times at once, with o, on a display of
// hz, counting the view's builds in *builds.
func many(copies int, o Options, builds *int) *ui.Tester {
	tt := ui.NewTester(func() {
		*builds++
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(2)).Children(func() {
			for _, s := range All() {
				ui.Row().Style(style.Gap(2)).Children(func() {
					for range copies {
						s.New(o)
					}
				})
			}
		})
	}, 480, 640)
	tt.SetRefreshRate(hz)
	tt.SetFocused(true)
	return tt
}

// Indicators with an explicit FPS cap paint at that rate, not at every
// refresh of a 120 Hz display, and never rebuild the view.
func TestManyAtTheirRate(t *testing.T) {
	for _, c := range []struct {
		fps      float32
		lo, hi   int
	}{
		// AnimationFrameRate schedules half a refresh early on a 120 Hz
		// display (3.5/120s for 30 fps, 5.5/120s for 20 fps), which in
		// Tester.Advance fires ~34 and ~22 timers/s rather than 120.
		{DefaultFPS, 28, 36},
		{20, 18, 24},
	} {
		o := Options{Size: 12, FPS: c.fps}
		var builds int
		tt := many(4, o, &builds)
		tt.Frame()
		builds = 0
		f0 := tt.Stats().Frames
		tt.Advance(time.Second)
		frames := tt.Stats().Frames - f0
		if frames < c.lo || frames > c.hi {
			t.Errorf("FPS %v: %d indicators drew %d frames in a second of a %d Hz display, want [%d,%d]", c.fps, 4*len(All()), frames, hz, c.lo, c.hi)
		}
		if builds != 0 {
			t.Errorf("FPS %v: built the view %d times in a second, want 0", c.fps, builds)
		}
	}
}

// In an inactive window behind another, rate-capped indicators move at half
// their rate.
func TestManyInTheBackground(t *testing.T) {
	o := Options{Size: 12, FPS: DefaultFPS}
	var builds int
	tt := many(4, o, &builds)
	tt.Frame()
	tt.SetWindowActive(false)
	tt.Advance(time.Second)
	f0 := tt.Stats().Frames
	tt.Advance(time.Second)
	bg := tt.Stats().Frames - f0
	if bg < 14 || bg > 19 {
		t.Errorf("in the background: drew %d frames in a second, want ~15-17", bg)
	}
	tt.SetWindowActive(true)
	tt.Advance(time.Second)
	f0 = tt.Stats().Frames
	tt.Advance(time.Second)
	fg := tt.Stats().Frames - f0
	if fg < 28 || fg > 36 {
		t.Errorf("active again: drew %d frames in a second, want ~30-35", fg)
	}
}

// A window that does not show requests no frames for its indicators.
func TestManyHidden(t *testing.T) {
	o := Options{Size: 12, FPS: DefaultFPS}
	var builds int
	tt := many(4, o, &builds)
	tt.Frame()
	tt.SetWindowHidden(true)
	if tt.FrameRequested() {
		t.Error("hidden window still requested a frame")
	}
}

// Indicators under Reduce Motion ask for no frames.
func TestManyReduceMotion(t *testing.T) {
	o := Options{Size: 12, FPS: DefaultFPS}
	var builds int
	tt := many(4, o, &builds)
	tt.SetReduceMotion(true)
	tt.Frame()
	f0 := tt.Stats().Frames
	tt.Advance(time.Second)
	if frames := tt.Stats().Frames - f0; frames > 1 {
		t.Errorf("reduce motion: drew %d frames in a second, want <= 1", frames)
	}
}
