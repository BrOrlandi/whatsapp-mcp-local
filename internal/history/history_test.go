package history

import (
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
	g := &Guard{State: in.st, Index: idx, StoreDir: in.store, DataDir: in.data}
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

// previousGone checks that the previous number's conversations, and what the
// app kept about them, are gone.
func previousGone(t *testing.T, in *install) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(in.store, "wacli.db")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the previous number's messages are still stored: %v", err)
	}
	ctx := t.Context()
	if tr, _ := in.st.Transcripts(ctx, "5511988887777@s.whatsapp.net", []string{"A1"}); len(tr) != 0 {
		t.Errorf("transcripts left: %v", tr)
	}
	if marks, _ := in.st.Marks(ctx); len(marks) != 0 {
		t.Errorf("marks left: %v", marks)
	}
	if entries, _ := os.ReadDir(filepath.Join(in.data, "media")); len(entries) != 0 {
		t.Errorf("media left: %d files", len(entries))
	}
}

// pairedDevice is the device the session holds.
func pairedDevice(t *testing.T, in *install) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(in.store, "session.db")+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var jid string
	_ = db.QueryRow(`SELECT jid FROM whatsmeow_device`).Scan(&jid)
	return jid
}

func TestAnotherNumberDeletesThePreviousOnes(t *testing.T) {
	in := newInstall(t)
	pairedFirstAs(t, in, numberA, true)
	sup, g := pairAs(t, in, numberB)
	waitState(t, sup, "connected")
	previousGone(t, in)
	// The pairing stopped as soon as it saw the other number, before the
	// rest of its history came in, and its session is the one kept.
	for _, e := range sup.Status().Recent {
		if e.Event == "auth:idle_exit" {
			t.Error("the pairing went on writing the other number's history")
		}
	}
	if jid := pairedDevice(t, in); jid != numberB+":7@s.whatsapp.net" {
		t.Errorf("the new number's session: %q", jid)
	}
	ctx := t.Context()
	if !g.Cleared(ctx) || g.setting(ctx, ownerSetting) != numberB {
		t.Errorf("cleared %t, owner %q", g.Cleared(ctx), g.setting(ctx, ownerSetting))
	}
	if err := g.Seen(ctx); err != nil || g.Cleared(ctx) {
		t.Errorf("the note stays after it was seen: %v", err)
	}
}

// Paired as another number outside the app's own pairing (the command line,
// an older version): sync deletes the previous number's conversations before
// it starts.
func TestSyncDeletesBeforeStarting(t *testing.T) {
	in := newInstall(t)
	pairedFirstAs(t, in, numberA, true)
	in.touch(t, "AUTHED", "")
	in.touch(t, "PHONE", numberB)
	sup, g := in.run(t)
	waitState(t, sup, "connected")
	previousGone(t, in)
	if !g.Cleared(t.Context()) {
		t.Error("no note for the panel")
	}
}

// The same number again (a new phone, a device WhatsApp removed), an owner
// never recorded, or nothing stored: nothing is deleted.
func TestNothingDeleted(t *testing.T) {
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
			if g.Cleared(t.Context()) {
				t.Error("deleted")
			}
			if tc.history {
				if n := messageCount(t, in); n != 1 {
					t.Errorf("messages: %d", n)
				}
				if _, err := os.Stat(filepath.Join(in.data, "media", "audio.ogg")); err != nil {
					t.Errorf("media: %v", err)
				}
			}
			if got := g.setting(t.Context(), ownerSetting); got != tc.second {
				t.Errorf("owner %q, want %q", got, tc.second)
			}
		})
	}
}

// Deleting never touches the session: the new number stays linked.
func TestClearKeepsTheSession(t *testing.T) {
	in := newInstall(t)
	in.seedMessages(t)
	in.touch(t, "session.db", "the new number's session")
	idx, err := index.Open(filepath.Join(in.store, "wacli.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer idx.Close()
	g := &Guard{State: in.st, Index: idx, StoreDir: in.store, DataDir: in.data}
	g.Adopt(t.Context(), numberA)
	if !g.Changed(t.Context(), numberB) {
		t.Fatal("another number with history is not a change")
	}
	if err := g.Clear(t.Context(), numberB); err != nil {
		t.Fatal(err)
	}
	previousGone(t, in)
	if b, err := os.ReadFile(filepath.Join(in.store, "session.db")); err != nil || string(b) != "the new number's session" {
		t.Fatalf("session.db: %q %v", b, err)
	}
}
