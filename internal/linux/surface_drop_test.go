//go:build linux && !android && (amd64 || arm64)

package linux

import (
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// Hyprland says Move for whatever may move, and GDK tells no more: files of
// other apps can be copied still, and the drop finishes with none, so that
// no source deletes them (#3587). Elsewhere, and for drags of the app's
// own, Move alone is that.
func TestFilesHyprlandOffersToMove(t *testing.T) {
	savedActions, savedFormats, savedDrag := gdkDropGetActions, gdkDropGetFormats, gdkDropGetDrag
	savedTypes, savedBackend := gdkContentFormatsGetMimeTypes, theBackend
	t.Cleanup(func() {
		gdkDropGetActions, gdkDropGetFormats, gdkDropGetDrag = savedActions, savedFormats, savedDrag
		gdkContentFormatsGetMimeTypes, theBackend = savedTypes, savedBackend
		delete(dragSources, 5)
	})
	var actions int32
	var mimes [1]*byte
	var drag ptr
	gdkDropGetActions = func(ptr) int32 { return actions }
	gdkDropGetFormats = func(ptr) ptr { return 1 }
	gdkDropGetDrag = func(ptr) ptr { return drag }
	gdkContentFormatsGetMimeTypes = func(_ ptr, n *uintptr) ptr {
		*n = 1
		return ptr(unsafe.Pointer(&mimes[0]))
	}
	dragSources[5] = &surface{dragRequest: &platform.DragRequest{}}

	const both = gdkActionCopy | gdkActionMove
	for _, tc := range []struct {
		name            string
		hyprland, onX11 bool
		mime            string
		drag            ptr
		actions         int32
		want            transfer.Operation // for a target that copies
		finish          int32
	}{
		{"files on Hyprland", true, false, "text/uri-list", 0, gdkActionMove, transfer.Copy, 0},
		{"files that can be copied", true, false, "text/uri-list", 0, both, transfer.Copy, gdkActionCopy},
		{"files on another compositor", false, false, "text/uri-list", 0, gdkActionMove, transfer.None, 0},
		{"files through XWayland", true, true, "text/uri-list", 0, gdkActionMove, transfer.None, 0},
		{"files of the app", true, false, "text/uri-list", 5, gdkActionMove, transfer.None, 0},
		{"text", true, false, "text/plain", 0, gdkActionMove, transfer.None, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			signature := ""
			if tc.hyprland {
				signature = "abc_1"
			}
			t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", signature)
			theBackend = &Backend{onX11: tc.onX11}
			actions, drag, mimes[0] = tc.actions, tc.drag, cs(tc.mime)
			d, _ := gtkOffer(1)
			got := transfer.Negotiate(d.Offer.Operations, transfer.Copy, d.Offer.Suggested)
			if got != tc.want {
				t.Errorf("offered %v, copying it is %v, want %v", d.Offer.Operations, got, tc.want)
			}
			if finish := dropAction(1, got != transfer.None, got); finish != tc.finish {
				t.Errorf("finishes with %d, want %d", finish, tc.finish)
			}
		})
	}
}
