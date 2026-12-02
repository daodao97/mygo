package richtext

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// longParagraphText returns one paragraph of n bytes of real English prose.
func longParagraphText(n int) Text {
	const sample = "The quick brown fox jumps over the lazy dog, and a long paragraph of real English prose wraps cleanly across visual lines with punctuation and numbers like 12345. "
	var b strings.Builder
	b.Grow(n + len(sample))
	for b.Len() < n {
		b.WriteString(sample)
	}
	return NewText(b.String()[:n])
}

// longRichParagraphText returns one paragraph of roughly n bytes with bold,
// italic, code and link runs.
func longRichParagraphText(n int) Text {
	bold := Attributes{Weight: 700}
	italic := Attributes{Italic: true}
	code := Attributes{Code: true}
	link := Attributes{Link: "https://example.com"}
	const unitBytes = 94
	reps := max(1, (n+unitBytes-1)/unitBytes)
	runs := make([]Run, 0, reps*9)
	for range reps {
		runs = append(runs,
			Run{Text: "This sentence has "},
			Run{Text: "bold words", Attributes: bold},
			Run{Text: ", an "},
			Run{Text: "italic phrase", Attributes: italic},
			Run{Text: ", "},
			Run{Text: "inline_code()", Attributes: code},
			Run{Text: ", and a "},
			Run{Text: "link", Attributes: link},
			Run{Text: " in one long line. "},
		)
	}
	return TextOf(Paragraph{Runs: runs})
}

func benchSize(n int) string {
	if n >= 1<<20 {
		return "1MiB"
	}
	return fmt.Sprint(n>>10) + "KiB"
}

func longParagraphTester(text Text) (*ui.Tester, *Document) {
	doc := NewDocument(text)
	tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc).Fill() }, 1000, 800)
	tt.Press(500, 400)
	tt.Release(500, 400)
	return tt, doc
}

// BenchmarkLongParagraphFirstFrame measures the first frame of one long
// paragraph of real prose at the sizes where whole-paragraph shaping is slow.
func BenchmarkLongParagraphFirstFrame(b *testing.B) {
	for _, n := range []int{50 << 10, 250 << 10, 1 << 20} {
		b.Run(benchSize(n), func(b *testing.B) {
			text := longParagraphText(n)
			b.ReportAllocs()
			for b.Loop() {
				tt, _ := longParagraphTester(text)
				tt.Frame()
			}
		})
	}
}

// BenchmarkLongParagraphType measures one keystroke and its frame in the
// middle of one long paragraph of real prose.
func BenchmarkLongParagraphType(b *testing.B) {
	for _, n := range []int{50 << 10, 250 << 10, 1 << 20} {
		b.Run(benchSize(n), func(b *testing.B) {
			text := longParagraphText(n)
			tt, doc := longParagraphTester(text)
			doc.SetSelection(text.Len()/2, text.Len()/2)
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				tt.Type("a")
			}
		})
	}
}

// BenchmarkLongParagraphRichType measures one keystroke and its frame in the
// middle of a styled 250 KiB paragraph with bold/italic/code/link runs.
func BenchmarkLongParagraphRichType(b *testing.B) {
	text := longRichParagraphText(250 << 10)
	tt, doc := longParagraphTester(text)
	doc.SetSelection(text.Len()/2, text.Len()/2)
	tt.Frame()
	b.ReportAllocs()
	for b.Loop() {
		tt.Type("a")
	}
}

// BenchmarkLongParagraphScroll measures one wheel step and its frame.
func BenchmarkLongParagraphScroll(b *testing.B) {
	for _, n := range []int{50 << 10, 250 << 10, 1 << 20} {
		b.Run(benchSize(n), func(b *testing.B) {
			tt, _ := longParagraphTester(longParagraphText(n))
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				tt.Scroll(500, 400, 0, 120)
			}
		})
	}
}

// BenchmarkLongParagraphShortParagraphs is the unchanged short-paragraph
// control: 10k and 100k paragraphs all stay on the single-layout path.
func BenchmarkLongParagraphShortParagraphs(b *testing.B) {
	for _, n := range []int{10_000, 100_000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			text := shortParagraphs(n)
			tt, doc := longParagraphTester(text)
			doc.SetSelection(text.Len()/2, text.Len()/2)
			tt.Frame()
			b.ReportAllocs()
			for b.Loop() {
				tt.Type("a")
			}
		})
	}
}
