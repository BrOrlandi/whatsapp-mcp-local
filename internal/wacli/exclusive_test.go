package wacli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/diag"
)

// running is a supervisor with sync connected, stopped when the test ends.
func running(t *testing.T, files ...string) (*Supervisor, string, context.CancelFunc, <-chan struct{}) {
	t.Helper()
	return runningWith(t, nil, files...)
}

func runningWith(t *testing.T, l *diag.Log, files ...string) (*Supervisor, string, context.CancelFunc, <-chan struct{}) {
	t.Helper()
	store, cli := fakeStore(t)
	for _, f := range append(files, "AUTHED") {
		if err := os.WriteFile(filepath.Join(store, f), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := NewSupervisor(cli, nil)
	s.SetDiag(l)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	waitState(t, s, "connected")
	return s, store, cancel, done
}

func syncStarts(store string) int {
	b, _ := os.ReadFile(filepath.Join(store, "calls.log"))
	return strings.Count(string(b), "sync_start")
}

func set[T any](t *testing.T, v *T, to T) {
	old := *v
	*v = to
	t.Cleanup(func() { *v = old })
}

// waitLine waits until n operations are in line behind the running one.
func waitLine(t *testing.T, s *Supervisor, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		s.queue.mu.Lock()
		got := len(s.queue.waiting)
		s.queue.mu.Unlock()
		if got == n {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never saw %d operations in line", n)
}

func waitSends(t *testing.T, s *Supervisor, n int32) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for s.queue.sends.Load() != n {
		if time.Now().After(deadline) {
			t.Fatalf("never saw %d sends waiting", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// together runs n operations asked for while the first one runs, and the
// first with them.
func together(t *testing.T, s *Supervisor, n int, fn func(ctx context.Context, i int) error) []error {
	t.Helper()
	errs := make([]error, n)
	var wg sync.WaitGroup
	started, release := make(chan struct{}), make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = s.Exclusive(context.Background(), "forward message", func(ctx context.Context) error {
				if i == 0 {
					close(started)
					<-release
				}
				return fn(ctx, i)
			})
		}()
		if i == 0 {
			<-started
		} else {
			waitLine(t, s, i)
		}
	}
	close(release)
	wg.Wait()
	return errs
}

func forward(s *Supervisor) func(context.Context, int) error {
	return func(ctx context.Context, _ int) error {
		_, err := s.cli.Run(ctx, "messages", "forward", "--id", "M1")
		return err
	}
}

func TestForwardsAskedForTogetherShareOnePause(t *testing.T) {
	s, store, _, _ := running(t)
	for i, err := range together(t, s, 3, forward(s)) {
		if err != nil {
			t.Errorf("forward %d: %v", i, err)
		}
	}
	waitState(t, s, "connected")
	if n := syncStarts(store); n != 2 {
		t.Errorf("sync started %d times, want 2: at first and once after the three", n)
	}
}

func TestAPauseTakesThreeOperationsAtMost(t *testing.T) {
	s, store, _, _ := running(t)
	for i, err := range together(t, s, 5, forward(s)) {
		if err != nil {
			t.Errorf("forward %d: %v", i, err)
		}
	}
	waitState(t, s, "connected")
	if n := syncStarts(store); n != 3 {
		t.Errorf("sync started %d times, want 3: at first, after three and after two", n)
	}
}

func TestAPauseEndsAtItsTimeLimit(t *testing.T) {
	set(t, &maxSharedFor, 100*time.Millisecond)
	s, store, _, _ := running(t)
	together(t, s, 2, func(ctx context.Context, i int) error {
		time.Sleep(150 * time.Millisecond)
		return forward(s)(ctx, i)
	})
	waitState(t, s, "connected")
	if n := syncStarts(store); n != 3 {
		t.Errorf("sync started %d times, want 3: the limit ends the pause after each one", n)
	}
}

// A send waits for the three operations of the pause, not for the whole line.
func TestASendGoesBetweenTwoPauses(t *testing.T) {
	s, _, _, _ := running(t)
	var mu sync.Mutex
	var order []string
	add := func(v string) { mu.Lock(); order = append(order, v); mu.Unlock() }
	sent := make(chan error, 1)
	together(t, s, 5, func(ctx context.Context, i int) error {
		if i == 0 {
			go func() {
				sent <- s.Delegated(context.Background(), func(ctx context.Context) error {
					add("send")
					_, err := s.cli.Run(ctx, "send", "text", "--to", "x", "--message", "hi")
					return err
				})
			}()
			waitSends(t, s, 1)
		}
		add(fmt.Sprint(i))
		return nil
	})
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, " "); got != "0 1 2 send 3 4" {
		t.Errorf("order = %s", got)
	}
}

func TestAFailedOperationPassesThePauseOn(t *testing.T) {
	s, store, _, _ := running(t)
	boom := errors.New("boom")
	errs := together(t, s, 3, func(_ context.Context, i int) error {
		if i == 1 {
			return boom
		}
		return nil
	})
	if errs[0] != nil || !errors.Is(errs[1], boom) || errs[2] != nil {
		t.Errorf("errors = %v", errs)
	}
	waitState(t, s, "connected")
	if n := syncStarts(store); n != 2 {
		t.Errorf("sync started %d times, want 2", n)
	}
}

func TestAnOperationCancelledInLineNeverRuns(t *testing.T) {
	s, store, _, _ := running(t)
	started, release := make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- s.Exclusive(context.Background(), "a", func(context.Context) error { close(started); <-release; return nil })
	}()
	<-started
	ctx, cancel := context.WithCancel(context.Background())
	second := make(chan error, 1)
	go func() {
		second <- s.Exclusive(ctx, "b", func(context.Context) error { t.Error("a cancelled operation ran"); return nil })
	}()
	waitLine(t, s, 1)
	cancel()
	if err := <-second; !errors.Is(err, ErrNotStarted) || OutcomeUnknown(err) || IsLockError(err) {
		t.Errorf("cancelled in line: %v", err)
	}
	close(release)
	if err := <-first; err != nil {
		t.Error(err)
	}
	waitState(t, s, "connected")

	// One cancelled while it runs frees the store too.
	ctx, cancel = context.WithCancel(context.Background())
	if err := s.Exclusive(ctx, "c", func(ctx context.Context) error { cancel(); return ctx.Err() }); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled while running: %v", err)
	}
	waitState(t, s, "connected")
	// And one that arrives cancelled does not stop sync at all.
	n := syncStarts(store)
	if err := s.Exclusive(ctx, "d", func(context.Context) error { return nil }); !errors.Is(err, ErrNotStarted) {
		t.Errorf("already cancelled: %v", err)
	}
	if got := syncStarts(store); got != n || s.Status().State != "connected" {
		t.Errorf("a cancelled operation stopped sync: %d starts, was %d; %+v", got, n, s.Status())
	}
}

// Many operations, sends and cancellations at once: all end, and sync is back.
func TestThePauseSurvivesContention(t *testing.T) {
	s, _, _, _ := running(t)
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			if i%4 == 0 {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), time.Duration(i)*20*time.Millisecond)
			}
			defer cancel()
			work := func(context.Context) error { time.Sleep(5 * time.Millisecond); return nil }
			var err error
			if i%2 == 0 {
				err = s.Exclusive(ctx, "x", work)
			} else {
				err = s.Delegated(ctx, work)
			}
			if err != nil && !errors.Is(err, ErrNotStarted) {
				t.Errorf("operation %d: %v", i, err)
			}
		}()
	}
	wg.Wait()
	waitState(t, s, "connected")
}

func TestClosingTheAppDuringAPauseIsPrompt(t *testing.T) {
	s, store, cancel, done := running(t)
	started, release := make(chan struct{}), make(chan struct{})
	var ends sync.WaitGroup
	ends.Add(2)
	go func() {
		defer ends.Done()
		_ = s.Exclusive(context.Background(), "a", func(context.Context) error { close(started); <-release; return nil })
	}()
	<-started
	ran := 0
	go func() {
		defer ends.Done()
		s.History(context.Background(), []string{"c1", "c2"}, func(context.Context, string) error { ran++; return nil },
			func(_ string, err error) {
				if !errors.Is(err, ErrNotStarted) {
					t.Errorf("a conversation left behind by the closing app: %v", err)
				}
			})
	}()
	waitLine(t, s, 1)
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the app waited for the pause to close")
	}
	began := time.Now()
	close(release)
	ends.Wait()
	if d := time.Since(began); d > 5*time.Second {
		t.Errorf("the operations took %v to end after the app closed", d)
	}
	if ran != 0 || syncStarts(store) != 1 {
		t.Errorf("after closing: %d conversations asked for, %d sync starts", ran, syncStarts(store))
	}
}

func backfill(s *Supervisor) func(context.Context, string) error {
	return func(ctx context.Context, chat string) error {
		_, err := s.cli.Run(ctx, "history", "backfill", "--events", "--chat", chat)
		return err
	}
}

func TestHistoryOfFiveConversationsIsOnePause(t *testing.T) {
	s, store, _, _ := running(t)
	var asked []string
	s.History(context.Background(), []string{"1", "2", "3", "4", "5"}, backfill(s), func(chat string, err error) {
		if err != nil {
			t.Errorf("%s: %v", chat, err)
		}
		asked = append(asked, chat)
	})
	waitState(t, s, "connected")
	if got := strings.Join(asked, ""); got != "12345" {
		t.Errorf("conversations asked for: %s", got)
	}
	if n := syncStarts(store); n != 2 {
		t.Errorf("sync started %d times, want 2", n)
	}
}

func TestHistoryLetsSyncBackAtItsTimeLimit(t *testing.T) {
	set(t, &maxHistoryFor, 0)
	set(t, &historySettle, 200*time.Millisecond)
	s, store, _, _ := running(t)
	s.History(context.Background(), []string{"1", "2", "3"}, func(ctx context.Context, chat string) error {
		return backfill(s)(ctx, chat)
	}, func(chat string, err error) {
		if err != nil {
			t.Errorf("%s: %v", chat, err)
		}
	})
	waitState(t, s, "connected")
	if n := syncStarts(store); n != 4 {
		t.Errorf("sync started %d times, want 4: every pause ends at once", n)
	}
}

func TestASendWaitsForOneConversationOfAHistory(t *testing.T) {
	set(t, &historySettle, 100*time.Millisecond)
	s, store, _, _ := running(t)
	var mu sync.Mutex
	var order []string
	add := func(v string) { mu.Lock(); order = append(order, v); mu.Unlock() }
	sent := make(chan error, 1)
	s.History(context.Background(), []string{"1", "2", "3"}, func(ctx context.Context, chat string) error {
		add(chat)
		if chat == "1" {
			go func() {
				sent <- s.Delegated(context.Background(), func(ctx context.Context) error {
					add("send")
					_, err := s.cli.Run(ctx, "send", "text", "--to", "x", "--message", "hi")
					return err
				})
			}()
			waitSends(t, s, 1)
		}
		return nil
	}, func(string, error) {})
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, " "); got != "1 send 2 3" {
		t.Errorf("order = %s", got)
	}
	waitState(t, s, "connected")
	if n := syncStarts(store); n != 3 {
		t.Errorf("sync started %d times, want 3", n)
	}
}

// An operation asked for during a history runs in its pause, next in line.
func TestAnOperationGoesBetweenTwoConversations(t *testing.T) {
	s, store, _, _ := running(t)
	var order []string
	forwarded := make(chan error, 1)
	s.History(context.Background(), []string{"1", "2"}, func(ctx context.Context, chat string) error {
		order = append(order, chat)
		if chat == "1" {
			go func() {
				forwarded <- s.Exclusive(context.Background(), "forward message", func(context.Context) error {
					order = append(order, "forward")
					return nil
				})
			}()
			waitLine(t, s, 1)
		}
		return nil
	}, func(string, error) {})
	if err := <-forwarded; err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(order, " "); got != "1 forward 2" {
		t.Errorf("order = %s", got)
	}
	waitState(t, s, "connected")
	if n := syncStarts(store); n != 2 {
		t.Errorf("sync started %d times, want 2", n)
	}
}

func TestDisconnectingNeverSharesAPause(t *testing.T) {
	s, store, _, _ := running(t)
	started, release := make(chan struct{}), make(chan struct{})
	first, logout := make(chan error, 1), make(chan error, 1)
	go func() {
		first <- s.Exclusive(context.Background(), "a", func(context.Context) error { close(started); <-release; return nil })
	}()
	<-started
	go func() { logout <- s.Logout(context.Background()) }()
	waitLine(t, s, 1)
	close(release)
	if err := errors.Join(<-first, <-logout); err != nil {
		t.Fatal(err)
	}
	waitState(t, s, "not_paired")
	// Sync was launched again in between; it may be stopped before it says so.
	if _, err := os.Stat(filepath.Join(store, "AUTHED")); !os.IsNotExist(err) {
		t.Error("logout did not run")
	}
}

func TestTheDiagnosticLogCountsStartsAndRecoveryRequests(t *testing.T) {
	dir := t.TempDir()
	l, err := diag.Open(filepath.Join(dir, "d"), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	s, _, _, _ := runningWith(t, l, "RECOVERY")
	together(t, s, 2, forward(s))
	waitState(t, s, "connected")
	s.History(context.Background(), []string{"5511987654321@s.whatsapp.net"}, backfill(s), func(string, error) {})
	waitState(t, s, "connected")

	// The recovery request follows "connected" in sync's output.
	want := []string{"sync_starts=3", "sync_starts_app_started=1", "sync_starts_after_forward_message=1",
		"sync_starts_after_history_backfill=1", "app_state_recovery_requested=1", "app_state_recovery_requested_background=3"}
	var line string
	deadline := time.Now().Add(5 * time.Second)
	for {
		line = strings.Join(l.DailyTotals(time.Now()), "\n") + " "
		missing := ""
		for _, w := range want {
			if !strings.Contains(line, " "+w+" ") {
				missing = w
			}
		}
		if missing == "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s missing from %q", missing, line)
		}
		time.Sleep(20 * time.Millisecond)
	}
	var out bytes.Buffer
	if _, err := l.WriteSince(&out, time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "app day_totals day=") || strings.Contains(out.String()+line, "5511987654321") ||
		strings.Contains(out.String(), "3EB0C431D5A2F1E9B7") {
		t.Errorf("the log lacks the totals or holds personal data:\n%s", out.String())
	}
}

func TestOnlyABusyStoreMayRunACommandAgain(t *testing.T) {
	for _, c := range []struct {
		err           error
		lock, unknown bool
	}{
		{&Error{Message: "store is locked (another wacli is running?): store locked: resource temporarily unavailable (pid=1)"}, true, false},
		{&Error{Message: `{"success":false,"data":null,"error":"store is locked (another wacli is running?): store locked"}`}, true, false},
		{&Error{Message: "timed out waiting for store lock after 5s"}, true, false},
		{&Error{Message: "you are blocked by this contact"}, false, false},
		{&Error{Message: "message M1 is not stored for x; it was not deleted"}, false, false},
		{&Error{Message: "request timed out in the send queue before dispatch; it was not sent"}, false, false},
		{&Error{Message: "delete outcome unknown: the message may already be deleted for everyone, so check the chat before retrying: database is locked"}, false, true},
		{&Error{Message: "lost reply from the running sync process; the group_invite_link may still have gone through, so check before retrying: EOF"}, false, true},
		{&Error{Message: "could not write the group_invite_link request to sync; check before retrying: broken pipe"}, false, true},
		{&Error{Message: "signal: killed", Killed: true}, false, true},
		{fmt.Errorf("wacli did not finish in time: %w", context.DeadlineExceeded), false, true},
		{errors.New("could not read wacli's answer to messages revoke"), false, true},
		{ErrNotStarted, false, false},
		{nil, false, false},
	} {
		if got := IsLockError(c.err); got != c.lock {
			t.Errorf("IsLockError(%v) = %v", c.err, got)
		}
		if got := OutcomeUnknown(c.err); got != c.unknown {
			t.Errorf("OutcomeUnknown(%v) = %v", c.err, got)
		}
	}
}
