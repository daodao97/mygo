package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Going back with a gesture, in a Router: iOS's swipe from the screen's
// edge, which UIKit's stacks have and native UI draws for itself, and
// Android's predictive back, which the system reports as it goes
// (platform.SurfaceBackGesture). The page shown follows the finger off the
// page before it, which shows beneath; let go past half the way, or
// thrown, it goes back, sliding on from where it was, and otherwise it
// slides back over the page before. Only fingers (touch.go) start one,
// which desktops do not link.

// predictiveReach is how far Android's predictive back takes the page, of
// the gesture's progress: part of the way, as the system's own preview of
// going back.
const predictiveReach = 0.35

// pagePeek is a gesture's page before, under the page shown.
type pagePeek struct {
	v *routeView
	// under is the page before, and shown the page the gesture takes
	// back.
	under, shown *routePage
	// side is +1 left to right, -1 right to left, matching v.slide().
	side float32
	// settle cancels the slide back of a gesture given up.
	settle func()
}

// backRouter returns the Router the Back key goes back in now, nil when
// it goes elsewhere or nowhere: what is open, as a menu or a sheet, takes
// the system's back first.
func (f *fingers) backRouter() *Router {
	e := f.e
	if e.takesKey(KeyEscape) || f.layerTakesBack() {
		return nil
	}
	for i := len(e.shortcuts) - 1; i >= 0; i-- {
		s := e.shortcuts[i]
		if s.key == KeyBack && s.mods == 0 && !e.shortcutHeld(s.at) && s.takes() {
			r, _ := s.router.(*Router)
			return r
		}
	}
	return nil
}

// backRouteView returns the shallowest view whose page going back in r
// replaces, and the entry it goes back to. nil when r cannot go back or
// the entry before shows the same page (as with another query).
func backRouteView(r *Router) (*routeView, *routeEntry) {
	if r == nil || r.at == 0 {
		return nil, nil
	}
	cur, prev := r.entries[r.at], r.entries[r.at-1]
	level := 0
	for level < len(cur.pages) && level < len(prev.pages) && cur.pages[level] == prev.pages[level] {
		level++
	}
	if level >= len(cur.pages) {
		return nil, nil
	}
	for _, v := range r.views {
		if v.level == level && v.shown == cur.pages[level] && v.pages[v.shown] != nil &&
			(v.parent == nil || v.parent.page.id == cur.pages[level-1]) {
			return v, prev
		}
	}
	return nil, nil
}

// backView returns the view whose page a gesture going back moves in r,
// and the entry it goes back to: the shallowest view whose page the entry
// before shows another of. nil where the pages do not slide, the page shown
// prevents its pop, or the entry before is the same page with another query.
func backView(r *Router) (*routeView, *routeEntry) {
	if r == nil || (r.Transition != PageAuto && r.Transition != PageSlide && r.Transition != PageSlideFade) || r.stackMoves {
		return nil, nil
	}
	v, prev := backRouteView(r)
	if v == nil || v.c.e.reduceMotion || r.prevents(r.current()) {
		return nil, nil
	}
	return v, prev
}

// startSwipe starts a gesture going back in the Router the Back key goes
// back in, if its page slides.
func (f *fingers) startSwipe() {
	f.giveUpSwipe()
	if v, prev := backView(f.backRouter()); v != nil {
		v.peekStart(prev)
		f.swipe = v
	}
}

// swipeTo takes the page of the gesture going on x of the way back, from
// 0 to 1.
func (f *fingers) swipeTo(x float32) {
	if v := f.swipe; v != nil && v.peek != nil && v.peek.settle == nil {
		v.peekAt(max(0, min(x, 1)))
	}
}

// giveUpSwipe sends the page of the gesture going on back over the page
// before.
func (f *fingers) giveUpSwipe() {
	if v := f.swipe; v != nil {
		f.swipe = nil
		if v.peek != nil {
			v.peekGiveUp()
		}
	}
}

// backGesture follows Android's predictive back. Letting go goes back
// with the back key, which commits it (routeView.update); or it comes as
// cancelled.
func (f *fingers) backGesture(ev platform.SurfaceEvent) bool {
	switch ev.Text {
	case "started":
		f.startSwipe()
	case "progress":
		f.swipeTo(float32(ev.Scale) * predictiveReach)
	case "cancelled":
		f.giveUpSwipe()
	}
	return true
}

// peekStart shows the page of entry prev under the page shown, for a
// gesture going back: the page shown slides over it, as the gesture
// takes it (peekAt).
func (v *routeView) peekStart(prev *routeEntry) {
	if v.unpeek != nil {
		v.unpeek(true)
	}
	v.done()
	e := v.c.e
	id := v.r.pageAt(prev, v.level)
	under := v.pages[id]
	if under == nil {
		under = v.make(id, prev, false)
	} else {
		under.frame.Hidden(false)
	}
	shown := v.pages[v.shown]
	// The page shown in front, over the one before.
	e.unlink(shown.frame.id)
	e.insert(v.stage.id, shown.frame.id, 0)
	// The page beneath takes neither the pointer nor the focus until it
	// shows. Cache both in temporary layers while the gesture moves them.
	e.inertRoots = append(e.inertRoots, under.frame.id)
	e.setSlideLayer(under.frame.id, true, false)
	e.setSlideLayer(shown.frame.id, true, false)
	upper, lower, _ := v.slide()
	side := float32(1)
	if e.rtlAt(v.stage.id) {
		side = -1
	}
	// Set the slide base styles once; peekAt updates only paint-time poses
	// so every touch move avoids interning throwaway styles or restyling.
	v.still(shown)
	shown.frame.baseResolved(&upper)
	v.still(under)
	under.frame.baseResolved(&lower)
	p := &pagePeek{v: v, under: under, shown: shown, side: side}
	v.peek, v.peekX, v.unpeek = p, 0, p.end
	v.peekAt(0)
}

// peekAt takes the page shown x of the way back, from 0 to 1, the page
// before moving less beneath it.
func (v *routeView) peekAt(x float32) {
	p := v.peek
	e := v.c.e
	v.peekX = x
	if shown := v.pages[v.shown]; shown != nil {
		v.still(shown)
		e.setPeekPose(shown.frame.id, 100*x*p.side)
	}
	v.still(p.under)
	e.setPeekPose(p.under.frame.id, -30*(1-x)*p.side)
}

// setPeekPose updates id's horizontal slide offset (in percent of its width)
// at paint time without interning a style or triggering a restyle.
func (e *engine) setPeekPose(id nodeID, xPercent float32) {
	l := e.liveOf(id)
	if !l.posed {
		l.posed = true
		e.n(id).flags |= flagPosed
		e.overflowUp(id)
	}
	e.setLivePose(id, style.Transform{XPercent: xPercent})
}

// clearPeekPose drops the temporary paint-time pose set by setPeekPose.
func (e *engine) clearPeekPose(id nodeID) {
	if x := e.ext[id]; x != nil && x.motion != nil && x.motion.live != nil {
		x.motion.live = nil
		e.n(id).live = false
	}
}

// still stops what moves page pg: a gesture given up sliding it back.
func (v *routeView) still(pg *routePage) {
	if e := v.c.e; pg.frame.Valid() && e.n(pg.frame.id).flags&flagMoving != 0 {
		e.stopMotion(pg.frame.id)
	}
}

// peekGiveUp slides the page shown back over the page before, which then
// hides.
func (v *routeView) peekGiveUp() {
	e := v.c.e
	upper, lower, at := v.slide()
	x := v.peekX
	v.peekX = 0
	anim := v.r.animation(-1)
	if e.motion == nil {
		e.motion = motionCode{}
	}
	tr := &Transition{Animation: anim, Pose: true}
	move := func(pg *routePage, from, to cstyle) {
		v.still(pg)
		e.clearPeekPose(pg.frame.id)
		pg.frame.baseResolved(&to)
		e.animateWith(pg.frame.id, &from, &to, tr, anim)
	}
	if shown := v.pages[v.shown]; shown != nil {
		move(shown, at(upper, 100*x), upper)
	}
	p := v.peek
	move(p.under, at(lower, -30*(1-x)), at(lower, -30))
	d := anim.Duration
	if d <= 0 {
		d = anim.Spring.SettleTime()
	}
	if p.settle != nil {
		p.settle()
	}
	p.settle = e.settleAfter(d+anim.Delay, func() {
		p.settle = nil
		if v.peek == p {
			p.end(true)
		}
	})
	e.wake()
}

// end ends the gesture: the page before hides and both stand as they did
// before, if reset; else the page before shows, as going back, which
// poses them anew.
func (p *pagePeek) end(reset bool) {
	v := p.v
	e := v.c.e
	if p.settle != nil {
		p.settle()
		p.settle = nil
	}
	if v.peek == p {
		v.peek, v.peekX, v.unpeek = nil, 0, nil
	}
	e.inertRoots = slices.DeleteFunc(e.inertRoots, func(id nodeID) bool { return id == p.under.frame.id })
	for _, pg := range [2]*routePage{p.shown, p.under} {
		if pg.frame.Valid() {
			e.clearPeekPose(pg.frame.id)
		}
	}
	if !reset {
		return
	}
	for _, pg := range [2]*routePage{p.shown, p.under} {
		if !pg.frame.Valid() {
			continue
		}
		v.still(pg)
		e.setSlideLayer(pg.frame.id, false, false)
		pg.frame.baseStyle(pageStyle())
		if pg.id != v.shown {
			pg.frame.Hidden(true)
		}
	}
	if v.stage.Valid() {
		v.stage.baseStyle(pageStyle())
	}
	e.wake()
}

// layerTakesBack reports whether an open layer takes the system's back:
// one Escape closes, above any modal one.
func (f *fingers) layerTakesBack() bool {
	e := f.e
	for i := len(e.layers) - 1; i >= 0; i-- {
		l := e.layers[i]
		if l.flags&layerEscape != 0 && l.dismiss != nil {
			return true
		}
		if l.flags&layerModal != 0 {
			break
		}
	}
	return false
}

// BackGesture is going back in a Router as the app's own gesture goes,
// as UIKit's percent-driven transitions are: the page shown follows the
// gesture off the page before, which shows beneath it as it was left,
// with its state and where it was scrolled (BeginBack).
type BackGesture struct {
	r *Router
	// v is the view whose page moves, nil where the pages do not slide;
	// peek is the gesture's, which ends as it does, or as something else
	// shows another page.
	v    *routeView
	peek *pagePeek
	done bool
}

// BeginBack starts going back as a gesture of the app's own goes, as a
// drag from the window's edge on a desktop's touchscreen or with the
// mouse, or a swipe on Android with three-button navigation: Update takes
// the page shown the gesture's way off the page before, Finish goes back
// one entry from there, and Cancel slides it back, staying. Where the
// pages do not slide (Transition, reduced motion, SystemStack), Update
// moves nothing and Finish goes back all the same; where the page prevents
// its pop (Route.PreventPop), Finish calls its OnPopAttempt instead. It
// returns nil where there is no page before. The swipe from iOS's edge and Android's
// predictive back need none of it.
//
//	var back *ui.BackGesture
//	var from float32
//	edge.OnPointer(func(p ui.PointerEvent) {
//		switch p.Kind {
//		case ui.PointerPress:
//			back, from = router.BeginBack(), p.Window.X
//		case ui.PointerMove:
//			back.Update((p.Window.X - from) / width)
//		case ui.PointerRelease:
//			if p.Window.X-from > width/2 {
//				back.Finish()
//			} else {
//				back.Cancel()
//			}
//		}
//	})
//
// Its methods do nothing on nil, or once it ended.
func (r *Router) BeginBack() *BackGesture {
	r.current()
	if r.at == 0 {
		return nil
	}
	g := &BackGesture{r: r}
	v, prev := backView(r)
	if v == nil {
		return g
	}
	if f, ok := v.c.e.touch.(*fingers); ok && f.swipe != nil {
		// A finger's swipe going on gives way.
		f.swipe = nil
	}
	v.peekStart(prev)
	g.v, g.peek = v, v.peek
	return g
}

// moving reports whether the gesture still moves the page.
func (g *BackGesture) moving() bool {
	return g.v != nil && g.v.peek == g.peek && g.peek.settle == nil
}

// Update takes the page shown progress of the way back, from 0, where it
// is, to 1, off the page before: the gesture's way, right to left too.
func (g *BackGesture) Update(progress float32) {
	if g == nil || g.done || !g.moving() {
		return
	}
	g.v.peekAt(max(0, min(progress, 1)))
	g.v.c.e.wake()
}

// Finish goes back, the page sliding on from where the gesture took it.
func (g *BackGesture) Finish() {
	if g == nil || g.done {
		return
	}
	g.done = true
	if g.v == nil || g.moving() {
		g.r.userBack(1)
	}
}

// Cancel slides the page shown back over the page before, staying.
func (g *BackGesture) Cancel() {
	if g == nil || g.done {
		return
	}
	g.done = true
	if g.moving() {
		g.v.peekGiveUp()
	}
}
