package panel

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/localasr"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/localkey"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/public"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/state"
)

func listState(t *testing.T) *state.State {
	t.Helper()
	st, err := state.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// One row per access: a key used by two tools is one row that names both;
// a cut key leaves the list; tools without a credential come after, the
// first one marked for the subtitle.
func TestOneRowPerAccess(t *testing.T) {
	st, ctx := listState(t), context.Background()
	now := time.Now()
	_, k, _ := public.CreateKey(ctx, st, "Automação", true, now)
	_ = st.SeeClientUse(ctx, "key:"+k.ID, "n8n", "1", now)
	_ = st.SeeClientUse(ctx, "key:"+k.ID, "claude-code", "2", now.Add(-time.Minute))
	_, cut, _ := public.CreateKey(ctx, st, "Velha", false, now)
	_ = public.RevokeKey(ctx, st, cut.ID, now)
	_, lk, _ := localkey.Create(ctx, st, "Claude Code", "claude-code", false, now)
	_ = st.SeeClientUse(ctx, "local:"+lk.ID, "claude-code", "2", now)
	_ = st.SeeClientUse(ctx, "", "windsurf", "1", now.Add(-time.Hour))
	p := &Panel{State: st, PublicURL: "https://wa.example.com"}
	rows := p.connections(ctx, setup{})
	byID := map[string]Connection{}
	for _, c := range rows {
		if _, dup := byID[c.ID]; dup {
			t.Fatalf("row %s twice", c.ID)
		}
		byID[c.ID] = c
	}
	key := byID["key:"+k.ID]
	if len(rows) != 3 || key.Tool != "Automação" || !key.ReadOnly || len(key.Users) != 2 || !key.Live {
		t.Fatalf("rows: %+v", rows)
	}
	if !strings.Contains(key.Summary(), "Só leitura") || !strings.Contains(key.Summary(), "pelo n8n e pelo Claude Code") {
		t.Fatalf("summary: %q", key.Summary())
	}
	if _, ok := byID["key:"+cut.ID]; ok {
		t.Fatal("a cut key is listed")
	}
	if c := byID["local:"+lk.ID]; c.Mark != "claude-code" || c.Key != "claude-code" || c.Credential != "local" {
		t.Fatalf("local key row: %+v", c)
	}
	bare := byID["client:windsurf"]
	if !bare.FirstBare || bare.Credential != "" || !strings.Contains(bare.Summary(), "sem chave própria") || rows[2].ID != "client:windsurf" {
		t.Fatalf("tool without a key: %+v", bare)
	}
	// On a computer, the server's keys are not listed.
	p.PublicURL = ""
	if rows := p.connections(ctx, setup{}); len(rows) != 2 {
		t.Fatalf("computer rows: %+v", rows)
	}
}

// The logos are the panel's own, by the tool's name: Orca and ChatGPT
// included.
func TestMarksByName(t *testing.T) {
	for name, want := range map[string]string{"Orca": "orca", "ChatGPT": "chatgpt", "Claude": "claude", "claude-code": "claude-code", "n8n": ""} {
		if got := markFor("", name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	for _, m := range []string{"orca", "chatgpt"} {
		if !strings.Contains(string(toolmark(m)), "<path") {
			t.Errorf("%s has no logo", m)
		}
	}
}

// Connecting Cursor writes a key of its own, with the level chosen, and
// connecting it again cuts the key before; the page's snippet carries no key.
func TestConnectingWritesAToolKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	st, ctx := listState(t), context.Background()
	_ = st.SeeClientUse(ctx, "", "cursor-vscode", "1", time.Now())
	p := &Panel{State: st, Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}
	if _, err := p.configureTool(ctx, "cursor", true, false, false); err != nil {
		t.Fatal(err)
	}
	keyIn := func() string {
		raw, err := os.ReadFile(filepath.Join(home, ".cursor", "mcp.json"))
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			MCPServers map[string]struct {
				Headers map[string]string `json:"headers"`
			} `json:"mcpServers"`
		}
		_ = json.Unmarshal(raw, &cfg)
		return strings.TrimPrefix(cfg.MCPServers[ServerName].Headers["Authorization"], "Bearer ")
	}
	first := keyIn()
	k, err := st.LocalKeyByHash(ctx, localkey.Hash(first))
	if !strings.HasPrefix(first, localkey.Prefix) || err != nil || !k.ReadOnly || k.Tool != "cursor" {
		t.Fatalf("the key written: %q %+v %v", first, k, err)
	}
	if uses, _ := st.ClientUses(ctx); len(uses) != 0 {
		t.Fatalf("Cursor's keyless use is still listed: %+v", uses)
	}
	if _, err := p.configureTool(ctx, "cursor", false, false, false); err != nil {
		t.Fatal(err)
	}
	if old, _ := st.LocalKeyByHash(ctx, localkey.Hash(first)); old.RevokedAt == nil {
		t.Fatal("the key before was not cut")
	}
	if keys, _ := st.LocalKeys(ctx); len(keys) != 1 || keys[0].ReadOnly {
		t.Fatalf("keys: %+v", keys)
	}
	if strings.Contains(p.setup(ctx).CursorJSON, localkey.Prefix) {
		t.Fatal("the page's snippet shows a key")
	}
}

// Codex's file gets the key as a header in this server's section only.
func TestCodexHeader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	_ = os.WriteFile(path, []byte("model = \"x\"\n\n[mcp_servers.whatsapp]\nurl = \"http://127.0.0.1:47821/mcp\"\nhttp_headers = { \"Authorization\" = \"Bearer old\" }\n\n[mcp_servers.other]\nurl = \"http://x\"\nhttp_headers = { \"A\" = \"b\" }\n"), 0o600)
	if err := addCodexHeader(path, "Bearer new"); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	got := string(raw)
	if strings.Contains(got, "Bearer old") || !strings.Contains(got, "[mcp_servers.whatsapp]\nhttp_headers = { \"Authorization\" = \"Bearer new\" }\nurl") || !strings.Contains(got, `http_headers = { "A" = "b" }`) {
		t.Fatalf("%s", got)
	}
}

// The dialog's forms: a local key renamed and made Só leitura.
func TestSaveALocalKey(t *testing.T) {
	st, ctx := listState(t), context.Background()
	_, k, _ := localkey.Create(ctx, st, "Claude Code", "claude-code", false, time.Now())
	p := &Panel{State: st}
	r := httptest.NewRequest("POST", "/conexoes/salvar", strings.NewReader("client=local:"+k.ID+"&name=Meu+Claude&access=read"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := p.saveConnection(r); err != nil {
		t.Fatal(err)
	}
	got, _ := st.LocalKey(ctx, k.ID)
	if got.Name != "Meu Claude" || !got.ReadOnly {
		t.Fatalf("%+v", got)
	}
}

// The Cursor is Grok Build now: a tool that connects as cursor-… or grok-…
// is listed as Grok Build, with Grok's mark, and a key made under the old
// name shows the new one.
func TestCursorIsGrokBuild(t *testing.T) {
	st, ctx := listState(t), context.Background()
	_ = st.SeeClientUse(ctx, "", "cursor-vscode", "1", time.Now().Add(-time.Hour))
	_, k, _ := localkey.Create(ctx, st, "Cursor", "cursor", false, time.Now())
	_ = st.SeeClientUse(ctx, "", "grok-build", "1", time.Now())
	p := &Panel{State: st}
	rows := p.connections(ctx, setup{})
	byID := map[string]Connection{}
	for _, c := range rows {
		byID[c.ID] = c
	}
	if c := byID["local:"+k.ID]; c.Tool != "Grok Build" || c.Mark != "cursor" {
		t.Fatalf("the old key: %+v", c)
	}
	if c := byID["cursor"]; c.Tool != "Grok Build" || !c.Live {
		t.Fatalf("Grok Build without a key: %+v (rows %+v)", c, rows)
	}
	if len(rows) != 2 {
		t.Fatalf("rows: %+v", rows)
	}
	if !strings.Contains(string(toolmark("cursor")), "M9.27 15.29") {
		t.Fatal("not Grok's mark")
	}
}

// With the old token set, the access card says that the tools sending it
// still get in while "Pedir permissão" is on; without it, it says nothing.
func TestAccessCardSaysTheTokenStillWorks(t *testing.T) {
	render := func(token bool) string {
		var b strings.Builder
		err := parseTemplates().ExecuteTemplate(&b, "configuracoes", struct {
			layout
			Setup       setup
			Port        int
			PortChanged bool
			Local       localasr.Status
			ASR         transcriptionView
			Total       int
			Corrected   int
			Access      accessCard
		}{layout: layout{Title: "Configurações", Active: "configuracoes"}, Access: accessCard{Available: true, On: true, Token: token}})
		if err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	const line = "As ferramentas que usam o token deste computador continuam entrando."
	if !strings.Contains(render(true), line) || strings.Contains(render(false), line) {
		t.Fatal("the card does not say, with the token only, that it still gets in")
	}
}
