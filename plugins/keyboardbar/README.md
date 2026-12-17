# keyboardbar

`keyboardbar.Bar` draws a row of buttons that preserve the input's focus
and any text being composed. Place it last in a column filling the window
so it sits above a phone's software keyboard. The Go-only plugin also
works on desktops and in headless tests.

```go
func terminalKeys(field ui.Element, onAction func(string)) {
	ui.Show(field.Focused, func() {
		expanded := ui.NewSignal(false)
		keyboardbar.Bar([]keyboardbar.Action{
			{ID: "tab", Label: "Tab"},
			{Label: "More", Items: []keyboardbar.Action{
				{ID: "esc", Label: "Esc"},
			}},
		}, expanded, onAction)
	})
}
```

Tapping More toggles the panel above the row. Other buttons send their
`ID` to `onAction`, or their `LongPressID` on a long press if configured.
Pass `nil` for `expanded` if no action has `Items`.

For software modifiers, call `ModifierLatch.Tap` to arm a modifier or
`Lock` to keep it active. Read `Active()` when sending a key, then call
`Consume()` to release one-shot modifiers.
