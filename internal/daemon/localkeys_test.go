package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/localkey"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/public"
)

// localTools lists the tools a program on this computer sees, with the
// given Authorization (none when empty), and the status of the answer.
func localTools(t *testing.T, d *Daemon, auth string) (int, int) {
	t.Helper()
	h := map[string]string{"Content-Type": "application/json"}
	if auth != "" {
		h["Authorization"] = auth
	}
	rec := local(d, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, h)
	if rec.Code != http.StatusOK {
		return rec.Code, 0
	}
	var out struct {
		Result struct {
			Tools []any `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s", rec.Body)
	}
	return rec.Code, len(out.Result.Tools)
}

func localSend(t *testing.T, d *Daemon, auth string) string {
	t.Helper()
	rec := local(d, "POST", "/mcp", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"send_text_message","arguments":{"to":"1@s.whatsapp.net","message":"x","dry_run":true}}}`,
		map[string]string{"Content-Type": "application/json", "Authorization": auth})
	return rec.Body.String()
}

// On this computer, a tool without a key keeps full access, as in 1.9; one
// with a "Só leitura" key sees and may call only the read tools; a key that
// was cut is refused, rather than falling back to the access of a tool
// without a key.
func TestALocalKeyHoldsAToolToItsAccess(t *testing.T) {
	d := startWithToken(t, "")
	ctx := context.Background()
	st := d.Primary().st
	ro, roKey, _ := localkey.Create(ctx, st, "Claude Code", "claude-code", true, time.Now())
	full, _, _ := localkey.Create(ctx, st, "Codex", "codex", false, time.Now())

	_, all := localTools(t, d, "")
	if all == 0 {
		t.Fatal("no tools without a key")
	}
	if code, n := localTools(t, d, "Bearer "+full); code != 200 || n != all {
		t.Fatalf("a full local key: %d, %d tools of %d", code, n, all)
	}
	code, n := localTools(t, d, "Bearer "+ro)
	if code != 200 || n == 0 || n >= all {
		t.Fatalf("a read-only local key: %d, %d tools of %d", code, n, all)
	}
	if out := localSend(t, d, "Bearer "+ro); !strings.Contains(out, "not allowed for this connection") {
		t.Fatalf("a read-only local key sends: %s", out)
	}
	// The level changes from the next request.
	if err := st.SetLocalKeyReadOnly(ctx, roKey.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, n := localTools(t, d, "Bearer "+ro); n != all {
		t.Fatalf("after Completo: %d tools of %d", n, all)
	}
	if err := st.RevokeLocalKey(ctx, roKey.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if code, _ := localTools(t, d, "Bearer "+ro); code != http.StatusUnauthorized {
		t.Fatalf("a cut local key: %d", code)
	}
	if code, _ := localTools(t, d, "Bearer "+localkey.Prefix+"made-up"); code != http.StatusUnauthorized {
		t.Fatalf("an unknown local key: %d", code)
	}
	// Uploads and the health report take the same key, as the bridge
	// sends it to all of them.
	if rec := local(d, "POST", "/mcp/files", "x", map[string]string{"Authorization": "Bearer " + ro}); rec.Code != http.StatusUnauthorized {
		t.Fatalf("an upload with a cut key: %d", rec.Code)
	}
	if rec := local(d, "GET", "/health", "", map[string]string{"Authorization": "Bearer " + full}); rec.Code == http.StatusUnauthorized {
		t.Fatalf("the health report with a key: %d", rec.Code)
	}
	// Its use is counted under the key.
	local(d, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":"codex-mcp-client","version":"1"}}}`,
		map[string]string{"Content-Type": "application/json", "Authorization": "Bearer " + full})
	uses, _ := st.ClientUses(ctx)
	found := false
	for _, u := range uses {
		if strings.HasPrefix(u.Access, "local:l_") && u.Name == "codex-mcp-client" {
			found = true
		}
	}
	if !found {
		t.Fatalf("uses: %+v", uses)
	}
}

// With the old token on, a tool with a live local key gets in without it
// (its configuration has only the key); without a key, the token is still
// asked for.
func TestALocalKeyStandsForTheOldToken(t *testing.T) {
	d := startWithToken(t, localToken)
	key, _, _ := localkey.Create(context.Background(), d.Primary().st, "Claude Desktop", "claude-desktop", false, time.Now())
	if code, n := localTools(t, d, "Bearer "+key); code != 200 || n == 0 {
		t.Fatalf("a local key with the token on: %d, %d tools", code, n)
	}
	if code, _ := localTools(t, d, ""); code != http.StatusUnauthorized {
		t.Fatalf("no key and no token: %d", code)
	}
	if code, _ := localTools(t, d, "Bearer "+localToken); code != 200 {
		t.Fatalf("the token: %d", code)
	}
}

// A local key opens only the local listener, and a server key only the
// public one: on this computer, a server key is no key at all.
func TestLocalAndServerKeysStayOnTheirListener(t *testing.T) {
	d := startWithToken(t, "")
	ctx := context.Background()
	lk, _, _ := localkey.Create(ctx, d.Primary().st, "Claude Code", "claude-code", false, time.Now())
	sk, _, _ := public.CreateKey(ctx, d.Primary().st, "Reader", true, time.Now())
	rec := serveAgent(d.PublicHandler(), outsideRequest("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, map[string]string{"Authorization": "Bearer " + lk}))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("a local key on the public address: %d", rec.Code)
	}
	// The read-only server key does not make a local caller read-only: it
	// is ignored there, as before.
	_, all := localTools(t, d, "")
	if code, n := localTools(t, d, "Bearer "+sk); code != 200 || n != all {
		t.Fatalf("a server key on the local listener: %d, %d tools of %d", code, n, all)
	}
}

func localkeyCreate(d *Daemon, name string, readOnly bool) (string, any, error) {
	k, s, err := localkey.Create(context.Background(), d.Primary().st, name, "", readOnly, time.Now())
	return k, s, err
}
