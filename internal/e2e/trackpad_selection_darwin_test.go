//go:build darwin && !ios

package e2e

import (
	"slices"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/darwin"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestTrackpadMouseDragSelectsText(t *testing.T) {
	var built atomic.Bool
	w := newWindow(t, mygo.WindowOptions{Title: "Trackpad selection", Width: 400, Height: 200, TitleBarStyle: mygo.TitleBarHidden, Content: ui.View(func() {
		built.Store(true)
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(20)).Selectable().Children(func() {
			ui.Text("First paragraph.").Style(style.Height(30))
			ui.Text("Second paragraph.").Style(style.Height(30))
		})
	})})
	previousMenu := mygo.App.Menu()
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleEditMenu}}))
	defer mygo.App.SetMenu(previousMenu)
	clipboard := mygo.Clipboard.ReadText()
	defer mygo.Clipboard.WriteText(clipboard)
	w.Focus()
	waitOnScreen(w)
	eventually(t, "the trackpad window focused", w.IsFocused)
	eventually(t, "view built", built.Load)
	for _, reverse := range []bool{false, true} {
		points := [][2]float64{{20, 28}, {200, 78}, {380, 78}}
		if reverse {
			slices.Reverse(points)
		}
		var ok bool
		mygo.RunOnMain(func() { ok = darwin.TestTrackpadDrag(w.NativeHandle(), points) })
		if !ok {
			t.Fatal("AppKit did not preserve the trackpad mouse subtype")
		}
		eventually(t, "Copy enabled after trackpad drag", func() bool {
			enabled, err := menuItemEnabled(w, "Edit", "Copy")
			return err == nil && enabled
		})
		mygo.Clipboard.WriteText("before copy")
		if err := activateMenu(w, "Edit", "Copy"); err != nil {
			t.Fatal(err)
		}
		eventually(t, "trackpad selection copied", func() bool { return mygo.Clipboard.ReadText() == "First paragraph.\nSecond paragraph." })
	}
	// A trackpad double click must select a word immediately, without a hold.
	var ok bool
	mygo.RunOnMain(func() { ok = darwin.TestTrackpadDoubleClick(w.NativeHandle(), 25, 28) })
	if !ok {
		t.Fatal("AppKit did not preserve the double-click subtype")
	}
	mygo.Clipboard.WriteText("before double-click copy")
	eventually(t, "trackpad double-click word copied", func() bool {
		if err := activateMenu(w, "Edit", "Copy"); err != nil {
			return false
		}
		return mygo.Clipboard.ReadText() == "First"
	})
}
