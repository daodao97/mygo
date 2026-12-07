package markdown

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestViewMenu checks that Options.Menu adds its items after the view's
// own, told the Markdown of the selection, "" without one.
func TestViewMenu(t *testing.T) {
	const src = "Some **bold** words.\n\nA second paragraph."
	var quoted []string
	o := &Options{
		Reveal: &Reveal{Unit: AtOnce},
		Menu: func(m *ui.Menu, selection string) {
			m.Item("Quote").OnClick(func() {
				quoted = append(quoted, selection)
			})
		},
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10)).Children(func() { View(src, o) })
	}, 600, 400)
	if err := tt.RightClick("A second paragraph."); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	if len(menu) < 2 || !slices.Equal(menu[len(menu)-2:], []string{"-", "Quote"}) || !slices.Contains(menu, "Copy") {
		t.Fatalf("menu %q, want the view's items, then Quote", menu)
	}
	if err := tt.ChooseMenuItem("Select All"); err != nil {
		t.Fatal(err)
	}
	if err := tt.RightClick("A second paragraph."); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Quote"); err != nil {
		t.Fatal(err)
	}
	if len(quoted) != 1 || quoted[0] != src {
		t.Fatalf("quoted %q, want the selection's Markdown %q", quoted, src)
	}
}

// TestViewMenuShared checks that a view sharing its selection leaves the
// menu to the container around it and does not ask Menu.
func TestViewMenuShared(t *testing.T) {
	asked := false
	o := &Options{ShareSelection: true, Menu: func(*ui.Menu, string) { asked = true }}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10)).Selectable().ContextMenu(func(m *ui.Menu) { m.EditItems() }).Children(func() {
			View("Shared text.", o)
		})
	}, 600, 400)
	if err := tt.RightClick("Shared text."); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(tt.Menu(), "Quote") || asked {
		t.Fatalf("a shared view asked Menu: %q", tt.Menu())
	}
}
