package wacli

import (
	"context"
	"errors"
	"strings"
)

// The messages wacli keeps are not tagged with the number they belong to: a
// pairing with another number would write that number's conversations into
// the same store, among the previous one's. A HistoryGuard knows whose the
// stored history is; when WhatsApp connects as another number, sync stays off,
// and nothing new is stored, until the person says what to do with the
// previous number's conversations. The same number paired again (a new phone,
// a revoked device) asks nothing.
type HistoryGuard interface {
	// Adopt records phone as the history's owner when none is known yet.
	Adopt(ctx context.Context, phone string)
	// Check is called with the number WhatsApp is connected as. It reports
	// whether the stored history belongs to another number, in which case a
	// question stays open until answered.
	Check(ctx context.Context, phone string) (otherNumber bool)
	// Open reports whether that question is open.
	Open(ctx context.Context) bool
}

// ErrHistoryQuestion is what a send or another change answers while the panel
// waits for the person to choose what happens to the previous number's
// conversations: nothing reaches WhatsApp until then.
var ErrHistoryQuestion = errors.New("WhatsApp is now connected as another number: open the WhatsApp MCP panel and choose whether to keep or delete the previous number's conversations; until then nothing is sent or stored")

// SetHistoryGuard sets who decides whether the store's history belongs to the
// number WhatsApp connects as. It is set before Run.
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

// historyOpen reports whether sync must stay off for the history question.
func (s *Supervisor) historyOpen(ctx context.Context) bool {
	g := s.historyGuard()
	return g != nil && g.Open(ctx)
}

// heldForHistory decides, before sync starts, whether the number WhatsApp is
// paired as owns the stored history. A number not known (an old wacli that
// does not say it) is never taken for another one.
func (s *Supervisor) heldForHistory(ctx context.Context, phone string) bool {
	g := s.historyGuard()
	if g == nil {
		return false
	}
	if phone = phoneOf(phone); phone != "" && g.Check(ctx, phone) {
		return true
	}
	return g.Open(ctx)
}

// Resume starts sync again once the history question is answered.
func (s *Supervisor) Resume() { s.nudge() }

// exemptFromHistory are the exclusive operations that still run while the
// question is open: pairing again, unlinking, and the answer itself.
func exemptFromHistory(reason string) bool {
	switch reason {
	case "pairing", "logout", "history":
		return true
	}
	return false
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
