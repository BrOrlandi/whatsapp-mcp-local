package wacli

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/diag"
)

// Every start of sync can make it ask the phone to send the account's
// settings again, which some iPhones answer with a notification. So the
// operations that need sync stopped share one pause whenever they can: the
// one that ends hands the store to the next in line, and sync starts again
// only when nobody is waiting or a limit is reached.

// The limits of a shared pause. Variables, so the tests need not wait.
var (
	// maxShared and maxSharedFor bound a pause of short operations, so a
	// send never waits behind a long line of them.
	maxShared    = 3
	maxSharedFor = 15 * time.Second
	// maxHistoryFor bounds a pause that is asking the phone for history. It
	// also ends as soon as a send is waiting.
	maxHistoryFor = 2 * time.Minute
	// historySettle is how long sync stays connected between two history
	// pauses, to receive what arrived meanwhile.
	historySettle = 5 * time.Second
)

// ErrNotStarted is an operation that ran out of time waiting for its turn:
// it never reached wacli.
var ErrNotStarted = errors.New("WhatsApp was busy with another operation until the time for this one ran out; nothing was done, so it is safe to try again")

type turnKind int

const (
	shortTurn   turnKind = iota
	historyTurn          // one conversation of a history request
	aloneTurn            // pairing and logout: they change whose store it is
)

// turn is one operation waiting for the store. grant says it may go: true
// when it has to stop sync itself, false when it takes over a pause.
type turn struct {
	reason string
	kind   turnKind
	asked  time.Time
	grant  chan bool
}

// pauseQueue orders the operations that need sync stopped.
type pauseQueue struct {
	mu      sync.Mutex
	busy    bool // someone has the turn
	waiting []*turn

	// The running pause, touched only by whoever has the turn.
	started time.Time
	first   string
	count   int
	history bool
	alone   bool

	// sends is how many delegated operations wait for sync to come back.
	sends atomic.Int32
}

// enqueue puts an operation in line; with nobody there, its turn comes at once.
func (s *Supervisor) enqueue(reason string, kind turnKind) *turn {
	t := &turn{reason: reason, kind: kind, asked: time.Now(), grant: make(chan bool, 1)}
	q := &s.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.busy {
		q.busy = true
		t.grant <- true
	} else {
		q.waiting = append(q.waiting, t)
	}
	return t
}

// await blocks until t has the turn. It fails, with t out of the line, when
// ctx ends first.
func (s *Supervisor) await(ctx context.Context, t *turn) (leads bool, err error) {
	select {
	case leads = <-t.grant:
	case <-ctx.Done():
		q := &s.queue
		q.mu.Lock()
		for i, w := range q.waiting {
			if w == t {
				q.waiting = append(q.waiting[:i], q.waiting[i+1:]...)
				q.mu.Unlock()
				return false, ErrNotStarted
			}
		}
		q.mu.Unlock()
		leads = <-t.grant // it came at the same moment
	}
	if ctx.Err() == nil {
		return leads, nil
	}
	if leads {
		s.passTurn()
	} else {
		s.endTurn()
	}
	return false, ErrNotStarted
}

// passTurn gives the turn to the next in line, with sync running.
func (s *Supervisor) passTurn() {
	q := &s.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.waiting) == 0 {
		q.busy = false
		return
	}
	next := q.waiting[0]
	q.waiting = q.waiting[1:]
	next.grant <- true
}

// beginTurn makes the store ready for t: it stops sync, or joins the pause
// it was handed.
func (s *Supervisor) beginTurn(ctx context.Context, t *turn, leads bool) error {
	q := &s.queue
	if leads {
		s.ops.Lock()
		if ctx.Err() != nil {
			s.ops.Unlock()
			s.passTurn()
			return ErrNotStarted
		}
		q.started, q.first, q.count, q.history, q.alone = time.Now(), t.reason, 0, false, false
		s.stopSync(t.reason)
	} else {
		s.mu.Lock()
		s.pausedFor = t.reason
		s.mu.Unlock()
		s.signalChange()
	}
	q.count++
	q.history = q.history || t.kind == historyTurn
	q.alone = q.alone || t.kind == aloneTurn
	s.note("exclusive_operation", diag.Fields{"reason": t.reason, "waited_ms": time.Since(t.asked).Milliseconds(), "shared_pause": !leads})
	return nil
}

// endTurn hands the pause to the next in line when it may go on, and starts
// sync again otherwise.
func (s *Supervisor) endTurn() {
	q := &s.queue
	q.mu.Lock()
	if len(q.waiting) > 0 && s.mayShare(q.waiting[0]) {
		next := q.waiting[0]
		q.waiting = q.waiting[1:]
		q.mu.Unlock()
		next.grant <- false
		return
	}
	q.mu.Unlock()
	s.startSync("after " + q.first)
	s.note("sync_resumed", diag.Fields{"reason": q.first, "operations": q.count, "stopped_ms": time.Since(q.started).Milliseconds()})
	s.ops.Unlock()
	s.passTurn()
}

// mayShare reports whether next can run in the pause that is ending its turn.
func (s *Supervisor) mayShare(next *turn) bool {
	q := &s.queue
	elapsed := time.Since(q.started)
	switch {
	case q.alone || next.kind == aloneTurn:
		return false
	case q.history || next.kind == historyTurn:
		return elapsed < maxHistoryFor && q.sends.Load() == 0
	}
	return q.count < maxShared && elapsed < maxSharedFor
}

// Exclusive runs an operation that needs the store lock with sync stopped,
// and starts sync again whatever the outcome. Operations asked for while one
// runs share its pause, within the limits above.
func (s *Supervisor) Exclusive(ctx context.Context, reason string, fn func(context.Context) error) error {
	return s.exclusive(ctx, reason, shortTurn, fn)
}

func (s *Supervisor) exclusive(ctx context.Context, reason string, kind turnKind, fn func(context.Context) error) error {
	t := s.enqueue(reason, kind)
	leads, err := s.await(ctx, t)
	if err != nil {
		return err
	}
	if err := s.beginTurn(ctx, t, leads); err != nil {
		return err
	}
	defer s.endTurn()
	return holdingStore(ctx, fn)
}

// holdingStore runs fn with sync stopped.
func holdingStore(ctx context.Context, fn func(context.Context) error) error {
	err := fn(ctx)
	if IsLockError(err) {
		// The lock is an flock the kernel releases as sync exits; give a
		// straggling exit a moment before concluding someone else holds it.
		time.Sleep(time.Second)
		err = fn(ctx)
	}
	if IsLockError(err) {
		return errors.Join(err, errors.New("the store is locked by a wacli process this gateway does not own; stop any `wacli sync` you started by hand"))
	}
	return err
}

// History runs step for each conversation, with sync stopped, in as few
// pauses as it can: several conversations share one, which ends when a send
// is waiting or after maxHistoryFor. A send waits for one conversation at
// most, and so does any other operation that needs the store. done hears how
// each conversation went.
func (s *Supervisor) History(ctx context.Context, chats []string, step func(ctx context.Context, chat string) error, done func(chat string, err error)) {
	if len(chats) == 0 {
		return
	}
	reason := func(chat string) string { return "history backfill " + chat }
	t := s.enqueue(reason(chats[0]), historyTurn)
	for i, chat := range chats {
		err := s.historyTurn(ctx, t, i > 0)
		if err == nil && s.stopping.Load() {
			// The app is closing: the rest is asked for another time.
			s.endTurn()
			err = ErrNotStarted
		}
		if err != nil {
			for _, c := range chats[i:] {
				done(c, err)
			}
			return
		}
		func() {
			// The next conversation is in line before this turn ends, behind
			// whoever is waiting already.
			defer func() {
				if i+1 < len(chats) {
					t = s.enqueue(reason(chats[i+1]), historyTurn)
				}
				s.endTurn()
			}()
			done(chat, holdingStore(ctx, func(ctx context.Context) error { return step(ctx, chat) }))
		}()
	}
}

// historyTurn waits for a conversation's turn. When the pause before it
// ended, sync gets a moment connected before being stopped again.
func (s *Supervisor) historyTurn(ctx context.Context, t *turn, resumed bool) error {
	leads, err := s.await(ctx, t)
	if err != nil {
		return err
	}
	if leads && resumed {
		s.passTurn()
		s.settle(ctx)
		next := s.enqueue(t.reason, historyTurn)
		if leads, err = s.await(ctx, next); err != nil {
			return err
		}
		t = next
	}
	return s.beginTurn(ctx, t, leads)
}

// settle waits until sync has been connected for historySettle, or a minute
// when it does not connect.
func (s *Supervisor) settle(ctx context.Context) {
	deadline := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) && ctx.Err() == nil && !s.stopping.Load() {
		s.mu.Lock()
		connected, since := s.state == "connected", s.since
		s.mu.Unlock()
		if connected && time.Since(since) >= historySettle {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// reasonKey is a reason as a counter's name, without the conversation a
// history request names.
func reasonKey(reason string) string {
	if strings.Contains(reason, "history backfill") {
		reason = "after history backfill"
	}
	return strings.ReplaceAll(reason, " ", "_")
}
