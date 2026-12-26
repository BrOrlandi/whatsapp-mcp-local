package wacli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/diag"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/platform"
)

// Supervisor owns the single `wacli sync --follow` process for a store.
//
// wacli lets exactly one process hold a store's lock. While sync holds it, the
// send-like commands are delegated to it over a local socket, and everything
// else (history backfill, archive/pin/mute, live lookups) needs the lock
// itself. The supervisor is what makes both kinds safe to call at any moment:
// delegated operations share a read lock and wait for the socket, exclusive
// operations take the write lock, stop sync, run, and start it again, several
// in one pause when they are asked for together (exclusive.go). The
// seconds sync is down are covered by WhatsApp's offline queue, which it
// replays on reconnect.
type Supervisor struct {
	cli    *CLI
	logger *slog.Logger

	ops   sync.RWMutex // delegated operations read-lock it, exclusive ones write-lock it
	queue pauseQueue   // the exclusive ones, in line (exclusive.go)

	mu        sync.Mutex
	changed   chan struct{}
	followers []chan struct{}
	want      bool
	proc      *os.Process
	exited    chan struct{}
	wake      chan struct{}
	state     string
	since     time.Time
	lastError string
	restarts  int
	pausedFor string
	startWhy  string // why sync starts next, for the diagnostic log
	events    []Event

	pair   pairer
	pairWG sync.WaitGroup

	history HistoryProgress

	// webhook is where sync posts each live message, when set.
	webhook []string

	// diag is the diagnostic log, when there is one.
	diag *diag.Log

	// journalTried is set once the store's interrupted write has been rolled
	// back, and cleared when a status check reads it again: one try for each
	// time the store is left that way, never a loop (journal.go).
	journalTried atomic.Bool

	// stopping is set as soon as Run's context ends: sync will not be
	// launched again, so startSync must not wait for it.
	stopping atomic.Bool

	// guard knows whose the stored history is (history.go).
	guard HistoryGuard
}

// HistoryProgress is the history the phone has been sending to the running
// sync: after pairing, most of an account's past arrives this way.
type HistoryProgress struct {
	Messages      int64     `json:"messages_synced"`
	Conversations int       `json:"conversations"`
	LastAt        time.Time `json:"last_at,omitempty"`
}

// Event is one lifecycle line sync printed, kept for the status report.
type Event struct {
	At    time.Time      `json:"at"`
	Event string         `json:"event"`
	Data  map[string]any `json:"data,omitempty"`
}

// Status is what the supervisor knows about sync right now.
type Status struct {
	State     string          `json:"state"`
	Since     time.Time       `json:"since"`
	LastError string          `json:"last_error,omitempty"`
	Restarts  int             `json:"restarts"`
	PausedFor string          `json:"paused_for,omitempty"`
	Delegate  bool            `json:"delegate_socket_ready"`
	History   HistoryProgress `json:"history"`
	Recent    []Event         `json:"recent_events,omitempty"`
}

const maxEvents = 30

func NewSupervisor(cli *CLI, logger *slog.Logger) *Supervisor {
	if logger == nil {
		logger = slog.Default()
	}
	return &Supervisor{cli: cli, logger: logger, want: true, wake: make(chan struct{}, 1), changed: make(chan struct{}, 1),
		state: "starting", since: time.Now(), startWhy: "app started"}
}

// SetWebhook makes sync post every live message and receipt to url, signed
// with secret. It takes effect when sync next starts, so it is set before Run.
func (s *Supervisor) SetWebhook(url, secret string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.webhook = []string{"--webhook", url, "--webhook-secret", secret, "--webhook-allow-private", "--webhook-events", "message,receipt"}
}

// SetDiag sends what sync does to the diagnostic log, and the wacli commands
// with it. It is set before Run.
func (s *Supervisor) SetDiag(l *diag.Log) {
	s.mu.Lock()
	s.diag = l
	s.mu.Unlock()
	s.cli.Diag = l
}

func (s *Supervisor) note(event string, fields diag.Fields) {
	s.mu.Lock()
	l := s.diag
	s.mu.Unlock()
	l.Event("sync", event, fields)
}

func (s *Supervisor) count(name string) {
	s.mu.Lock()
	l := s.diag
	s.mu.Unlock()
	l.Count(name)
}

// daily adds one to each of the day's totals.
func (s *Supervisor) daily(names ...string) {
	s.mu.Lock()
	l := s.diag
	s.mu.Unlock()
	l.Daily(names...)
}

// Changes signals, without blocking, every time sync's state changes, so a
// tray icon can follow it without asking over and over.
func (s *Supervisor) Changes() <-chan struct{} { return s.changed }

// Subscribe is Changes for one more follower: every follower gets its own
// channel, signalled the same way, so a second one does not take the tray's
// signals.
func (s *Supervisor) Subscribe() <-chan struct{} {
	c := make(chan struct{}, 1)
	s.mu.Lock()
	s.followers = append(s.followers, c)
	s.mu.Unlock()
	return c
}

func (s *Supervisor) signalChange() {
	s.mu.Lock()
	followers := s.followers
	s.mu.Unlock()
	for _, c := range append([]chan struct{}{s.changed}, followers...) {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (s *Supervisor) setState(state, lastError string) {
	s.mu.Lock()
	changed := s.state != state
	from, since := s.state, s.since
	if changed {
		s.state = state
		s.since = time.Now()
	}
	if lastError != "" {
		s.lastError = lastError
	}
	s.mu.Unlock()
	if changed {
		s.note("state", diag.Fields{"from": from, "to": state, "lasted_s": int(time.Since(since).Seconds()), "error": lastError})
		s.signalChange()
	}
}

// Status reports the supervisor's view of sync.
func (s *Supervisor) Status() Status {
	s.mu.Lock()
	st := Status{State: s.state, Since: s.since, LastError: s.lastError, Restarts: s.restarts, PausedFor: s.pausedFor, History: s.history}
	st.Recent = append([]Event(nil), s.events...)
	running := s.proc != nil
	s.mu.Unlock()
	st.Delegate = running && s.socketReady()
	return st
}

// Run keeps sync alive until ctx ends. It waits while the store is not paired,
// restarts sync with backoff when it exits unexpectedly, and stays down while
// an exclusive operation holds the store.
func (s *Supervisor) Run(ctx context.Context) {
	// A pairing runs wacli in its own process group, which a stop of the
	// daemon does not reach: end it explicitly, and wait for it, so it never
	// outlives the daemon holding the store lock.
	defer s.pairWG.Wait()
	defer s.CancelPairing()
	// A pairing cancelled by the stop ends in Exclusive's startSync, which
	// waits for this loop to launch sync again; it never will once ctx ends.
	s.stopping.Store(false)
	stopWatch := context.AfterFunc(ctx, func() { s.stopping.Store(true) })
	defer func() {
		// Run can see ctx end before the watch above fires, and calling it
		// off then would leave an operation waiting for a sync that never
		// comes back.
		s.stopping.Store(true)
		stopWatch()
	}()
	s.reclaimOrphan()
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		s.mu.Lock()
		want := s.want
		s.mu.Unlock()
		if !want {
			s.waitWake(ctx, time.Minute)
			continue
		}

		paired, phone, err := s.paired(ctx)
		if err != nil || !paired {
			if err != nil {
				s.setState("error", err.Error())
			} else {
				s.setState("not_paired", "")
			}
			s.waitWake(ctx, 15*time.Second)
			continue
		}
		// Paired as another number than the stored history's: its
		// conversations go before sync stores the new number's.
		if g := s.historyGuard(); g != nil && phoneOf(phone) != "" && g.Changed(ctx, phoneOf(phone)) {
			s.ops.Lock()
			err := s.clearIfAnotherNumber(ctx, phone)
			s.ops.Unlock()
			if err != nil {
				s.setState("error", err.Error())
				s.waitWake(ctx, 15*time.Second)
				continue
			}
		}

		started := time.Now()
		err = s.runOnce(ctx)
		s.mu.Lock()
		wanted, reason := s.want, s.pausedFor
		s.mu.Unlock()
		s.diag.FlushCounts()
		s.note("sync_exited", diag.Fields{"error": err, "ran_s": int(time.Since(started).Seconds()),
			"requested": !wanted || ctx.Err() != nil, "reason": reason, "app_stopping": ctx.Err() != nil})
		if ctx.Err() != nil {
			return
		}
		s.mu.Lock()
		want = s.want
		if want {
			s.restarts++
		}
		s.mu.Unlock()
		if !want {
			continue
		}
		if err != nil {
			s.mu.Lock()
			reason := s.lastError
			s.mu.Unlock()
			if reason == "" {
				reason = err.Error()
			}
			s.setState("exited", reason)
			s.logger.Warn("wacli sync exited", "error", err, "reason", reason)
		} else {
			s.setState("exited", "")
		}
		if time.Since(started) > 5*time.Minute {
			backoff = 2 * time.Second
		}
		if s.reclaimOrphan() {
			s.note("orphan_wacli_stopped", nil)
			backoff = 2 * time.Second
		}
		s.note("restart_scheduled", diag.Fields{"wait_ms": backoff.Milliseconds(), "restarts": s.Status().Restarts})
		s.waitWake(ctx, backoff)
		backoff = min(backoff*2, time.Minute)
	}
}

func (s *Supervisor) waitWake(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-s.wake:
	case <-t.C:
	}
}

func (s *Supervisor) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Supervisor) paired(ctx context.Context) (bool, string, error) {
	var status struct {
		Authenticated bool   `json:"authenticated"`
		Phone         string `json:"phone"`
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	err := s.cli.Decode(cctx, &status, "--read-only", "auth", "status")
	// Sync is down here; if no exclusive operation holds the store either,
	// roll back the write a stopped wacli left half done, and read again.
	if s.blockedByJournal(err) && !s.journalTried.Load() && s.ops.TryLock() {
		s.journalTried.Store(true)
		if s.settleSession(ctx) == nil {
			err = s.cli.Decode(cctx, &status, "--read-only", "auth", "status")
		}
		s.ops.Unlock()
	}
	if err != nil {
		return false, "", err
	}
	s.journalTried.Store(false)
	return status.Authenticated, status.Phone, nil
}

// runOnce starts sync and blocks until it exits.
func (s *Supervisor) runOnce(ctx context.Context) error {
	args := []string{"sync", "--follow", "--events", "--max-reconnect", "0", "--presence-mode", "quiet", "--refresh-contacts", "--refresh-groups"}
	s.mu.Lock()
	args = append(args, s.webhook...)
	s.mu.Unlock()
	cmd := exec.Command(s.cli.Bin, args...)
	cmd.Env = s.cli.env()
	// Its own process group, so a stop reaches every process it started, and a
	// bounded wait for its pipes, so a stray child cannot hang the supervisor.
	platform.Prepare(cmd)
	cmd.WaitDelay = 5 * time.Second
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	cmd.Stdout = io.Discard

	s.mu.Lock()
	if !s.want {
		s.mu.Unlock()
		return nil
	}
	if err := cmd.Start(); err != nil {
		s.mu.Unlock()
		return fmt.Errorf("could not start wacli sync: %w", err)
	}
	if err := platform.Started(cmd); err != nil {
		s.logger.Warn("wacli sync is not tied to this process", "error", err)
	}
	exited := make(chan struct{})
	s.proc, s.exited = cmd.Process, exited
	s.state, s.since = "starting", time.Now()
	webhook := len(s.webhook) > 0
	why := s.startWhy
	s.startWhy = "exited" // unless a pause says otherwise, the next start follows an exit
	s.mu.Unlock()
	s.signalChange()
	// The flags, never the webhook's address or secret.
	s.note("sync_started", diag.Fields{"pid": cmd.Process.Pid, "flags": syncFlags(args), "webhook": webhook, "why": why})
	s.daily("sync_starts", "sync_starts_"+reasonKey(why))

	// A stop of the daemon interrupts sync, and gives it the same 20 seconds
	// a pause does to close its store before it is killed.
	stop := context.AfterFunc(ctx, func() {
		_ = platform.Interrupt(cmd.Process.Pid)
		select {
		case <-exited:
		case <-time.After(20 * time.Second):
			_ = platform.Kill(cmd.Process.Pid)
		}
	})
	defer stop()

	s.readEvents(stderr)
	err = cmd.Wait()

	s.mu.Lock()
	s.proc, s.exited = nil, nil
	s.mu.Unlock()
	close(exited)
	return err
}

func (s *Supervisor) readEvents(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		var ev struct {
			Event string         `json:"event"`
			Data  map[string]any `json:"data"`
		}
		if json.Unmarshal(scanner.Bytes(), &ev) != nil || ev.Event == "" {
			// whatsmeow's own errors, which wacli prints as plain lines.
			if line := strings.TrimSpace(scanner.Text()); line != "" {
				s.note("wacli_stderr", diag.Fields{"line": line})
			}
			continue
		}
		s.noteEvent(ev.Event, ev.Data)
		if ev.Event == "progress" || ev.Event == "history_sync" {
			// Frequent and uninteresting once seen; keep only the latest.
			s.mu.Lock()
			if n := len(s.events); n > 0 && s.events[n-1].Event == ev.Event {
				s.events[n-1] = Event{At: time.Now(), Event: ev.Event, Data: ev.Data}
				s.mu.Unlock()
				continue
			}
			s.mu.Unlock()
		}
		s.record(Event{At: time.Now(), Event: ev.Event, Data: ev.Data})
		switch ev.Event {
		case "history_sync":
			if n, ok := ev.Data["conversations"].(float64); ok {
				s.mu.Lock()
				s.history.Conversations += int(n)
				s.history.LastAt = time.Now()
				s.mu.Unlock()
			}
		case "progress":
			if n, ok := ev.Data["messages_synced"].(float64); ok {
				s.mu.Lock()
				s.history.Messages = int64(n)
				s.history.LastAt = time.Now()
				s.mu.Unlock()
			}
		case "error":
			// wacli's own words say more than the exit status that follows.
			if msg, ok := ev.Data["message"].(string); ok {
				s.mu.Lock()
				s.lastError = strings.SplitN(msg, "\n", 2)[0]
				s.mu.Unlock()
			}
		case "connected":
			s.mu.Lock()
			s.lastError = ""
			s.mu.Unlock()
			s.setState("connected", "")
		case "disconnected", "reconnecting":
			s.setState("reconnecting", "")
		case "logged_out":
			s.setState("logged_out", "WhatsApp revoked this linked device; pair again with `wacli auth`")
		case "stream_replaced":
			s.setState("reconnecting", "another client took over this session")
		}
	}
}

// noteEvent writes a sync event to the diagnostic log. Presence and typing
// of contacts, and history progress, come too often: they are counted.
func (s *Supervisor) noteEvent(event string, data map[string]any) {
	switch event {
	case "presence", "chat_presence", "progress", "history_sync", "media_retry_progress":
		s.count("wacli_" + event)
		return
	}
	if name := recoveryRequest(event, data); name != "" {
		s.daily(name)
	}
	fields := diag.Fields{}
	for k, v := range data {
		fields[k] = v
	}
	s.mu.Lock()
	l := s.diag
	s.mu.Unlock()
	l.Event("wacli", event, fields)
}

// recoveryRequest names the event by which wacli says it asked the phone to
// send the account's settings again, or "" for any other event. The one it
// makes in the background comes as a warning, with the name in its code.
func recoveryRequest(event string, data map[string]any) string {
	if event == "warning" {
		event, _ = data["code"].(string)
	}
	switch event {
	case "app_state_recovery_requested", "app_state_recovery_requested_background":
		return event
	}
	return ""
}

// syncFlags are sync's flag names and plain values, without the webhook's.
func syncFlags(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "--webhook") {
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
			}
			continue
		}
		out = append(out, a)
	}
	return out
}

func (s *Supervisor) record(ev Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
	if len(s.events) > maxEvents {
		s.events = s.events[len(s.events)-maxEvents:]
	}
}

func (s *Supervisor) socketReady() bool {
	return sendSocketReady(s.cli.StoreDir)
}

// stopSync stops the sync process and keeps it down until startSync.
func (s *Supervisor) stopSync(reason string) {
	s.note("sync_pausing", diag.Fields{"reason": reason})
	s.mu.Lock()
	s.want = false
	s.pausedFor = reason
	proc, exited := s.proc, s.exited
	s.state, s.since = "paused", time.Now()
	s.mu.Unlock()
	s.signalChange()
	if proc == nil {
		return
	}
	_ = platform.Interrupt(proc.Pid)
	select {
	case <-exited:
	case <-time.After(20 * time.Second):
		_ = platform.Kill(proc.Pid)
		<-exited
	}
}

// startSync lets sync run again and waits until it has been launched (or the
// loop has decided it cannot run, or Run is stopping). endTurn calls it
// while still holding the operations lock, so a send queued behind a pause
// cannot slip in, take the store lock itself, and make the restarting sync
// fail on it.
func (s *Supervisor) startSync(why string) {
	s.mu.Lock()
	s.want = true
	s.startWhy = why
	s.pausedFor = ""
	s.mu.Unlock()
	s.nudge()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		launched := s.proc != nil || s.state != "paused"
		s.mu.Unlock()
		if launched || s.stopping.Load() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Delegated runs an operation that wacli hands to the running sync process.
// When sync is up it waits for its delegate socket, so a send issued seconds
// after a restart does not fail on the lock.
func (s *Supervisor) Delegated(ctx context.Context, fn func(context.Context) error) error {
	s.queue.sends.Add(1)
	s.ops.RLock()
	s.queue.sends.Add(-1)
	defer s.ops.RUnlock()
	s.awaitDelegate(ctx)
	if ctx.Err() != nil {
		return ErrNotStarted
	}
	err := fn(ctx)
	if IsLockError(err) {
		// Sync was between holding the lock and opening its socket.
		s.awaitDelegate(ctx)
		if ctx.Err() == nil {
			err = fn(ctx)
		}
	}
	return err
}

func (s *Supervisor) awaitDelegate(ctx context.Context) {
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		s.mu.Lock()
		running := s.proc != nil
		s.mu.Unlock()
		if !running || s.socketReady() {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}
