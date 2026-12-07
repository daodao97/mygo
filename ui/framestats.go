package ui

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/internal/pacing"
)

// Frame statistics: with MYGO_FRAME_STATS set, the engine logs each frame
// slower than a threshold, with how long each part took, which path drew
// it, what the process allocated meanwhile and whether the garbage
// collector ran. Unset, frames measure nothing. With MYGO_UNCAPPED set
// too, frames wait for no refresh, so a frame's present is its own work,
// and the engine logs once a second how many frames came: the rate a scene
// draws at, which the display's no longer hides.

// frameStatsThreshold is how long a frame takes before it is logged, from
// MYGO_FRAME_STATS: 1 (or true, on) logs those over 8 ms, another number
// those over that many milliseconds, and all every frame. frameStatsOn
// tells whether it is set.
var frameStatsThreshold, frameStatsOn = frameStatsSetting(os.Getenv("MYGO_FRAME_STATS"))

// SetFrameStats turns the per-frame log on or off at run time, and sets the
// threshold in milliseconds below which a frame is not logged (0 logs every
// frame). An app on Android has no environment of its own — the shell's does
// not reach it — so the switch the environment reads at start-up is useless
// there, and this is how an Android build turns measurement on.
//
// It is safe to call before the first frame and does nothing after that:
// the stats are read on the first frame's begin, so the switch has to be
// set before the app runs.
func SetFrameStats(threshold time.Duration) {
	frameStatsThreshold, frameStatsOn = threshold, true
}

// frameLog writes the log of a frame; tests replace it.
var frameLog = log.Print

func frameStatsSetting(v string) (threshold time.Duration, on bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "0", "false", "off", "no":
		return 0, false
	case "1", "true", "on", "yes":
		return 8 * time.Millisecond, true
	case "all":
		return 0, true
	}
	ms, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || ms < 0 {
		log.Printf("mygo: MYGO_FRAME_STATS=%q is not a number of milliseconds: logging frames over 8 ms", v)
		return 8 * time.Millisecond, true
	}
	return time.Duration(ms * float64(time.Millisecond)), true
}

// The parts of a frame.
const (
	phaseAnimate = iota // frame loops, transitions and drawings painted again
	phaseLayout
	phasePaint
	phasePresent
	phases
)

// frameStats measures a frame for MYGO_FRAME_STATS.
type frameStats struct {
	threshold   time.Duration
	start, last time.Time
	laps        [phases]time.Duration
	// mem is the runtime's counters, before the frame and as it ends:
	// read only while MYGO_FRAME_STATS is set, as reading them stops the
	// world for a moment (runtime/metrics, which does not, would grow
	// every app by its table of descriptions).
	before, after runtime.MemStats
	layouts       uint64 // the text system's, before the frame
	counts        Stats  // the engine's, before the frame
	// bindings is how many bindings had run as the last frame ended.
	bindings int
	// rateFrom is when the frames counted for the rate began (rate),
	// rateFrames how many ended since, the last at rateLast.
	rateFrom, rateLast time.Time
	rateFrames         int
}

// rateGap is a pause between frames that starts the count of the frame
// rate anew: the time a window idled tells nothing of how fast it draws.
const rateGap = 250 * time.Millisecond

func newFrameStats(threshold time.Duration) *frameStats {
	return &frameStats{threshold: threshold}
}

// begin starts measuring a frame. The methods of a nil frameStats do
// nothing, as frames go while MYGO_FRAME_STATS is unset.
func (f *frameStats) begin(e *engine) {
	if f == nil {
		return
	}
	runtime.ReadMemStats(&f.before)
	f.layouts, f.counts = e.text.LayoutsMade(), e.stats
	f.laps = [phases]time.Duration{}
	f.start = time.Now()
	f.last = f.start
}

// lap ends a part of the frame.
func (f *frameStats) lap(phase int) {
	if f == nil {
		return
	}
	now := time.Now()
	f.laps[phase] += now.Sub(f.last)
	f.last = now
}

// end logs the frame if it took longer than the threshold.
func (f *frameStats) end(e *engine) {
	if f == nil {
		return
	}
	end := time.Now()
	total := end.Sub(f.start)
	c := e.stats
	bindings := c.Bindings - f.bindings
	f.bindings = c.Bindings
	if pacing.Uncapped {
		f.rate(f.start, end)
	}
	// The last frame's parts, kept for a display to show: a readout that
	// wants to say WHERE a frame's time goes cannot read a log (writing one
	// costs what it measures — a log.Print is several milliseconds), and
	// the frame's own numbers are gone by the time the next one starts.
	lastLaps = f.laps
	lastTotal = total
	if total < f.threshold {
		return
	}
	runtime.ReadMemStats(&f.after)
	m, n := &f.before, &f.after
	ms := func(t time.Duration) string { return strconv.FormatFloat(t.Seconds()*1000, 'f', 1, 64) }
	other := total
	for _, t := range f.laps {
		other -= t
	}
	path := "not shown"
	if p, ok := e.host.(interface{ framePath() string }); ok {
		if fp := p.framePath(); fp != "" {
			path = fp
		}
	}
	if pacing.Uncapped {
		// Its present waited for no refresh.
		path += ", uncapped"
	}
	gc := "no GC"
	if n.NumGC > m.NumGC {
		gc = fmt.Sprintf("GC: %d cycles ended", n.NumGC-m.NumGC)
	}
	frameLog(fmt.Sprintf("mygo: frame %d took %s ms: animation %s, layout %s (%d measured, %d arranged, %d shaped), paint %s (%d painted, %d reused, %d moved), present %s (%s), other %s; %d bindings ran since the frame before; meanwhile the process made %d allocations, %.1f KB, %d text layouts; %s",
		c.Frames, ms(total), ms(f.laps[phaseAnimate]),
		ms(f.laps[phaseLayout]), c.Measured-f.counts.Measured, c.Arranged-f.counts.Arranged, c.Shaped-f.counts.Shaped,
		ms(f.laps[phasePaint]), c.Painted-f.counts.Painted, c.Reused-f.counts.Reused, c.Moved-f.counts.Moved,
		ms(f.laps[phasePresent]), path, ms(other), bindings,
		n.Mallocs-m.Mallocs, float64(n.TotalAlloc-m.TotalAlloc)/1024, e.text.LayoutsMade()-f.layouts, gc))
}

// PhaseReading is the parts of the last frame that was measured, and how
// long it took in all. A display can show them (the lab's HUD does) — the
// frame's own numbers are overwritten by the next frame, and a log is not a
// place to read them from: measuring by printing costs more than what it
// measures.
type PhaseReading struct {
	Build, Layout, Paint, Present, Other time.Duration
	Total                                time.Duration
	Valid                                bool
}

// FramePhases returns the parts of the last measured frame.
func FramePhases() PhaseReading {
	r := PhaseReading{Build: lastLaps[phaseAnimate], Layout: lastLaps[phaseLayout],
		Paint: lastLaps[phasePaint], Present: lastLaps[phasePresent], Total: lastTotal}
	r.Other = r.Total - r.Build - r.Layout - r.Paint - r.Present
	r.Valid = r.Total > 0
	return r
}

// lastLaps and lastTotal are the parts of the last frame measured (end),
// written by the pump goroutine and read by a display on it too.
var (
	lastLaps  [phases]time.Duration
	lastTotal time.Duration
)

// rate counts a frame that ran from start to end while frames are uncapped
// (MYGO_UNCAPPED), and once they followed each other for a second, logs how
// many came a second and counts anew: the frame rate, which the display's
// refreshes no longer cap, tells how much of a refresh a scene leaves. A
// pause longer than rateGap starts the count anew, and so does a frame
// that took longer, as one that waited on the system, which the frame's
// own line tells: counted, it would have the second it ends in log a few
// frames a second, as if the frames after it still came that slowly.
func (f *frameStats) rate(start, end time.Time) {
	if end.Sub(start) > rateGap {
		f.rateFrom, f.rateFrames, f.rateLast = end, 0, end
		return
	}
	if f.rateFrom.IsZero() || start.Sub(f.rateLast) > rateGap {
		f.rateFrom, f.rateFrames = start, 0
	}
	f.rateFrames++
	f.rateLast = end
	if d := end.Sub(f.rateFrom); d >= time.Second {
		frameLog(fmt.Sprintf("mygo: %.0f frames a second, uncapped: %.2f ms a frame", float64(f.rateFrames)/d.Seconds(), d.Seconds()*1000/float64(f.rateFrames)))
		f.rateFrom, f.rateFrames = end, 0
	}
}
