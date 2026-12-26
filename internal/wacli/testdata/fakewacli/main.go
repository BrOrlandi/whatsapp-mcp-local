// Command fakewacli behaves like wacli where the supervisor depends on it, on
// every system the app runs on: sync holds the store lock and opens the
// delegate socket, exclusive commands fail while the lock is held, delegated
// commands succeed while the socket is up, and auth walks through a pairing.
//
// Files in the store steer it: AUTHED marks the store as paired, HANG makes
// auth keep going after the link like a large account's history does,
// calls.log records which kind of command ran, and args.log every command
// line, sync's included. SESSION_REVOKED makes auth refuse to start, as wacli
// does since 0.31. DEVICE_REVOKED with a device row in session.db, or
// REJECT_ALWAYS, makes auth report a logout on connect, before any code, and
// leave SESSION_REVOKED.
// session.db-journal makes a read-only auth status fail until a writable one
// runs, LEAVE_JOURNAL makes auth leave one after the link. PHONE is the
// number auth status reports; PAIR_AS makes auth link that number.
// SEND_UNREADABLE makes send file answer half a reply, as a send that may
// have gone out without its confirmation. NO_SECONDS makes send file refuse
// --seconds, as wacli did before 0.28.
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	_ "modernc.org/sqlite"
)

var store = os.Getenv("WACLI_STORE_DIR")

func main() {
	args := os.Args[1:]
	readOnly := false
	for len(args) > 0 && (args[0] == "--json" || args[0] == "--read-only") {
		readOnly = readOnly || args[0] == "--read-only"
		args = args[1:]
	}
	if len(args) == 1 && args[0] == "doctor" {
		reply(map[string]any{"authenticated": exists("AUTHED"), "session_revoked": false})
		return
	}
	if len(args) < 2 {
		fail("unknown")
	}
	logArgs(args)
	switch args[0] + " " + args[1] {
	case "sync --help":
		fmt.Println("Flags:\n      --webhook string\n      --webhook-events string")
	case "chats mark-read", "chats mark-unread", "chats pin", "presence typing", "presence paused", "send file", "send sticker", "send react":
		if args[1] == "file" && exists("NO_SECONDS") && strings.Contains(strings.Join(args, " "), " --seconds ") {
			// wacli reports a flag it does not know on stderr.
			fmt.Fprintln(os.Stderr, `{"success":false,"data":null,"error":"unknown flag: --seconds"}`)
			os.Exit(1)
		}
		// What a running sync accepts over its socket, like send text.
		if locked() && !delegateUp() {
			fail("store is locked")
		}
		record("delegated")
		if args[1] == "file" && exists("SEND_UNREADABLE") {
			// A send whose answer never comes back whole: it may have gone.
			fmt.Println(`{"success":true,"data":{"id":`)
			return
		}
		reply(map[string]any{"ok": true})
	case "messages forward", "messages delete", "messages revoke", "groups participants", "groups leave", "groups rename", "groups invite":
		if locked() {
			fail("store is locked by another process")
		}
		record("exclusive")
		reply(map[string]any{"ok": true, "id": "FWD"})
	case "auth status":
		// A session.db-journal is a write a stopped wacli left half done:
		// SQLite refuses a read-only open until a writable one rolls it back.
		// JOURNAL_STUCK makes the rollback never take.
		if exists("session.db-journal") {
			if readOnly {
				fail("read auth status: attempt to write a readonly database")
			}
			record("rollback")
			if !exists("JOURNAL_STUCK") {
				_ = os.Remove(filepath.Join(store, "session.db-journal"))
			}
		}
		phone := "5511912345678"
		if raw, err := os.ReadFile(filepath.Join(store, "PHONE")); err == nil {
			phone = strings.TrimSpace(string(raw))
		}
		reply(map[string]any{"authenticated": exists("AUTHED"), "phone": phone})
	case "auth --events":
		auth(args)
	case "auth logout":
		if locked() {
			fail("store is locked by another process")
		}
		_ = os.Remove(filepath.Join(store, "AUTHED"))
		reply(map[string]any{"logged_out": true})
	case "sync --follow":
		syncFollow()
	case "chats archive":
		if locked() {
			fail("store is locked by another process")
		}
		record("exclusive")
		reply(map[string]any{"archived": true})
	case "send text":
		if locked() && !delegateUp() {
			fail("store is locked")
		}
		record("delegated")
		reply(map[string]any{"sent": true, "id": "ABC"})
	default:
		fail("unknown")
	}
}

func logArgs(args []string) {
	f, err := os.OpenFile(filepath.Join(store, "args.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, strings.Join(args, " "))
}

func reply(data any) {
	body, _ := json.Marshal(map[string]any{"success": true, "data": data, "error": nil})
	fmt.Println(string(body))
}

func fail(msg string) {
	body, _ := json.Marshal(map[string]any{"success": false, "data": nil, "error": msg})
	fmt.Println(string(body))
	os.Exit(1)
}

func event(name string, data map[string]any) {
	body, _ := json.Marshal(map[string]any{"event": name, "data": data, "ts": 1})
	fmt.Fprintln(os.Stderr, string(body))
}

func exists(name string) bool {
	_, err := os.Stat(filepath.Join(store, name))
	return err == nil
}

func record(kind string) {
	f, err := os.OpenFile(filepath.Join(store, "calls.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, kind)
}

// locked reports whether another process holds the store lock, the way an
// exclusive wacli command finds out.
func locked() bool {
	f, err := os.OpenFile(filepath.Join(store, "LOCK"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true
	}
	defer f.Close()
	if err := tryLock(f); err != nil {
		return true
	}
	unlock(f)
	return false
}

func interrupted() <-chan os.Signal {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	return c
}

func auth(args []string) {
	if locked() {
		fmt.Fprintln(os.Stderr, "store is locked")
		os.Exit(1)
	}
	stop := interrupted()
	pause := func(d time.Duration) {
		select {
		case <-stop:
			os.Exit(130)
		case <-time.After(d):
		}
	}
	if exists("SESSION_REVOKED") {
		event("error", map[string]any{"message": "WhatsApp session was revoked; run `wacli auth logout`, then `wacli auth` or `wacli auth --phone NUMBER` to pair again"})
		os.Exit(1)
	}
	event("auth_starting", nil)
	reject := func() {
		_ = os.WriteFile(filepath.Join(store, "SESSION_REVOKED"), nil, 0o600)
		event("logged_out", map[string]any{"on_connect": true, "reason_code": 401})
	}
	// REJECT_ALWAYS stands for a store WhatsApp keeps rejecting even after
	// the old device is gone, so a recovery that loops would show.
	if exists("REJECT_ALWAYS") {
		reject()
		return
	}
	// A revoked store can still contain the old device. Real wacli then
	// tries that device, emits logged_out and exits cleanly before any QR.
	if exists("DEVICE_REVOKED") {
		db, err := sql.Open("sqlite", filepath.Join(store, "session.db"))
		if err != nil {
			fail(err.Error())
		}
		var devices int
		err = db.QueryRow("SELECT count(*) FROM whatsmeow_device").Scan(&devices)
		db.Close()
		if err != nil {
			fail(err.Error())
		}
		if devices != 0 {
			reject()
			return
		}
	}
	// QR_PAUSE (in the store, in milliseconds) holds each QR code longer.
	step := 300 * time.Millisecond
	if raw, err := os.ReadFile(filepath.Join(store, "QR_PAUSE")); err == nil {
		if ms, err := time.ParseDuration(strings.TrimSpace(string(raw)) + "ms"); err == nil {
			step = ms
		}
	}
	if phoneGiven(args) {
		event("pair_code", map[string]any{"code": "ABCD-EFGH"})
		pause(2 * step)
	} else {
		event("qr_code", map[string]any{"code": "2@first"})
		pause(step)
		event("qr_code", map[string]any{"code": "2@second"})
		pause(step)
	}
	_ = os.WriteFile(filepath.Join(store, "AUTHED"), nil, 0o600)
	_ = os.Remove(filepath.Join(store, "SESSION_REVOKED"))
	if raw, err := os.ReadFile(filepath.Join(store, "PAIR_AS")); err == nil {
		// The phone links this number: the device saved in the session is
		// its own, as whatsmeow saves it on PairSuccess.
		saveDevice(strings.TrimSpace(string(raw)))
	}
	event("connected", nil)
	if exists("LEAVE_JOURNAL") {
		// Stopped in the middle of saving what came after the link.
		_ = os.WriteFile(filepath.Join(store, "session.db-journal"), nil, 0o600)
	}
	event("history_sync", map[string]any{"conversations": 12})
	event("progress", map[string]any{"messages_synced": 340})
	if exists("HANG") {
		// A large account: the history keeps coming long after the link.
		<-stop
		os.Exit(130)
	}
	pause(300 * time.Millisecond)
	event("idle_exit", map[string]any{"messages_synced": 512})
}

func phoneGiven(args []string) bool {
	for _, a := range args {
		if a == "--phone" {
			return true
		}
	}
	return false
}

func syncFollow() {
	stop := interrupted()
	lock, err := os.OpenFile(filepath.Join(store, "LOCK"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := tryLock(lock); err != nil {
		fmt.Fprintln(os.Stderr, "store is locked")
		os.Exit(1)
	}
	writePID(lock)
	closeDelegate, err := serveDelegate()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	event("connected", nil)
	if exists("UNDECRYPTABLE") {
		// What a real sync reports when a message cannot be read, and the
		// way whatsmeow's own errors arrive: a plain line.
		event("warning", map[string]any{"code": "undecryptable_message", "chat_jid": "120363025246125486@g.us",
			"sender_jid": "5511987654321:3@s.whatsapp.net", "msg_id": "3EB0C431D5A2F1E9B7", "recovery": "requested_if_possible",
			"message": "warning: could not read message 3EB0C431D5A2F1E9B7 in 120363025246125486@g.us from 5511987654321:3@s.whatsapp.net"})
		fmt.Fprintln(os.Stderr, "10:00:00.000 [Client ERROR] Failed to decrypt message from 5511987654321@s.whatsapp.net")
	}
	<-stop
	closeDelegate()
	unlock(lock)
	lock.Close()
}

// saveDevice makes the session hold one device of phone, and auth status
// report that number.
func saveDevice(phone string) {
	db, err := sql.Open("sqlite", filepath.Join(store, "session.db"))
	if err != nil {
		fail(err.Error())
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS whatsmeow_device (jid TEXT PRIMARY KEY, registration_id INTEGER)`,
		`DELETE FROM whatsmeow_device`,
		`INSERT INTO whatsmeow_device VALUES ('` + phone + `:7@s.whatsapp.net', 42)`,
	} {
		if _, err := db.Exec(q); err != nil {
			fail(err.Error())
		}
	}
	_ = os.WriteFile(filepath.Join(store, "PHONE"), []byte(phone), 0o600)
}
