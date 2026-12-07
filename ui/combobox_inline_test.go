package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestComboboxInlineChoiceAndFocus(t *testing.T) {
	for _, action := range []string{"first", "arrows", "click"} {
		t.Run(action, func(t *testing.T) {
			query := NewSignal("")
			picked, count := "", 0
			tt := NewTester(func() {
				p := ComboboxBase(query)
				p.Input.Label("Search").AutoFocus()
				p.Inline(func(panel Element) {
					panel.Style(style.Width(style.Fill))
					for _, value := range []string{"Alpha", "Beta"} {
						v := value
						p.Item(v).Style(style.Height(30)).OnClick(func() {
							picked, count = v, count+1
						}).Children(func() { Text(v) })
					}
				})
			}, 300, 200)
			want := "Alpha"
			switch action {
			case "arrows":
				tt.Key(0, KeyDown)
				tt.Key(0, KeyUp)
				tt.Key(0, KeyDown)
				want = "Beta"
			case "click":
				if err := tt.Click("Beta"); err != nil {
					t.Fatal(err)
				}
				want = "Beta"
			}
			if action != "click" {
				tt.Key(0, KeyEnter)
			}
			tt.Frame()
			if picked != want || count != 1 || !tt.Focused("Search") {
				t.Fatalf("picked %q, count %d, focused %v", picked, count, tt.Focused("Search"))
			}
		})
	}
}

func TestComboboxInlineEmptyAndFiltering(t *testing.T) {
	query := NewSignal("")
	picked := ""
	all := []string{"Alpha", "Beta"}
	tt := NewTester(func() {
		p := ComboboxBase(query)
		p.Input.Label("Search").AutoFocus()
		filtered := func() []string {
			q := strings.ToLower(query.Get())
			var out []string
			for _, value := range all {
				if strings.Contains(strings.ToLower(value), q) {
					out = append(out, value)
				}
			}
			return out
		}
		p.Inline(func(panel Element) {
			For(filtered, func(v string) string { return v }, func(value string) {
				v := value
				p.Item(v).Style(style.Height(30)).OnClick(func() {
					picked = v
				}).Children(func() { Text(v) })
			})
			Show(func() bool { return len(filtered()) == 0 }, func() {
				Text("No matches")
			})
		})
	}, 300, 200)
	tt.Type("zz")
	if !tt.HasText("No matches") {
		t.Fatal("empty message hidden")
	}
	tt.Key(0, KeyEnter)
	if picked != "" {
		t.Fatal("empty list chose an old option")
	}
	tt.Key(Cmd, KeyA)
	tt.Type("beta")
	tt.Key(0, KeyEnter)
	if picked != "Beta" {
		t.Fatalf("filtered choice %q", picked)
	}
}

func TestComboboxInlineEscapeClosesContainingDialog(t *testing.T) {
	open := NewSignal(true)
	query := NewSignal("")
	tt := NewTester(func() {
		Dialog(open, func(Element) {
			p := ComboboxBase(query)
			p.Input.Label("Search").AutoFocus()
			p.Inline(func(panel Element) {
				p.Item("Alpha").Children(func() { Text("Alpha") })
			})
			Button("Other")
		})
	}, 400, 300)
	tt.Key(0, KeyTab)
	if !tt.HasText("Alpha") || !tt.Focused("Other") {
		t.Fatal("inline options closed when the field lost focus")
	}
	tt.Key(0, KeyEscape)
	if open.Peek() || tt.HasText("Alpha") {
		t.Fatal("Escape did not close the containing dialog")
	}
}

func TestComboboxInlineFieldLeavesEscapeToDialog(t *testing.T) {
	open := NewSignal(true)
	query := NewSignal("")
	tt := NewTester(func() {
		Dialog(open, func(Element) {
			p := ComboboxBase(query)
			p.Input.Label("Search").AutoFocus()
			p.Inline(func(panel Element) {
				p.Item("Alpha").Children(func() { Text("Alpha") })
			})
		})
	}, 400, 300)
	tt.Type("al")
	if !tt.Focused("Search") {
		t.Fatal("the field did not take the focus")
	}
	tt.Key(0, KeyEscape)
	if open.Peek() {
		t.Fatal("Escape in the field did not close the containing dialog")
	}
}

func TestComboboxInlineScrollAndAccessibility(t *testing.T) {
	query := NewSignal("")
	tt := NewTester(func() {
		p := ComboboxBase(query)
		p.Input.Label("Search").AutoFocus()
		p.Inline(func(panel Element) {
			panel.Style(style.Height(120), style.Overflow(style.Scroll))
			for i := range 40 {
				value := fmt.Sprintf("Option %02d", i)
				p.Item(value).Label(value).Style(style.Height(24)).Children(func() { Text(value) })
			}
		})
	}, 300, 220)
	tt.send(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	var f platform.AccessNode
	var ok bool
	for _, n := range tt.h.access.Nodes {
		if n.ID == tt.h.access.Focus {
			f, ok = n, true
			break
		}
	}
	if !ok || f.Label != "Option 00" || f.PosInSet != 1 || f.SetSize != 40 {
		t.Fatalf("initial accessible choice %+v", f)
	}
	first, _ := tt.Find("Option 00")
	x, y := first.X+first.W/2, first.Y+first.H/2
	tt.MoveTo(Point{x, y})
	for range 15 {
		tt.Scroll(Point{x, y}, 0, 120)
	}
	last, _ := tt.Find("Option 39")
	if last.H == 0 || last.Y > first.Y+120 {
		t.Fatalf("wheel pulled back to highlight: %v", last)
	}
	tt.MoveTo(Point{295, 215})
	for range 30 {
		tt.Key(0, KeyUp)
	}
	top, _ := tt.Find("Option 05")
	if top.Y < first.Y || top.Y+top.H > first.Y+120 {
		t.Fatalf("arrow did not reveal earlier option: %v", top)
	}
}
