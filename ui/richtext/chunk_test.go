package richtext

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/ui"
)

// englishProse returns a long English paragraph of at least n runes.
func englishProse(n int) string {
	const sample = "The quick brown fox jumps over the lazy dog, and a long paragraph of real English prose wraps cleanly across visual lines with punctuation, numbers like 12345, and \"quoted phrases\"—without losing alignment. "
	var b strings.Builder
	b.Grow(n + len(sample))
	for utf8.RuneCountInString(b.String()) < n {
		b.WriteString(sample)
	}
	return sliceRunes(b.String(), 0, n)
}

// chineseProse returns a long Chinese paragraph of at least n runes.
func chineseProse(n int) string {
	const sample = "这是一段用于测试超长段落视口分片排版的真实中文散文内容，包含常见标点符号、长短句切分以及连续汉字换行边界，确保与整段排版完全一致。"
	var b strings.Builder
	for utf8.RuneCountInString(b.String()) < n {
		b.WriteString(sample)
	}
	return sliceRunes(b.String(), 0, n)
}

// mixedCJKProse returns a long Chinese+English mixed paragraph including
// Han characters directly adjacent to Latin words (no separating space).
func mixedCJKProse(n int) string {
	const sample = "中文排版遇上EnglishWord和CoreText12345混排时，行首行尾的中英间距与断行位置必须保持一致，再加一段普通说明文字TestingMixedBoundary。"
	var b strings.Builder
	for utf8.RuneCountInString(b.String()) < n {
		b.WriteString(sample)
	}
	return sliceRunes(b.String(), 0, n)
}

// richParagraph returns a long paragraph with bold, italic, code, link,
// astral emoji and inline attachment runs, as a real document has.
func richParagraph(n int) Text {
	bold := Attributes{Weight: 700}
	italic := Attributes{Italic: true}
	code := Attributes{Code: true}
	link := Attributes{Link: "https://example.com"}
	attachment := &Attachment{Name: "picture", Width: 12, Height: 12}
	runs := make([]Run, 0, n*9)
	for range n {
		runs = append(runs,
			Run{Text: "This sentence has "},
			Run{Text: "bold words", Attributes: bold},
			Run{Text: ", an "},
			Run{Text: "italic phrase", Attributes: italic},
			Run{Text: ", "},
			Run{Text: "inline_code()", Attributes: code},
			Run{Text: ", a "},
			Run{Text: "link", Attributes: link},
			Run{Text: " and 😀 in one long line. "},
			Run{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: attachment}},
		)
	}
	return TextOf(Paragraph{Runs: runs})
}

func chunkTesterWith(t *testing.T, text Text, opts ...EditorOptions) (*ui.Tester, *view) {
	t.Helper()
	doc := NewDocument(text)
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc, opts...).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	return tt, v
}

func chunkTester(t *testing.T, text Text) (*ui.Tester, *view) {
	return chunkTesterWith(t, text)
}

func chunkedTesterWith(t *testing.T, text Text, opts ...EditorOptions) (*ui.Tester, *view) {
	t.Helper()
	tt, v := chunkTesterWith(t, text, opts...)
	if !v.chunked(0) {
		t.Fatal("eligible paragraph did not use windows")
	}
	v.paraLayout(0)
	if len(v.paras[0].chunks) == 0 {
		t.Fatal("eligible paragraph has no windows")
	}
	v.chunkOf(0, v.displayLen(0), ui.TextDownstream)
	return tt, v
}

func chunkedTester(t *testing.T, text Text) (*ui.Tester, *view) {
	return chunkedTesterWith(t, text)
}

func wholeShape(v *view, p int) (*ui.TextLayout, []int) {
	para := v.para(p)
	compose, cl := v.composeAt(p)
	indent := v.firstLine(p, para.style)
	return v.shapeWindow(p, para, 0, v.displayLen(p), 0, compose, cl, nil, indent, false)
}

func wholeLines(v *view) []ui.TextLine {
	l, _ := wholeShape(v, 0)
	return l.Lines()
}

func chunkLines(v *view) []ui.TextLine {
	pv := v.paraLayout(0)
	n := v.displayLen(0)
	for at := 0; at < n; {
		k := v.chunkOf(0, at, ui.TextDownstream)
		at = pv.chunks[k].end
	}
	_, wholeUnits := wholeShape(v, 0)
	var out []ui.TextLine
	for k := range pv.chunks {
		c := &pv.chunks[k]
		if k > 0 && pv.chunks[k-1].end != c.start {
			panic("gap between chunks")
		}
		ready := v.ready(0, k)
		lines := ready.layout.Lines()
		limit := min(len(c.starts), len(lines))
		unitOff := wholeUnits[c.start]
		for _, line := range lines[:limit] {
			line.Rect.Y += c.y
			line.Baseline += c.y
			line.Start += unitOff
			line.End += unitOff
			out = append(out, line)
		}
	}
	return out
}

func sameLines(t *testing.T, got, want []ui.TextLine) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d lines in chunks, %d at once", len(got), len(want))
	}
	for i := range want {
		if got[i].Start != want[i].Start || got[i].End != want[i].End ||
			math.Abs(float64(got[i].Rect.X-want[i].Rect.X)) > 0.01 ||
			math.Abs(float64(got[i].Rect.Y-want[i].Rect.Y)) > 0.01 ||
			math.Abs(float64(got[i].Rect.W-want[i].Rect.W)) > 0.01 ||
			math.Abs(float64(got[i].Rect.H-want[i].Rect.H)) > 0.01 ||
			math.Abs(float64(got[i].Baseline-want[i].Baseline)) > 0.01 {
			t.Fatalf("line %d: chunked %+v, whole %+v", i, got[i], want[i])
		}
	}
}

func sameCaret(t *testing.T, v *view, i int) {
	t.Helper()
	whole, units := wholeShape(v, 0)
	sameCaretWith(t, v, i, whole, units)
}

func sameCaretWith(t *testing.T, v *view, i int, whole *ui.TextLayout, units []int) {
	t.Helper()
	gotX, gotY, gotH := v.caretAt(i, 0, ui.TextDownstream)
	if got, _ := v.positionAt(gotX+0.5, gotY+float64(gotH)/2); got != i {
		t.Fatalf("position at caret %d is %d", i, got)
	}
	want := whole.CaretAt(ui.TextCaretPosition{Index: units[i], Affinity: ui.TextDownstream})
	ox, oy := v.origin(0)
	if math.Abs(float64(gotX-(ox+want.X))) > 0.01 ||
		math.Abs(gotY-(oy+float64(want.Y))) > 0.01 ||
		math.Abs(float64(gotH-want.H)) > 0.01 {
		t.Fatalf("caret %d: chunked (%v,%v,%v), whole (%v,%v,%v)", i, gotX, gotY, gotH, ox+want.X, oy+float64(want.Y), want.H)
	}
}

func sameBounds(t *testing.T, v *view, start, end int) {
	t.Helper()
	u := func(i int) int { return v.units(i) }
	got, actual, ok := v.BoundsForRange(ui.TextInputRange{Start: u(start), End: u(end)})
	if !ok {
		t.Fatalf("bounds for %d…%d not visible", start, end)
	}
	whole, units := wholeShape(v, 0)
	wa := whole.CaretAt(ui.TextCaretPosition{Index: units[start], Affinity: ui.TextDownstream})
	we := whole.CaretAt(ui.TextCaretPosition{Index: units[end], Affinity: ui.TextUpstream})
	ox, oy := v.origin(0)
	want := ui.Rect{X: v.padX + ox + wa.X, Y: v.padY + float32(oy-v.scroll) + wa.Y, W: 1, H: wa.H}
	if we.Y == wa.Y {
		want.W = max(1, we.X-wa.X)
	}
	if math.Abs(float64(got.X-want.X)) > 0.01 || math.Abs(float64(got.Y-want.Y)) > 0.01 ||
		math.Abs(float64(got.W-want.W)) > 0.01 || math.Abs(float64(got.H-want.H)) > 0.01 ||
		(actual.End != u(end) && we.Y == wa.Y) {
		t.Fatalf("bounds %d…%d: chunked %+v %+v, whole %+v", start, end, got, actual, want)
	}
}

func (v *view) wholeGeometry(p, a, z int) []ui.Rect {
	l, units := wholeShape(v, p)
	return l.SelectionRects(ui.TextInputRange{Start: units[a], End: units[z]})
}

func sameRects(t *testing.T, got, want []ui.Rect) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("selection gave %d rects, whole layout %d", len(got), len(want))
	}
	for i := range got {
		if math.Abs(float64(got[i].X-want[i].X)) > 0.01 ||
			math.Abs(float64(got[i].Y-want[i].Y)) > 0.01 ||
			math.Abs(float64(got[i].W-want[i].W)) > 0.01 ||
			math.Abs(float64(got[i].H-want[i].H)) > 0.01 {
			t.Fatalf("rect %d: chunked %+v, whole %+v", i, got[i], want[i])
		}
	}
}

// Long paragraphs of real English, Chinese, mixed CJK+Latin, rich spans
// (with emoji and inline attachments), and styled paragraphs all chunk and
// match whole-paragraph layout line for line. Short paragraphs stay on the
// single-layout path with no chunk state.
func TestChunkedParagraphMatchesWholeLayout(t *testing.T) {
	cases := []struct {
		name string
		text Text
		opts []EditorOptions
	}{
		{"english", NewText(englishProse(22000)), nil},
		{"chinese", NewText(chineseProse(16000)), nil},
		{"mixed_cjk_latin", NewText(mixedCJKProse(16000)), nil},
		{"rich_with_attachments", richParagraph(200), nil},
		{"heading", TextOf(Paragraph{Style: ParagraphStyle{Heading: 2}, Runs: []Run{{Text: englishProse(8000)}}}), nil},
		{"quote_list", TextOf(Paragraph{Style: ParagraphStyle{Quote: true, List: Bullets}, Runs: []Run{{Text: englishProse(8000)}}}), nil},
		{"code_block", TextOf(Paragraph{Style: ParagraphStyle{CodeBlock: true}, Runs: []Run{{Text: englishProse(8000)}}}), nil},
		{"center_align", TextOf(Paragraph{Style: ParagraphStyle{Align: ui.Center}, Runs: []Run{{Text: englishProse(8000)}}}), nil},
		{"end_align", TextOf(Paragraph{Style: ParagraphStyle{Align: ui.End}, Runs: []Run{{Text: englishProse(8000)}}}), nil},
		{
			"first_line_indent_and_spacing",
			NewText(englishProse(8000)),
			[]EditorOptions{{Theme: &Theme{FirstLineIndent: 28, ParagraphSpacing: 14}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, v := chunkedTesterWith(t, tc.text, tc.opts...)
			sameLines(t, chunkLines(v), wholeLines(v))
			if len(v.paras[0].chunks) < 2 {
				t.Fatalf("%d chunks for %s", len(v.paras[0].chunks), tc.name)
			}
		})
	}
	_, short := chunkTester(t, NewText(strings.Repeat("short words ", 100)))
	if len(short.paras[0].chunks) != 0 || short.paras[0].layout == nil {
		t.Fatalf("short paragraph has %d chunks, whole layout %v", len(short.paras[0].chunks), short.paras[0].layout)
	}
	if short.paras[0].perRune != 0 {
		t.Fatalf("short paragraph estimated %v per rune", short.paras[0].perRune)
	}
}

// Caret geometry, hit testing and vertical moves work at and across
// window edges on real prose, with the same positions as whole-paragraph layout.
func TestChunkedCaretAndPositionParity(t *testing.T) {
	tt, v := chunkedTester(t, NewText(englishProse(20000)))
	// Converge all windows so chunk boundaries match whole-paragraph layout.
	chunkLines(v)
	pv := v.paraLayout(0)
	edges := []int{0, 1}
	for k := 1; k < len(pv.chunks); k++ {
		edges = append(edges, pv.chunks[k].start-1, pv.chunks[k].start, pv.chunks[k].start+1)
	}
	edges = append(edges, v.para(0).n-200)
	doc := v.doc
	for _, i := range edges {
		if i < 0 || i >= v.para(0).n {
			continue
		}
		sameCaret(t, v, i)
		_, y, _ := v.caretAt(i, 0, ui.TextDownstream)
		doc.SetSelection(i, i)
		tt.Frame()
		tt.Key(0, ui.KeyDown)
		_, down := doc.Selection()
		if down <= i {
			continue
		}
		_, dy, _ := v.caretAt(down, 0, ui.TextDownstream)
		if dy <= y {
			t.Errorf("down from rune %d y %v stayed at %v", i, y, dy)
		}
		tt.Key(0, ui.KeyUp)
		_, back := doc.Selection()
		if back < i-200 || back > i+200 {
			t.Errorf("up/down from rune %d returned to %d", i, back)
		}
		_, by, _ := v.caretAt(back, 0, ui.TextDownstream)
		if math.Abs(by-y) > 12 {
			t.Errorf("up/down from rune %d: y %v, back %v", i, y, by)
		}
	}
}

// Selection rectangles cross window boundaries with exactly the geometry
// of the whole-paragraph layout, including on rich text with astral emoji.
func TestChunkedSelectionRectsAcrossEdges(t *testing.T) {
	for _, tc := range []struct {
		name string
		text Text
	}{
		{"english", NewText(englishProse(20000))},
		{"rich", richParagraph(200)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, v := chunkedTester(t, tc.text)
			edge := v.paras[0].chunks[1].start
			a, z := edge-37, min(edge+41, v.para(0).n)
			got := v.selectionRects(0, a, z)
			if len(got) < 2 {
				t.Fatalf("selection across a window edge gave %d rects", len(got))
			}
			sameRects(t, got, v.wholeGeometry(0, a, z))
		})
	}
}

// Selecting an entire long paragraph (Cmd+A) paints only visible windows
// without shaping off-screen chunks.
func TestChunkedSelectAllStaysBounded(t *testing.T) {
	tt, v := chunkTester(t, NewText(englishProse(60000)))
	v.doc.SetSelection(0, v.doc.Text().Len())
	tt.Frame()
	pv := &v.paras[0]
	if len(pv.chunks) == 0 {
		t.Fatal("paragraph was not chunked")
	}
	shaped := 0
	for _, c := range pv.chunks {
		if c.layout != nil {
			shaped++
		}
	}
	if shaped > 10 {
		t.Fatalf("select-all kept %d shaped chunks in memory, want bounded near viewport", shaped)
	}
	if len(pv.chunks) > 20 {
		t.Fatalf("select-all materialized %d chunks for top-of-paragraph view", len(pv.chunks))
	}
}

// Edits inside a window invalidate it and its predecessor; downstream
// windows shift without reshaping and still match a complete relayout.
func TestChunkedEditsMatchWholeLayout(t *testing.T) {
	doc := NewDocument(richParagraph(200))
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	if !v.chunked(0) {
		t.Fatal("eligible rich paragraph did not use windows")
	}
	// Populate all chunks so we can verify downstream chunks survive an edit.
	chunkLines(v)
	beforeChunks := len(v.paras[0].chunks)
	if beforeChunks < 5 {
		t.Fatalf("expected at least 5 chunks, got %d", beforeChunks)
	}
	// Edit near the start and check downstream chunks were shifted rather than all forgotten.
	doc.SetSelection(10, 10)
	tt.Frame()
	tt.Type("Inserted words at start ")
	tt.Frame()
	if len(v.paras[0].chunks) < beforeChunks-2 {
		t.Fatalf("edit near start dropped too many chunks: %d before, %d after", beforeChunks, len(v.paras[0].chunks))
	}
	if v.laid != 1 {
		t.Fatalf("v.laid = %d after single-paragraph edit, want 1", v.laid)
	}
	sameLines(t, chunkLines(v), wholeLines(v))

	for _, at := range []int{v.para(0).n / 3, v.para(0).n / 2, v.para(0).n - 20} {
		doc.SetSelection(at, at)
		tt.Frame()
		tt.Type("More real prose typed in the middle. ")
		tt.Frame()
		sameLines(t, chunkLines(v), wholeLines(v))
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		sameLines(t, chunkLines(v), wholeLines(v))
	}
	// Formatting a range inside a chunked paragraph also matches whole layout.
	mid := v.para(0).n / 2
	doc.SetSelection(mid-20, mid+20)
	doc.Format(func(a *Attributes) { a.Weight = 700; a.Size = 20 })
	tt.Frame()
	sameLines(t, chunkLines(v), wholeLines(v))
}

// Strong RTL, explicit direction controls, and custom Spans callbacks keep
// whole-paragraph layout; inserting RTL into a chunked paragraph also falls
// back cleanly.
func TestChunkedUnsupportedParagraphsFallBackToWholeLayout(t *testing.T) {
	cases := map[string]Text{
		"rtl":     NewText(englishProse(4000) + "مرحبا " + englishProse(4000)),
		"lrm":     NewText(englishProse(8000) + "\u200e"),
		"rlm":     NewText(englishProse(8000) + "\u200f"),
		"rlo":     NewText(englishProse(8000) + "\u202e"),
		"isolate": NewText(englishProse(8000) + "\u2067"),
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			_, v := chunkTester(t, text)
			if v.chunked(0) {
				t.Fatalf("%s was chunked", name)
			}
			pv := v.paraLayout(0)
			if len(pv.chunks) != 0 || pv.layout == nil {
				t.Fatalf("%s has %d chunks, whole layout %v", name, len(pv.chunks), pv.layout)
			}
			if _, h := pv.layout.Size(); h <= 0 {
				t.Fatal("whole layout has no height")
			}
		})
	}
	t.Run("spans_callback", func(t *testing.T) {
		_, v := chunkTesterWith(t, NewText(englishProse(8000)), EditorOptions{Spans: func(_ int, _ ParagraphStyle, s []ui.Span) []ui.Span { return s }})
		if v.chunked(0) {
			t.Fatal("paragraph with Spans callback was chunked")
		}
	})
	t.Run("table_row", func(t *testing.T) {
		text := TextOf(
			Paragraph{Style: ParagraphStyle{Row: HeaderRow, Columns: "--"}, Runs: []Run{{Text: "a\tb"}}},
			Paragraph{Style: ParagraphStyle{Row: BodyRow, Columns: "--"}, Runs: []Run{{Text: englishProse(8000) + "\tx"}}},
		)
		tt, v := chunkTester(t, text)
		if v.chunked(1) {
			t.Fatal("a long table row was chunked")
		}
		if _, ok := v.paraLayout(1).layout.(*rowText); !ok || len(v.paras[1].chunks) != 0 {
			t.Fatalf("a long table row is not laid out as a row: %T, %d chunks", v.paras[1].layout, len(v.paras[1].chunks))
		}
		at := v.shown.paraStart(1) + 10
		v.doc.SetSelection(at, at)
		tt.Frame()
		tt.Type("z")
		tt.Frame()
		if _, ok := v.paraLayout(1).layout.(*rowText); !ok || len(v.paras[1].chunks) != 0 {
			t.Fatal("typing in a long table row chunked it")
		}
		if s, e := v.lineEdges(at); s < v.shown.paraStart(1) || e > v.shown.paraStart(1)+v.para(1).n || s > e {
			t.Fatalf("line edges %d..%d out of the row", s, e)
		}
	})
	t.Run("dynamic_rtl_insert", func(t *testing.T) {
		tt, v := chunkedTester(t, NewText(englishProse(8000)))
		v.doc.SetSelection(100, 100)
		tt.Frame()
		tt.Type("مرحبا")
		tt.Frame()
		if v.chunked(0) || len(v.paras[0].chunks) != 0 || v.paras[0].layout == nil {
			t.Fatalf("inserting RTL did not fall back to whole layout: chunked=%v chunks=%d layout=%v",
				v.chunked(0), len(v.paras[0].chunks), v.paras[0].layout)
		}
		if v.laid != 1 {
			t.Fatalf("v.laid = %d after RTL fallback, want 1", v.laid)
		}
	})
}

// Accessibility reports the exact text and selection of a windowed
// paragraph. BoundsForRange stays exact inside a window, safely refuses a
// range spanning a line break, and returns safely past the text.
func TestChunkedAccessAndBoundsForRange(t *testing.T) {
	doc := NewDocument(NewText(englishProse(18000)))
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	v.chunkOf(0, v.para(0).n, ui.TextDownstream)
	edge := v.paras[0].chunks[1].start
	_, edgeY, _ := v.caretAt(edge, 0, ui.TextDownstream)
	v.scrollTo(edgeY - float64(v.viewH)/2)
	tt.Frame()
	doc.SetSelection(edge-3, edge+5)
	tt.Frame()
	n := &platform.AccessNode{}
	v.access(n)
	if n.Value != doc.Text().String() || n.SelStart != edge-3 || n.SelEnd != edge+5 {
		t.Fatalf("access value length %d, selection %d…%d", len(n.Value), n.SelStart, n.SelEnd)
	}
	u := func(i int) int { return v.units(i) }
	inside, actual, ok := v.BoundsForRange(ui.TextInputRange{Start: u(edge - 20), End: u(edge - 5)})
	if !ok || actual.End != u(edge-5) || inside.W <= 1 {
		t.Fatalf("bounds inside a window: %+v %+v %v", inside, actual, ok)
	}
	sameBounds(t, v, edge-20, edge-5)
	across, actual, ok := v.BoundsForRange(ui.TextInputRange{Start: u(edge - 20), End: u(edge + 20)})
	if !ok || actual.End != u(edge-20) || across.W <= 0 {
		t.Fatalf("bounds across a window edge: %+v %+v %v", across, actual, ok)
	}
	sameBounds(t, v, edge-20, edge+20)
	endUnit := u(doc.Text().Len())
	if _, _, ok := v.BoundsForRange(ui.TextInputRange{Start: endUnit, End: endUnit + 50}); ok {
		t.Fatal("past-the-end range unexpectedly reported visible bounds")
	}
}

// Selection painting, word/paragraph selection, dragging, arrow movement
// and IME bounds keep their coordinates at a window boundary.
func TestChunkedSelectionPaintingAndBoundsAtEdge(t *testing.T) {
	doc := NewDocument(NewText(englishProse(20000)))
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	v.chunkOf(0, v.para(0).n, ui.TextDownstream)
	edge := v.paras[0].chunks[1].start
	_, edgeY, _ := v.caretAt(edge, 0, ui.TextDownstream)
	v.scrollTo(edgeY - float64(v.viewH)/2)
	tt.Frame()
	sameBounds(t, v, edge-2, edge+2)
	doc.SetSelection(edge-4, edge+4)
	tt.Frame()
	got := v.selectionRects(0, edge-4, edge+4)
	sameRects(t, got, v.wholeGeometry(0, edge-4, edge+4))

	_, y, h := v.caretAt(edge, 0, ui.TextDownstream)
	v.scrollTo(y - float64(v.viewH)/2)
	tt.Frame()
	x, y, h := v.caretAt(edge, 0, ui.TextDownstream)
	px, py := x+v.padX, float32(y-v.scroll)+v.padY+float32(h)/2
	tt.Advance(time.Second)
	tt.Press(px, py)
	tt.Move(px+30, py)
	tt.Release(px+30, py)
	if a, z := doc.Selection(); a == z || min(a, z) > edge || max(a, z) < edge {
		t.Fatalf("drag across edge selected %d…%d", a, z)
	}
	doc.SetSelection(edge, edge)
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	_, up := doc.Selection()
	tt.Key(0, ui.KeyDown)
	_, down := doc.Selection()
	if up >= edge || down <= up {
		t.Fatalf("vertical move across edge: up %d, down %d", up, down)
	}
}

// Selection gestures, link hits and programmatic find-jump into unmeasured
// windows work through the public selection, scrolling and range APIs.
func TestChunkedSelectionGesturesAndFindJump(t *testing.T) {
	doc := NewDocument(richParagraph(200))
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	v.chunkOf(0, v.para(0).n, ui.TextDownstream)
	edge := v.paras[0].chunks[1].start
	wordStart, _ := v.wordAt(edge + 3)
	doc.SetSelection(wordStart, wordStart)
	tt.Frame()
	_, y, h := v.caretAt(wordStart, 0, ui.TextDownstream)
	v.scrollTo(y - float64(v.viewH)/2)
	tt.Frame()
	x, y, h := v.caretAt(wordStart, 0, ui.TextDownstream)
	px, py := x+v.padX, float32(y-v.scroll)+v.padY+float32(h)/2
	v.press(ui.InputEvent{Kind: ui.InputPointerDown, Clicks: 2, X: px, Y: py})
	v.release(ui.InputEvent{Kind: ui.InputPointerUp, Clicks: 2, X: px, Y: py})
	v.publish()
	if a, z := doc.Selection(); a == z {
		t.Fatal("double-click selected no word")
	}
	v.press(ui.InputEvent{Kind: ui.InputPointerDown, Clicks: 3, X: px, Y: py})
	v.release(ui.InputEvent{Kind: ui.InputPointerUp, Clicks: 3, X: px, Y: py})
	v.publish()
	if a, z := doc.Selection(); a != 0 || z != doc.Text().Len() {
		t.Fatalf("triple-click selected %d…%d", a, z)
	}
	tt.Press(px, py)
	tt.Move(px+100, py+40)
	tt.Release(px+100, py+40)
	if a, z := doc.Selection(); a == z {
		t.Fatal("drag selected no runes")
	}
	// Programmatic find-jump to a link deep in the paragraph and link hit test.
	full := doc.Text().String()
	found := strings.LastIndex(full, "link")
	if found < 0 {
		t.Fatal("find text missing")
	}
	foundRunes := utf8.RuneCountInString(full[:found])
	doc.SetSelection(foundRunes, foundRunes+4)
	tt.Frame()
	if _, caret := doc.Selection(); caret != foundRunes+4 {
		t.Fatalf("find-jump caret %d, want %d", caret, foundRunes+4)
	}
	v.scrollTo(v.caretY(foundRunes) - float64(v.viewH)/2)
	tt.Frame()
	rect, ok := doc.CaretRect()
	if !ok || rect.Y < 0 || rect.Y > v.rect.H {
		t.Fatalf("find-jump caret out of view: %+v %v", rect, ok)
	}
	start := v.units(foundRunes)
	bounds, actual, ok := v.BoundsForRange(ui.TextInputRange{Start: start, End: start + utf16.RuneLen('l')})
	if !ok || actual.End != start+utf16.RuneLen('l') || bounds.W <= 1 {
		t.Fatalf("find-jump range bounds %+v %+v %v", bounds, actual, ok)
	}
	lx, ly, lh := v.caretAt(foundRunes, 0, ui.TextDownstream)
	if got := v.linkAt(lx+2, ly+float64(lh)/2); got != "https://example.com" {
		t.Fatalf("linkAt on chunked link = %q, want https://example.com", got)
	}
}

func (v *view) caretY(i int) float64 { _, y, _ := v.caretAt(i, 0, ui.TextDownstream); return y }

// Active IME composition stays chunked inside a long paragraph, keeps
// exact line breaks, underline rects and BoundsForRange, and commits cleanly.
func TestChunkedIMEComposition(t *testing.T) {
	doc := NewDocument(NewText(englishProse(16000)))
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	v.chunkOf(0, v.para(0).n, ui.TextDownstream)
	edge := v.paras[0].chunks[1].start
	doc.SetSelection(edge, edge)
	tt.Frame()
	v.SetMarkedText(nil, "nihao", ui.TextInputRange{Start: 5, End: 5})
	tt.Frame()
	if !v.chunked(0) || len(v.paras[0].chunks) == 0 {
		t.Fatal("composition unexpectedly abandoned chunked layout")
	}
	sameLines(t, chunkLines(v), wholeLines(v))
	start := v.units(edge)
	compositionUnits := 0
	for _, r := range "nihao" {
		compositionUnits += utf16.RuneLen(r)
	}
	b, actual, ok := v.BoundsForRange(ui.TextInputRange{Start: start, End: start + compositionUnits})
	if !ok || actual.End != start+compositionUnits || b.W <= 1 {
		t.Fatalf("composition bounds %+v %+v %v", b, actual, ok)
	}
	if rects := v.selectionRects(0, edge, edge+5); len(rects) == 0 {
		t.Fatal("composition underline has no selection rects")
	}
	tt.Type("你好")
	tt.Frame()
	if !strings.Contains(doc.Text().String(), "你好") {
		t.Fatal("committed composition missing from document")
	}
	sameLines(t, chunkLines(v), wholeLines(v))
}

// An unbreakable word wider than a window doubles its window to break at
// the exact same boundary as whole layout, and inline attachments inside a
// chunked paragraph match whole layout without duplicates.
func TestChunkedUnbreakableWordAndAttachments(t *testing.T) {
	word := strings.Repeat("x", chunkRunes*3)
	_, v := chunkedTester(t, NewText(word))
	sameLines(t, chunkLines(v), wholeLines(v))

	attachment := &Attachment{Name: "picture", Width: 12, Height: 12, Draw: func(*ui.Painter, ui.Rect) {}}
	var runs []Run
	for range 200 {
		runs = append(runs,
			Run{Text: "a "},
			Run{Text: string(ObjectReplacement), Attributes: Attributes{Attachment: attachment}},
			Run{Text: " long line with an attachment and words to wrap. "},
		)
	}
	_, v = chunkedTester(t, TextOf(Paragraph{Runs: runs}))
	sameLines(t, chunkLines(v), wholeLines(v))
	// Ensure all chunks have layouts to compare collected inline objects.
	for k := range v.paras[0].chunks {
		v.ready(0, k)
	}
	gotObjs := v.objects(0)
	whole, wholeUnits := wholeShape(v, 0)
	wantObjs := whole.Objects()
	if len(gotObjs) != len(wantObjs) {
		t.Fatalf("chunked objects = %d, whole = %d", len(gotObjs), len(wantObjs))
	}
	for i, w := range wantObjs {
		wantAt := runeOfUnit(wholeUnits, w.Index)
		if gotObjs[i].at != wantAt ||
			math.Abs(float64(gotObjs[i].rect.X-w.Rect.X)) > 0.01 ||
			math.Abs(float64(gotObjs[i].rect.Y-w.Rect.Y)) > 0.01 {
			t.Fatalf("object %d: chunked %+v, whole at=%d rect=%+v", i, gotObjs[i], wantAt, w.Rect)
		}
	}
}

// Measured windows settle into the paragraph's exact height; the scroll
// anchor stays on its visual line and the content height stops changing.
func TestChunkedScrollbarStabilityWhileHeightsSettle(t *testing.T) {
	doc := NewDocument(NewText(englishProse(50000)))
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	mid := v.para(0).n / 2
	doc.SetSelection(mid, mid)
	tt.Frame()
	y := v.caretY(mid)
	var hs, scrolls []float64
	for range 5 {
		tt.Frame()
		hs = append(hs, v.hs.top(len(v.paras)))
		scrolls = append(scrolls, v.scroll)
	}
	for i := 1; i < len(hs); i++ {
		if math.Abs(hs[i]-hs[i-1]) > 0.01 {
			t.Fatalf("content height jittered: %v", hs)
		}
		if math.Abs(scrolls[i]-scrolls[i-1]) > 0.01 {
			t.Fatalf("scroll jittered while heights settled: %v", scrolls)
		}
	}
	if _, after, _ := v.caretAt(mid, 0, ui.TextDownstream); math.Abs(after-y) > 0.01 {
		t.Fatalf("anchor line moved from %v to %v", y, after)
	}
	// While unmeasured gaps remain, the estimate stays close to the true height.
	wholeLayout, _ := wholeShape(v, 0)
	_, wholeHeight := wholeLayout.Size()
	est := v.paras[0].h - v.paras[0].space
	if math.Abs(float64(wholeHeight-est)) > float64(wholeHeight)*0.02 {
		t.Fatalf("estimated text height %v too far from whole layout %v", est, wholeHeight)
	}
	// Once all windows converge, measured height matches whole layout exactly.
	chunkLines(v)
	settled := v.paras[0].h - v.paras[0].space
	if math.Abs(float64(wholeHeight-settled)) > 1 {
		t.Fatalf("settled text height %v, whole layout %v", settled, wholeHeight)
	}
}

// Multi-width stress test for mixed Chinese+English prose (including Han
// directly adjacent to Latin words) to catch any cross-window shaping drift.
func TestChunkedMixedCJKMultiWidthParity(t *testing.T) {
	text := NewText(mixedCJKProse(10000))
	for w := 280; w <= 360; w += 4 {
		doc := NewDocument(text)
		var v *view
		tt := ui.NewTester(func(c *ui.Context) {
			e := Editor(c, doc).Fill()
			v = ui.Local(e, "richtext", func() view { return view{} })
		}, w, 400)
		tt.Press(float32(w)/2, 200)
		tt.Release(float32(w)/2, 200)
		tt.Frame()
		if !v.chunked(0) {
			t.Fatalf("width %d: not chunked", w)
		}
		whole, units := wholeShape(v, 0)
		sameLines(t, chunkLines(v), whole.Lines())
		// Also check caret X at every chunk boundary and one rune after.
		for k := 1; k < len(v.paras[0].chunks); k++ {
			edge := v.paras[0].chunks[k].start
			sameCaretWith(t, v, edge, whole, units)
			if edge+1 < v.para(0).n {
				sameCaretWith(t, v, edge+1, whole, units)
			}
		}
	}
}

// FirstLineIndent only applies to body paragraphs after another body
// paragraph (p > 0). Verify chunk 0 keeps the first-line indent before and
// after editing chunk 0.
func TestChunkedFirstLineIndentAndEdit(t *testing.T) {
	text := TextOf(
		Paragraph{Runs: []Run{{Text: "Lead paragraph."}}},
		Paragraph{Runs: []Run{{Text: englishProse(8000)}}},
	)
	doc := NewDocument(text)
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc, EditorOptions{Theme: &Theme{FirstLineIndent: 28, ParagraphSpacing: 12}}).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	if !v.chunked(1) {
		t.Fatal("second paragraph was not chunked")
	}
	if indent := v.firstLine(1, v.para(1).style); indent <= 0 {
		t.Fatalf("expected non-zero firstLine indent on paragraph 1, got %v", indent)
	}
	checkPara1 := func() {
		t.Helper()
		pv := v.paraLayout(1)
		n := v.displayLen(1)
		for at := 0; at < n; {
			k := v.chunkOf(1, at, ui.TextDownstream)
			at = pv.chunks[k].end
		}
		whole, wholeUnits := wholeShape(v, 1)
		var got []ui.TextLine
		for k := range pv.chunks {
			c := &pv.chunks[k]
			ready := v.ready(1, k)
			lines := ready.layout.Lines()
			limit := min(len(c.starts), len(lines))
			unitOff := wholeUnits[c.start]
			for _, line := range lines[:limit] {
				line.Rect.Y += c.y
				line.Baseline += c.y
				line.Start += unitOff
				line.End += unitOff
				got = append(got, line)
			}
		}
		sameLines(t, got, whole.Lines())
	}
	checkPara1()
	// Edit inside chunk 0 of paragraph 1 and confirm first-line indent survives.
	p1Start := v.shown.paraStart(1)
	doc.SetSelection(p1Start+5, p1Start+5)
	tt.Frame()
	tt.Type("Edited start ")
	tt.Frame()
	checkPara1()
}

// Splitting a chunked paragraph with Enter, joining back with Backspace,
// and undoing/redoing maintain exact layout and v.laid accounting.
func TestChunkedSplitJoinAndUndo(t *testing.T) {
	doc := NewDocument(NewText(englishProse(10000)))
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	if !v.chunked(0) {
		t.Fatal("paragraph was not chunked")
	}
	mid := v.para(0).n / 2
	doc.SetSelection(mid, mid)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if doc.Text().ParagraphCount() != 2 {
		t.Fatalf("expected 2 paragraphs after split, got %d", doc.Text().ParagraphCount())
	}
	if !v.chunked(0) || !v.chunked(1) {
		t.Fatalf("split halves chunked = (%v, %v), want both true", v.chunked(0), v.chunked(1))
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if doc.Text().ParagraphCount() != 1 {
		t.Fatalf("expected 1 paragraph after join, got %d", doc.Text().ParagraphCount())
	}
	sameLines(t, chunkLines(v), wholeLines(v))
	if v.laid != 1 {
		t.Fatalf("v.laid = %d after split+join, want 1", v.laid)
	}
	doc.Undo()
	tt.Frame()
	doc.Redo()
	tt.Frame()
	sameLines(t, chunkLines(v), wholeLines(v))
}

// Scrolling far into a long paragraph and scrolling back up converges
// provisional chunks onto exact line boundaries while keeping shaped layouts
// bounded near the viewport.
func TestChunkedFarScrollDownAndBackUp(t *testing.T) {
	doc := NewDocument(NewText(englishProse(40000)))
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	// Jump near end, scroll back up in large steps.
	v.scrollTo(v.hs.top(1) * 0.85)
	tt.Frame()
	for frac := 0.7; frac >= 0; frac -= 0.15 {
		v.scrollTo(v.hs.top(1) * frac)
		tt.Frame()
		shaped := 0
		for _, c := range v.paras[0].chunks {
			if c.layout != nil {
				shaped++
			}
		}
		if shaped > 12 {
			t.Fatalf("at scroll frac %.2f: %d shaped layouts kept, want bounded", frac, shaped)
		}
	}
	sameLines(t, chunkLines(v), wholeLines(v))
}

// Live resizing a chunked paragraph drops stale chunks and re-wraps cleanly
// at every new width, matching whole-paragraph layout.
func TestChunkedLiveResize(t *testing.T) {
	doc := NewDocument(richParagraph(150))
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	for _, w := range []int{600, 420, 760, 500} {
		tt.SetSize(w, 400)
		tt.Frame()
		if !v.chunked(0) {
			t.Fatalf("width %d: paragraph not chunked", w)
		}
		sameLines(t, chunkLines(v), wholeLines(v))
	}
}

// Rendering a chunked rich paragraph—including a selection spanning a chunk
// boundary—produces the exact same RGBA pixels as whole-paragraph layout.
func TestChunkedRenderedFrameMatchesWholeLayout(t *testing.T) {
	text := richParagraph(150)
	chunkDoc := NewDocument(text)
	var cv *view
	ct := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, chunkDoc).Fill()
		cv = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	ct.Press(300, 200)
	ct.Release(300, 200)
	ct.Frame()
	chunkLines(cv)
	edge := cv.paras[0].chunks[1].start
	_, edgeY, _ := cv.caretAt(edge, 0, ui.TextDownstream)
	scrollY := max(0, edgeY-120)
	chunkDoc.SetSelection(edge-30, edge+35)
	cv.scrollTo(scrollY)
	ct.Frame()

	wholeDoc := NewDocument(text)
	var wv *view
	wt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, wholeDoc, EditorOptions{Spans: func(_ int, _ ParagraphStyle, s []ui.Span) []ui.Span { return s }}).Fill()
		wv = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	wt.Press(300, 200)
	wt.Release(300, 200)
	wt.Frame()
	wholeDoc.SetSelection(edge-30, edge+35)
	wv.scrollTo(scrollY)
	wt.Frame()

	if len(cv.paras[0].chunks) < 2 || len(wv.paras[0].chunks) != 0 {
		t.Fatalf("expected chunked (%d) vs whole (%d)", len(cv.paras[0].chunks), len(wv.paras[0].chunks))
	}
	gotImg := ct.Image()
	wantImg := wt.Image()
	if !bytes.Equal(gotImg.Pix, wantImg.Pix) {
		b := gotImg.Bounds()
		diffs, maxChDiff := 0, 0
		ys := map[int]int{}
		minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X, b.Min.Y
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				i := gotImg.PixOffset(x, y)
				d := 0
				for k := range 4 {
					dk := int(gotImg.Pix[i+k]) - int(wantImg.Pix[i+k])
					if dk < 0 {
						dk = -dk
					}
					if dk > d {
						d = dk
					}
				}
				if d > 0 {
					diffs++
					ys[y]++
					if d > maxChDiff {
						maxChDiff = d
					}
					minX, minY = min(minX, x), min(minY, y)
					maxX, maxY = max(maxX, x), max(maxY, y)
				}
			}
		}
		t.Fatalf("chunked frame differs from whole layout in %d pixels (maxChDiff=%d, distinctYs=%d, edgeScreenY=%v) in box (%d,%d)-(%d,%d) scroll=(%v,%v) h=(%v,%v)",
			diffs, maxChDiff, len(ys), float32(edgeY-scrollY)+cv.padY, minX, minY, maxX, maxY, cv.scroll, wv.scroll, cv.paras[0].h, wv.paras[0].h)
	}
}

// Left/Right arrow movement, Backspace, and Delete step cleanly across
// chunk boundaries without jumping to neighboring paragraphs or stalling.
func TestChunkedLeftRightBackspaceDeleteAtEdge(t *testing.T) {
	text := TextOf(
		Paragraph{Runs: []Run{{Text: "Before paragraph."}}},
		Paragraph{Runs: []Run{{Text: englishProse(8000)}}},
		Paragraph{Runs: []Run{{Text: "After paragraph."}}},
	)
	doc := NewDocument(text)
	var v *view
	tt := ui.NewTester(func(c *ui.Context) {
		e := Editor(c, doc).Fill()
		v = ui.Local(e, "richtext", func() view { return view{} })
	}, 600, 400)
	tt.Press(300, 200)
	tt.Release(300, 200)
	tt.Frame()
	if !v.chunked(1) {
		t.Fatal("paragraph 1 was not chunked")
	}
	v.chunkOf(1, v.para(1).n, ui.TextDownstream)
	p1Start := v.shown.paraStart(1)
	edge := p1Start + v.paras[1].chunks[1].start

	// Left arrow at chunk boundary (Downstream affinity) must stay in paragraph 1.
	doc.SetSelection(edge, edge)
	tt.Frame()
	tt.Key(0, ui.KeyLeft)
	_, got := doc.Selection()
	if got != edge-1 {
		t.Fatalf("KeyLeft at chunk edge %d moved to %d, want %d", edge, got, edge-1)
	}
	// Right arrow back across chunk edge must land at edge, then edge+1.
	tt.Key(0, ui.KeyRight)
	_, got = doc.Selection()
	if got != edge {
		t.Fatalf("KeyRight to chunk edge %d moved to %d, want %d", edge, got, edge)
	}
	tt.Key(0, ui.KeyRight)
	_, got = doc.Selection()
	if got != edge+1 {
		t.Fatalf("KeyRight past chunk edge %d moved to %d, want %d", edge, got, edge+1)
	}
	// Backspace at chunk edge must delete rune edge-1 (not stall).
	doc.SetSelection(edge, edge)
	tt.Frame()
	beforeLen := doc.Text().Len()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if doc.Text().Len() != beforeLen-1 {
		t.Fatalf("KeyBackspace at chunk edge left len %d, want %d", doc.Text().Len(), beforeLen-1)
	}
	// Delete at chunk edge must delete the rune at edge.
	doc.SetSelection(edge-1, edge-1)
	tt.Frame()
	tt.Key(0, ui.KeyDelete)
	tt.Frame()
	if doc.Text().Len() != beforeLen-2 {
		t.Fatalf("KeyDelete at chunk edge left len %d, want %d", doc.Text().Len(), beforeLen-2)
	}
}
