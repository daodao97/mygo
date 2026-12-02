package ui

import "testing"

// A short row of children with definite heights is as tall as the tallest
// outer child, whatever it gives them along the main axis. Hidden and
// absolute children take no room, automatic cross margins are zero while
// measuring, and the minimum and maximum heights still bind.
func TestDefiniteRowHeight(t *testing.T) {
	var row *node
	coreNewTester(func(c *context) {
		row = coreRow(c).Width(100).Children(func() {
			coreBox(c).Height(10).Grow(1).MarginTop(2).MarginBottom(3)
			coreBox(c).Height(20).MinHeight(25)
			coreBox(c).Height(100).Hidden(true)
			coreBox(c).Height(200).Absolute()
		})
	}, 100, 100)

	if h, ok := definiteRowHeight(row); !ok || h != 25 {
		t.Fatalf("definiteRowHeight = %v, %v, want 25, true", h, ok)
	}
	forgetLayout(row)
	if h := naturalHeight(row, 100, inf); h != 25 {
		t.Fatalf("naturalHeight = %v, want 25", h)
	}
	if row.nmeasure != 1 {
		t.Fatalf("naturalHeight kept %d measurements, want 1", row.nmeasure)
	}
}

// A row with an automatic or percentage height, or a child aligning its
// baseline, needs the full layout. The fast path must leave those cases to
// contentHeight rather than guessing a height from the other children.
func TestDefiniteRowHeightFallsBack(t *testing.T) {
	for _, tt := range []struct {
		name  string
		child func(*context)
	}{
		{"automatic", func(c *context) {
			coreBox(c).Children(func() { coreBox(c).Height(10) })
		}},
		{"percentage", func(c *context) { coreBox(c).HeightPercent(50) }},
		{"baseline", func(c *context) { coreBox(c).Height(10).AlignSelf(Baseline) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var row *node
			coreNewTester(func(c *context) {
				row = coreRow(c).Width(100).Children(func() { tt.child(c) })
			}, 100, 100)
			if _, ok := definiteRowHeight(row); ok {
				t.Fatal("definiteRowHeight took a row that needs the full layout")
			}
			forgetLayout(row)
			want := contentHeight(row, row.w-row.padX()) + row.padY()
			forgetLayout(row)
			if got := naturalHeight(row, row.w, inf); got != want {
				t.Fatalf("naturalHeight = %v, want %v from the full layout", got, want)
			}
		})
	}
}
