package history

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/index"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/platform"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/state"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/wacli"

	_ "modernc.org/sqlite"
)

const numberA, numberB = "5511900000001", "5511900000002"

var fakeWacli string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "fakewacli")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fakeWacli = filepath.Join(dir, platform.ExeName("wacli"))
	if out, err := exec.Command("go", "build", "-o", fakeWacli, "../wacli/testdata/fakewacli").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "building the fake wacli: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// install is one account's folders: the store (short, for the delegate
// socket's path on macOS) and the data folder with a state database.
type install struct {
	store, data string
	st          *state.State
}

func newInstall(t *testing.T) *install {
	t.Helper()
	base := ""
	if runtime.GOOS != "windows" {
		base = "/tmp"
	}
	store, err := os.MkdirTemp(base, "h")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(store) })
	in := &install{store: store, data: t.TempDir()}
	if in.st, err = state.Open(in.data); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.st.Close() })
	return in
}

func (in *install) touch(t *testing.T, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(in.store, name)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(in.store, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// seedMessages stores one conversation of the number paired first, with a
// transcript, a handled mark and a downloaded file the app kept about it.
func (in *install) seedMessages(t *testing.T) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(in.store, "wacli.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE messages (rowid INTEGER PRIMARY KEY AUTOINCREMENT, chat_jid TEXT NOT NULL, chat_name TEXT, msg_id TEXT NOT NULL, sender_jid TEXT, sender_name TEXT,
			ts INTEGER NOT NULL, from_me INTEGER NOT NULL, text TEXT, display_text TEXT, quoted_msg_id TEXT, is_forwarded INTEGER NOT NULL DEFAULT 0,
			reaction_to_id TEXT, reaction_emoji TEXT, media_type TEXT, media_caption TEXT, filename TEXT, mime_type TEXT, direct_path TEXT,
			revoked INTEGER NOT NULL DEFAULT 0, deleted_at INTEGER, edited INTEGER NOT NULL DEFAULT 0, buttons TEXT, UNIQUE(chat_jid, msg_id))`,
		fmt.Sprintf(`INSERT INTO messages (chat_jid, msg_id, sender_jid, ts, from_me, text) VALUES ('5511988887777@s.whatsapp.net', 'M1', '5511988887777@s.whatsapp.net', %d, 0, 'oi')`, time.Now().Unix()),
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	if err := in.st.SaveTranscript(ctx, state.Transcript{ChatJID: "5511988887777@s.whatsapp.net", MessageID: "A1", Text: "olá", Source: "local", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := in.st.MarkHandled(ctx, "5511988887777@s.whatsapp.net", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(in.data, "media"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(in.data, "media", "audio.ogg"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// run starts the account's supervisor with its guard, as the daemon does,
// and stops it when the test ends.
func (in *install) run(t *testing.T) (*wacli.Supervisor, *Guard) {
	t.Helper()
	idx, err := index.Open(filepath.Join(in.store, "wacli.db"))
	if err != nil {
		t.Fatal(err)
	}
	sup := wacli.NewSupervisor(&wacli.CLI{Bin: fakeWacli, StoreDir: in.store}, nil)
	g := &Guard{State: in.st, Index: idx, Supervisor: sup, StoreDir: in.store, DataDir: in.data}
	sup.SetHistoryGuard(g)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { sup.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; idx.Close() })
	return sup, g
}

func waitState(t *testing.T, sup *wacli.Supervisor, want string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if st := sup.Status(); st.State == want && (want != "connected" || st.Delegate) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("never reached %q: %+v", want, sup.Status())
}

// pairedFirstAs runs the install paired as phone, with history, so the guard
// learns whose the history is; then WhatsApp unlinks it (a new phone, another
// number to come).
func pairedFirstAs(t *testing.T, in *install, phone string, history bool) {
	t.Helper()
	in.touch(t, "AUTHED", "")
	in.touch(t, "PHONE", phone)
	if history {
		in.seedMessages(t)
	}
	t.Run("first", func(t *testing.T) {
		sup, _ := in.run(t)
		waitState(t, sup, "connected")
	})
	if err := os.Remove(filepath.Join(in.store, "AUTHED")); err != nil {
		t.Fatal(err)
	}
}

// pairAs pairs the install again, now as phone, and waits for the pairing.
func pairAs(t *testing.T, in *install, phone string) (*wacli.Supervisor, *Guard) {
	t.Helper()
	in.touch(t, "PAIR_AS", phone)
	sup, g := in.run(t)
	waitState(t, sup, "not_paired")
	if err := sup.StartPairing(""); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(20 * time.Second)
	for sup.Pairing().State != "done" {
		if p := sup.Pairing(); p.State == "error" || time.Now().After(deadline) {
			t.Fatalf("pairing: %+v", p)
		}
		time.Sleep(50 * time.Millisecond)
	}
	return sup, g
}

func messageCount(t *testing.T, in *install) int {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(in.store, "wacli.db")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM messages`).Scan(&n); err != nil {
		return -1
	}
	return n
}

func TestAnotherNumberAsksAndHoldsSync(t *testing.T) {
	in := newInstall(t)
	pairedFirstAs(t, in, numberA, true)
	sup, g := pairAs(t, in, numberB)
	waitState(t, sup, "held")
	q, ok := g.Question(t.Context())
	if !ok || q.Previous != numberA || q.Current != numberB {
		t.Fatalf("question: %+v %t", q, ok)
	}
	// The pairing stopped as soon as it saw the other number, before the
	// rest of its history came in.
	for _, e := range sup.Status().Recent {
		if e.Event == "auth:idle_exit" {
			t.Fatal("the pairing went on writing the other number's history")
		}
	}
	if err := sup.Delegated(t.Context(), func(context.Context) error { return nil }); !errors.Is(err, wacli.ErrHistoryQuestion) {
		t.Fatalf("a send while the question is open: %v", err)
	}
	if err := sup.Exclusive(t.Context(), "archive chat", func(context.Context) error { return nil }); !errors.Is(err, wacli.ErrHistoryQuestion) {
		t.Fatalf("a change while the question is open: %v", err)
	}
	if n := messageCount(t, in); n != 1 {
		t.Fatalf("nothing is deleted while the question is open: %d messages", n)
	}
	// Still asked after a restart, and sync still off.
	t.Run("restart", func(t *testing.T) {
		again, _ := in.run(t)
		waitState(t, again, "held")
	})
}

func TestEraseLeavesTheNewNumberAClean(t *testing.T) {
	in := newInstall(t)
	pairedFirstAs(t, in, numberA, true)
	sup, g := pairAs(t, in, numberB)
	waitState(t, sup, "held")
	session, err := os.ReadFile(filepath.Join(in.store, "session.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Erase(t.Context()); err != nil {
		t.Fatal(err)
	}
	waitState(t, sup, "connected")
	if _, err := os.Stat(filepath.Join(in.store, "wacli.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the previous number's messages are still stored: %v", err)
	}
	after, err := os.ReadFile(filepath.Join(in.store, "session.db"))
	if err != nil || !bytes.Equal(session, after) {
		t.Fatalf("the new number's session changed: %v", err)
	}
	ctx := t.Context()
	if tr, _ := in.st.Transcripts(ctx, "5511988887777@s.whatsapp.net", []string{"A1"}); len(tr) != 0 {
		t.Fatalf("transcripts left: %v", tr)
	}
	if marks, _ := in.st.Marks(ctx); len(marks) != 0 {
		t.Fatalf("marks left: %v", marks)
	}
	if entries, _ := os.ReadDir(filepath.Join(in.data, "media")); len(entries) != 0 {
		t.Fatalf("media left: %d files", len(entries))
	}
	if _, open := g.Question(ctx); open {
		t.Fatal("the question is still open")
	}
}

func TestKeepDeletesNothing(t *testing.T) {
	in := newInstall(t)
	pairedFirstAs(t, in, numberA, true)
	sup, g := pairAs(t, in, numberB)
	waitState(t, sup, "held")
	if err := g.Keep(t.Context()); err != nil {
		t.Fatal(err)
	}
	waitState(t, sup, "connected")
	if n := messageCount(t, in); n != 1 {
		t.Fatalf("messages after keeping: %d", n)
	}
	if marks, _ := in.st.Marks(t.Context()); len(marks) != 1 {
		t.Fatalf("marks after keeping: %v", marks)
	}
	if _, err := os.Stat(filepath.Join(in.data, "media", "audio.ogg")); err != nil {
		t.Fatalf("media after keeping: %v", err)
	}
	if _, open := g.Question(t.Context()); open {
		t.Fatal("the question is still open")
	}
}

// The same number again (a new phone, a device WhatsApp removed), an owner
// never recorded, or nothing stored: no question, sync goes on.
func TestNoQuestion(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second string
		history       bool
	}{
		{"same number", numberA, numberA, true},
		{"unknown owner", "", numberB, true},
		{"empty store", numberA, numberB, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := newInstall(t)
			if tc.first != "" {
				pairedFirstAs(t, in, tc.first, tc.history)
			} else if tc.history {
				in.seedMessages(t)
			}
			sup, g := pairAs(t, in, tc.second)
			waitState(t, sup, "connected")
			if _, open := g.Question(t.Context()); open {
				t.Fatal("asked")
			}
		})
	}
}
