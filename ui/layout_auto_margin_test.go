package ui

import "testing"

// An item with an automatic margin along the main axis takes the room
// that is left, and the items around it are placed as they are: the
// layout counts the automatic margins of a line to give them that room,
// and the walk that counts them is skipped when no item has one.
func TestAutoMarginTakesTheRoomLeft(t *testing.T) {
	var second *node
	coreNewTester(func(c *context) {
		coreRow(c).Width(100).Height(20).Children(func() {
			coreBox(c).Width(20).Height(10)
			second = coreBox(c).Width(20).Height(10).Margin(Auto, Auto)
		})
	}, 100, 100)
	// The row leaves 60 for the margins, 30 at each end of the second
	// item, which is at 20 + 30.
	if second.x != 50 {
		t.Errorf("the item with the automatic margins is at %v, want 50", second.x)
	}
	wantSize(t, "the item with the automatic margins", second, 20, 10)
}

// A column's items with an automatic margin along the main axis take the
// room that is left the same way.
func TestAutoMarginInAColumn(t *testing.T) {
	var second *node
	coreNewTester(func(c *context) {
		coreColumn(c).Width(100).Height(100).Children(func() {
			coreBox(c).Width(20).Height(20)
			second = coreBox(c).Width(20).Height(20).Margin(Auto, Auto)
		})
	}, 100, 100)
	// The column leaves 60 for the margins, 30 above and below the
	// second item, which is at 20 + 30.
	if second.y != 50 {
		t.Errorf("the item with the automatic margins is at %v, want 50", second.y)
	}
	wantSize(t, "the item with the automatic margins", second, 20, 20)
}
