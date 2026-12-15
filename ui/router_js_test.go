//go:build js

package ui

import (
	"syscall/js"
	"testing"
)

func TestRouterBrowserLocation(t *testing.T) {
	u := js.Global().Get("URL").New("https://example.com/app/auth/callback?code=a%2Bb&state=ok#/notes/42")
	r := NewRouter("/")
	r.Replace(r.browserLocation(u))
	if r.Location() != "/notes/42" || r.browserURL() != "#/notes/42" {
		t.Fatalf("fragment: %q at %q", r.Location(), r.browserURL())
	}
	r.HistoryMode, r.BasePath = HistoryPath, "app/"
	r.Replace(r.browserLocation(u))
	if r.Path() != "/auth/callback" || r.Query("code") != "a+b" || r.Query("state") != "ok" {
		t.Fatalf("callback: %q", r.Location())
	}
	r.Push("edit")
	r.Push("?tab=2")
	if got := r.browserURL(); got != "/app/auth/edit?tab=2" {
		t.Errorf("relative navigation: %q", got)
	}
	r.Back()
	r.Back()
	if got := r.browserURL(); got != "/app/auth/callback?code=a%2Bb&state=ok" {
		t.Errorf("back: %q", got)
	}
}

func TestRouterBrowserQuery(t *testing.T) {
	r := NewRouter("/start")
	r.HistoryMode = HistoryPath
	r.Push("/search?name=O'Reilly&code=a%2Bb%26c&title=Go UI")
	u := js.Global().Get("URL").New(r.browserURL(), "https://example.com")
	r.Push("/more")
	h := tabHistory{r: r}
	h.popped(js.ValueOf(map[string]any{stateKey: 1}), r.browserLocation(u))
	if r.Query("name") != "O'Reilly" || r.Query("code") != "a+b&c" || r.Query("title") != "Go UI" {
		t.Fatalf("search after browser back: %q", r.Location())
	}
	r.Back()
	if r.Location() != "/start" {
		t.Errorf("router back after browser back: %q", r.Location())
	}
}

// A query the browser escapes is still the entry's as the browser goes back
// to it in the fragment too.
func TestRouterBrowserFragmentQuery(t *testing.T) {
	r := NewRouter("/start")
	r.Push("/search?name=O'Reilly&title=Go UI")
	u := js.Global().Get("URL").New(r.browserURL(), "https://example.com")
	r.Push("/more")
	h := tabHistory{r: r}
	h.popped(js.ValueOf(map[string]any{stateKey: 1}), r.browserLocation(u))
	if r.Query("name") != "O'Reilly" || r.Query("title") != "Go UI" || !r.CanGoBack() || !r.CanGoForward() {
		t.Fatalf("after browser back: %q, back %v, forward %v", r.Location(), r.CanGoBack(), r.CanGoForward())
	}
}

// The app opened at its root shows the router's own first page, as without
// a fragment, and "/" where the router went there itself.
func TestRouterBrowserFirstLocation(t *testing.T) {
	entry := js.ValueOf(map[string]any{stateKey: 3})
	for _, tc := range []struct {
		url   string
		state js.Value
		want  string
	}{
		{"/app/", js.Null(), "/notes"},
		{"/app", js.Null(), "/notes"},
		{"/app/", entry, "/"},
		{"/app/?code=1", js.Null(), "/?code=1"},
		{"/app/settings", js.Null(), "/settings"},
	} {
		r := NewRouter("/notes")
		r.HistoryMode, r.BasePath = HistoryPath, "/app"
		u := js.Global().Get("URL").New(tc.url, "https://example.com")
		if got := r.firstLocation(u, tc.state); got != tc.want {
			t.Errorf("at %s: got %q, want %q", tc.url, got, tc.want)
		}
	}
	r := NewRouter("/notes")
	if got := r.firstLocation(js.Global().Get("URL").New("https://example.com/app/"), js.Null()); got != "" {
		t.Errorf("without a fragment: got %q", got)
	}
}

func TestRouterBasePath(t *testing.T) {
	for _, tc := range []struct{ base, path, want string }{
		{"", "/notes/a%2Fb", "/notes/a%2Fb"},
		{"/", "/notes", "/notes"},
		{"/app/", "/app", "/"},
		{"app", "/app/", "/"},
		{"/app", "/apple/42", "/apple/42"},
		{"/app", "/%61pp/auth/callback", "/auth/callback"},
		{"/app", "/%61pp/notes/a%2fb", "/notes/a%2Fb"},
		{"my app", "/my%20app/42", "/42"},
	} {
		r := &Router{HistoryMode: HistoryPath, BasePath: tc.base}
		u := js.Global().Get("URL").New("https://example.com" + tc.path + "?q=1")
		if got := r.browserLocation(u); got != tc.want+"?q=1" {
			t.Errorf("base %q, path %q: got %q", tc.base, tc.path, got)
		}
	}
}

// After a reload at entry 2 the router has no record of entries 0 and 1.
func TestRouterBrowserBackPastReload(t *testing.T) {
	r := NewRouter("/detail")
	r.base = 2
	r.Transition = PageSlide
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			if rt.Match("/detail") {
				rt.Transition(PageNone)
			}
			Text(rt.Path())
		})
	}, 400, 300)
	defer tt.Close()
	h := tabHistory{r: r}
	h.popped(js.ValueOf(map[string]any{stateKey: 0}), "/home")
	tt.Frame()
	if !tt.HasText("/home") || tt.Animating() {
		t.Errorf("back two entries: %q, animating %v", tt.Texts(), tt.Animating())
	}
}
