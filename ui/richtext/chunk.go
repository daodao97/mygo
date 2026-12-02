package richtext

import (
	"math"
	"slices"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/bidi"
)

// chunkRunes is how many runes of a long paragraph a window shapes. The
// last visual line of a window may be cut short by its edge, so the next
// window starts at that line and shapes it whole.
const chunkRunes = 1024

// chunk is the whole visual lines of a paragraph from start to end, in
// display rune coordinates (including any active IME composition). y is
// its top in the paragraph's text and h its measured height. Its layout,
// kept only while it is near the view, holds exactly [start, end). starts
// and tops are the display runes and y offsets of its lines.
type chunk struct {
	start, end int
	y, h       float32
	starts     []int
	tops       []float32
	layout     *ui.TextLayout
	units      []int
	clipped    bool
}

type plainState uint8

const (
	plainUnknown plainState = iota
	plainYes
	plainNo
)

// chunked reports whether paragraph p can be laid out in viewport windows.
// Ordinary paragraphs (up to 2*chunkRunes) keep their single layout with no
// overhead; paragraphs with custom span callbacks or strong RTL/BiDi
// reordering stay whole so cross-window reordering remains exact.
func (v *view) chunked(p int) bool {
	para := v.para(p)
	// A table's row lays its cells out side by side, as a whole.
	if para.n <= 2*chunkRunes || v.width <= 0 || v.opts.Spans != nil || para.style.Row != NoRow {
		return false
	}
	if compose, cl := v.composeAt(p); compose != "" && cl >= 0 && textHasDirectional(compose) {
		return false
	}
	pv := &v.paras[p]
	if pv.plain == plainUnknown {
		pv.plain = plainNo
		if !textHasDirectional(v.lineOf(p)) {
			pv.plain = plainYes
		}
	}
	return pv.plain == plainYes
}

// textHasDirectional reports whether s contains any strong right-to-left
// letter or bidirectional control whose reordering may cross a window.
func textHasDirectional(s string) bool {
	for _, r := range s {
		if r >= 0x0590 && directionalRune(r) {
			return true
		}
	}
	return false
}

// hasDirectionalRunes reports whether runes [start, end) of t contain any
// directional rune that requires whole-paragraph BiDi layout.
func hasDirectionalRunes(t Text, start, end int) bool {
	if end <= start {
		return false
	}
	s := rope.TextOf(t.text).Slice(rope.ByteOfRune(t.text, start), rope.ByteOfRune(t.text, end))
	return textHasDirectional(s)
}

// directionalRune reports whether r has a strong right-to-left class or is
// a bidirectional control, whose reordering may cross a window.
func directionalRune(r rune) bool {
	if r == '\u200e' || r == '\u200f' {
		return true
	}
	class, _ := bidi.LookupRune(r)
	return class.Class() == bidi.R || class.Class() == bidi.AL || class.Class() >= bidi.LRO
}

// displayLen returns the length of paragraph p in display runes, including
// any active composition in paragraph p.
func (v *view) displayLen(p int) int {
	n := v.para(p).n
	if compose, cl := v.composeAt(p); compose != "" && cl >= 0 {
		n += utf8.RuneCountInString(compose)
	}
	return n
}

// sliceRunes returns the substring of s spanning runes [from, to).
func sliceRunes(s string, from, to int) string {
	start, end := 0, 0
	for i := 0; i < to && end < len(s); i++ {
		if i == from {
			start = end
		}
		_, size := utf8.DecodeRuneInString(s[end:])
		end += size
	}
	if from >= to {
		return ""
	}
	return s[start:end]
}

// windowSpans returns the spans of display runes [s, e) of paragraph p,
// with compose spliced at display rune cl. Runs outside the window take
// no part in the shape.
func (v *view) windowSpans(p int, para *richPara, s, e int, compose string, cl int) []ui.Span {
	root := v.shown.text
	ps := v.shown.paraStart(p)
	clen := 0
	if compose != "" && cl >= 0 {
		clen = utf8.RuneCountInString(compose)
	}
	var spans []ui.Span
	addDoc := func(docS, docE int) {
		if docS >= docE {
			return
		}
		line := rope.TextOf(root).Slice(rope.ByteOfRune(root, ps+docS), rope.ByteOfRune(root, ps+docE))
		off, at := 0, 0
		add := func(n int, a Attributes) {
			end := off
			for k := 0; k < n && end < len(line); k++ {
				_, size := utf8.DecodeRuneInString(line[end:])
				end += size
			}
			if end > off {
				spans = append(spans, v.look.span(line[off:end], a, para.style))
			}
			off = end
		}
		for _, run := range para.runs {
			a, z := max(at, docS), min(at+run.n, docE)
			if a < z {
				add(z-a, run.a)
			}
			at += run.n
			if at >= docE {
				break
			}
		}
	}
	if clen == 0 {
		addDoc(s, e)
		return spans
	}
	if s < cl {
		addDoc(s, min(e, cl))
	}
	if compS, compE := max(s, cl)-cl, min(e, cl+clen)-cl; compS < compE {
		v.doc.lock()
		typing := v.doc.typingAttributes()
		v.doc.mu.Unlock()
		spans = append(spans, v.look.span(sliceRunes(compose, compS, compE), typing, para.style))
	}
	if e > cl+clen {
		addDoc(max(s, cl+clen)-clen, e-clen)
	}
	return spans
}

// shapeWindow lays out display runes [s, e) of paragraph p. When tailEnd > e,
// real text up to tailEnd is shaped past e (for mid-word breaks where Pango
// inserts a soft-wrap hyphen between adjacent letters) and painted clipped
// at the chunk height. Otherwise, when tail is true (a normal soft wrap
// before paragraph end), a zero-ink inline object wider than the line is
// appended so every text engine treats the window's final line as wrapped
// without painting or clipping any overflow pixels.
func (v *view) shapeWindow(p int, para *richPara, s, e, tailEnd int, compose string, cl int, units []int, indent float32, tail bool) (*ui.TextLayout, []int) {
	left, right := v.insets(para.style)
	// Match whole(): keep the last column for the caret.
	v.look.width = max(v.width-left-right-1, 1)
	spanEnd := e
	if tailEnd > e {
		spanEnd = tailEnd
	}
	spans := v.windowSpans(p, para, s, spanEnd, compose, cl)
	keep := e - s
	units = append(units[:0], 0)
	for _, sp := range spans {
		for _, r := range sp.Text {
			if len(units)-1 >= keep {
				break
			}
			units = append(units, units[len(units)-1]+utf16.RuneLen(r))
		}
		if len(units)-1 >= keep {
			break
		}
	}
	if tailEnd <= e && tail {
		spans = append(spans, ui.Span{
			Text:         string(ObjectReplacement),
			ObjectWidth:  v.look.width + 1,
			ObjectHeight: 1,
		})
	}
	l := ui.ShapeRichTextWith(spans, v.paraFont(para.style), ui.TextShape{Width: v.look.width, Align: para.style.Align, Indent: indent})
	return l, units
}

// composeAt returns the composition and its rune in paragraph p, or -1.
func (v *view) composeAt(p int) (string, int) {
	if v.compose == "" || v.shown.paraAt(v.caret) != p {
		return "", -1
	}
	return v.compose, v.caret - v.shown.paraStart(p)
}

// syncCompose updates paragraph p's chunks when its active composition
// starts, changes, moves or clears.
func (v *view) syncCompose(p int) {
	pv := &v.paras[p]
	compose, cl := v.composeAt(p)
	if cl < 0 {
		compose, cl = "", 0
	}
	if pv.compose == compose && pv.at == cl {
		return
	}
	oldLen := utf8.RuneCountInString(pv.compose)
	newLen := utf8.RuneCountInString(compose)
	oldAt := pv.at
	pv.compose, pv.at = compose, cl
	switch {
	case oldLen == 0:
		v.invalidateChunks(p, cl, cl, cl+newLen)
	case newLen == 0:
		v.invalidateChunks(p, oldAt, oldAt+oldLen, oldAt)
	case oldAt == cl:
		v.invalidateChunks(p, cl, cl+oldLen, cl+newLen)
	default:
		v.invalidateChunks(p, oldAt, oldAt+oldLen, oldAt)
		if len(pv.chunks) > 0 {
			v.invalidateChunks(p, cl, cl, cl+newLen)
		}
	}
}

// isEastAsian reports whether r is in the CJK scripts or fullwidth forms
// where Core Text inserts automatic spacing against adjacent Western text.
func isEastAsian(r rune) bool {
	switch {
	case r < 0x1100:
		return false
	case r <= 0x11FF,
		r >= 0x2E80 && r <= 0xA4CF,
		r >= 0xA960 && r <= 0xA97F,
		r >= 0xAC00 && r <= 0xD7FF,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE30 && r <= 0xFE4F,
		r >= 0xFF00 && r <= 0xFFEF,
		r >= 0x1B000 && r <= 0x1B2FF,
		r >= 0x20000 && r <= 0x3FFFF:
		return true
	}
	return false
}

// safeChunkEdge reports whether ending a window at prev and starting the
// next at next preserves exact Core Text line metrics: it avoids splitting
// an East Asian / Western boundary (which would drop Core Text's 1/8 em
// inter-script spacing on the next line) and avoids ending a window on East
// Asian punctuation (whose trailing half-em Core Text compresses only at
// paragraph end, not on a wrapped line).
func safeChunkEdge(prev, next rune) bool {
	if isEastAsian(prev) && unicode.IsPunct(prev) {
		return false
	}
	if unicode.IsSpace(prev) || unicode.IsSpace(next) {
		return true
	}
	return isEastAsian(prev) == isEastAsian(next)
}

// runeAt returns the display rune at index i in paragraph p, or 0 if out of range.
func (v *view) displayRuneAt(p, i int) rune {
	n := v.displayLen(p)
	if i < 0 || i >= n {
		return 0
	}
	if compose, cl := v.composeAt(p); compose != "" && cl >= 0 {
		clen := utf8.RuneCountInString(compose)
		if i >= cl && i < cl+clen {
			r, _ := utf8.DecodeRuneInString(sliceRunes(compose, i-cl, i-cl+1))
			return r
		}
		if i >= cl+clen {
			i -= clen
		}
	}
	ps := v.shown.paraStart(p)
	root := v.shown.text
	s := rope.TextOf(root).Slice(rope.ByteOfRune(root, ps+i), rope.ByteOfRune(root, ps+i+1))
	r, _ := utf8.DecodeRuneInString(s)
	return r
}

func (v *view) isMidWordEdge(p, at int) bool {
	if at <= 0 || at >= v.displayLen(p) {
		return false
	}
	prev, next := v.displayRuneAt(p, at-1), v.displayRuneAt(p, at)
	return prev != ObjectReplacement && next != ObjectReplacement &&
		!unicode.IsSpace(prev) && !isEastAsian(prev) &&
		!unicode.IsSpace(next) && !isEastAsian(next)
}

func (v *view) safeEdge(p, at int) bool {
	if at <= 0 || at >= v.displayLen(p) {
		return true
	}
	return safeChunkEdge(v.displayRuneAt(p, at-1), v.displayRuneAt(p, at))
}

// find shapes the chunk starting at display rune start before chunk k. It
// joins a following chunk at the first shared visual line, or replaces
// following chunks whose measured lines it overlaps.
func (v *view) find(p, start, k int) {
	pv := &v.paras[p]
	para := v.para(p)
	pv.id, pv.runs, pv.nruns, pv.style = para.id, nil, len(para.runs), para.style
	if len(para.runs) > 0 {
		pv.runs = unsafe.SliceData(para.runs)
	}
	compose, cl := v.composeAt(p)
	n := v.displayLen(p)
	indent := float32(0)
	if start == 0 {
		indent = pv.indent
	}
	size := chunkRunes
	var l *ui.TextLayout
	var units []int
	var ls []ui.TextLine
	var e int
	for {
		e = n
		if n > 2*chunkRunes && start+size*3/2 < n {
			e = start + size
		}
		l, units = v.shapeWindow(p, para, start, e, 0, compose, cl, nil, indent, false)
		ls = l.Lines()
		if e >= n || len(ls) >= 2 {
			break
		}
		// One line filled the window (e.g. a very long unbreakable word or
		// wide viewport): double the window so the line breaks where the
		// whole paragraph breaks it instead of at the window edge.
		size *= 2
	}
	starts, tops := make([]int, len(ls)), make([]float32, len(ls))
	for j, line := range ls {
		starts[j], tops[j] = start+runeOfUnit(units, line.Start), line.Rect.Y
	}
	_, h := l.Size()
	cut := len(ls)
	if e < n && len(ls) > 1 {
		cut = len(ls) - 1
		// Back up past an East Asian / Western boundary so the next window
		// does not lose Core Text's inter-script spacing on its first line.
		for j := cut; j > 0; j-- {
			if starts[j] > start && v.safeEdge(p, starts[j]) {
				cut = j
				break
			}
		}
	}
	for cut > 0 && cut < len(ls) && starts[cut] <= start {
		cut--
	}
	if cut <= 0 || cut >= len(ls) || starts[cut] <= start {
		cut = len(ls)
	}
	for k < len(pv.chunks) {
		next := &pv.chunks[k]
		end := e
		if cut < len(ls) {
			end = starts[cut]
		}
		if next.start >= end {
			break
		}
		joined := false
		for j := 1; j <= min(cut, len(ls)-1); j++ {
			if !v.safeEdge(p, starts[j]) {
				continue
			}
			if m, ok := slices.BinarySearch(next.starts, starts[j]); ok {
				cut = j
				if m > 0 {
					dy := next.tops[m]
					next.start, next.h = next.starts[m], next.h-dy
					next.starts = next.starts[m:]
					next.tops = slices.Clone(next.tops[m:])
					for i := range next.tops {
						next.tops[i] -= dy
					}
					v.dropLayout(pv, next)
				}
				joined = true
				break
			}
		}
		if joined {
			break
		}
		v.dropLayout(pv, next)
		pv.chunks = slices.Delete(pv.chunks, k, k+1)
	}
	c := chunk{start: start, end: e, h: h, starts: starts[:cut], tops: tops[:cut], layout: l, units: units}
	if cut < len(ls) {
		c.end, c.h = starts[cut], tops[cut]
		// Drop the probe layout that held the overflow line; ready() will
		// shape [start, end) cleanly on demand without clipping descenders
		// or double-painting the next window's first line.
		c.layout, c.units = nil, nil
	}
	pv.chunks = slices.Insert(pv.chunks, k, c)
	if len(pv.chunks) == 1 {
		v.laid++
	}
	v.restack(p)
	v.measure(p)
}

// guess returns a display rune near target, after start, to begin a chunk
// at. A space is a likely visual line boundary.
func (v *view) guess(p, start, target int) int {
	g := max(target-chunkRunes/4, start)
	lo := max(g-256, start)
	if lo == start {
		return start
	}
	ps := v.shown.paraStart(p)
	docLo := min(v.global(p, lo)-ps, v.para(p).n)
	docG := min(v.global(p, g)-ps, v.para(p).n)
	if docG <= docLo {
		return g
	}
	s := []rune(v.shown.Slice(ps+docLo, ps+docG).String())
	for i := len(s) - 1; i > 0; i-- {
		if unicode.IsSpace(s[i-1]) && !unicode.IsSpace(s[i]) {
			return v.local(p, ps+docLo+i)
		}
	}
	return g
}

// ready returns chunk k laid out.
func (v *view) ready(p, k int) *chunk {
	pv := &v.paras[p]
	c := &pv.chunks[k]
	if c.layout != nil {
		return c
	}
	para := v.para(p)
	compose, cl := v.composeAt(p)
	indent := float32(0)
	if c.start == 0 {
		indent = pv.indent
	}
	n := v.displayLen(p)
	tail := c.end < n
	tailEnd := 0
	if tail && v.isMidWordEdge(p, c.end) {
		tailEnd = min(c.end+16, n)
	}
	l, units := v.shapeWindow(p, para, c.start, c.end, tailEnd, compose, cl, c.units, indent, tail)
	c.layout, c.units, c.clipped = l, units, tailEnd > c.end
	return c
}

// restack sets the tops of a paragraph's chunks. Unmeasured runes
// between windows take the average height per rune of those measured.
func (v *view) restack(p int) {
	pv := &v.paras[p]
	var h float32
	runes := 0
	for _, c := range pv.chunks {
		h += c.h
		runes += c.end - c.start
	}
	pv.perRune = h / float32(max(runes, 1))
	y, at := float32(0), 0
	for i := range pv.chunks {
		c := &pv.chunks[i]
		y += float32(c.start-at) * pv.perRune
		c.y = y
		y, at = y+c.h, c.end
	}
}

// measure sets a paragraph's height: measured windows plus unmeasured
// runes after the last window at the average height per rune.
func (v *view) measure(p int) {
	pv := &v.paras[p]
	para := v.para(p)
	last := &pv.chunks[len(pv.chunks)-1]
	h := last.y + last.h + float32(max(v.displayLen(p)-last.end, 0))*pv.perRune
	above, below := v.space(p, para.style)
	v.setHeight(p, h+above+below, above+below)
}

// setHeight records a paragraph's measured height in the height sum.
func (v *view) setHeight(p int, h, space float32) {
	pv := &v.paras[p]
	was := pv.h
	if was > 0 {
		v.hs.add(p, float64(h-was), 0)
	} else {
		v.hs.add(p, float64(h), -1)
	}
	pv.h, pv.space = h, space
}

// dropLayout drops one chunk's layout, keeping its lines and height.
func (v *view) dropLayout(pv *paraView, c *chunk) {
	if c.layout != nil {
		c.layout, c.units = nil, nil
	}
}

// forgetChunks forgets a paragraph's windows, keeping its measured height.
func (v *view) forgetChunks(pv *paraView) {
	if len(pv.chunks) > 0 {
		v.laid--
	}
	pv.chunks = nil
}

// chunkOf returns the chunk holding display rune l, with affinity
// resolving the edge between two chunks, finding windows in gaps as needed.
func (v *view) chunkOf(p, l int, affinity ui.TextAffinity) int {
	pv := &v.paras[p]
	n := v.displayLen(p)
	t := min(max(l, 0), n)
	for range n/chunkRunes + 8 {
		k, found := slices.BinarySearchFunc(pv.chunks, t, func(c chunk, t int) int { return c.start - t })
		if !found {
			k--
		}
		if k >= 0 {
			c := &pv.chunks[k]
			if t < c.end || c.end == n {
				if found && t > 0 && affinity == ui.TextUpstream {
					if k > 0 && pv.chunks[k-1].end == t {
						return k - 1
					}
					return v.chunkOf(p, t-1, ui.TextDownstream)
				}
				return k
			}
		}
		from := 0
		if k >= 0 {
			from = pv.chunks[k].end
		}
		if from >= n {
			return max(k, 0)
		}
		if t-from < 2*chunkRunes {
			v.find(p, from, k+1)
		} else {
			v.find(p, v.guess(p, from, t), k+1)
		}
	}
	return len(pv.chunks) - 1
}

// chunkAtY returns the chunk at y down a paragraph's text, finding
// windows in estimated gaps as needed.
func (v *view) chunkAtY(p int, y float32) int {
	pv := &v.paras[p]
	n := v.displayLen(p)
	for range 64 {
		k := v.chunkIndexAtY(pv, y)
		if k < len(pv.chunks) && pv.chunks[k].y <= y {
			return k
		}
		from, top := 0, float32(0)
		if k > 0 {
			from, top = pv.chunks[k-1].end, pv.chunks[k-1].y+pv.chunks[k-1].h
		}
		if from >= n {
			return len(pv.chunks) - 1
		}
		to := n
		if k < len(pv.chunks) {
			to = max(pv.chunks[k].start, from+1)
		}
		t := from + int((y-top)/max(pv.perRune, 1e-3))
		v.chunkOf(p, min(max(t, from), to-1), ui.TextDownstream)
	}
	return min(v.chunkIndexAtY(pv, y), len(pv.chunks)-1)
}

func (v *view) chunkIndexAtY(pv *paraView, y float32) int {
	k, _ := slices.BinarySearchFunc(pv.chunks, y, func(c chunk, y float32) int {
		if c.y+c.h <= y {
			return -1
		}
		return 1
	})
	return k
}

// at returns the layout holding display rune l of paragraph p, l in that
// layout, and its y in the paragraph's text.
func (v *view) at(p, l int, affinity ui.TextAffinity) (paraText, []int, int, float32) {
	pv := v.paraLayout(p)
	if len(pv.chunks) == 0 {
		local := min(max(l, 0), len(pv.units)-1)
		return pv.layout, pv.units, local, 0
	}
	k := v.chunkOf(p, l, affinity)
	c := v.ready(p, k)
	cl := min(max(l-c.start, 0), len(c.units)-1)
	return plainText{c.layout}, c.units, cl, c.y
}

// graphemeAt returns the paragraph layout holding display rune l, l in it,
// and the display rune of the paragraph the layout starts at.
func (v *view) graphemeAt(p, l int, affinity ui.TextAffinity) (paraText, []int, int, int) {
	pv := v.paraLayout(p)
	if len(pv.chunks) == 0 {
		local := min(max(l, 0), len(pv.units)-1)
		return pv.layout, pv.units, local, 0
	}
	k := v.chunkOf(p, l, affinity)
	c := v.ready(p, k)
	cl := min(max(l-c.start, 0), len(c.units)-1)
	return plainText{c.layout}, c.units, cl, c.start
}

// selectionRects returns the selection rectangles of display runes [a, z)
// of paragraph p, relative to the paragraph's layout origin, split at
// window boundaries.
func (v *view) selectionRects(p, a, z int) []ui.Rect {
	pv := v.paraLayout(p)
	end := v.displayLen(p)
	a, z = min(max(a, 0), end), min(max(z, a), end)
	if len(pv.chunks) == 0 {
		a, z = min(a, len(pv.units)-1), min(z, len(pv.units)-1)
		return pv.layout.SelectionRects(ui.TextInputRange{Start: pv.units[a], End: pv.units[z]})
	}
	var out []ui.Rect
	for at := a; at < z; {
		k := v.chunkOf(p, at, ui.TextDownstream)
		c := v.ready(p, k)
		from := min(max(at-c.start, 0), len(c.units)-1)
		to := min(max(min(z, c.end)-c.start, 0), min(len(c.units)-1, c.end-c.start))
		if from < to {
			rects := c.layout.SelectionRects(ui.TextInputRange{Start: c.units[from], End: c.units[to]})
			out = append(out, offsetRects(rects, 0, float64(c.y))...)
		}
		if c.end <= at {
			break
		}
		at = c.end
	}
	return out
}

// selectionRectsIn returns the selection rectangles of display runes [a, z)
// of paragraph p that fall within paragraph-local vertical band [loY, hiY],
// avoiding shaping off-screen windows during painting.
func (v *view) selectionRectsIn(p, a, z int, loY, hiY float32) []ui.Rect {
	pv := v.paraLayout(p)
	end := v.displayLen(p)
	a, z = min(max(a, 0), end), min(max(z, a), end)
	if len(pv.chunks) == 0 {
		a, z = min(a, len(pv.units)-1), min(z, len(pv.units)-1)
		return pv.layout.SelectionRects(ui.TextInputRange{Start: pv.units[a], End: pv.units[z]})
	}
	var out []ui.Rect
	for k := range pv.chunks {
		c := &pv.chunks[k]
		if c.y+c.h < loY || c.y > hiY {
			continue
		}
		if c.end <= a || c.start >= z {
			continue
		}
		ready := v.ready(p, k)
		from := min(max(a-c.start, 0), len(ready.units)-1)
		to := min(max(min(z, c.end)-c.start, 0), min(len(ready.units)-1, c.end-c.start))
		if from >= to {
			continue
		}
		rects := ready.layout.SelectionRects(ui.TextInputRange{Start: ready.units[from], End: ready.units[to]})
		out = append(out, offsetRects(rects, 0, float64(c.y))...)
	}
	return out
}

func offsetRects(in []ui.Rect, x float32, y float64) []ui.Rect {
	out := make([]ui.Rect, len(in))
	for i, r := range in {
		out[i] = ui.Rect{X: x + r.X, Y: float32(y) + r.Y, W: r.W, H: r.H}
	}
	return out
}

// inlineObject is an attachment of a paragraph in layout coordinates,
// with the display rune its layout holds it at.
type inlineObject struct {
	at   int
	rect ui.Rect
}

// objects returns the inline objects of paragraph p, relative to the
// paragraph's layout origin, with the display rune their layout holds them at.
func (v *view) objects(p int) []inlineObject {
	pv := v.paraLayout(p)
	var out []inlineObject
	add := func(l paraText, units []int, start int, y float32) {
		for _, o := range l.Objects() {
			out = append(out, inlineObject{start + runeOfUnit(units, o.Index), ui.Rect{X: o.Rect.X, Y: y + o.Rect.Y, W: o.Rect.W, H: o.Rect.H}})
		}
	}
	if len(pv.chunks) == 0 {
		add(pv.layout, pv.units, 0, 0)
		return out
	}
	for k := range pv.chunks {
		c := &pv.chunks[k]
		if c.layout == nil {
			continue
		}
		limit := c.end - c.start
		for _, o := range c.layout.Objects() {
			at := runeOfUnit(c.units, o.Index)
			if o.Index >= c.units[len(c.units)-1] || at >= limit {
				continue
			}
			out = append(out, inlineObject{c.start + at, ui.Rect{
				X: o.Rect.X, Y: c.y + o.Rect.Y,
				W: o.Rect.W, H: o.Rect.H,
			}})
		}
	}
	return out
}

// firstCaret returns the caret of the first rune of paragraph p, in its
// layout, for list markers.
func (v *view) firstCaret(p int) ui.Rect {
	pv := v.paraLayout(p)
	if len(pv.chunks) == 0 {
		return pv.layout.CaretAt(ui.TextCaretPosition{})
	}
	return v.ready(p, 0).layout.CaretAt(ui.TextCaretPosition{})
}

// lastCaret returns the caret at the end of paragraph p, relative to its
// layout origin, as the newline's selection mark needs it.
func (v *view) lastCaret(p int) (x, y, h float32) {
	pv := v.paraLayout(p)
	if len(pv.chunks) == 0 {
		r := pv.layout.CaretAt(ui.TextCaretPosition{Index: pv.units[len(pv.units)-1], Affinity: ui.TextUpstream})
		return r.X, r.Y, r.H
	}
	k := v.chunkOf(p, v.displayLen(p), ui.TextUpstream)
	c := v.ready(p, k)
	r := c.layout.CaretAt(ui.TextCaretPosition{Index: c.units[len(c.units)-1], Affinity: ui.TextUpstream})
	return r.X, c.y + r.Y, r.H
}

// caretAt returns the caret before rune i, extra runes into a composition
// there, in the content: its x, top and height.
func (v *view) caretAt(i, extra int, affinity ui.TextAffinity) (x float32, y float64, h float32) {
	p := v.shown.paraAt(i)
	layout, units, l, cy := v.at(p, v.local(p, i)+extra, affinity)
	r := layout.CaretAt(ui.TextCaretPosition{Index: units[l], Affinity: affinity})
	ox, oy := v.origin(p)
	return ox + r.X, oy + float64(cy+r.Y), r.H
}

// layoutPositionAt returns the paragraph closest to (x, y) in the content
// and the display rune of its layout there; p is -1 past the paragraphs.
func (v *view) layoutPositionAt(x float32, y float64) (p, l int, aff ui.TextAffinity) {
	n := len(v.paras)
	y = max(y, 0)
	p = v.hs.at(y)
	for range n {
		pv := v.paraLayout(p)
		top := v.hs.top(p)
		switch {
		case y < top && p > 0:
			p--
		case y >= top+float64(pv.h) && p < n-1:
			p++
		default:
			ox, oy := v.origin(p)
			if len(pv.chunks) == 0 {
				pos := pv.layout.PositionAt(ui.Point{X: x - ox, Y: float32(y - oy)})
				return p, pv.runeOfUnit(pos.Index), pos.Affinity
			}
			py := float32(y - oy)
			k := v.chunkAtY(p, py)
			c := v.ready(p, k)
			pos := c.layout.PositionAt(ui.Point{X: x - ox, Y: py - c.y})
			if last := c.units[len(c.units)-1]; pos.Index >= last && c.end < v.displayLen(p) {
				pos.Index, pos.Affinity = last, ui.TextUpstream
			}
			return p, c.start + runeOfUnit(c.units, pos.Index), pos.Affinity
		}
	}
	return -1, 0, ui.TextUpstream
}

// lineEdges returns the edges of the visual line holding rune i.
func (v *view) lineEdges(i int) (int, int) {
	p := v.shown.paraAt(i)
	layout, units, cl, start := v.graphemeAt(p, min(v.local(p, i), max(v.displayLen(p), 0)), v.affinity)
	r := layout.CaretAt(ui.TextCaretPosition{Index: units[cl], Affinity: v.affinity})
	mid := r.Y + r.H/2
	lo, hi := float32(-1e6), float32(1e6)
	if t, ok := layout.(*rowText); ok {
		// The line's edges in its cell, not the row's.
		k := t.cellAtUnit(units[cl])
		lo, hi = t.edges[min(k, len(t.edges)-1)]+1, t.edges[min(k+1, len(t.edges)-1)]-1
	}
	a := layout.PositionAt(ui.Point{X: lo, Y: mid})
	z := layout.PositionAt(ui.Point{X: hi, Y: mid})
	s, e := start+runeOfUnit(units, a.Index), start+runeOfUnit(units, z.Index)
	return v.global(p, min(s, e)), v.global(p, max(s, e))
}

// invalidateChunks drops the window holding display rune start, its
// immediate predecessor (whose last line may pull text up), and any window
// overlapping [start, oldEnd]; downstream windows shift without reshaping.
func (v *view) invalidateChunks(p, start, oldEnd, newEnd int) {
	pv := &v.paras[p]
	if len(pv.chunks) == 0 {
		return
	}
	d := newEnd - oldEnd
	k, found := slices.BinarySearchFunc(pv.chunks, start, func(c chunk, t int) int { return c.start - t })
	if !found {
		k--
	}
	keep := max(k-1, 0)
	out := pv.chunks[:keep]
	for _, window := range pv.chunks[keep:] {
		if window.start <= oldEnd || window.start <= start {
			v.dropLayout(pv, &window)
			continue
		}
		window.start, window.end = window.start+d, window.end+d
		window.starts = slices.Clone(window.starts)
		for i := range window.starts {
			window.starts[i] += d
		}
		out = append(out, window)
	}
	pv.chunks = out
	if len(out) > 0 {
		v.restack(p)
		v.measure(p)
	} else {
		v.forgetChunks(pv)
	}
}

// editChunks takes an in-paragraph edit of a long chunked paragraph: the
// window it is in and the one before go, and those after shift without
// reshaping.
func (v *view) editChunks(c change) {
	if c.oldEnd < c.start || c.newEnd < c.start {
		return
	}
	pa := v.shown.paraAt(c.start)
	if pa != v.shown.paraAt(c.newEnd) || len(v.paras[pa].chunks) == 0 {
		return
	}
	pv := &v.paras[pa]
	para := v.para(pa)
	if pv.compose != "" {
		oldLen := utf8.RuneCountInString(pv.compose)
		oldAt := pv.at
		pv.compose, pv.at = "", 0
		v.invalidateChunks(pa, oldAt, oldAt+oldLen, oldAt)
	}
	pv.id, pv.runs, pv.nruns, pv.style = para.id, nil, len(para.runs), para.style
	if len(para.runs) > 0 {
		pv.runs = unsafe.SliceData(para.runs)
	}
	if len(pv.chunks) == 0 {
		return
	}
	ps := v.shown.paraStart(pa)
	v.invalidateChunks(pa, c.start-ps, c.oldEnd-ps, c.newEnd-ps)
}

// cover finds the windows of the paragraphs in view, h high.
func (v *view) cover(h float32) {
	for p := v.first; p <= v.last && p < len(v.paras); p++ {
		pv := &v.paras[p]
		if len(pv.chunks) == 0 {
			continue
		}
		_, oy := v.origin(p)
		top, bottom := float32(v.scroll-oy), float32(v.scroll+float64(h)-oy)
		n := v.displayLen(p)
		for y := max(top, 0); y < bottom; {
			k := v.chunkAtY(p, y)
			c := &pv.chunks[k]
			if c.end >= n || c.y+c.h <= y {
				break
			}
			y = c.y + c.h
		}
	}
}

// pinAtTop remembers the window at the top of a long paragraph, so the
// line under it stays there as windows found nearby settle.
func (v *view) pinAtTop() {
	v.pin = scrollPin{}
	if v.anchor >= len(v.paras) || len(v.paras[v.anchor].chunks) == 0 {
		return
	}
	pv := &v.paras[v.anchor]
	_, oy := v.origin(v.anchor)
	y := float32(v.scroll - oy)
	for _, c := range pv.chunks {
		if c.y <= y && y < c.y+c.h {
			v.pin = scrollPin{start: c.start, offset: y - c.y, ok: true}
			return
		}
	}
}

// repin follows the window remembered at the top of the view.
func (v *view) repin() bool {
	if !v.pin.ok || v.anchor >= len(v.paras) {
		return false
	}
	pv := &v.paras[v.anchor]
	k, found := slices.BinarySearchFunc(pv.chunks, v.pin.start, func(c chunk, start int) int { return c.start - start })
	if !found {
		return false
	}
	_, oy := v.origin(v.anchor)
	want := oy + float64(pv.chunks[k].y+v.pin.offset)
	if math.Abs(want-v.scroll) <= 0.01 {
		return false
	}
	v.setScroll(want)
	return true
}

// trim keeps only the layouts of windows near the painter's clip, while
// their whole visual lines and heights stay for every window.
func (v *view) trim() {
	for p := v.first; p <= v.last && p < len(v.paras); p++ {
		pv := &v.paras[p]
		if len(pv.chunks) == 0 {
			continue
		}
		_, oy := v.origin(p)
		lo, hi := float32(v.scroll-oy)-2*v.viewH, float32(v.scroll-oy)+3*v.viewH
		for k := range pv.chunks {
			c := &pv.chunks[k]
			if c.y+c.h < lo || c.y > hi {
				v.dropLayout(pv, c)
			} else {
				v.ready(p, k)
			}
		}
	}
}

// runeOfUnit returns the rune of a layout at UTF-16 unit u.
func runeOfUnit(units []int, u int) int {
	i, found := slices.BinarySearch(units, u)
	if !found && i > 0 {
		i--
	}
	return min(i, len(units)-1)
}
