// Package history knows whose the stored conversations are. The store keeps
// messages without saying which number they belong to, so pairing another
// number would mix its conversations with the previous one's. When WhatsApp
// connects as another number, the Guard deletes the previous number's
// conversations, with sync stopped, before the new number's are stored, and
// leaves a note for the panel to say so once. Only a known owner of a store
// that holds messages is ever replaced: the same number paired again, an
// owner never recorded or an empty store delete nothing.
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
)

const (
	// ownerSetting is the number (digits only) the stored history belongs to.
	ownerSetting = "history.owner"
	// clearedSetting is set when another number's pairing deleted the
	// previous number's conversations, until the panel has said so.
	clearedSetting = "history.cleared"
)

// Guard is one account's: its state, its index over the store, and where its
// files are.
type Guard struct {
	State *state.State
	Index *index.Index
	// StoreDir is wacli's store; DataDir holds media/ and exports/.
	StoreDir, DataDir string
	Logger            *slog.Logger

	mu sync.Mutex
}

func (g *Guard) setting(ctx context.Context, key string) string {
	v, _ := g.State.Setting(ctx, key)
	return v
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

// Changed reports whether phone is another number than the known owner of a
// store that holds messages. Otherwise phone becomes the owner: a number seen
// with no owner recorded, or over an empty store, has nothing to delete.
func (g *Guard) Changed(ctx context.Context, phone string) bool {
	if phone == "" {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	owner := g.setting(ctx, ownerSetting)
	if owner != "" && owner != phone && g.Index.HasMessages(ctx) {
		return true
	}
	if owner != phone {
		_ = g.State.SetSetting(ctx, ownerSetting, phone)
	}
	return false
}

// Clear deletes the previous number's conversations and makes phone the
// owner: the message store, the transcripts, the handled and snoozed marks,
// the downloaded media and the exports. The session, the settings, the
// webhooks, the keys and the connections stay. Sync is stopped, and the
// caller holds the store.
func (g *Guard) Clear(ctx context.Context, phone string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if owner := g.setting(ctx, ownerSetting); phone == "" || owner == "" || owner == phone {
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
	if err := g.State.SetSetting(ctx, ownerSetting, phone); err != nil {
		return err
	}
	if g.Logger != nil {
		g.Logger.Warn("WhatsApp was paired as another number: the previous number's conversations were deleted")
	}
	return g.State.SetSetting(ctx, clearedSetting, "1")
}

// Cleared reports whether the previous number's conversations were deleted
// and the panel has not said so yet.
func (g *Guard) Cleared(ctx context.Context) bool {
	return g.setting(ctx, clearedSetting) != ""
}

// Seen records that the panel said so.
func (g *Guard) Seen(ctx context.Context) error {
	return g.State.SetSetting(ctx, clearedSetting, "")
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
