package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/brand"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/i18n"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/panel"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/platform"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/updater"
)

// updates looks for a new version once a day, tells the person, and installs
// it when they ask.
type updates struct {
	app *App
	u   *updater.Updater

	mu        sync.Mutex
	announced string
}

func newUpdates(a *App) *updates {
	return &updates{app: a, u: &updater.Updater{
		Repo: strings.TrimPrefix(brand.RepositoryURL, "https://github.com/"),
		// A version installed by hand is downloaded from the site, which
		// offers every system's file, never from the GitHub release.
		DownloadPage: brand.DownloadURL,
		// WHATSAPP_MCP_UPDATES_API points the checks at a stand-in for
		// GitHub's API, to try an update before publishing it.
		API:     os.Getenv("WHATSAPP_MCP_UPDATES_API"),
		Version: strings.TrimPrefix(version, "v"),
		Logger:  a.logger,
		Dir:     filepath.Join(a.dataDir, "updates"),
		Target:  updater.DetectTarget(platform.Executable()),
	}}
}

func (u *updates) state() panel.UpdateState {
	s := u.u.State()
	return panel.UpdateState{State: s.Phase, Current: version, Latest: s.Latest, Page: s.Page, Progress: s.Progress, Error: s.Error, CheckedAt: s.CheckedAt}
}

// check looks now and returns with the answer, so the page can say whether
// there is a new version.
func (u *updates) check() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if found, _ := u.u.Check(ctx); found {
		u.announce()
	}
}

// install downloads, checks and installs the new version in the background,
// then quits so the new one can start. The page follows the progress.
func (u *updates) install() error {
	if st := u.u.State(); st.Phase == updater.Downloading || st.Phase == updater.Ready {
		return updater.ErrBusy
	}
	started := make(chan struct{})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		close(started)
		if err := u.u.Apply(ctx); err != nil {
			return
		}
		u.app.logger.Info("restarting into the new version", "version", u.u.State().Latest)
		time.Sleep(time.Second)
		u.app.quit()
	}()
	<-started
	time.Sleep(100 * time.Millisecond)
	return nil
}

// loop checks a minute after start and then twice a day.
func (u *updates) loop() {
	if !u.u.Enabled() {
		return
	}
	time.Sleep(time.Minute)
	for {
		if found, _ := u.u.Check(context.Background()); found {
			u.announce()
		}
		time.Sleep(12 * time.Hour)
	}
}

// announce tells the person once per version: a notification, and a line in
// the tray's menu.
func (u *updates) announce() {
	s := u.u.State()
	u.mu.Lock()
	seen := u.announced == s.Latest
	u.announced = s.Latest
	u.mu.Unlock()
	if seen {
		return
	}
	u.app.tray.offerUpdate(s.Latest)
	u.app.notify("update-"+s.Latest, i18n.Tf("Versão %s do WhatsApp MCP disponível", s.Latest), i18n.T("Abra Configurações para instalar."))
}
