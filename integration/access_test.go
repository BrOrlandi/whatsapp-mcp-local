//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// testLocalAccess covers 1.10's own access for a tool on this computer
// (docs/plano-permissoes-local.md): a tool that came without a key shows in
// Suas conexões; "Dar uma chave própria" makes it a "Só leitura" key, which
// sees fewer tools and is refused a send; "Completo" in Gerenciar lets the
// same key send (a dry run) without reconnecting; cutting it is refused at
// once. Nothing reaches WhatsApp: the sends are dry runs.
func testLocalAccess(t *testing.T, a *app) {
	const tool = "integration-access"
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	rpc := func(key string, body any) (int, obj) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, a.e.base+"/mcp", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		} else if a.e.token != "" {
			req.Header.Set("Authorization", "Bearer "+a.e.token)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		var out obj
		_ = json.Unmarshal(raw, &out)
		return res.StatusCode, out
	}
	form := func(path string, v url.Values) (*http.Response, string) {
		req, _ := http.NewRequest(http.MethodPost, a.e.base+path, strings.NewReader(v.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", a.e.base)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if a.e.token != "" {
			req.Header.Set("Authorization", "Bearer "+a.e.token)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res, string(raw)
	}
	page := func() string {
		_, body := a.do(http.MethodGet, "/", nil)
		return string(body)
	}
	tools := func(key string) int {
		code, out := rpc(key, obj{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
		if code != 200 {
			return -code
		}
		return len(list(out, "result.tools"))
	}
	sendRefused := func(key string) bool {
		_, out := rpc(key, obj{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": obj{"name": "send_text_message",
			"arguments": obj{"to": "1@s.whatsapp.net", "message": "x", "dry_run": true}}})
		b, _ := json.Marshal(out)
		return strings.Contains(string(b), "not allowed for this connection")
	}

	// A tool without a key: full access, a row of its own.
	rpc("", obj{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": obj{"clientInfo": obj{"name": tool, "version": "1"}}})
	all := tools("")
	if all <= 0 || !strings.Contains(page(), tool) {
		t.Fatalf("a tool without a key: %d tools, listed %v", all, strings.Contains(page(), tool))
	}
	// Its own key, Só leitura, shown once.
	res, body := form("/conexoes/chave-propria", url.Values{"client": {"client:" + tool}, "access": {"read"}})
	key := regexp.MustCompile(`wamcp_local_[A-Za-z0-9_-]{43}`).FindString(body)
	if res.StatusCode != 200 || key == "" {
		t.Fatalf("Dar uma chave própria: %d, key %v", res.StatusCode, key != "")
	}
	if n := tools(key); n <= 0 || n >= all || !sendRefused(key) {
		t.Fatalf("a Só leitura key: %d tools of %d, send refused %v", n, all, sendRefused(key))
	}
	rpc(key, obj{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": obj{"clientInfo": obj{"name": tool, "version": "1"}}})
	// Its row, by the dialog titled with the tool's name.
	m := regexp.MustCompile(`<h2 id="conexao-local-l-([0-9a-f]+)-dialog-titulo">` + tool + `</h2>`).FindStringSubmatch(page())
	if m == nil || !strings.Contains(page(), "Só leitura") {
		t.Fatal("the key is not in Suas conexões")
	}
	id := "local:l_" + m[1]
	// Completo, without reconnecting.
	if res, _ := form("/conexoes/salvar", url.Values{"client": {id}, "name": {tool}, "access": {"full"}}); res.StatusCode != http.StatusSeeOther || strings.Contains(res.Header.Get("Location"), "erro") {
		t.Fatalf("saving: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	if sendRefused(key) || tools(key) != all {
		t.Fatal("a key made Completo is still held to reading")
	}
	// Cut: refused at once, and off the list.
	form("/conexoes/remover", url.Values{"client": {id}})
	if code, _ := rpc(key, obj{"jsonrpc": "2.0", "id": 1, "method": "ping"}); code != http.StatusUnauthorized {
		t.Fatalf("a cut key: %d", code)
	}
	if strings.Contains(page(), `value="`+id+`"`) {
		t.Fatal("a cut key is still listed")
	}
}
