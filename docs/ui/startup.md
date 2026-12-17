# Startup

`ui.Startup` holds an application-defined startup view until the window's
first frame has been presented and the application marks itself ready.
It then crossfades to the content. Both views use ordinary MyGo UI components
and inherit the current theme.

```go
func openWindow(load, content func()) *mygo.Window {
	ready := ui.NewSignal(false)
	startup := ui.Startup{Ready: ready, Duration: 600 * time.Millisecond}
	window := mygo.NewWindow(mygo.WindowOptions{
		Content: ui.View(func() {
			startup.View(func() { ui.Text("Loading…") }, content)
		}),
	})
	go func() {
		load()
		window.Update(func() { ready.Set(true) })
	}()
	return window
}
```

Use a signal if the app loads data in the background. `window.Update`
sets the signal on the UI thread. Set `Ready: true` to wait only for the
first frame. Each mounted startup view transitions once, independently
in each window. Setting the signal back to false does not replay it.

A zero `Duration` uses 200ms. `Ease` defaults to `ui.EaseInOut`.
Enabling Reduce Motion skips the fade, even while it is in progress.
Content is built when the transition begins and cannot receive pointer,
keyboard or accessibility actions until it ends.

Set `SkipTransition: true` to display content as soon as readiness and
first-frame presentation are complete. `Duration` controls only the crossfade.

Headless tests acknowledge their first rendered frame. `Startup` manages
the UI after Go starts. Configure the operating system's launch screen
separately when packaging the app.
