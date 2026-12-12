//go:build linux && !android && (amd64 || arm64)

package linux

import "github.com/egoist/mygo/transfer"

var (
	gdkDisplayGetPrimaryClipboard func(display ptr) ptr
	gdkClipboardGetContent        func(cb ptr) ptr
)

// SetPrimarySelection publishes the surface's selection through GDK on
// both X11 and Wayland. An empty selection relinquishes only our offer.
func (s *surface) SetPrimarySelection(text string) {
	if text == "" {
		s.clearPrimarySelection()
		return
	}
	if gdkDisplayGetPrimaryClipboard == nil {
		mustBind(libGTK, &gdkDisplayGetPrimaryClipboard, "gdk_display_get_primary_clipboard")
		mustBind(libGTK, &gdkClipboardGetContent, "gdk_clipboard_get_content")
		bindClipboardSetContent()
	}
	board := gdkDisplayGetPrimaryClipboard(gtkWidgetGetDisplay(s.area))
	_, provider := newLazyContent(transfer.TextData(text), nil, nil)
	if !gdkClipboardSetContent(board, provider) {
		gObjectUnref(provider)
		return
	}
	if s.primaryOffer != 0 {
		gObjectUnref(s.primaryOffer)
	}
	s.primaryBoard, s.primaryOffer = board, provider
}

func (s *surface) clearPrimarySelection() {
	if s.primaryOffer == 0 {
		return
	}
	if gdkClipboardGetContent(s.primaryBoard) == s.primaryOffer {
		gdkClipboardSetContent(s.primaryBoard, 0)
	}
	gObjectUnref(s.primaryOffer)
	s.primaryBoard, s.primaryOffer = 0, 0
}
