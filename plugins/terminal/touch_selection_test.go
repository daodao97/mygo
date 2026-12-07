package terminal

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
)

func TestMobileLongPressSelectsAndExpandsWithoutRemoteMouse(t *testing.T) {
	loadLib(t)
	conn := newPipe()
	term, err := New(Options{CopyOnSelect: CopyOnSelectClipboard, Conn: conn, FixedCols: 80, FixedRows: 20})
	if err != nil {
		t.Fatal(err)
	}
	term.Feed([]byte("\x1b[?1002h\x1b[?1006hhello 中文🙂 world"))
	tt := newTester(func() { View(term).Style(s.Width(s.Fill), s.Height(s.Fill)) }, 393, 300)
	x, y := cellCenter(term, 2, 0)
	term.v.longPressAt(x, y)
	tt.Frame()
	if text, ok := term.SelectedText(); !ok || text != "hello" {
		t.Fatalf("long press selected %q", text)
	}
	if _, visible := term.SelectionAnchor(); visible {
		t.Fatal("selection actions obstructed the active drag")
	}
	x1, y1 := cellCenter(term, 15, 0)
	term.v.input(ptrEvent{kind: ui.PointerMove, x: x1, y: y1, button: 0})
	term.v.input(ptrEvent{kind: ui.PointerRelease, x: x1, y: y1, button: 0})
	tt.Frame()
	if copied := tt.Clipboard(); !strings.Contains(copied, "hello 中文🙂 world") {
		t.Fatalf("expanded selection copied %q", copied)
	}
	if anchor, visible := term.SelectionAnchor(); !visible || anchor.X != x1 || anchor.Y != y1 || anchor.H <= 0 {
		t.Fatalf("released selection has no usable context anchor: %+v, %v", anchor, visible)
	}
	term.SelectAll()
	if text, ok := term.SelectedText(); !ok || !strings.Contains(text, "hello 中文🙂 world") {
		t.Fatalf("select all lost the displayed text: %q", text)
	}
	if data := conn.take(term); data != "" {
		t.Fatalf("mobile selection reached remote program: %q", data)
	}
	term.v.input(ptrEvent{kind: ui.PointerPress, x: x, y: y, button: 0})
	term.v.input(ptrEvent{kind: ui.PointerRelease, x: x, y: y, button: 0})
	tt.Frame()
	term.Close()
}
