package ui

import (
	"slices"
	"time"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// Startup shows an application-defined startup view until the first frame
// has been presented and Ready is true, then shows its content.
// Ready may be a bool, func() bool, *Signal[bool], *Memo[bool], or
// Reader[bool]. The transition is one-shot and kept separately for each
// window.
type Startup struct {
	// Ready reports application readiness. Once the transition has started,
	// becoming false does not replay the startup view.
	Ready any
	// Duration is the crossfade duration; zero uses 200ms.
	Duration time.Duration
	// SkipTransition switches directly to content when ready, without a
	// timed crossfade. It still waits for first-frame presentation and Ready.
	SkipTransition bool
	// Ease defaults to EaseInOut. Reduce Motion always switches immediately,
	// including when enabled in the middle of the transition.
	Ease Easing
}

func (s *Startup) isReady() bool {
	switch v := s.Ready.(type) {
	case bool:
		return v
	case func() bool:
		if v == nil {
			return false
		}
		return v()
	case *Signal[bool]:
		if v == nil {
			return false
		}
		return v.Get()
	case *Memo[bool]:
		if v == nil {
			return false
		}
		return v.Get()
	case Reader[bool]:
		if v == nil {
			return false
		}
		return v.Get()
	default:
		return false
	}
}

// View builds splash until startup is ready, then shows content, crossfading
// unless SkipTransition is set. Both builders use ordinary UI components and
// inherit the current theme. Content is inert until the transition completes,
// including its keyboard shortcuts and accessibility actions. The returned box
// fills its parent.
func (s *Startup) View(splash, content func()) Element {
	if s.Duration < 0 {
		panic("ui.Startup: Duration must not be negative")
	}
	c := cur()
	e := c.e
	duration, ease := s.Duration, s.Ease
	if duration == 0 {
		duration = 200 * time.Millisecond
	}
	if ease == nil {
		ease = EaseInOut
	}

	presented := NewSignal(false).OwnedWrite()
	started := NewSignal(false).OwnedWrite()
	finished := NewSignal(false).OwnedWrite()
	opacity := NewAnimated(1, Animation{Duration: duration, Ease: ease})

	if ffh, ok := e.host.(firstFrameHost); ok {
		if ffh.firstFramePresented(func() {
			e.handle(func() { presented.Set(true) })
		}) {
			presented.Set(true)
		}
	} else {
		presented.Set(true)
	}

	Effect(func() {
		ready := s.isReady()
		shown := presented.Get()
		if !started.Peek() && ready && shown {
			started.Set(true)
			if s.SkipTransition || e.reduceMotion {
				opacity.Jump(0)
				finished.Set(true)
			} else {
				opacity.Animate(0, Animation{Duration: duration, Ease: ease})
			}
		}
	})
	Effect(func() {
		if !started.Get() || finished.Peek() {
			return
		}
		reduce := c.Preferences().ReduceMotion
		v := opacity.Get()
		if reduce || v <= 0 {
			if v != 0 {
				opacity.Jump(0)
			}
			finished.Set(true)
		}
	})

	fillOverlay := style.Of(
		style.Position(style.Absolute),
		style.Top(0), style.Left(0),
		style.Width(style.Fill), style.Height(style.Fill),
	)

	stage := Box().Style(style.Width(style.Fill), style.Height(style.Fill))
	stage.Children(func() {
		Show(started, func() {
			col := Column().Style(
				fillOverlay,
				style.Opacity(func() float64 { return 1 - float64(opacity.Get()) }),
			).Disabled(func() bool { return !finished.Get() })
			id := col.id
			Effect(func() {
				done := finished.Get()
				has := slices.Contains(e.inertRoots, id)
				if !done && !has {
					e.inertRoots = append(e.inertRoots, id)
				} else if done && has {
					e.inertRoots = slices.DeleteFunc(e.inertRoots, func(x nodeID) bool { return x == id })
				}
			})
			reactive.OnCleanup(func() {
				e.inertRoots = slices.DeleteFunc(e.inertRoots, func(x nodeID) bool { return x == id })
			})
			col.Children(content)
		})
		Show(func() bool { return !finished.Get() }, func() {
			Column().Style(
				fillOverlay,
				style.Opacity(func() float64 { return float64(opacity.Get()) }),
			).Children(splash)
		})
	})
	return stage
}
