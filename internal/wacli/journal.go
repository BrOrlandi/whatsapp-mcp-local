package wacli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/diag"
)

// A wacli that stops in the middle of a write to session.db (a pairing handed
// over to sync, a crash, the computer losing power) leaves a rollback journal
// behind. SQLite undoes that write the next time anyone opens the database for
// writing, but every read-only open fails first with "attempt to write a
// readonly database", and every status check the app makes is read-only: the
// app would read the store as broken forever. One writable open, with nothing
// else holding the store, puts it right.

// journalLeft reports whether session.db has a rollback journal next to it.
// With sync and every other wacli stopped, that journal is a hot one.
func (s *Supervisor) journalLeft() bool {
	_, err := os.Stat(filepath.Join(s.cli.StoreDir, "session.db-journal"))
	return err == nil
}

// blockedByJournal reports whether a read-only wacli failed on a hot journal.
func (s *Supervisor) blockedByJournal(err error) bool {
	var werr *Error
	if err == nil || !errors.As(err, &werr) || !strings.Contains(werr.Message, "readonly database") {
		return false
	}
	return s.journalLeft()
}

// settleSession has wacli open the store for writing once, which rolls back
// the interrupted write. The caller holds the store: sync is not running.
// wacli does it through its own lock and SQLite; the journal is never touched
// by hand.
func (s *Supervisor) settleSession(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	var status struct {
		Authenticated bool `json:"authenticated"`
	}
	err := s.cli.Decode(ctx, &status, "auth", "status")
	s.note("session_journal_recovered", diag.Fields{"error": err})
	if err != nil {
		s.logger.Warn("could not roll back an interrupted write to the WhatsApp session", "error", err)
	}
	return err
}
