//go:build darwin && !ios

package e2e

import (
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A terminal types a key as the key goes down, its text coming from
// macOS's input method: a key the terminal keeps until its text comes is
// no handler's (#2419), so the input method still types it. Without that
// the text comes only as the key goes up, and a letter typed quickly
// enough to overlap the next one is lost.
func TestContentWindowTerminalTypesOnPress(t *testing.T) {
	conn, program := net.Pipe()
	defer program.Close()
	term, err := terminal.New(terminal.Options{Conn: conn})
	if err != nil {
		t.Skipf("no terminal: %v", err)
	}
	defer term.Close()
	var built atomic.Bool
	w := newWindow(t, mygo.WindowOptions{Title: "Terminal", Width: 520, Height: 240, Content: ui.View(func() {
		terminal.View(term).Style(style.Width(style.Fill), style.Height(style.Fill)).AutoFocus()
		built.Store(true)
	})})
	eventually(t, "a terminal frame", built.Load)
	typed := make(chan string, 1)
	go func() {
		buf := make([]byte, 64)
		if n, err := program.Read(buf); err == nil {
			typed <- string(buf[:n])
		}
	}()
	const kVKANSIJ = 38
	if !pressKeyDown(w, kVKANSIJ, "j") {
		t.Skip("key automation unavailable")
	}
	select {
	case got := <-typed:
		pressKeyUp(w, kVKANSIJ, "j")
		if got != "j" {
			t.Fatalf("the key typed %q as it went down, want %q", got, "j")
		}
	case <-time.After(2 * time.Second):
		pressKeyUp(w, kVKANSIJ, "j")
		select {
		case got := <-typed:
			t.Fatalf("the key typed %q only as it went up, want it as it goes down", got)
		case <-time.After(2 * time.Second):
			t.Fatal("the key typed nothing")
		}
	}
}
