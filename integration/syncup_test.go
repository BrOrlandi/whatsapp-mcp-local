//go:build integration

package integration

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncPID is the process of the app's own wacli sync on the test Mac.
func syncPID(t *testing.T, e env) string {
	t.Helper()
	out, _ := remote(t, e, `pgrep -f "^/Applications/WhatsApp MCP.app/.*/wacli.* sync"`, nil)
	pid := strings.TrimSpace(out)
	if _, err := strconv.Atoi(pid); err != nil {
		t.Fatalf("want one wacli sync on the test Mac, got %q", pid)
	}
	return pid
}

// dayTotal reads one of today's counters from the support log.
func dayTotal(t *testing.T, a *app, name string) int {
	t.Helper()
	_, body := a.do(http.MethodGet, "/diagnostico/logs.txt?horas=24", nil)
	_, section, ok := strings.Cut(string(body), "== Per day ==\n")
	if !ok {
		t.Fatal("the support log has no totals per day")
	}
	section, _, _ = strings.Cut(section, "\n\n")
	total := 0
	for _, m := range regexp.MustCompile(` `+name+`=(\d+)`).FindAllStringSubmatch(section, -1) {
		n, _ := strconv.Atoi(m[1])
		total += n // yesterday's line does not change while the test runs
	}
	return total
}

func waitConnected(t *testing.T, a *app) {
	t.Helper()
	eventually(t, 2*time.Minute, "sync connected", func() bool {
		st := a.call("whatsapp_status", nil)
		return str(st, "sync.state") == "connected" && get(st, "sync.delegate_socket_ready") == true
	})
}

// waitHistory waits for the running history request, if there is one.
func waitHistory(t *testing.T, a *app, within time.Duration) any {
	t.Helper()
	var job any
	eventually(t, within, "the history request to finish", func() bool {
		job = get(a.call("whatsapp_status", nil), "history_request")
		return job == nil || get(job, "finished_at") != nil
	})
	return job
}

// testSyncStaysUp checks that the lookups and deletes leave the running sync
// alone, and that the operations that do stop it share the pause.
func testSyncStaysUp(t *testing.T, a *app, r *receiver) {
	to := os.Getenv("WMCP_TO")
	if to == "" {
		t.Skip("WMCP_TO is not set: no conversation to send the test messages to")
	}
	waitHistory(t, a, 5*time.Minute) // the one the messaging step asked for
	waitConnected(t, a)
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	label := "[teste de integração " + "it" + hex.EncodeToString(b) + "]"
	a.hook(t, r, "/up", obj{"events": []string{"message", "receipt"}, "include_own": true})

	var chat string
	var mu sync.Mutex
	left := map[string]bool{} // sent and not deleted yet
	t.Cleanup(func() {
		for id := range left {
			if v, isErr := a.tryCall("delete_message", obj{"message_id": id, "chat_jid": chat, "confirm": true}); isErr {
				t.Errorf("could not delete %s: %s", id, clipAny(v))
			}
		}
	})
	send := func(text string) string {
		t.Helper()
		v := a.call("send_text_message", obj{"to": to, "text": label + " " + text})
		id := sentID(v)
		if id == "" {
			t.Fatalf("no message id: %s", clipAny(v))
		}
		chat = str(v, "chat_jid")
		left[id] = true
		return id
	}
	receipt := func(id string) {
		t.Helper()
		r.wait(t, "/up", 2*time.Minute, "the receipt of "+id, func(d delivery) bool {
			return d.event == "receipt" && strings.Contains(mustJSON(d.body), id)
		})
	}

	group := a.e.group
	if group == "" {
		if groups := firstList(a.call("list_groups", obj{"limit": 1}), "groups"); len(groups) > 0 {
			group = str(groups[0], "jid")
		}
	}
	forMe, forAll := send("apagar só para mim"), send("apagar para todos")
	eventually(t, time.Minute, "the messages in the index", func() bool {
		s := mustJSON(a.call("get_chat_messages", obj{"chat_jid": chat, "limit": 10}))
		return strings.Contains(s, forMe) && strings.Contains(s, forAll)
	})

	pid, starts := syncPID(t, a.e), dayTotal(t, a, "sync_starts")
	same := func(after string) {
		t.Helper()
		if got := syncPID(t, a.e); got != pid {
			t.Errorf("%s restarted sync: process %s, was %s", after, got, pid)
			pid = got
		}
	}
	during := send("no meio das consultas")
	if v := a.call("check_numbers", obj{"numbers": []string{digits(to)}}); len(list(v, "results")) != 1 {
		t.Errorf("check_numbers = %s", clipAny(v))
	}
	same("check_numbers")
	// A person can hide the picture: refused or not, nothing may stop.
	if v, isErr := a.tryCall("get_profile_picture", obj{"to": chat}); isErr {
		t.Logf("get_profile_picture answered %s", clipAny(v))
	}
	same("get_profile_picture")
	if group == "" {
		t.Log("the test account is in no group: the group tools are skipped")
	} else {
		if v := a.call("get_group", obj{"group_jid": group, "live": true}); str(v, "jid") != group {
			t.Errorf("get_group live = %s", clipAny(v))
		}
		same("get_group live")
		v, isErr := a.tryCall("get_group_invite_link", obj{"group_jid": group})
		if isErr && a.e.group != "" || !isErr && !strings.Contains(mustJSON(v), "chat.whatsapp.com") {
			t.Errorf("get_group_invite_link = %s", clipAny(v))
		} else if isErr {
			t.Logf("get_group_invite_link, on a group the account may not administer, answered %s", clipAny(v))
		}
		same("get_group_invite_link")
		if a.e.group != "" {
			v := a.call("get_group_invite_link", obj{"group_jid": group, "reset": true, "confirm": true})
			if !strings.Contains(mustJSON(v), "chat.whatsapp.com") {
				t.Errorf("resetting the link = %s", clipAny(v))
			}
			same("resetting the invite link")
		}
	}
	for _, d := range []struct {
		id    string
		forMe bool
	}{{forAll, false}, {forMe, true}} {
		if v := a.call("delete_message", obj{"message_id": d.id, "chat_jid": chat, "confirm": true, "for_me": d.forMe}); get(v, "deleted") != true {
			t.Errorf("delete_message for_me=%v = %s", d.forMe, clipAny(v))
		}
		delete(left, d.id)
		same("delete_message")
	}
	// The other side still has the one deleted for this account only.
	if v, isErr := a.tryCall("delete_message", obj{"message_id": forMe, "chat_jid": chat, "confirm": true}); isErr {
		t.Logf("the message deleted only for this account stays on the other phone: %s", clipAny(v))
	}
	same("deleting for everyone what was deleted for me")
	receipt(during) // it came through the sync that never stopped
	receipt(send("logo depois"))
	if n := dayTotal(t, a, "sync_starts") - starts; n != 0 {
		t.Errorf("sync started %d times during the lookups and deletes", n)
	}

	// Three forwards asked for together: fewer restarts than forwards.
	before := dayTotal(t, a, "sync_starts")
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, isErr := a.tryCall("forward_message", obj{"message_id": during, "chat_jid": chat, "to": to})
			if id := sentID(v); isErr || id == "" {
				t.Errorf("forward_message = %s", clipAny(v))
			} else {
				mu.Lock()
				left[id] = true
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	waitConnected(t, a)
	n := dayTotal(t, a, "sync_starts") - before
	t.Logf("three forwards together: %d sync starts", n)
	if n < 1 || n > 2 { // one, or two when WhatsApp is slow and they pass 15 s
		t.Errorf("three forwards together started sync %d times", n)
	}

	// A history of five conversations: one restart for each two minutes.
	before = dayTotal(t, a, "sync_starts")
	began := time.Now()
	if v := a.call("sync_history", obj{"chats": 5, "count": 5}); get(v, "started") != true {
		t.Fatalf("sync_history = %s", clipAny(v))
	}
	job := waitHistory(t, a, 15*time.Minute)
	took := time.Since(began)
	waitConnected(t, a)
	n = dayTotal(t, a, "sync_starts") - before
	t.Logf("a history of %d conversations in %s: %d sync starts, failures %s", len(list(job, "chats")), took.Round(time.Second), n, clipAny(get(job, "failures")))
	if most := 1 + int(took/(2*time.Minute)); n < 1 || n > most {
		t.Errorf("the history started sync %d times in %s, want at most %d", n, took.Round(time.Second), most)
	}
}
