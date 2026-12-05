// Package history knows whose the stored conversations are. The store keeps
// messages without saying which number they belong to, so pairing another
// number would mix its conversations with the previous one's. When WhatsApp
// connects as another number, the Guard opens a question, sync stays off
// until the person answers it in the panel, and the answer either keeps the
// previous number's conversations or deletes them. Nothing is deleted
// without that answer, and pairing the same number again asks nothing.
package history

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/index"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/state"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/wacli"
)

const (
	// ownerSetting is the number (digits only) the stored history belongs to.
	ownerSetting = "history.owner"
	// otherSetting is the number WhatsApp connected as when it was not the
	// owner: set while the question is open.
	otherSetting = "history.other_number"
)

// Guard is one account's: its state, its index over the store and the
// supervisor that keeps sync, plus where its files are.
type Guard struct {
	State      *state.State
	Index      *index.Index
	Supervisor *wacli.Supervisor
	// StoreDir is wacli's store; DataDir holds media/ and exports/.
	StoreDir, DataDir string
	Logger            *slog.Logger

	mu sync.Mutex
}

// Question is an open question: the number the stored conversations are
// from, and the one WhatsApp is connected as now (digits only).
type Question struct {
	Previous, Current string
}

func (g *Guard) setting(ctx context.Context, key string) string {
	v, _ := g.State.Setting(ctx, key)
	return v
}

// hasHistory reports whether the store holds any message. A store not made
// yet holds none.
func (g *Guard) hasHistory(ctx context.Context) bool {
	return g.Index.HasMessages(ctx)
}

// Adopt records phone as the owner when none is recorded: an install from
// before this was kept, whose device from then is still in the session.
func (g *Guard) Adopt(ctx context.Context, phone string) {
	if phone == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.setting(ctx, ownerSetting) == "" {
		_ = g.State.SetSetting(ctx, ownerSetting, phone)
	}
}

// Check is told the number WhatsApp is connected as, and reports whether the
// stored history is another number's. A number seen for the first time with
// no owner recorded becomes the owner: not knowing is never a reason to ask.
// Nor is an empty store, which has nothing to mix.
func (g *Guard) Check(ctx context.Context, phone string) bool {
	if phone == "" {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	owner, other := g.setting(ctx, ownerSetting), g.setting(ctx, otherSetting)
	switch {
	case owner == "" || owner == phone || !g.hasHistory(ctx):
		_ = g.State.SetSetting(ctx, ownerSetting, phone)
		if other != "" {
			_ = g.State.SetSetting(ctx, otherSetting, "")
		}
		return false
	case other != phone:
		_ = g.State.SetSetting(ctx, otherSetting, phone)
		if g.Logger != nil {
			g.Logger.Warn("WhatsApp is now connected as another number than the stored conversations': nothing is stored or sent until the panel's question about them is answered")
		}
	}
	return true
}

// Open reports whether the question is open.
func (g *Guard) Open(ctx context.Context) bool {
	return g.setting(ctx, otherSetting) != ""
}

// Question is the open question, if there is one.
func (g *Guard) Question(ctx context.Context) (Question, bool) {
	q := Question{Previous: g.setting(ctx, ownerSetting), Current: g.setting(ctx, otherSetting)}
	return q, q.Current != ""
}

// Keep answers the question by keeping the previous number's conversations
// next to the new number's, and lets sync start.
func (g *Guard) Keep(ctx context.Context) error {
	g.mu.Lock()
	q, ok := g.Question(ctx)
	if ok {
		if err := g.State.SetSetting(ctx, ownerSetting, q.Current); err != nil {
			g.mu.Unlock()
			return err
		}
		if err := g.State.SetSetting(ctx, otherSetting, ""); err != nil {
			g.mu.Unlock()
			return err
		}
	}
	g.mu.Unlock()
	g.Supervisor.Resume()
	return nil
}

// Erase answers the question by deleting the previous number's
// conversations: the message store, the transcripts, the handled and snoozed
// marks, the downloaded media and the exports. The session, the settings,
// the webhooks, the keys and the connections stay. Sync is off throughout, and
// starts on a clean store for the new number.
func (g *Guard) Erase(ctx context.Context) error {
	return g.Supervisor.Exclusive(ctx, "history", func(ctx context.Context) error {
		g.mu.Lock()
		defer g.mu.Unlock()
		q, ok := g.Question(ctx)
		if !ok {
			return nil
		}
		resume := g.Index.LetGo()
		defer resume()
		for _, name := range []string{"wacli.db", "wacli.db-wal", "wacli.db-shm", "wacli.db-journal"} {
			if err := removeFile(ctx, filepath.Join(g.StoreDir, name)); err != nil {
				return err
			}
		}
		if err := g.State.ForgetConversations(ctx); err != nil {
			return err
		}
		for _, dir := range []string{"media", "exports"} {
			if err := emptyDir(filepath.Join(g.DataDir, dir)); err != nil {
				return err
			}
		}
		if err := g.State.SetSetting(ctx, ownerSetting, q.Current); err != nil {
			return err
		}
		return g.State.SetSetting(ctx, otherSetting, "")
	})
}

// removeFile deletes a file that may still be open for a moment by a read
// that started before the index let go of it (Windows refuses until it ends).
func removeFile(ctx context.Context, path string) error {
	var err error
	for range 25 {
		if err = os.Remove(path); err == nil || errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(200 * time.Millisecond):
		}
	}
	return err
}

// emptyDir deletes what a folder holds and keeps the folder.
func emptyDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}
