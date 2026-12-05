package wacli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func rollbacks(t *testing.T, store string) int {
	t.Helper()
	log, _ := os.ReadFile(filepath.Join(store, "calls.log"))
	return strings.Count(string(log), "rollback")
}

// A wacli stopped mid-write leaves a journal that every read-only open
// trips on: the supervisor rolls it back once and goes on to sync.
func TestSupervisorRecoversAnInterruptedWrite(t *testing.T) {
	store, cli := fakeStore(t)
	for _, name := range []string{"AUTHED", "session.db-journal"} {
		if err := os.WriteFile(filepath.Join(store, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := NewSupervisor(cli, nil)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	waitState(t, s, "connected")
	if n := rollbacks(t, store); n != 1 {
		t.Fatalf("rollbacks: %d, want 1", n)
	}
}

// A journal the rollback does not clear is tried once, not on every check;
// a check that reads the store again allows one more try next time.
func TestJournalRecoveryRunsOncePerOccurrence(t *testing.T) {
	store, cli := fakeStore(t)
	for _, name := range []string{"AUTHED", "session.db-journal", "JOURNAL_STUCK"} {
		if err := os.WriteFile(filepath.Join(store, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := NewSupervisor(cli, nil)
	for range 3 {
		if _, _, err := s.paired(t.Context()); err == nil || !strings.Contains(err.Error(), "readonly database") {
			t.Fatalf("a stuck journal must still be reported, got %v", err)
		}
	}
	if n := rollbacks(t, store); n != 1 {
		t.Fatalf("rollbacks after 3 checks: %d, want 1", n)
	}
	if err := os.Remove(filepath.Join(store, "JOURNAL_STUCK")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(store, "session.db-journal")); err != nil {
		t.Fatal(err)
	}
	if paired, _, err := s.paired(t.Context()); err != nil || !paired {
		t.Fatalf("clean store: %t, %v", paired, err)
	}
	if err := os.WriteFile(filepath.Join(store, "session.db-journal"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if paired, _, err := s.paired(t.Context()); err != nil || !paired {
		t.Fatalf("a new interrupted write: %t, %v", paired, err)
	}
	if n := rollbacks(t, store); n != 2 {
		t.Fatalf("rollbacks: %d, want 2", n)
	}
}

// The handover can stop auth mid-write: the pairing still ends done, and
// sync takes over.
func TestPairingSettlesAJournalLeftByTheHandover(t *testing.T) {
	old := HandoverAfter
	HandoverAfter = 300 * time.Millisecond
	defer func() { HandoverAfter = old }()
	store, cli := fakeStore(t)
	if err := os.WriteFile(filepath.Join(store, "LEAVE_JOURNAL"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewSupervisor(cli, nil)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	waitState(t, s, "not_paired")
	if err := s.StartPairing(""); err != nil {
		t.Fatal(err)
	}
	s.pairWG.Wait()
	if p := s.Pairing(); p.State != "done" {
		t.Fatalf("pairing: %+v", p)
	}
	waitState(t, s, "connected")
}
