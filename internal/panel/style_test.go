package panel

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// In the desktop app on Linux the window is WebKitGTK, which crashes the app
// on a navigation while a view transition is on: the stylesheet must not turn
// it on there, and the language change fades the new page in instead. A
// browser, the server version's, keeps the cross-fade.
func TestPageTransitionNotInTheLinuxApp(t *testing.T) {
	const crossFade = "@view-transition{navigation:auto}"
	got := pageTransition("linux", true)
	if strings.Contains(got, "view-transition") {
		t.Fatalf("pageTransition(linux, app) = %q, want no view transition", got)
	}
	if !strings.Contains(got, "@media (prefers-reduced-motion:no-preference){[data-language-fade] body{animation:language-fade") {
		t.Errorf("pageTransition(linux, app) = %q, want the fade-in, kept from reduced motion", got)
	}
	for _, c := range []struct {
		goos string
		app  bool
	}{{"linux", false}, {"darwin", true}, {"windows", true}} {
		if got := pageTransition(c.goos, c.app); !strings.Contains(got, crossFade) {
			t.Errorf("pageTransition(%s, app=%v) = %q, want the cross-fade", c.goos, c.app, got)
		}
	}
	// The rule lives only in pageTransition, and every page gets it from there.
	if strings.Contains(stylesheet, "view-transition") {
		t.Error("the base stylesheet turns the view transition on by itself")
	}
	for _, app := range []bool{true, false} {
		if !strings.HasSuffix(pageStylesheet(app), pageTransition(goos, app)) {
			t.Errorf("pageStylesheet(%v) does not carry pageTransition", app)
		}
	}
	theme, err := assets.ReadFile("assets/theme.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(theme), `root.setAttribute("data-language-fade", "")`) {
		t.Error("theme.js does not mark the page that comes back from a language change")
	}
}

// fakeHost is a desktop app around the panel that does nothing.
type fakeHost struct{}

func (fakeHost) Settings() HostSettings    { return HostSettings{} }
func (fakeHost) SetAutostart(bool) error   { return nil }
func (fakeHost) SetCloseToTray(bool) error { return nil }
func (fakeHost) SetLanguage(string) error  { return nil }
func (fakeHost) SetPort(int) error         { return nil }
func (fakeHost) OpenURL(string) error      { return nil }
func (fakeHost) OpenDataFolder() error     { return nil }
func (fakeHost) Update() UpdateState       { return UpdateState{} }
func (fakeHost) CheckUpdate()              {}
func (fakeHost) InstallUpdate() error      { return nil }
func (fakeHost) Quit()                     {}
func (fakeHost) ShowWindow(string)         {}
func (fakeHost) EraseEverything() error    { return nil }

// Regression for 1.9.6 (#15): every page of the desktop app on Linux must
// leave the cross-document view transition out, or WebKitGTK closes the app
// on the first link clicked. This walks every way a page gets its stylesheet,
// so a new page, or one that forgets it is the app's, fails here rather than
// on someone's Linux desktop.
func TestNoPageOfTheLinuxAppTurnsOnTheViewTransition(t *testing.T) {
	defer func(was string) { goos = was }(goos)
	const rule = "@view-transition"

	// Every page opens with "head", and "head" carries the only stylesheet,
	// the one css gives for the page's App.
	if n := strings.Count(pageSource, "<!doctype"); n != 1 {
		t.Errorf("the templates open %d documents, want only \"head\" to", n)
	}
	if n, own := strings.Count(pageSource, "<style"), strings.Count(pageSource, "<style>{{css .App}}</style>"); n != 1 || own != 1 {
		t.Errorf("the templates have %d stylesheets, %d of them css .App; want just that one", n, own)
	}
	head := func(app bool) string {
		var b strings.Builder
		if err := parseTemplates().ExecuteTemplate(&b, "head", layout{Title: "Status", App: app}); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	for _, system := range []string{"linux", "darwin", "windows"} {
		goos = system
		for _, app := range []bool{true, false} {
			if has, want := strings.Contains(head(app), rule), !(system == "linux" && app); has != want {
				t.Errorf("on %s, app=%v: the page has the view transition: %v, want %v", system, app, has, want)
			}
		}
	}

	// In the app every page is the app's: those built by layout, which every
	// route of p.page goes through, and the two the app's own handlers build.
	goos = "linux"
	p := &Panel{Host: fakeHost{}, pages: parseTemplates()}
	if l := p.layout(httptest.NewRequest("GET", "/status", nil), "Status", "status", snapshot{}); !l.App {
		t.Error("a page of the desktop app is not marked as the app's")
	}
	for _, c := range []struct {
		path string
		h    http.HandlerFunc
		form string
	}{{"/configuracoes/encerrar", p.quit, ""}, {"/configuracoes/apagar", p.erase, "confirm=apagar"}} {
		r := httptest.NewRequest("POST", c.path, strings.NewReader(c.form))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		Internal(c.h).ServeHTTP(w, r)
		body := w.Body.String()
		if !strings.Contains(body, "<!doctype") {
			t.Errorf("%s answered %d without a page: %.200s", c.path, w.Code, body)
		} else if strings.Contains(body, rule) {
			t.Errorf("%s: the Linux app's page turns the view transition on", c.path)
		}
	}

	// Nothing else in the code turns a view transition on: no stylesheet,
	// template or script outside pageTransition.
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "build", "dist", "site", "video", "docs":
				return filepath.SkipDir
			}
			return nil
		}
		switch filepath.Ext(path) {
		case ".go", ".js", ".css", ".html", ".tmpl":
		default:
			return nil
		}
		if strings.HasSuffix(path, "_test.go") || strings.HasSuffix(filepath.ToSlash(path), "internal/panel/style.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, bad := range []string{rule, "startViewTransition"} {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s has %s; on Linux the app's window crashes with it (see pageTransition)", path, bad)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
