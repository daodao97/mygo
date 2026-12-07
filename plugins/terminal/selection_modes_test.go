package terminal

import (
	"fmt"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPrimaryScreenDragSelectsListMarkerWithMouseTracking(t *testing.T) {
	loadLib(t)
	for _, mode := range []int{1000, 1002, 1003} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			conn := newPipe()
			term, err := New(Options{CopyOnSelect: CopyOnSelectClipboard, Conn: conn, SelectOnDrag: true})
			if err != nil {
				t.Fatal(err)
			}
			defer term.Close()
			tt := newTester(func() { View(term).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 640, 200)
			term.Feed([]byte(fmt.Sprintf("\x1b[?%dh\x1b[?1006h", mode)))
			term.Feed([]byte("\x1b[2m4.\x1b[0m 命令起始位置显示结果"))
			tt.Frame()
			// Drag back from the body to the list marker, matching the
			// screenshot's attempted selection. No mouse events reach the
			// PrimaryScreen, so its Markdown/body-only selection never starts.
			x0, y := cellCenter(term, 0, 0)
			x1, _ := cellCenter(term, 26, 0)
			tt.SetClipboard("previous")
			tt.Press(x1+2, y)
			tt.Move(x0-2, y)
			tt.Release(x0-2, y)
			if got := tt.Clipboard(); got != "4. 命令起始位置显示结果" {
				t.Fatalf("PrimaryScreen drag copied %q", got)
			}
			if got := conn.take(term); strings.Contains(got, "\x1b[<0;") || strings.Contains(got, "\x1b[<32;") {
				t.Fatalf("selection sent mouse events to PrimaryScreen: %q", got)
			}
			if line := term.v.lines[0]; !line.sel || line.selA != 0 {
				t.Fatal("the marker was copied without being visibly selected")
			}
		})
	}
}

func TestApplicationSelectionOnlyOwnsTrackedAlternateScreenDrags(t *testing.T) {
	loadLib(t)
	for _, alt := range []bool{false, true} {
		for _, tracking := range []bool{false, true} {
			t.Run(fmt.Sprintf("alternate%v-tracking%v", alt, tracking), func(t *testing.T) {
				conn := newPipe()
				term, err := New(Options{CopyOnSelect: CopyOnSelectClipboard, Conn: conn, SelectOnDrag: true})
				if err != nil {
					t.Fatal(err)
				}
				defer term.Close()
				tt := newTester(func() { View(term).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 500, 300)
				if alt {
					term.Feed([]byte("\x1b[?1049h"))
				}
				if tracking {
					term.Feed([]byte("\x1b[?1002h\x1b[?1006h"))
				}
				term.Feed([]byte("4. selected transcript text"))
				tt.Frame()
				x0, y := cellCenter(term, 0, 0)
				x1, _ := cellCenter(term, 20, 0)
				tt.SetClipboard("previous")
				tt.Press(x0, y)
				tt.Move(x1, y)
				tt.Release(x1, y)
				want := "\x1b[<0;1;1M\x1b[<32;21;1M\x1b[<0;21;1m"
				data := conn.take(term)
				if alt && tracking {
					if data != want {
						t.Fatalf("application did not receive complete native drag: %q", data)
					}
					if _, selected := term.SelectedText(); selected || tt.Clipboard() != "previous" {
						t.Fatal("terminal selection intercepted the application drag")
					}
					// The program can return the selected off-screen history using
					// OSC 52, through the terminal's existing clipboard channel.
					term.Feed([]byte("\x1b]52;c;ZnVsbCBoaXN0b3J5\x07"))
					tt.Frame()
					if tt.Clipboard() != "full history" {
						t.Fatal("application selection copy did not reach clipboard")
					}
					v := term.v
					v.input(ptrEvent{kind: ui.PointerPress, x: x0, y: y, mods: ui.Shift})
					v.input(ptrEvent{kind: ui.PointerMove, x: x1, y: y, mods: ui.Shift})
					v.input(ptrEvent{kind: ui.PointerRelease, x: x1, y: y, mods: ui.Shift})
					tt.Frame()
					if text, ok := term.SelectedText(); !ok || !strings.Contains(text, "4.") {
						t.Fatal("Shift did not retain local selection override")
					}
					if data := conn.take(term); data != "" {
						t.Fatalf("Shift selection reached the program: %q", data)
					}
				} else if data != "" || tt.Clipboard() == "previous" {
					t.Fatalf("non-fullscreen/native selection changed: input %q clipboard %q", data, tt.Clipboard())
				}
			})
		}
	}
}

func TestPrimaryScreenSelectionKeepsClicksWheelAndOverrides(t *testing.T) {
	loadLib(t)
	conn := newPipe()
	term, err := New(Options{CopyOnSelect: CopyOnSelectClipboard, Conn: conn, SelectOnDrag: true})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { View(term).Style(s.Width(s.Fill), s.Height(s.Fill)).AutoFocus() }, 400, 200)
	term.Feed([]byte("\x1b[?1002h\x1b[?1006h4. example"))
	tt.Frame()
	x, y := cellCenter(term, 2, 3)
	tt.Press(x, y)
	if got := conn.take(term); got != "" {
		t.Fatalf("PrimaryScreen saw press before click/drag was decided: %q", got)
	}
	tt.Release(x, y)
	if got := conn.take(term); got != "\x1b[<0;3;4M\x1b[<0;3;4m" {
		t.Fatalf("plain click = %q", got)
	}
	tt.Scroll(x, y, 0, 40)
	if got := conn.take(term); !strings.Contains(got, "\x1b[<65;") {
		t.Fatalf("wheel was not passed to PrimaryScreen: %q", got)
	}
	tt.ClickAtWith(ui.Alt, x, y)
	if got := conn.take(term); !strings.Contains(got, "\x1b[<8;3;4M") || !strings.Contains(got, "\x1b[<8;3;4m") {
		t.Fatalf("Option override = %q", got)
	}
	tt.SetClipboard("previous")
	x0, y0 := cellCenter(term, 0, 0)
	x1, _ := cellCenter(term, 2, 0)
	// Release at a different position without an intervening motion event.
	tt.Press(x0-2, y0)
	tt.Release(x1+2, y0)
	if got := tt.Clipboard(); got != "4. " && got != "4." {
		t.Fatalf("quick drag lost marker: %q", got)
	}
	if got := conn.take(term); got != "" {
		t.Fatalf("quick drag became an PrimaryScreen click: %q", got)
	}
	tt.RightClickAt(x0, y0)
	if !strings.Contains(strings.Join(tt.Menu(), ","), "Copy") {
		t.Fatal("PrimaryScreen selection lost terminal context menu")
	}
}
