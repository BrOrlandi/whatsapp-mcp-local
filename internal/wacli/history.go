package wacli

import (
	"context"
	"strings"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/diag"
)

// The messages wacli keeps are not tagged with the number they belong to: a
// pairing with another number would write that number's conversations into
// the same store, among the previous one's. A HistoryGuard knows whose the
// stored history is; when WhatsApp connects as another number, the previous
// number's conversations are deleted, with sync stopped, before the new
// number's are stored. The same number paired again (a new phone, a revoked
// device) deletes nothing, and neither does a number whose history owner was
// never known.
type HistoryGuard interface {
	// Adopt records phone as the history's owner when none is known yet.
	Adopt(ctx context.Context, phone string)
	// Changed reports whether phone is another number than the known owner
	// of a store that holds messages. It records phone as the owner when
	// there is nothing to delete.
	Changed(ctx context.Context, phone string) bool
	// Clear deletes the previous number's conversations and makes phone the
	// owner. Sync is stopped, and the caller holds the store.
	Clear(ctx context.Context, phone string) error
}

// SetHistoryGuard sets who knows whose the store's history is. It is set
// before Run.
func (s *Supervisor) SetHistoryGuard(g HistoryGuard) {
	s.mu.Lock()
	s.guard = g
	s.mu.Unlock()
}

func (s *Supervisor) historyGuard() HistoryGuard {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.guard
}

// clearIfAnotherNumber deletes the previous number's conversations when
// WhatsApp is paired as another number. The caller holds the store, with
// sync stopped. A number not known is never taken for another one.
func (s *Supervisor) clearIfAnotherNumber(ctx context.Context, phone string) error {
	g := s.historyGuard()
	if g == nil {
		return nil
	}
	if phone = phoneOf(phone); phone == "" || !g.Changed(ctx, phone) {
		return nil
	}
	err := g.Clear(ctx, phone)
	s.note("history_cleared", diag.Fields{"error": err})
	return err
}

// phoneOf is the phone number in a JID ("5511912345678:3@s.whatsapp.net"),
// or in a bare number, without the device or the server: the part that stays
// the same each time the same number is paired.
func phoneOf(jid string) string {
	jid = strings.TrimSpace(jid)
	if i := strings.IndexAny(jid, ":@"); i >= 0 {
		jid = jid[:i]
	}
	jid = strings.TrimPrefix(jid, "+")
	for _, r := range jid {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return jid
}
