# terminal

A terminal for [MyGo](https://github.com/egoist/mygo) apps of native UI: a
view that runs the user's shell, or any program, in a pseudo-terminal, with
[Ghostty](https://ghostty.org)'s terminal emulator, libghostty-vt, loaded
at run time with no cgo.

```go
import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

term, err := terminal.New(terminal.Options{})
// ...
mygo.NewWindow(mygo.WindowOptions{Title: "Terminal", Content: ui.View(func() {
	terminal.View(term).Style(s.Width(s.Fill), s.Height(s.Fill)).Focus()
})})
```

See [the documentation](../../docs/plugins/terminal.md), and
`examples/terminal` for an app.

`go generate` here builds libghostty-vt for the supported desktops with Zig, from
the commit of Ghostty in `internal/libbuild`, into `build/`, and writes
`mygo-plugin.json`, which names the files and their SHA-256 for the CLI and
this package: publish them as the assets of the release that file points
at. It writes `ghostty_themes.go` too, the themes that Ghostty ships, which
`go run ./internal/libbuild -themes` writes alone, without Zig.

This fork adds fixed grids for remote sessions, selection text and anchors,
software key encoding, and optional adaptive colors. Use `SelectOnDrag` to
select text when a program tracks the mouse, and `SelectOnDragInAltScreen`
to extend this to full-screen programs. The manifest supplies libghostty-vt
for macOS, Linux and Windows only. For application menus, `Terminal.EditMenu`
adds Copy, Paste and Select All.
