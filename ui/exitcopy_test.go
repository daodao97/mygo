package ui

import (
	"testing"
	"time"
)

// An element that goes with an Exit as another element is built in its
// place, under the same identity, leaves as it showed: its copy is taken
// of the node it was built in the frame before, which the element built
// in its place does not take (#1974).
func TestExitCopyKeepsWhatTheElementShowed(t *testing.T) {
	for _, keyed := range []string{"place", "early", "late"} {
		t.Run(keyed, func(t *testing.T) {
			first := true
			tt, now := clockTester(func(c *context) {
				coreColumn(c).Children(func() {
					if keyed == "early" {
						c.nextKey, c.keySet = "k", true
					}
					var e *node
					if first {
						e = coreText(c, "before").Transition(ElementTransition{Exit: &Motion{Opacity: 0}})
					} else {
						e = coreText(c, "after")
					}
					if keyed == "late" {
						e.Key("k")
					}
				})
			}, 200, 100)
			first = false
			*now = now.Add(10 * time.Millisecond)
			tt.Frame()
			var ghost, live *node
			for e := tt.rt.c.root.first.first; e != nil; e = e.next {
				if e.leaving != 0 {
					ghost = e
				} else {
					live = e
				}
			}
			if ghost == nil || live == nil {
				t.Fatal("no copy going beside the element built in its place")
			}
			if ghost.text != "before" || live.text != "after" {
				t.Fatalf("the copy going shows %q and the element in its place %q, want \"before\" and \"after\"", ghost.text, live.text)
			}
			// Once the copy is gone, the node it was taken of is back in
			// the pool: the pool holds the nodes of the tree alone.
			for range 3 {
				*now = now.Add(time.Second)
				tt.Frame()
			}
			n := 0
			var count func(e *node)
			count = func(e *node) {
				n++
				for c := e.first; c != nil; c = c.next {
					count(c)
				}
			}
			count(tt.rt.c.root)
			if int(tt.rt.c.used) != n || len(tt.rt.loose) != 0 {
				t.Fatalf("the pool holds %d nodes (%d loose) for a tree of %d", tt.rt.c.used, len(tt.rt.loose), n)
			}
		})
	}
}

// The copy of an element going with an Exit holds the elements inside it
// as they showed, also when the element built in its place builds its
// children under the same identities: the same place without a Transition,
// or a Key given after Children, which leaves the children their
// positional identities (#2691).
func TestExitCopyKeepsTheChildren(t *testing.T) {
	for _, keyed := range []string{"place", "early", "late"} {
		t.Run(keyed, func(t *testing.T) {
			first := true
			tt, now := clockTester(func(c *context) {
				coreColumn(c).Children(func() {
					if keyed == "early" {
						c.nextKey, c.keySet = first, true
					}
					e := coreRow(c)
					e.Children(func() {
						if first {
							coreText(c, "before")
						} else {
							coreText(c, "after")
						}
					})
					if keyed == "late" {
						e.Key(first)
					}
					if first || keyed != "place" {
						e.Transition(ElementTransition{Exit: &Motion{Opacity: 0}})
					}
				})
			}, 200, 100)
			first = false
			*now = now.Add(10 * time.Millisecond)
			tt.Frame()
			var ghost, live *node
			for e := tt.rt.c.root.first.first; e != nil; e = e.next {
				if e.leaving != 0 {
					ghost = e
				} else {
					live = e
				}
			}
			if ghost == nil || live == nil {
				t.Fatal("no copy going beside the element built in its place")
			}
			if ghost.first == nil || live.first == nil {
				t.Fatalf("the copy going has a child: %v, the element in its place: %v", ghost.first != nil, live.first != nil)
			}
			if ghost.first.text != "before" || live.first.text != "after" {
				t.Fatalf("the copy going shows %q and the element in its place %q, want \"before\" and \"after\"", ghost.first.text, live.first.text)
			}
			for range 3 {
				*now = now.Add(time.Second)
				tt.Frame()
			}
			n := 0
			var count func(e *node)
			count = func(e *node) {
				n++
				for c := e.first; c != nil; c = c.next {
					count(c)
				}
			}
			count(tt.rt.c.root)
			if int(tt.rt.c.used) != n || len(tt.rt.loose) != 0 {
				t.Fatalf("the pool holds %d nodes (%d loose) for a tree of %d", tt.rt.c.used, len(tt.rt.loose), n)
			}
		})
	}
}
