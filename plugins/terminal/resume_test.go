package terminal

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
)

func TestSnapshotReplacementPreservesReadingAcrossAppendedOutput(t *testing.T) {
	loadLib(t)
	for _, history := range []int{200, 900} {
		for _, fit := range []bool{false, true} {
			t.Run(fmt.Sprintf("history%d-fit%v", history, fit), func(t *testing.T) {
				source, err := New(Options{Conn: newPipe(), FixedCols: 80, FixedRows: 24})
				if err != nil {
					t.Fatal(err)
				}
				defer source.Close()
				phone, err := New(Options{Conn: newPipe(), FixedCols: 80, FixedRows: 24, FitToView: fit, NoBlink: true})
				if err != nil {
					t.Fatal(err)
				}
				defer phone.Close()
				for i := range history {
					source.Feed([]byte(fmt.Sprintf("row %04d 中文🙂 reading position\r\n", i)))
				}
				phone.Feed(source.Snapshot())
				tt := newTester(func() { View(phone).Style(style.Width(style.Fill), style.Height(style.Fill)) }, 390, 620)
				phone.mu.Lock()
				screen := phone.v.screen()
				screen.ScrollBy(-100)
				phone.mu.Unlock()
				tt.Frame()
				phone.mu.Lock()
				before, _ := phone.v.screen().RowText(0)
				offset := phone.v.screen().Scrollbar().Offset
				phone.mu.Unlock()
				for i := history; i < history+40; i++ {
					source.Feed([]byte(fmt.Sprintf("row %04d 中文🙂 reading position\r\n", i)))
				}
				phone.restoreSnapshot(source.Snapshot(), 80, 24)
				tt.Frame()
				phone.mu.Lock()
				after, _ := phone.v.screen().RowText(0)
				bar := phone.v.screen().Scrollbar()
				phone.mu.Unlock()
				if strings.TrimSpace(string(before)) == "" || string(before) != string(after) || offset != bar.Offset {
					t.Fatalf("reading position moved: before=%q after=%q offset=%d/%d", string(before), string(after), offset, bar.Offset)
				}
				if phone.Text() != source.Text() {
					t.Fatal("replacement appended duplicate history or lost output")
				}
			})
		}
	}
}

func TestSnapshotReplacementKeepsBottomAndChangesBuffers(t *testing.T) {
	loadLib(t)
	phone, err := New(Options{Conn: newPipe(), FixedCols: 80, FixedRows: 24})
	if err != nil {
		t.Fatal(err)
	}
	defer phone.Close()
	source, err := New(Options{Conn: newPipe(), FixedCols: 100, FixedRows: 32})
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	phone.Feed([]byte("\x1b[?1049hOLD FULLSCREEN"))
	source.Feed([]byte("fresh shell 中文🙂"))
	phone.restoreSnapshot(source.Snapshot(), 100, 32)
	if phone.Text() != source.Text() || phone.term.AltScreen() || !phone.term.AtBottom() {
		t.Fatal("snapshot retained stale alternate screen or lost bottom follow")
	}
	if c, r := phone.Size(); c != 100 || r != 32 {
		t.Fatal("replacement decoded with stale source geometry")
	}
}

func TestDisabledInputDiscardsPendingKeysAndAllowsReading(t *testing.T) {
	loadLib(t)
	phone, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer phone.Close()
	phone.Feed([]byte("kept while offline"))
	phone.SetInputEnabled(false)
	phone.Send([]byte("dangerous command\r"))
	phone.in.mu.Lock()
	queued := len(phone.in.queue)
	phone.in.mu.Unlock()
	if queued != 0 || !strings.Contains(phone.Text(), "kept while offline") {
		t.Fatal("disabled input queued commands or cleared reading content")
	}
	phone.SetInputEnabled(true)
	phone.in.mu.Lock()
	queued = len(phone.in.queue)
	phone.in.mu.Unlock()
	if queued != 0 {
		t.Fatal("reenabling input resurrected offline commands")
	}
}

type snapshotUpdate struct {
	cols, rows     int
	data, snapshot []byte
	err            error
}
type snapshotPipe struct {
	*pipe
	updates chan snapshotUpdate
}

func (p *snapshotPipe) ReadScreenUpdate(buf []byte) (int, int, int, []byte, error) {
	select {
	case u := <-p.updates:
		return copy(buf, u.data), u.cols, u.rows, u.snapshot, u.err
	case <-p.closed:
		return 0, 0, 0, nil, io.EOF
	}
}
func TestConnectionSnapshotReplacesScreenBeforeFollowingOutput(t *testing.T) {
	loadLib(t)
	conn := &snapshotPipe{pipe: newPipe(), updates: make(chan snapshotUpdate, 1)}
	term, err := New(Options{Conn: conn, FixedCols: 80, FixedRows: 24})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Feed([]byte("old history\r\nold screen"))
	tt := newTester(func() { View(term).Style(style.Width(style.Fill), style.Height(style.Fill)) }, 400, 200)
	conn.updates <- snapshotUpdate{cols: 100, rows: 32, snapshot: []byte("replacement")}
	waitFor(t, tt, "replacement snapshot", func() bool {
		cols, rows := term.Size()
		return cols == 100 && rows == 32 && term.Text() == "replacement"
	})
	conn.updates <- snapshotUpdate{cols: 100, rows: 32, data: []byte(" + increment")}
	waitFor(t, tt, "following increment", func() bool { return term.Text() == "replacement + increment" })
	term.Search("increment")
	waitFor(t, tt, "search of replaced output", func() bool { s := term.SearchStatus(); return !s.Searching && s.Total == 1 })
}

func TestOnResizeFixedGrid(t *testing.T) {
	loadLib(t)
	conn := &snapshotPipe{pipe: newPipe(), updates: make(chan snapshotUpdate, 3)}
	var sizes [][2]int
	var term *Terminal
	var err error
	term, err = New(Options{Conn: conn, FixedCols: 80, FixedRows: 24, OnResize: func(cols, rows int) {
		if c, r := term.Size(); c != cols || r != rows {
			t.Errorf("OnResize(%d, %d) saw size %d by %d", cols, rows, c, r)
		}
		sizes = append(sizes, [2]int{cols, rows})
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	conn.updates <- snapshotUpdate{cols: 100, rows: 32, snapshot: []byte("replacement")}
	conn.updates <- snapshotUpdate{cols: 100, rows: 32, data: []byte("same size")}
	conn.updates <- snapshotUpdate{cols: 120, rows: 40, data: []byte("larger"), err: io.EOF}
	wait.For(t, "Done", term.Done())
	if want := [][2]int{{100, 32}, {120, 40}}; !slices.Equal(sizes, want) {
		t.Errorf("OnResize saw %v, want %v", sizes, want)
	}
}
