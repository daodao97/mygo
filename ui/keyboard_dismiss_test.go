package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestContextBlurClearsFocusAndTextInput(t *testing.T) {
	val := NewSignal("hello")
	var focused bool
	var ctx *Context
	tt := NewTester(func() {
		ctx = Current()
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			TextInput(val).Label("Note").OnFocus(func(f bool) { focused = f }).Style(style.Width(200), style.Height(36))
		})
	}, 320, 240)
	defer tt.Close()

	// Blurring when nothing is focused is a no-op.
	ctx.Blur()
	if focused || tt.h.input.Active {
		t.Fatalf("unexpected focus after initial blur: focused=%v active=%v", focused, tt.h.input.Active)
	}

	if err := tt.Click("Note"); err != nil {
		t.Fatal(err)
	}
	if !focused || !tt.h.input.Active {
		t.Fatalf("input did not focus: focused=%v active=%v", focused, tt.h.input.Active)
	}

	ctx.Blur()
	if focused || tt.h.input.Active {
		t.Fatalf("Blur did not clear focus/text input: focused=%v active=%v", focused, tt.h.input.Active)
	}
}

func TestKeyboardDismissOnTouchPan(t *testing.T) {
	for _, dismiss := range []bool{false, true} {
		name := "disabled"
		if dismiss {
			name = "enabled"
		}
		t.Run(name, func(t *testing.T) {
			val := NewSignal("draft")
			var focused bool
			tt := NewTester(func() {
				Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					scroll := ScrollView().Style(style.Width(style.Fill), style.Height(180))
					if dismiss {
						scroll.KeyboardDismiss()
					}
					scroll.Children(func() {
						Column().Style(style.Width(style.Fill), style.Height(500)).Children(func() {
							Text("Message list").Style(style.Height(40))
						})
					})
					TextInput(val).Label("Composer").OnFocus(func(f bool) { focused = f }).Style(style.Width(style.Fill), style.Height(40))
				})
			}, 320, 240)
			defer tt.Close()

			tt.FingerDown(Point{160, 200})
			tt.FingerUp(Point{160, 200})
			if !focused || !tt.h.input.Active {
				t.Fatalf("composer did not focus on tap: focused=%v active=%v", focused, tt.h.input.Active)
			}

			// Drag the scroll view past touch slop.
			tt.FingerDown(Point{160, 120})
			tt.FingerMove(Point{160, 80})
			tt.FingerUp(Point{160, 80})

			if dismiss {
				if focused || tt.h.input.Active {
					t.Fatalf("pan with KeyboardDismiss kept focus: focused=%v active=%v", focused, tt.h.input.Active)
				}
			} else {
				if !focused || !tt.h.input.Active {
					t.Fatalf("pan without KeyboardDismiss cleared focus: focused=%v active=%v", focused, tt.h.input.Active)
				}
			}
		})
	}
}
