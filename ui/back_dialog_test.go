package ui

import "testing"

// After a dialog closes, the window's shortcuts behind it take keys again,
// so the surface hears that the window takes back, without another input.
func TestBackAfterADialogCloses(t *testing.T) {
	enableTouch()
	open := true
	tt := NewTester(func(c *Context) {
		c.Shortcut(0, KeyBack) // a page that goes back
		Text(c, "page")
		DialogBase(c, &open, func(backdrop, panel Element) {
			panel.Children(func() { Text(c, "dialog") })
		})
	}, 400, 400)
	tt.Frame()
	if !tt.rt.backSent {
		t.Fatal("with the dialog, the surface was told that the window does not take back")
	}
	open = false
	tt.Frame()
	if !tt.rt.backSent {
		t.Error("after the dialog closed, the surface was told that the window does not take back")
	}
	if tt.FramePending() {
		t.Error("the view still asks for frames after the dialog closed")
	}
}
