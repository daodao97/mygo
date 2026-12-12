package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

type primaryTestHost struct {
	*testHost
	offers []string
}

func (h *primaryTestHost) primarySelection() primarySelectionSurface { return h }

func (h *primaryTestHost) SetPrimarySelection(text string) {
	h.offers = append(h.offers, text)
}

func TestPrimarySelectionTextInput(t *testing.T) {
	var password = NewSignal(false)
	tt := NewTester(func() {
		TextInput(NewSignal("a世🙂")).Password(password).Label("field").AutoFocus()
	}, 300, 100)
	h := &primaryTestHost{testHost: tt.h}
	tt.e.host = h
	tt.SetClipboard("clipboard")
	tt.Key(Cmd, KeyA)
	tt.Frame()
	tt.Frame()
	if !slices.Equal(h.offers, []string{"a世🙂"}) {
		t.Fatalf("PRIMARY offers = %q", h.offers)
	}
	if got := tt.Clipboard(); got != "clipboard" {
		t.Fatalf("selection changed CLIPBOARD to %q", got)
	}
	password.Set(true)
	tt.Frame()
	tt.Key(Cmd, KeyA)
	tt.Frame()
	if !slices.Equal(h.offers, []string{"a世🙂", ""}) {
		t.Fatalf("PRIMARY offers after masking the input = %q", h.offers)
	}
}

func TestPrimarySelectionSelectableText(t *testing.T) {
	tt := NewTester(func() {
		Column().Selectable().Style(style.Padding(20), style.Gap(12)).Children(func() {
			Text("First")
			Text("Second")
		})
	}, 300, 100)
	h := &primaryTestHost{testHost: tt.h}
	tt.e.host = h
	tt.SetClipboard("clipboard")
	selectBetween(t, tt, "First", 2, "Second", 3)
	if n := len(h.offers); n == 0 || h.offers[n-1] != "rst\nSec" {
		t.Fatalf("PRIMARY offers = %q", h.offers)
	}
	if got := tt.Clipboard(); got != "clipboard" {
		t.Fatalf("selection changed CLIPBOARD to %q", got)
	}
}

// countingPrimaryClient is a terminal-like TextClient whose selection
// only it knows, and whose caret moves as it scrolls.
type countingPrimaryClient struct {
	fakeTextClient
	selected string
	caretY   float32
	reads    int
}

func (c *countingPrimaryClient) TextInputState() TextInputState {
	return TextInputState{Caret: Rect{Y: c.caretY, W: 1, H: 10}}
}

func (c *countingPrimaryClient) PrimarySelectionText() string {
	c.reads++
	return c.selected
}

func TestPrimarySelectionReadOnlyAfterChange(t *testing.T) {
	c := &countingPrimaryClient{selected: "first"}
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(40)).TextClient(c).AutoFocus()
	}, 300, 100)
	h := &primaryTestHost{testHost: tt.h}
	tt.e.host = h
	tt.Key(0, KeyRight)
	tt.Frame()
	if !slices.Equal(h.offers, []string{"first"}) {
		t.Fatalf("PRIMARY offers = %q", h.offers)
	}
	// Frames that scroll the caret but select nothing read no text: a
	// large selection is not copied out each frame.
	reads := c.reads
	for i := range 10 {
		c.caretY = float32(i)
		tt.e.wake()
		tt.Frame()
	}
	if c.reads != reads {
		t.Fatalf("frames without an event read the selection %d times", c.reads-reads)
	}
	// A key may select: the next frame reads and offers it.
	c.selected = "second"
	tt.Key(Shift, KeyRight)
	tt.Frame()
	if !slices.Equal(h.offers, []string{"first", "second"}) {
		t.Fatalf("PRIMARY offers after a key = %q", h.offers)
	}
}
