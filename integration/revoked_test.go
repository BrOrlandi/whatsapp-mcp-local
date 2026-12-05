//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// storeDir is the app's wacli store on the test Mac, as the shell there sees it.
const storeDir = `"$HOME/Library/Application Support/WhatsApp MCP/wacli"`

// TestPairAfterRevokedSession puts a session that WhatsApp has already revoked
// in place of the live one, the state a person is left in when the phone
// removes the computer and the old device record survives, and checks that
// connecting again offers a QR code instead of ending "without pairing" (#18).
// It needs no phone: WhatsApp itself rejects the old session when wacli tries
// it. The live session is put back at the end, whatever happens.
//
// REVOKED_SESSION is a folder on the test Mac with that revoked session.db and
// its SESSION_REVOKED marker (docs/testes-integracao.md says how to make one).
func TestPairAfterRevokedSession(t *testing.T) {
	e := loadEnv(t)
	snapshot := os.Getenv("REVOKED_SESSION")
	if snapshot == "" {
		t.Skip("REVOKED_SESSION is not set: no revoked session to pair from (docs/testes-integracao.md)")
	}
	if rest, ok := strings.CutPrefix(snapshot, "~/"); ok {
		snapshot = `"$HOME/"` + shellQuote(rest)
	} else {
		snapshot = shellQuote(snapshot)
	}
	a := newApp(t, e)
	status := func() any {
		code, body, err := a.try(http.MethodGet, "/api/status", nil)
		var st any
		if err != nil || code != 200 || json.Unmarshal(body, &st) != nil {
			return nil
		}
		return st
	}
	if st := status(); st == nil || get(st, "whatsapp.connected") != true {
		t.Fatalf("the app must start connected to WhatsApp: %s", clipAny(st))
	}
	if out, err := remote(t, e, `test -f `+snapshot+`/session.db && test -f `+snapshot+`/SESSION_REVOKED`, nil); err != nil {
		t.Fatalf("REVOKED_SESSION has no session.db and SESSION_REVOKED on the test Mac: %v %s", err, out)
	}
	messages := func() int {
		out, err := remote(t, e, `sqlite3 "file:$HOME/Library/Application Support/WhatsApp MCP/wacli/wacli.db?mode=ro" "select count(*) from messages"`, nil)
		n, convErr := strconv.Atoi(strings.TrimSpace(out))
		if err != nil || convErr != nil {
			t.Fatalf("counting the messages: %v %s", err, out)
		}
		return n
	}
	before := messages()

	backup := `"$HOME/.config/whatsapp-mcp-teste/live-session-backup"`
	// Quitting while a pairing runs (the panel starts one on its own when the
	// store is not paired) takes about 30 seconds: the pairing waits that long
	// for sync to come back before giving up, and sync never does once the app
	// is stopping. It was so in 1.9.6 too; wait 60 seconds for the app.
	stop := `pkill -TERM -x "WhatsApp MCP"; for i in $(seq 1 60); do pgrep -x "WhatsApp MCP" >/dev/null || break; sleep 1; done
for i in $(seq 1 20); do pgrep -f "WhatsApp MCP.app/.*/wacli" >/dev/null || break; sleep 1; done
pgrep -x "WhatsApp MCP" >/dev/null && { echo "the app did not stop"; exit 1; }
cd ` + storeDir + `
`
	if out, err := remote(t, e, stop+`rm -rf `+backup+` && mkdir -p `+backup+` && chmod 700 `+backup+`
cp -p session.db* `+backup+`/ && { [ ! -f SESSION_REVOKED ] || cp -p SESSION_REVOKED `+backup+`/; }`, nil); err != nil {
		remote(t, e, `open -a "`+appPath+`"`, nil)
		t.Fatalf("backing up the live session: %v %s", err, out)
	}
	// From here on the live session is only in the backup: put it back,
	// restart and check it connects, even when the test fails.
	t.Cleanup(func() {
		out, err := remote(t, e, stop+`rm -f session.db session.db-journal session.db-wal session.db-shm SESSION_REVOKED
cp -p `+backup+`/* . && rm -rf `+backup+`
open -a "`+appPath+`"`, nil)
		if err != nil {
			t.Fatalf("PUTTING THE LIVE SESSION BACK FAILED, it is in %s on the test Mac: %v %s", backup, err, out)
		}
		var last any
		deadline := time.Now().Add(3 * time.Minute)
		for time.Now().Before(deadline) {
			if last = status(); last != nil && get(last, "whatsapp.connected") == true {
				break
			}
			time.Sleep(3 * time.Second)
		}
		if last == nil || get(last, "whatsapp.connected") != true {
			t.Fatalf("the app did not connect again with the live session: %s", clipAny(last))
		}
		if after := messages(); after < before {
			t.Errorf("messages in the local index: %d before, %d after", before, after)
		}
	})

	if out, err := remote(t, e, stop+`rm -f session.db session.db-journal session.db-wal session.db-shm
cp `+snapshot+`/session.db `+snapshot+`/SESSION_REVOKED .
open -a "`+appPath+`"`, nil); err != nil {
		t.Fatalf("putting the revoked session in place: %v %s", err, out)
	}
	eventually(t, 2*time.Minute, "the app back, not paired", func() bool {
		st := status()
		return st != nil && get(st, "whatsapp.paired") == false
	})
	// The panel may already have started pairing on its own; either way one runs.
	if code, body, err := a.try(http.MethodPost, "/api/pair", obj{}); err != nil || (code != 200 && code != http.StatusConflict) {
		t.Fatalf("POST /api/pair = %d %v: %s", code, err, clip(body))
	}
	defer a.try(http.MethodPost, "/api/pair/cancel", obj{})
	var last any
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		last = status()
		switch str(last, "pairing.state") {
		case "qr", "code":
			return
		case "error":
			t.Fatalf("pairing from a revoked session ended without a QR code: %s", str(last, "pairing.error"))
		case "idle", "cancelled":
			// An automatic attempt that ended: ask once more.
			a.try(http.MethodPost, "/api/pair", obj{})
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatalf("no QR code within 2 minutes: %s", clipAny(last))
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
