package terminal

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestClearSelectionPreservesScreenClipboardAndRemoteInput(t *testing.T) {
	loadLib(t)
	conn := newPipe()
	term, err := New(Options{Conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Feed([]byte("\x1b[?1002h\x1b[?1006hhello world"))
	initialized := false
	tt := newTester(func() {
		c := ui.Current()
		if !initialized {
			c.WriteClipboard("keep this clipboard")
			initialized = true
		}
		View(term).Style(s.Width(s.Fill), s.Height(s.Fill))
	}, 393, 300)
	term.SelectAll()
	if _, ok := term.SelectedText(); !ok {
		t.Fatal("fixture has no selection")
	}
	before := term.Text()
	term.ClearSelection()
	tt.Frame()
	if _, ok := term.SelectedText(); ok {
		t.Fatal("selection retained after clearing")
	}
	if _, ok := term.SelectionAnchor(); ok {
		t.Fatal("selection menu anchor retained after clearing")
	}
	if term.Text() != before || tt.Clipboard() != "keep this clipboard" {
		t.Fatal("clearing changed terminal contents or clipboard")
	}
	conn.mu.Lock()
	sent := string(conn.sent)
	conn.mu.Unlock()
	if sent != "" {
		t.Fatalf("clearing sent remote input: %q", sent)
	}
	term.ClearSelection()
	term.Close()
	term.ClearSelection()
}
