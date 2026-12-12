package ui

import "github.com/egoist/mygo/internal/platform"

// primarySelectionSurface is implemented by surfaces with a system PRIMARY
// selection independent of the ordinary clipboard.
type primarySelectionSurface interface {
	SetPrimarySelection(text string)
}

func (e *engine) primarySelection() primarySelectionSurface {
	if h, ok := e.host.(interface {
		primarySelection() primarySelectionSurface
	}); ok {
		return h.primarySelection()
	}
	return nil
}

// primaryKey is the focused editor's selection as the input method sees
// it, and a TextInputClient's Selection, which change with the selection
// but not as the editor scrolls.
type primaryKey struct {
	id         nodeID
	text       string
	start, end int
	sel        TextInputSelection
}

// updatePrimary offers the focused editor's selection as PRIMARY, reading
// its text only when an event or its input state may have changed it.
func (e *engine) updatePrimary(ed textEditor, state platform.TextInputState) {
	primary := e.primarySelection()
	if primary == nil {
		return
	}
	key := primaryKey{id: e.focused, text: state.Text, start: state.Start, end: state.End}
	if ce, ok := ed.(*clientEditor); ok {
		// Its input state has no text: the app may select from code.
		if c := ce.client(); c != nil {
			key.sel = c.Selection()
		}
	}
	if !e.primaryStale && key == e.primaryKey {
		return
	}
	e.primaryStale, e.primaryKey = false, key
	if editor, ok := ed.(interface {
		primarySelectionText(platform.TextInputState) string
	}); ok {
		source := Element{c: e.ctx, id: e.focused, gen: e.n(e.focused).gen}
		e.publishPrimary(primary, source, editor.primarySelectionText(state))
	}
}

func (e *engine) publishPrimary(primary primarySelectionSurface, source Element, text string) {
	if source == e.primarySource && text == e.primaryText || text == "" && source != e.primarySource {
		return
	}
	e.primarySource, e.primaryText = source, text
	primary.SetPrimarySelection(text)
}

func (ed *textEdit) primarySelectionText(platform.TextInputState) string {
	if ed.password || ed.isComposing() {
		return ""
	}
	return ed.selected()
}

func (ed *clientEditor) primarySelectionText(platform.TextInputState) string {
	c := ed.client()
	if c == nil {
		return ""
	}
	if _, marked := c.MarkedRange(); marked {
		return ""
	}
	if p, ok := c.(interface{ PrimarySelectionText() string }); ok {
		return p.PrimarySelectionText()
	}
	r := c.Selection().Range
	if r.Start == r.End {
		return ""
	}
	text, _ := c.TextForRange(r)
	return text
}

func (c textClient) primarySelectionText(state platform.TextInputState) string {
	if p, ok := c.tc.(interface{ PrimarySelectionText() string }); ok {
		return p.PrimarySelectionText()
	}
	if state.Start < state.End {
		runes := []rune(state.Text)
		start := min(max(0, state.Start), len(runes))
		end := min(max(0, state.End), len(runes))
		return string(runes[start:end])
	}
	return ""
}
