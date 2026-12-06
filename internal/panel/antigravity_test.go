package panel

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/localkey"
)

// antigravityHome is a home of its own, with no agy on the PATH.
func antigravityHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("PATH", "")
	return home
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// readServers is the mcpServers of a JSON configuration.
func readServers(t *testing.T, path string) map[string]map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return cfg.MCPServers
}

// Connecting Antigravity writes this server, by serverUrl, with a key of its
// own, into ~/.gemini/config/mcp_config.json, keeping the other servers and
// a copy of the file; disconnecting takes out only this one.
func TestAntigravityConfig(t *testing.T) {
	home := antigravityHome(t)
	path := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	writeFile(t, path, `{"mcpServers":{"ai-memory":{"command":"ai-memory","args":["mcp"],"timeout":60000}},"other":1}`)
	st, ctx := listState(t), context.Background()
	p := &Panel{State: st, Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}
	if AntigravityConfigPath() != path {
		t.Fatalf("config path %q", AntigravityConfigPath())
	}
	if _, err := p.configureTool(ctx, "antigravity", true, false, false); err != nil {
		t.Fatal(err)
	}
	servers := readServers(t, path)
	ours := servers[ServerName]
	key := strings.TrimPrefix(ours["headers"].(map[string]any)["Authorization"].(string), "Bearer ")
	if ours["serverUrl"] != "http://127.0.0.1:47821/mcp" || ours["url"] != nil || !strings.HasPrefix(key, localkey.Prefix) {
		t.Fatalf("entry written: %+v", ours)
	}
	if k, err := st.LocalKeyByHash(ctx, localkey.Hash(key)); err != nil || !k.ReadOnly || k.Tool != "antigravity" || k.Name != "Antigravity" {
		t.Fatalf("key: %+v %v", k, err)
	}
	if other := servers["ai-memory"]; other["command"] != "ai-memory" || other["timeout"] != float64(60000) {
		t.Fatalf("the other server changed: %+v", other)
	}
	if raw, _ := os.ReadFile(path); !strings.Contains(string(raw), `"other": 1`) {
		t.Fatalf("the rest of the file changed: %s", raw)
	}
	if backups, _ := filepath.Glob(path + ".bak-*"); len(backups) != 1 {
		t.Fatalf("backups: %v", backups)
	}
	if info := p.antigravityInfo(); !info.Configured || !info.Found {
		t.Fatalf("info: %+v", info)
	}
	if where, ok := p.configuredIn(ctx, "antigravity"); !ok || where != path {
		t.Fatalf("configuredIn: %q %v", where, ok)
	}
	if strings.Contains(p.setup(ctx).AntigravityJSON, localkey.Prefix) || !strings.Contains(p.setup(ctx).AntigravityJSON, `"serverUrl"`) {
		t.Fatalf("the page's snippet: %s", p.setup(ctx).AntigravityJSON)
	}
	if err := p.removeAntigravity(); err != nil {
		t.Fatal(err)
	}
	servers = readServers(t, path)
	if _, ok := servers[ServerName]; ok || servers["ai-memory"] == nil {
		t.Fatalf("after removing: %+v", servers)
	}
}

// A "whatsapp" of someone else's is a question before it is replaced, and
// is never removed.
func TestAntigravityOtherServer(t *testing.T) {
	home := antigravityHome(t)
	path := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	writeFile(t, path, `{"mcpServers":{"whatsapp":{"serverUrl":"https://elsewhere.example.com/mcp"}}}`)
	p := &Panel{State: listState(t), Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}
	var conflict errConflict
	if err := p.addAntigravity(false, ""); err == nil || !asConflict(err, &conflict) || conflict.other != "https://elsewhere.example.com/mcp" {
		t.Fatalf("no question before replacing: %v", err)
	}
	if err := p.removeAntigravity(); err != nil {
		t.Fatal(err)
	}
	if readServers(t, path)[ServerName]["serverUrl"] != "https://elsewhere.example.com/mcp" {
		t.Fatal("someone else's server was touched")
	}
	if err := p.addAntigravity(true, ""); err != nil || !p.antigravityInfo().Configured {
		t.Fatalf("replace: %v", err)
	}
}

func asConflict(err error, c *errConflict) bool {
	if e, ok := err.(errConflict); ok {
		*c = e
		return true
	}
	return false
}

// Antigravity 2.0 may keep the file behind a link (to antigravity-ide, after
// an update): the file it points at changes, and the link stays a link.
func TestAntigravityConfigBehindALink(t *testing.T) {
	home := antigravityHome(t)
	real := filepath.Join(home, ".gemini", "antigravity-ide", "mcp_config.json")
	writeFile(t, real, `{"mcpServers":{}}`)
	link := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	_ = os.MkdirAll(filepath.Dir(link), 0o755)
	if err := os.Symlink(real, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
	// The old place links to the new one, as 2.0 leaves it.
	legacy := filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")
	_ = os.MkdirAll(filepath.Dir(legacy), 0o755)
	_ = os.Symlink(link, legacy)
	p := &Panel{State: listState(t), Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}
	if err := p.addAntigravity(false, ""); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link was replaced by a file: %v", err)
	}
	if readServers(t, real)[ServerName]["serverUrl"] != "http://127.0.0.1:47821/mcp" {
		t.Fatal("the file behind the link has no WhatsApp")
	}
	if backups, _ := filepath.Glob(real + ".bak-*"); len(backups) != 1 {
		t.Fatalf("one copy of the one file: %v", backups)
	}
	if !p.antigravityInfo().Configured {
		t.Fatal("not read back")
	}
}

// Before 2.0 the file was ~/.gemini/antigravity/mcp_config.json: with no
// ~/.gemini/config, that one is used; with both as files of their own, both
// get the server.
func TestAntigravityOlderConfig(t *testing.T) {
	home := antigravityHome(t)
	legacy := filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")
	writeFile(t, legacy, `{"mcpServers":{}}`)
	if AntigravityConfigPath() != legacy {
		t.Fatalf("without ~/.gemini/config: %q", AntigravityConfigPath())
	}
	p := &Panel{State: listState(t), Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}
	if err := p.addAntigravity(false, ""); err != nil || !p.antigravityInfo().Configured {
		t.Fatalf("older version: %v", err)
	}
	current := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	writeFile(t, current, `{}`)
	if err := p.addAntigravity(false, ""); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{current, legacy} {
		if readServers(t, path)[ServerName] == nil {
			t.Errorf("%s has no WhatsApp", path)
		}
	}
	if err := p.removeAntigravity(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{current, legacy} {
		if readServers(t, path)[ServerName] != nil {
			t.Errorf("%s still has WhatsApp", path)
		}
	}
	// An old file whose "whatsapp" is someone else's is left alone.
	writeFile(t, legacy, `{"mcpServers":{"whatsapp":{"serverUrl":"https://elsewhere.example.com/mcp"}}}`)
	if err := p.addAntigravity(false, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.removeAntigravity(); err != nil {
		t.Fatal(err)
	}
	if readServers(t, legacy)[ServerName]["serverUrl"] != "https://elsewhere.example.com/mcp" {
		t.Fatal("someone else's server in the old file was touched")
	}
	// Without any file, the new place is the one made.
	home = antigravityHome(t)
	if AntigravityConfigPath() != filepath.Join(home, ".gemini", "config", "mcp_config.json") {
		t.Fatalf("fresh: %q", AntigravityConfigPath())
	}
}

// Antigravity is there when its own folders are: ~/.gemini alone is the
// Gemini CLI's.
func TestAntigravityInstalled(t *testing.T) {
	home := antigravityHome(t)
	_ = os.MkdirAll(filepath.Join(home, ".gemini"), 0o755)
	p := &Panel{State: listState(t), Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}
	if antigravityInstalled() || p.antigravityInfo().Found {
		t.Fatal("found with only ~/.gemini")
	}
	page := renderTool(t, guides[4], p.setup(context.Background()), layout{Active: "conectar"})
	if !strings.Contains(page, "https://antigravity.google/download") {
		t.Fatal("no download link when it is not installed")
	}
	for _, dir := range []string{"antigravity", "antigravity-cli", "antigravity-ide"} {
		path := filepath.Join(home, ".gemini", dir)
		_ = os.MkdirAll(path, 0o755)
		if !antigravityInstalled() {
			t.Errorf("not found with ~/.gemini/%s", dir)
		}
		_ = os.RemoveAll(path)
	}
}

// Antigravity connects as antigravity-client: its row is Antigravity's,
// with its mark, and its tool in the connect flow.
func TestAntigravityRow(t *testing.T) {
	antigravityHome(t)
	st, ctx := listState(t), context.Background()
	_ = st.SeeClientUse(ctx, "", "antigravity-client", "v1.0.0", time.Now())
	p := &Panel{State: st}
	rows := p.connections(ctx, setup{})
	if len(rows) != 1 || rows[0].Key != "antigravity" || rows[0].Tool != "Antigravity" || rows[0].Mark != "antigravity" || !rows[0].Live {
		t.Fatalf("rows: %+v", rows)
	}
	if toolName("antigravity-client") != "Antigravity" || markFor("", "antigravity-client") != "antigravity" || !isTool("antigravity-client", "antigravity") {
		t.Fatal("the name is not Antigravity's")
	}
	if !strings.Contains(string(toolmark("antigravity")), "M21.751 22.607") {
		t.Fatal("not Antigravity's mark")
	}
	if toolState(guides[4], rows) != "live" || guides[4].Key != "antigravity" {
		t.Fatalf("guide: %+v", guides[4])
	}
}
