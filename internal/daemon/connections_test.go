package daemon

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/public"
)

// The panel in server mode, seen from outside: /conexoes makes a key and
// shows it once; Suas conexões, on the first page, lists it and each login,
// with what it may do and which tool used it, renames it, changes its level
// and cuts it; the pages give the public address, never this computer's.
func TestTheConnectionsPage(t *testing.T) {
	d := startServerMode(t, true)
	_ = d.primary.st.SetSetting(context.Background(), "setup_step", "done")
	h := d.PublicHandler()
	cookie := signedIn(t, h)
	page := func(method, path, body string) *http.Response {
		hdr := map[string]string{"Cookie": cookie, "Origin": publicURL, "Sec-Fetch-Site": "same-origin"}
		if body != "" {
			hdr["Content-Type"] = "application/x-www-form-urlencoded"
		}
		return serveAgent(h, outsideRequest(method, path, body, hdr)).Result()
	}
	read := func(r *http.Response) string {
		var b strings.Builder
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			b.Write(buf[:n])
			if err != nil {
				return b.String()
			}
		}
	}
	r := page("GET", "/conexoes", "")
	if body := read(r); r.StatusCode != 200 || !strings.Contains(body, publicURL+"/mcp") {
		t.Fatalf("the page: %d", r.StatusCode)
	}
	r = page("POST", "/conexoes/chaves", url.Values{"name": {"Notebook"}, "access": {"read"}}.Encode())
	body := read(r)
	key := regexp.MustCompile(`wamcp_key_[A-Za-z0-9_-]{43}`).FindString(body)
	if r.StatusCode != 200 || key == "" || r.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("making a key: %d", r.StatusCode)
	}
	// It works, and the list shows it, with its level and the tool that
	// used it, but never again the key.
	mcpCall := func(credential, body string) int {
		return serveAgent(h, outsideRequest("POST", "/mcp", body, map[string]string{"Authorization": "Bearer " + credential})).Code
	}
	if code := mcpCall(key, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"clientInfo":{"name":"n8n","version":"1"}}}`); code != 200 {
		t.Fatalf("the new key: %d", code)
	}
	list := read(page("GET", "/", ""))
	if !strings.Contains(list, "Notebook") || strings.Contains(list, key) || !strings.Contains(list, "Só leitura") || !strings.Contains(list, "pelo n8n") {
		t.Fatal("the list does not show the key, its level and its tool, or shows the key")
	}
	id := regexp.MustCompile(`name="client" value="key:(k_[0-9a-f]+)"`).FindStringSubmatch(list)
	if id == nil {
		t.Fatal("no key in the list")
	}
	// Renamed and made Completo in its dialog, from the next request.
	if r := page("POST", "/conexoes/salvar", url.Values{"client": {"key:" + id[1]}, "name": {"Automação"}, "access": {"full"}}.Encode()); r.StatusCode != http.StatusSeeOther || strings.Contains(r.Header.Get("Location"), "erro") {
		t.Fatalf("saving: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	list = read(page("GET", "/", ""))
	if !strings.Contains(list, "Automação") || strings.Contains(list, ">Notebook<") {
		t.Fatal("the key was not renamed")
	}
	keys, _ := d.primary.st.APIKeys(context.Background())
	if len(keys) != 1 || keys[0].ReadOnly || keys[0].Name != "Notebook" {
		t.Fatalf("the key's level, or its stored name: %+v", keys)
	}
	if r := page("POST", "/conexoes/remover", url.Values{"client": {"key:" + id[1]}}.Encode()); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("cutting: %d", r.StatusCode)
	}
	if code := mcpCall(key, "{}"); code != 401 {
		t.Fatalf("a cut key: %d", code)
	}
	if list = read(page("GET", "/", "")); strings.Contains(list, "Automação") {
		t.Fatal("a cut key is still listed")
	}
	// A login shows up there too, and is cut off the same way.
	token := accessToken(t, h, "full")
	list = read(page("GET", "/", ""))
	login := regexp.MustCompile(`name="client" value="login:(c_[0-9a-f]+)"`).FindStringSubmatch(list)
	if login == nil || !strings.Contains(list, "Test client") {
		t.Fatal("the login is not listed")
	}
	page("POST", "/conexoes/remover", url.Values{"client": {"login:" + login[1]}}.Encode())
	if code := mcpCall(token, "{}"); code != 401 {
		t.Fatalf("a cut login: %d", code)
	}
	if list = read(page("GET", "/", "")); strings.Contains(list, "Test client") {
		t.Fatal("a cut login is still listed")
	}

	// Seen from outside, the pages give the public address and the two
	// ways in, and never the MCP's address on this computer (the webhook
	// examples' receivers, on another port, are the reader's own).
	local := "127.0.0.1:" + strconv.Itoa(d.Port())
	for _, path := range []string{"/", "/status", "/conectar", "/configuracoes", "/webhooks/documentacao", "/api/status"} {
		r := page("GET", path, "")
		body := read(r)
		if r.StatusCode == http.StatusSeeOther {
			continue // the first run sends / to the setup
		}
		if strings.Contains(body, local) {
			t.Errorf("%s shows the MCP's local address", path)
		}
	}
	if body := read(page("GET", "/conectar", "")); !strings.Contains(body, publicURL+"/mcp") || !strings.Contains(body, "Authorization: Bearer") {
		t.Error("the connect page does not give the public address and the two ways in")
	}
}

// Without the server mode, the page does not exist.
func TestNoConnectionsPageWithoutServerMode(t *testing.T) {
	d := startServerMode(t, false)
	rec := serveAgent(d.HTTPHandler(), outsideRequest("GET", "/conexoes", "", map[string]string{"X-Forwarded-For": "", "X-Forwarded-Proto": ""}))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/conexoes: %d", rec.Code)
	}
}

// While the first page is still the setup (a server whose WhatsApp is not
// connected yet), /conexoes lists the keys and logins itself, and its forms
// come back to it: they can always be seen and cut, as in 1.9.
func TestConnectionsBeforeTheSetupEnds(t *testing.T) {
	d := startServerMode(t, true)
	h := d.PublicHandler()
	cookie := signedIn(t, h)
	_, k, _ := public.CreateKey(context.Background(), d.primary.st, "Antes", false, time.Now())
	hdr := map[string]string{"Cookie": cookie, "Origin": publicURL, "Sec-Fetch-Site": "same-origin"}
	if rec := serveAgent(h, outsideRequest("GET", "/", "", hdr)); rec.Code != http.StatusSeeOther {
		t.Skipf("the first page is not the setup here: %d", rec.Code)
	}
	body := serveAgent(h, outsideRequest("GET", "/conexoes", "", hdr)).Body.String()
	if !strings.Contains(body, ">Antes<") || !strings.Contains(body, `name="back" value="/conexoes"`) {
		t.Fatal("/conexoes does not list the key before the setup ends")
	}
	hdr["Content-Type"] = "application/x-www-form-urlencoded"
	rec := serveAgent(h, outsideRequest("POST", "/conexoes/remover", url.Values{"client": {"key:" + k.ID}, "back": {"/conexoes"}}.Encode(), hdr))
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/conexoes") {
		t.Fatalf("cutting from /conexoes: %d %q", rec.Code, rec.Header().Get("Location"))
	}
	if keys, _ := public.Keys(context.Background(), d.primary.st, time.Now()); len(keys) != 0 {
		t.Fatalf("keys: %+v", keys)
	}
}
