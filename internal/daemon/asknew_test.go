package daemon

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/panel"
)

// With "Pedir permissão para novas ferramentas" on, a tool here without a
// key gets a 401 that points at the local sign-in; it registers, the person
// allows it on the panel's page (Só leitura here), and the token it gets is
// a local key, listed and held to its level. Off, nothing changes.
func TestAskingNewToolsSignsThemIn(t *testing.T) {
	d := startServerMode(t, false)
	ctx := context.Background()
	if code, _ := localTools(t, d, ""); code != 200 {
		t.Fatalf("off: %d", code)
	}
	// Off, there is no sign-in to find: a tool connects as before.
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server"} {
		if rec := local(d, "GET", path, "", nil); rec.Code != http.StatusNotFound {
			t.Fatalf("off, %s: %d", path, rec.Code)
		}
	}
	_ = d.Primary().st.SetSetting(ctx, panel.AskNewToolsSetting, "1")
	rec := local(d, "POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"ping"}`, map[string]string{"Content-Type": "application/json"})
	host := "127.0.0.1:" + strconv.Itoa(d.Port())
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), `resource_metadata="http://`+host+`/.well-known/oauth-protected-resource"`) {
		t.Fatalf("a tool without a key: %d %q", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}
	if rec := local(d, "GET", "/health", "", nil); rec.Code == http.StatusUnauthorized {
		t.Fatal("the health report asks for a sign-in")
	}
	var meta struct {
		Register string `json:"registration_endpoint"`
	}
	_ = json.Unmarshal(local(d, "GET", "/.well-known/oauth-authorization-server", "", nil).Body.Bytes(), &meta)
	if meta.Register != "http://"+host+"/oauth/register" {
		t.Fatalf("metadata: %+v", meta)
	}
	const redirect = "http://127.0.0.1:9/callback"
	rec = local(d, "POST", "/oauth/register", `{"client_name":"Claude Code","redirect_uris":["`+redirect+`"]}`, map[string]string{"Content-Type": "application/json"})
	var reg struct {
		ID string `json:"client_id"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &reg) != nil || reg.ID == "" {
		t.Fatalf("register: %d %s", rec.Code, rec.Body)
	}
	if rec := local(d, "POST", "/oauth/register", `{"client_name":"x","redirect_uris":["http://evil.example/cb"]}`, map[string]string{"Content-Type": "application/json"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("a redirect off this computer: %d", rec.Code)
	}
	verifier := strings.Repeat("v", 64)
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"response_type": {"code"}, "client_id": {reg.ID}, "redirect_uri": {"http://127.0.0.1:5555/callback"}, "state": {"s"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	if rec := local(d, "GET", "/oauth/authorize?"+q.Encode(), "", nil); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Claude Code") || !strings.Contains(rec.Body.String(), `name="access"`) {
		t.Fatalf("the page: %d", rec.Code)
	}
	own := "http://" + host
	form := map[string]string{"Origin": own, "Content-Type": "application/x-www-form-urlencoded"}
	// Without the panel's own page, no code.
	if rec := local(d, "POST", "/oauth/authorize", q.Encode()+"&access=read&decision=allow", map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Origin": "http://evil.example"}); rec.Code == http.StatusSeeOther {
		t.Fatal("a code from another page")
	}
	// Nor from a program that names no page at all.
	if rec := local(d, "POST", "/oauth/authorize", q.Encode()+"&access=read&decision=allow", map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Sec-Fetch-Site": "same-origin"}); rec.Code == http.StatusSeeOther {
		t.Fatal("a code without an Origin")
	}
	rec = local(d, "POST", "/oauth/authorize", q.Encode()+"&access=read&decision=allow", form)
	loc, _ := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusSeeOther || loc == nil || loc.Port() != "5555" || loc.Query().Get("code") == "" || loc.Query().Get("state") != "s" {
		t.Fatalf("allowing: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	ex := url.Values{"grant_type": {"authorization_code"}, "code": {loc.Query().Get("code")}, "client_id": {reg.ID},
		"redirect_uri": {"http://127.0.0.1:5555/callback"}, "code_verifier": {verifier}}
	rec = local(d, "POST", "/oauth/token", ex.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	var tok struct {
		Access string `json:"access_token"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &tok) != nil || !strings.HasPrefix(tok.Access, "wamcp_local_") {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
	if rec := local(d, "POST", "/oauth/token", ex.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); rec.Code == 200 {
		t.Fatal("a code used twice")
	}
	_, all := localTools(t, d, "Bearer "+localToolsKeyOfFullAccess(t, d))
	if code, n := localTools(t, d, "Bearer "+tok.Access); code != 200 || n == 0 || n >= all {
		t.Fatalf("the signed-in tool, Só leitura: %d, %d tools of %d", code, n, all)
	}
	if keys, _ := d.Primary().st.LocalKeys(ctx); len(keys) != 2 || keys[1].Name != "Claude Code" && keys[0].Name != "Claude Code" {
		t.Fatalf("keys: %+v", keys)
	}
	// Refusing sends the browser back with access_denied.
	rec = local(d, "POST", "/oauth/authorize", q.Encode()+"&decision=deny", form)
	if !strings.Contains(rec.Header().Get("Location"), "error=access_denied") {
		t.Fatalf("refusing: %q", rec.Header().Get("Location"))
	}
}

// localToolsKeyOfFullAccess is a Completo key, to count every tool while
// "Pedir permissão" is on.
func localToolsKeyOfFullAccess(t *testing.T, d *Daemon) string {
	t.Helper()
	key, _, err := localkeyCreate(d, "Todas", false)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// A server has no such option: the card is not on its Configurações, seen
// from outside or on the server's own listener, and its own listener has no
// sign-in.
func TestNoAskingOnAServer(t *testing.T) {
	d := startServerMode(t, true)
	_ = d.Primary().st.SetSetting(context.Background(), panel.AskNewToolsSetting, "1")
	if body := local(d, "GET", "/configuracoes", "", nil).Body.String(); strings.Contains(body, `id="acesso"`) {
		t.Fatal("the access card on a server's own listener")
	}
	h := d.PublicHandler()
	cookie := signedIn(t, h)
	if body := serveAgent(h, outsideRequest("GET", "/configuracoes", "", map[string]string{"Cookie": cookie})).Body.String(); strings.Contains(body, `id="acesso"`) {
		t.Fatal("the access card on a server, from outside")
	}
	if code, _ := localTools(t, d, ""); code != 200 {
		t.Fatalf("a server's own listener asks: %d", code)
	}
}
