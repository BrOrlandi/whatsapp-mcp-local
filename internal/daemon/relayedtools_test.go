package daemon

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// relayedTools are the calls that go through the running sync since 1.10.2,
// with what wacli runs for each and the field that says an action is
// uncertain (none for a lookup).
var relayedTools = []struct {
	name, tool, command, uncertain string
	args                           map[string]any
	check                          func(map[string]any) bool
}{
	{"check_numbers", "check_numbers", "contacts check", "", map[string]any{"numbers": []string{"5511900000001"}},
		func(r map[string]any) bool { l, _ := r["results"].([]any); return len(l) == 1 && r["note"] != nil }},
	{"get_profile_picture", "get_profile_picture", "profile picture-info", "", map[string]any{"to": testMae},
		func(r map[string]any) bool { return r["jid"] == testMae && r["url"] != nil }},
	{"get_group live", "get_group", "groups info", "", map[string]any{"group_jid": testGroup, "live": true},
		func(r map[string]any) bool { return r["jid"] == testGroup }},
	{"get_group_invite_link", "get_group_invite_link", "groups invite link get", "", map[string]any{"group_jid": testGroup},
		func(r map[string]any) bool {
			return r["link"] != nil && r["reset"] == false && r["group_jid"] == testGroup
		}},
	{"get_group_invite_link reset", "get_group_invite_link", "groups invite link revoke", "reset", map[string]any{"group_jid": testGroup, "reset": true, "confirm": true},
		func(r map[string]any) bool { return r["link"] != nil && r["reset"] == true }},
	{"delete_message", "delete_message", "messages revoke", "deleted", map[string]any{"message_id": "L1", "confirm": true},
		func(r map[string]any) bool {
			return r["deleted"] == true && r["message_id"] == "L1" && r["chat_jid"] == testLucas
		}},
	{"delete_message for me", "delete_message", "messages delete", "deleted", map[string]any{"message_id": "M1", "for_me": true, "confirm": true},
		func(r map[string]any) bool {
			return r["deleted"] == true && r["for_me"] == true && r["message_id"] == "M1"
		}},
}

func TestRelayedToolsKeepSyncRunning(t *testing.T) {
	port := freePort(t)
	d, store := startDaemon(t, port, true)
	t.Cleanup(d.Stop)
	seedStore(t, store)
	addGroup(t, store)
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(store, name)); return string(b) }
	starts := func() int { return strings.Count(read("calls.log"), "sync_start") }
	mark := func(name string, on bool) {
		t.Helper()
		path := filepath.Join(store, name)
		if on {
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		} else if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	ready := func() {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for st := d.Supervisor().Status(); st.State != "connected" || !st.Delegate; st = d.Supervisor().Status() {
			if time.Now().After(deadline) {
				t.Fatalf("sync is not back: %+v", st)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	ready()

	for _, c := range relayedTools {
		t.Run(c.name, func(t *testing.T) {
			ready()
			ran := func() int { return strings.Count(read("args.log"), c.command) }

			// Through the running sync, which stays the same process.
			pid, n, r := lockPID(store), starts(), ran()
			res, isErr := callTool(t, port, c.tool, c.args)
			if isErr || !c.check(res) {
				t.Errorf("relayed: %v", res)
			}
			if lockPID(store) != pid || starts() != n || ran() != r+1 {
				t.Errorf("relayed: sync %d → %d, %d new starts, ran %d times", pid, lockPID(store), starts()-n, ran()-r)
			}

			// A lost answer: asked for once, and sync goes on.
			mark("LOST_REPLY", true)
			r = ran()
			res, isErr = callTool(t, port, c.tool, c.args)
			mark("LOST_REPLY", false)
			if !isErr || ran() != r+1 || starts() != n {
				t.Errorf("lost answer: ran %d times, %d new starts: %v", ran()-r, starts()-n, res)
			}
			if c.uncertain != "" && (res[c.uncertain] != "uncertain" || res["next"] == nil) {
				t.Errorf("lost answer, want %s uncertain: %v", c.uncertain, res)
			}

			// An older wacli answers that the store is busy: sync pauses.
			mark("OLD_WACLI", true)
			res, isErr = callTool(t, port, c.tool, c.args)
			mark("OLD_WACLI", false)
			if isErr || !c.check(res) {
				t.Errorf("older wacli: %v", res)
			}
			ready()
			if got := starts(); got != n+1 {
				t.Errorf("older wacli: %d new sync starts, want 1", got-n)
			}
		})
	}
}

// A history request goes to its end over the tool, in one pause.
func TestHistoryToolAsksForSeveralConversationsInOnePause(t *testing.T) {
	port := freePort(t)
	d, store := startDaemon(t, port, true)
	t.Cleanup(d.Stop)
	seedStore(t, store)
	waitSync(t, d, "connected")
	res, isErr := callTool(t, port, "sync_history", map[string]any{"chats": 5})
	if isErr || res["started"] != true {
		t.Fatalf("sync_history: %v", res)
	}
	asked := len(res["chats"].([]any))
	deadline := time.Now().Add(20 * time.Second)
	for {
		st, _ := callTool(t, port, "whatsapp_status", nil)
		h, _ := st["history_request"].(map[string]any)
		if h != nil && h["finished_at"] != nil {
			if h["chats_done"] != float64(asked) || h["messages_added"] != float64(asked) || h["failures"] != nil {
				t.Errorf("the finished request: %v", h)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the history request never finished: %v", st)
		}
		time.Sleep(50 * time.Millisecond)
	}
	b, _ := os.ReadFile(filepath.Join(store, "calls.log"))
	if n := strings.Count(string(b), "sync_start"); asked < 2 || n > 2 {
		t.Errorf("%d conversations took %d sync starts:\n%s", asked, n, b)
	}
}

// addGroup puts testGroup in the store, as wacli does once it reads it.
func addGroup(t *testing.T, store string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(store, "wacli.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS group_participants (group_jid TEXT NOT NULL, user_jid TEXT NOT NULL, role TEXT, updated_at INTEGER NOT NULL, PRIMARY KEY (group_jid, user_jid))`,
		`INSERT INTO groups (jid, name, updated_at) VALUES ('` + testGroup + `', 'Família', 0)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}
