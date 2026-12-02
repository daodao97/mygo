package ui

import "testing"

// The item a container keeps for a child is the one it built, even when
// the child's measure grows the scratch while it is built: the measure
// lays out the containers in the child, and the scratch they are laid
// out in grows, which moves the items the container is building.
func TestItemsSurviveTheScratchGrowing(t *testing.T) {
	var root *node
	var second, third *node
	tt := coreNewTester(func(c *context) {
		root = coreColumn(c).Width(300).Children(func() {
			// The first child is a row of many boxes: measuring it lays
			// them out, and the scratch they are laid out in grows
			// while the column's own items are built.
			coreRow(c).Children(func() {
				for range 100 {
					coreBox(c).Size(10, 10)
				}
			})
			second = coreBox(c).Size(20, 20)
			third = coreBox(c).Size(30, 30)
		})
	}, 300, 500)
	// The scratch is let go of, so that the layout grows it again, and the
	// tree is laid out again, so that it is measured again.
	tt.rt.flex.items = nil
	forgetLayout(root)
	layoutBox(root, root.w, root.h)
	wantSize(t, "the second", second, 20, 20)
	wantSize(t, "the third", third, 30, 30)
	if second.y != 10 || third.y != 30 {
		t.Errorf("the second is at %v and the third at %v, want 10 and 30", second.y, third.y)
	}
}
