package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/caller"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/i18n"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/platform"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/public"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/state"
)

// ServerName is how this MCP appears in the clients.
const ServerName = "whatsapp"

// legacyNames are names earlier versions registered under, removed when the
// server is configured again so a client does not list it twice.
var legacyNames = []string{"whatsapp-local"}

// clientInfo is what the panel knows about one client's configuration.
type clientInfo struct {
	Found      bool   `json:"found"`
	Configured bool   `json:"configured"`
	Detail     string `json:"detail,omitempty"`
	// Other is where an existing server of the same name points, when it is
	// not this one: typically the hosted v1. Replacing it needs a yes.
	Other string `json:"other,omitempty"`
	// Stale is this same gateway configured with an older address: another
	// port, or the command line's bridge before the app. Updating it needs
	// no question.
	Stale bool `json:"stale,omitempty"`
}

// isLocalMCP reports whether an address is a WhatsApp MCP on this computer,
// whatever its port.
func isLocalMCP(addr string) bool {
	u, err := url.Parse(addr)
	if err != nil || u.Path != "/mcp" {
		return false
	}
	host := u.Hostname()
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// isOurBridge reports whether a Claude Desktop entry starts one of this
// gateway's bridges: the app's program, or the command line's subcommand.
func isOurBridge(entry map[string]any) bool {
	command, _ := entry["command"].(string)
	base := strings.TrimSuffix(strings.ToLower(filepath.Base(command)), ".exe")
	if base == "whatsapp-mcp-bridge" {
		return true
	}
	args, _ := entry["args"].([]any)
	// The command line's subcommand, or an AppImage started as the bridge.
	return strings.Contains(base, "whatsapp-mcp") && len(args) == 1 && args[0] == "bridge"
}

// errConflict is a server of the same name that is not this one.
type errConflict struct{ client, other string }

func (e errConflict) Error() string {
	return i18n.Tf("o %s já tem um servidor chamado %q, que aponta para %s", e.client, ServerName, e.other)
}

// parseMCPGet reads the address out of `claude mcp get`.
func parseMCPGet(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		for _, prefix := range []string{"URL:", "Command:"} {
			if v, ok := strings.CutPrefix(line, prefix); ok {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

// setup is everything the "connect a tool" instructions show, filled in.
type setup struct {
	Endpoint    string
	Command     string
	JSON        string
	DesktopPath string
	AgentPrompt string
	// DesktopPrompt has Claude set itself up, when the button was not
	// enough.
	DesktopPrompt string
	// QuitHint is how to really close Claude Desktop on this system.
	QuitHint string
	// DesktopReopens says the button closes and opens Claude Desktop itself.
	DesktopReopens bool
	CodexCommand   string
	CodexTOML      string
	CodexPath      string
	CursorJSON     string
	CursorPath     string
	// AntigravityJSON and AntigravityPath are Antigravity's entry and file.
	AntigravityJSON string
	AntigravityPath string
	Desktop         clientInfo
	Code            clientInfo
	Codex           clientInfo
	Cursor          clientInfo
	Antigravity     clientInfo
	// Remote is a page of the server mode seen on its public address: the
	// tool is on the person's own computer, not on the server, so the steps
	// use the public address and a key from Conexões (or the login, for
	// Claude), and nothing is run or read on the server.
	Remote bool
	// Key stands for that key in the snippets: the page fills in the key it
	// makes in the flow, or the person replaces it.
	Key string
	// LoginCommand, CodexLoginCommand and LoginAgentPrompt add the server
	// without a key, for Claude Code, Codex or another tool signing in with
	// the panel's password instead.
	LoginCommand      string
	CodexLoginCommand string
	LoginAgentPrompt  string
	// CursorLoginJSON and AntigravityLoginJSON are Grok Build's and
	// Antigravity's entries without a key: the address alone.
	CursorLoginJSON      string
	AntigravityLoginJSON string
}

// Connection is one row of "Suas conexões": one access to the WhatsApp. A
// key or a login of the server, or a tool's own key on this computer, is a
// row of its own, with what it may do and which tools used it; a tool that
// comes without a credential of its own (every tool connected before 1.10)
// is a row by its name, below them (docs/plano-permissoes-local.md,
// section 3).
type Connection struct {
	// Key is the connect flow's key of the tool, when the row is one it
	// knows ("claude-code"), or "client:<name>" for any other tool.
	Key string
	// ID names the row in the panel's forms: the tool's key or
	// "client:<name>" for a tool without a credential, and "local:<id>",
	// "key:<id>" or "login:<id>" for an access.
	ID   string
	Tool string
	// Mark is the tool's logo; empty for any other tool, which shows the
	// initial of its name.
	Mark       string
	Version    string
	Configured bool
	Live       bool
	LastUsed   time.Time
	// CreatedAt is when the access was made, or, for a tool without one,
	// when it first came: the connect flow waits for one made after its
	// page opened (waitHit).
	CreatedAt time.Time
	// Credential is "local", "key" or "login"; empty for a tool without one.
	Credential string
	ReadOnly   bool
	// Users are the tools that used this access, as a person calls them.
	Users []string
	// Expired is a server key nobody used in its first day; ExpiresAt is
	// when an unused one stops working.
	Expired   bool
	ExpiresAt *time.Time
	// Renamable is a row whose name the person may change.
	Renamable bool
	// FirstBare is the first row without a credential after rows with one:
	// the list puts a subtitle above it.
	FirstBare bool
	// Asking is a row without a credential while "Pedir permissão para
	// novas ferramentas" is on: the tool is refused until it has a key.
	Asking bool
}

// Level is what the access may do, in words.
func (c Connection) Level() string {
	if c.ReadOnly {
		return i18n.T("Só leitura")
	}
	return i18n.T("Completo")
}

// Summary is the row's configuration in words: what it may do, when it was
// last used and by which tools.
func (c Connection) Summary() string {
	parts := []string{c.Level()}
	if c.Asking {
		parts = []string{i18n.T("Sem acesso até você permitir")}
	}
	if c.Credential == "" {
		parts = append(parts, i18n.T("sem chave própria"))
	}
	switch {
	case c.Expired:
		parts = append(parts, i18n.T("ninguém usou nas primeiras 24 horas, e ela deixou de valer"))
	case c.Live:
		parts = append(parts, i18n.Tf("usada %s", relativeSince(c.LastUsed)))
		if by := usedBy(c.Users); by != "" {
			parts = append(parts, by)
		}
	case c.Configured:
		parts = append(parts, i18n.T("configurada, ainda não se conectou; reinicie a ferramenta"))
	case c.ExpiresAt != nil:
		parts = append(parts, i18n.Tf("ainda não usada: deixa de valer %s se ninguém usar", strings.TrimSpace(momentAny(*c.ExpiresAt))))
	default:
		parts = append(parts, i18n.T("ainda não usada"))
	}
	return strings.Join(parts, " · ")
}

// usedBy says which tools used an access: "pelo Claude Code e pelo Codex".
func usedBy(users []string) string {
	switch len(users) {
	case 0:
		return ""
	case 1:
		return i18n.Tf("pelo %s", users[0])
	case 2:
		return i18n.Tf("pelo %s e pelo %s", users[0], users[1])
	}
	return i18n.Tf("pelo %s e mais %d", users[0], len(users)-1)
}

// clientNames turns what a client calls itself at initialize into what a
// person calls it.
var clientNames = map[string]string{
	"claude-ai":   "Claude Desktop",
	"claude-code": "Claude Code",
	"cursor":      "Grok Build",
	"grok":        "Grok Build",
	"windsurf":    "Windsurf",
	"antigravity": "Antigravity",
	"codex":       "Codex",
}

func toolName(name string) string {
	if n, ok := clientNames[strings.ToLower(name)]; ok {
		return n
	}
	for prefix, n := range clientNames {
		if strings.HasPrefix(strings.ToLower(name), prefix) {
			return n
		}
	}
	return name
}

// bearer is what a tool's configuration sends: the tool's own key when the
// panel made one for it, or else the old token, when one is set. The
// snippets on the page always come without a key (bearer ""), so a key is
// never shown there: it only goes into the file the panel writes.
func (p *Panel) bearer(key string) string {
	if key != "" {
		return key
	}
	return p.Token
}

func (p *Panel) codeArgs() []string { return p.codeArgsWith("") }

func (p *Panel) codeArgsWith(key string) []string {
	args := []string{"mcp", "add", "--scope", "user", "--transport", "http", ServerName, p.endpoint()}
	if b := p.bearer(key); b != "" {
		args = append(args, "--header", "Authorization: Bearer "+b)
	}
	return args
}

func (p *Panel) codexArgs() []string { return p.codexArgsWith("") }

// codexArgsWith adds the server; with a key, the key goes into the file
// afterwards (addCodexHeader), in place of the old token's variable.
func (p *Panel) codexArgsWith(key string) []string {
	args := []string{"mcp", "add", ServerName, "--url", p.endpoint()}
	if p.Token != "" && key == "" {
		// Codex sends the key from its own environment, never from its file.
		args = append(args, "--bearer-token-env-var", "WHATSAPP_MCP_TOKEN")
	}
	return args
}

func (p *Panel) codexTOML() string {
	out := "[mcp_servers." + ServerName + "]\nurl = \"" + p.endpoint() + "\"\n"
	if p.Token != "" {
		out += "bearer_token_env_var = \"WHATSAPP_MCP_TOKEN\"\n"
	}
	return out
}

// cursorEntry is the server as Cursor's mcp.json lists it: by address.
func (p *Panel) cursorEntry() map[string]any { return p.cursorEntryWith("") }

func (p *Panel) cursorEntryWith(key string) map[string]any {
	entry := map[string]any{"url": p.endpoint()}
	if b := p.bearer(key); b != "" {
		entry["headers"] = map[string]string{"Authorization": "Bearer " + b}
	}
	return entry
}

// antigravityEntry is the server as Antigravity's mcp_config.json lists
// it: by address, under serverUrl (antigravity.google/docs/mcp).
func (p *Panel) antigravityEntry() map[string]any { return p.antigravityEntryWith("") }

func (p *Panel) antigravityEntryWith(key string) map[string]any {
	entry := map[string]any{"serverUrl": p.endpoint()}
	if b := p.bearer(key); b != "" {
		entry["headers"] = map[string]string{"Authorization": "Bearer " + b}
	}
	return entry
}

func (p *Panel) desktopEntry() map[string]any { return p.desktopEntryWith("") }

// desktopEntryWith is the bridge's entry; the bridge sends what
// WHATSAPP_MCP_TOKEN holds as the Bearer, the tool's key or the old token.
func (p *Panel) desktopEntryWith(key string) map[string]any {
	entry := map[string]any{"command": p.Desktop.Command}
	if len(p.Desktop.Args) > 0 {
		entry["args"] = p.Desktop.Args
	}
	env := map[string]string{}
	for k, v := range p.Desktop.Env {
		env[k] = v
	}
	if b := p.bearer(key); b != "" {
		env["WHATSAPP_MCP_TOKEN"] = b
	}
	if len(env) > 0 {
		entry["env"] = env
	}
	return entry
}

// codeCache keeps what a client's command line said about this server: it
// takes a second or two to answer, so the answer is kept briefly.
type codeCache struct {
	mu   sync.Mutex
	at   time.Time
	info clientInfo
	// endpoint is the address the answer was compared with: a port change
	// makes it stale at once.
	endpoint string
}

func (p *Panel) codeInfo(ctx context.Context, fresh bool) clientInfo {
	p.code.mu.Lock()
	defer p.code.mu.Unlock()
	endpoint := p.endpoint()
	if !fresh && time.Since(p.code.at) < 30*time.Second && p.code.endpoint == endpoint {
		return p.code.info
	}
	info := clientInfo{}
	if bin := findClaude(); bin != "" {
		info.Found = true
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "mcp", "get", ServerName)
		platform.Background(cmd)
		out, err := cmd.CombinedOutput()
		if err == nil {
			switch where := parseMCPGet(string(out)); {
			case where == endpoint:
				info.Configured = true
			case isLocalMCP(where):
				info.Stale = true
			default:
				info.Other = where
			}
		}
	} else {
		info.Detail = i18n.T("o comando claude não foi encontrado neste computador")
	}
	p.code.info, p.code.at, p.code.endpoint = info, time.Now(), endpoint
	return info
}

// codexInfo asks the codex CLI whether it has this server.
func (p *Panel) codexInfo(ctx context.Context, fresh bool) clientInfo {
	p.codex.mu.Lock()
	defer p.codex.mu.Unlock()
	endpoint := p.endpoint()
	if !fresh && time.Since(p.codex.at) < 30*time.Second && p.codex.endpoint == endpoint {
		return p.codex.info
	}
	info := clientInfo{}
	if bin := findCodex(); bin != "" {
		info.Found = true
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "mcp", "get", ServerName, "--json")
		platform.Background(cmd)
		if out, err := cmd.Output(); err == nil {
			switch where := parseCodexGet(out); {
			case where == endpoint:
				info.Configured = true
			case isLocalMCP(where):
				info.Stale = true
			case where != "":
				info.Other = where
			}
		}
	} else {
		info.Detail = i18n.T("o comando codex não foi encontrado neste computador")
	}
	p.codex.info, p.codex.at, p.codex.endpoint = info, time.Now(), endpoint
	return info
}

// parseCodexGet reads the address out of `codex mcp get --json`.
func parseCodexGet(out []byte) string {
	var got struct {
		Transport struct {
			URL     string   `json:"url"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"transport"`
	}
	if json.Unmarshal(out, &got) != nil {
		return ""
	}
	if got.Transport.URL != "" {
		return got.Transport.URL
	}
	return strings.TrimSpace(strings.Join(append([]string{got.Transport.Command}, got.Transport.Args...), " "))
}

// cursorInfo reads Cursor's mcp.json for this server.
func (p *Panel) cursorInfo() clientInfo {
	return p.urlConfigInfo(CursorConfigPath(), cursorInstalled, i18n.T("o Grok Build não parece estar instalado"))
}

// antigravityInfo reads Antigravity's mcp_config.json for this server.
func (p *Panel) antigravityInfo() clientInfo {
	return p.urlConfigInfo(AntigravityConfigPath(), antigravityInstalled, i18n.T("o Antigravity não parece estar instalado"))
}

// urlConfigInfo reads a tool's JSON configuration that lists servers by
// address; installed says whether the tool is here when the file is not.
func (p *Panel) urlConfigInfo(path string, installed func() bool, missing string) clientInfo {
	info := clientInfo{}
	cfg, err := readJSONConfig(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		info.Found = installed()
		if !info.Found {
			info.Detail = missing
		}
	case err != nil:
		info.Found = true
		info.Detail = i18n.Tf("não foi possível ler a configuração: %s", err.Error())
	default:
		info.Found = true
		if servers, ok := cfg["mcpServers"].(map[string]any); ok {
			if entry, ok := servers[ServerName].(map[string]any); ok {
				switch where := describeEntry(entry); {
				case where == p.endpoint():
					info.Configured = true
				case isLocalMCP(where):
					info.Stale = true
				default:
					info.Other = where
				}
			}
		}
	}
	return info
}

func cursorInstalled() bool {
	home, _ := os.UserHomeDir()
	// Grok Build (the Cursor renamed) keeps its own home in $GROK_HOME, or
	// ~/.grok; it reads the Cursor's mcp.json too, which the panel writes.
	for _, p := range []string{os.Getenv("GROK_HOME"), filepath.Join(home, ".cursor"), filepath.Join(home, ".grok"), "/Applications/Cursor.app", "/Applications/Grok Build.app",
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "cursor"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "grok-build")} {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// antigravityInstalled looks for Antigravity's own folders, which the app,
// the editor and the command line (agy) make on their first run, and for
// the app and the command where they are installed.
func antigravityInstalled() bool {
	home, _ := os.UserHomeDir()
	if _, err := exec.LookPath("agy"); err == nil {
		return true
	}
	gemini := filepath.Join(home, ".gemini")
	paths := []string{filepath.Join(gemini, "antigravity"), filepath.Join(gemini, "antigravity-cli"), filepath.Join(gemini, "antigravity-ide"),
		filepath.Join(home, ".local", "bin", "agy"), "/Applications/Antigravity.app"}
	if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
		paths = append(paths, filepath.Join(dir, "Programs", "Antigravity"))
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func (p *Panel) desktopInfo() clientInfo {
	info := clientInfo{}
	cfg, err := readJSONConfig(DesktopConfigPath())
	switch {
	case errors.Is(err, os.ErrNotExist):
		_, dirErr := os.Stat(filepath.Dir(DesktopConfigPath()))
		info.Found = dirErr == nil
		if !info.Found {
			info.Detail = i18n.T("o Claude Desktop não parece estar instalado")
		}
	case err != nil:
		info.Found = true
		info.Detail = i18n.Tf("não foi possível ler a configuração: %s", err.Error())
	default:
		info.Found = true
		if servers, ok := cfg["mcpServers"].(map[string]any); ok {
			if entry, ok := servers[ServerName].(map[string]any); ok {
				switch {
				case entry["command"] == p.Desktop.Command:
					info.Configured = true
				case isOurBridge(entry):
					info.Stale = true
				default:
					info.Other = describeEntry(entry)
				}
			}
		}
	}
	return info
}

func (p *Panel) setup(ctx context.Context) setup {
	if p.PublicURL != "" && caller.From(ctx).Kind != caller.Local {
		return p.remoteSetup()
	}
	snippet, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{ServerName: p.desktopEntry()}}, "", "  ")
	cursor, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{ServerName: p.cursorEntry()}}, "", "  ")
	antigravity, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{ServerName: p.antigravityEntry()}}, "", "  ")
	return setup{
		Endpoint:        p.endpointFor(ctx),
		Command:         "claude " + shellJoin(p.codeArgs()),
		JSON:            string(snippet),
		DesktopPath:     DesktopConfigPath(),
		AgentPrompt:     agentPrompt(p.endpoint(), string(snippet)),
		DesktopPrompt:   desktopPrompt(p.endpoint(), desktopCommandLine(p.desktopEntry()), desktopConfigPaths(), desktopEntryJSON(p.desktopEntry())),
		QuitHint:        quitHint(),
		DesktopReopens:  desktopControl,
		CodexCommand:    "codex " + shellJoin(p.codexArgs()),
		CodexTOML:       p.codexTOML(),
		CodexPath:       CodexConfigPath(),
		CursorJSON:      string(cursor),
		CursorPath:      CursorConfigPath(),
		AntigravityJSON: string(antigravity),
		AntigravityPath: AntigravityConfigPath(),
		Desktop:         p.desktopInfo(),
		Code:            p.codeInfo(ctx, false),
		Codex:           p.codexInfo(ctx, false),
		Cursor:          p.cursorInfo(),
		Antigravity:     p.antigravityInfo(),
	}
}

// remoteSetup is the steps for a tool on another computer, reaching the
// server by its public address, signing in with the panel's password or with
// a key made in the flow (guide.MaySignIn; the Claude connector only signs
// in: guide.SignsIn). The paths are
// the ones on that computer, written the way its owner knows them; the
// server's own files and programs are never looked at.
func (p *Panel) remoteSetup() setup {
	addr := p.PublicURL + "/mcp"
	key := i18n.T("SUA_CHAVE")
	bearer := "Bearer " + key
	cursor, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{ServerName: map[string]any{
		"url": addr, "headers": map[string]string{"Authorization": bearer}}}}, "", "  ")
	antigravity, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{ServerName: map[string]any{
		"serverUrl": addr, "headers": map[string]string{"Authorization": bearer}}}}, "", "  ")
	cursorLogin, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{ServerName: map[string]any{"url": addr}}}, "", "  ")
	antigravityLogin, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{ServerName: map[string]any{"serverUrl": addr}}}, "", "  ")
	return setup{
		Remote:   true,
		Key:      key,
		Endpoint: addr,
		Command:  "claude " + shellJoin([]string{"mcp", "add", "--scope", "user", "--transport", "http", ServerName, addr, "--header", "Authorization: " + bearer}),
		// The ChatGPT and Codex apps do not see a variable set in a terminal,
		// so the key goes in the file, as a header.
		CodexTOML:            "[mcp_servers." + ServerName + "]\nurl = \"" + addr + "\"\nhttp_headers = { \"Authorization\" = \"" + bearer + "\" }\n",
		CodexPath:            "~/.codex/config.toml",
		LoginCommand:         "claude " + shellJoin([]string{"mcp", "add", "--scope", "user", "--transport", "http", ServerName, addr}),
		CodexLoginCommand:    "codex " + shellJoin([]string{"mcp", "add", ServerName, "--url", addr}),
		CursorJSON:           string(cursor),
		CursorPath:           "~/.cursor/mcp.json",
		AntigravityJSON:      string(antigravity),
		AntigravityPath:      "~/.gemini/config/mcp_config.json",
		AgentPrompt:          remoteAgentPrompt(addr, key),
		LoginAgentPrompt:     remoteLoginAgentPrompt(addr),
		CursorLoginJSON:      string(cursorLogin),
		AntigravityLoginJSON: string(antigravityLogin),
	}
}

// connections is the list of "Suas conexões": first each access with a
// credential (a tool's own key here, a key or a login of the server), then
// each tool that came without one, merged with what is configured here.
func (p *Panel) connections(ctx context.Context, s setup) []Connection {
	uses, _ := p.State.ClientUses(ctx)
	byAccess := map[string][]state.ClientUse{}
	for _, u := range uses {
		byAccess[u.Access] = append(byAccess[u.Access], u)
	}
	configured := map[string]bool{"claude-desktop": s.Desktop.Configured, "claude-code": s.Code.Configured,
		"codex": s.Codex.Configured, "cursor": s.Cursor.Configured, "antigravity": s.Antigravity.Configured}
	var own []Connection
	// used fills in a row with what its access's uses say, and the tool it
	// is when the row does not say: the first known one among them.
	used := func(c *Connection, access string, at *time.Time) {
		if at != nil {
			c.LastUsed = *at
		}
		for _, u := range byAccess[access] {
			if u.LastSeen.After(c.LastUsed) {
				c.LastUsed = u.LastSeen
			}
			if u.Version != "" && c.Version == "" {
				c.Version = u.Version
			}
			name := p.toolLabel(ctx, u.Name)
			if name != c.Tool && !slices.Contains(c.Users, name) {
				c.Users = append(c.Users, name)
			}
		}
		c.Live = !c.LastUsed.IsZero()
		// An access one known tool used is that tool's, for its logo and
		// the connect flow; one several tools share is none of them.
		if names := byAccess[access]; c.Key == "" && len(names) > 0 {
			key := guideKeyOf(names[0].Name)
			for _, u := range names[1:] {
				if guideKeyOf(u.Name) != key {
					key = ""
				}
			}
			c.Key = key
		}
		// Any other tool that used it is the connect flow's "outra".
		if c.Key == "" && len(byAccess[access]) > 0 {
			c.Key = "client:" + byAccess[access][0].Name
		}
	}
	// keyedUse is when each tool the panel gave a key last used it.
	keyedUse := map[string]time.Time{}
	if keys, err := p.State.LocalKeys(ctx); err == nil {
		claimed := map[string]bool{}
		for _, k := range keys {
			c := Connection{ID: "local:" + k.ID, Tool: k.Name, Credential: "local", ReadOnly: k.ReadOnly, Renamable: true, Key: k.Tool, CreatedAt: k.CreatedAt}
			// A key made when Grok Build was still the Cursor.
			if k.Tool == "cursor" && k.Name == "Cursor" {
				c.Tool = toolTitle("cursor")
			}
			// The newest key of a tool the panel configured is the one in
			// its configuration.
			if k.Tool != "" && !claimed[k.Tool] {
				claimed[k.Tool], c.Configured = true, configured[k.Tool]
				configured[k.Tool] = false
			}
			used(&c, c.ID, k.LastUsedAt)
			c.Mark = markFor(c.Key, k.Name)
			if k.Tool != "" && c.LastUsed.After(keyedUse[k.Tool]) {
				keyedUse[k.Tool] = c.LastUsed
			}
			own = append(own, c)
		}
	}
	if p.PublicURL != "" {
		list := p.State.Connections
		if p.Logins != nil {
			list = p.Logins
		}
		if logins, err := list(ctx); err == nil {
			for _, l := range logins {
				// Every use of a login comes under the name the tool registered
				// ("Google Antigravity"), not the one it gives at initialize:
				// that name says which tool it is.
				c := Connection{ID: "login:" + l.ID, Tool: l.ClientName, Credential: "login", ReadOnly: l.ReadOnly, Renamable: true,
					Key: loginTool(l.ClientName), CreatedAt: l.CreatedAt}
				if label, _ := p.State.AccessLabel(ctx, c.ID); label != "" {
					c.Tool = label
				}
				used(&c, c.ID, l.LastUsedAt)
				c.Mark = markFor(c.Key, l.ClientName)
				own = append(own, c)
			}
		}
		if keys, err := public.Keys(ctx, p.State, time.Now()); err == nil {
			for _, k := range keys {
				c := Connection{ID: "key:" + k.ID, Tool: k.Name, Credential: "key", ReadOnly: k.ReadOnly, Renamable: true,
					Expired: k.Expired, ExpiresAt: k.ExpiresAt, CreatedAt: k.CreatedAt}
				if label, _ := p.State.AccessLabel(ctx, c.ID); label != "" {
					c.Tool = label
				}
				used(&c, c.ID, k.LastUsedAt)
				c.Mark = markFor(c.Key, k.Name)
				own = append(own, c)
			}
		}
	}
	sort.SliceStable(own, func(i, j int) bool { return own[i].LastUsed.After(own[j].LastUsed) })

	// The tools without a credential: one row per tool, by the start of the
	// name it gives (the rest may carry the editor or the version).
	byName := map[string]state.ClientUse{}
	for _, u := range byAccess[""] {
		byName[u.Name] = u
	}
	var bare []Connection
	add := func(key, tool string, configured bool, prefixes ...string) {
		var c state.ClientUse
		ok := false
		hasPrefix := func(name string) bool {
			return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(name, p) })
		}
		for name, seen := range byName {
			if hasPrefix(name) && (!ok || seen.LastSeen.After(c.LastSeen)) {
				c, ok = seen, true
			}
		}
		// A tool that has used its own key since it last came without one
		// is that key's row now.
		if !configured && !keyedUse[key].IsZero() && !c.LastSeen.After(keyedUse[key]) {
			ok = false
		}
		for name := range byName {
			if hasPrefix(name) {
				delete(byName, name)
			}
		}
		if !configured && !ok {
			return
		}
		bare = append(bare, Connection{Key: key, ID: key, Tool: tool, Mark: key, Version: c.Version, Configured: configured, Live: ok, LastUsed: c.LastSeen, CreatedAt: c.FirstSeen})
	}
	add("claude-desktop", "Claude Desktop", configured["claude-desktop"], "claude-ai")
	add("claude-code", "Claude Code", configured["claude-code"], "claude-code")
	add("codex", "Codex", configured["codex"], codexClient)
	add("cursor", "Grok Build", configured["cursor"], cursorClient, grokClient)
	add("antigravity", "Antigravity", configured["antigravity"], antigravityClient)
	for name, c := range byName {
		bare = append(bare, Connection{Key: "client:" + name, ID: "client:" + name, Tool: p.toolLabel(ctx, name), Mark: markFor("", name),
			Version: c.Version, Live: true, LastUsed: c.LastSeen, CreatedAt: c.FirstSeen, Renamable: true})
	}
	sort.SliceStable(bare, func(i, j int) bool { return bare[i].LastUsed.After(bare[j].LastUsed) })
	if p.AskNewTools(ctx) {
		for i := range bare {
			bare[i].Asking = true
		}
	}
	if len(own) > 0 && len(bare) > 0 {
		bare[0].FirstBare = true
	}
	return append(own, bare...)
}

// toolLabel is how a person calls a tool by the name it gives: the name
// they gave it here, or the tool's own.
func (p *Panel) toolLabel(ctx context.Context, name string) string {
	if label, _ := p.State.Setting(ctx, clientLabel+name); label != "" {
		return label
	}
	return toolName(name)
}

// guideKeyOf is the connect flow's key of the tool a name is, or "".
func guideKeyOf(name string) string {
	name = strings.ToLower(name)
	for _, k := range []struct{ prefix, key string }{{"claude-ai", "claude-desktop"}, {"claude-code", "claude-code"}, {codexClient, "codex"}, {cursorClient, "cursor"}, {grokClient, "cursor"}, {antigravityClient, "antigravity"}} {
		if strings.HasPrefix(name, k.prefix) {
			return k.key
		}
	}
	return ""
}

// loginTool is the connect flow's key of the tool an OAuth login is, by the
// name the tool registered with, or "". Those names are the product's, in
// words: Antigravity registers as "Google Antigravity", Claude Code as
// "Claude Code (whatsapp)", the Claude connector as "Claude". The name a
// tool gives at initialize (guideKeyOf) is checked too, for a tool that
// registers under it.
func loginTool(name string) string {
	n := strings.ToLower(strings.Join(strings.Fields(name), " "))
	n = strings.TrimPrefix(n, "google ")
	switch {
	case strings.HasPrefix(n, "claude code"), strings.HasPrefix(n, "claude-code"):
		return "claude-code"
	case n == "claude" || strings.HasPrefix(n, "claude.ai") || strings.HasPrefix(n, "claude ai") || strings.HasPrefix(n, "claudeai") || strings.HasPrefix(n, "claude-ai"):
		return "claude-desktop"
	case strings.HasPrefix(n, "codex"):
		return "codex"
	case strings.HasPrefix(n, "grok"), strings.HasPrefix(n, "cursor"):
		return "cursor"
	case strings.HasPrefix(n, "antigravity"):
		return "antigravity"
	}
	return guideKeyOf(n)
}

// markFor is the logo of a row: its tool's, when the connect flow knows it,
// or one known by the name (the Orca, the ChatGPT, a login named Claude).
// The panel only draws the logos it carries: never one an OAuth client
// sends (logo_uri), an image of someone else's choosing.
func markFor(key, name string) string {
	if key != "" && !strings.HasPrefix(key, "client:") {
		return key
	}
	n := strings.ToLower(strings.TrimSpace(name))
	switch {
	case guideKeyOf(n) != "":
		return guideKeyOf(n)
	case n == "claude" || strings.HasPrefix(n, "claude "):
		return "claude"
	case strings.HasPrefix(n, "chatgpt") || strings.HasPrefix(n, "openai"):
		return "chatgpt"
	case strings.HasPrefix(n, "codex"):
		return "codex"
	case strings.HasPrefix(n, "orca"):
		return "orca"
	}
	return ""
}

// desktopCommandLine is the Desktop entry as one command to run, quoted for
// the system's shell.
func desktopCommandLine(entry map[string]any) string {
	parts := []string{fmt.Sprint(entry["command"])}
	switch args := entry["args"].(type) {
	case []string:
		parts = append(parts, args...)
	case []any:
		for _, a := range args {
			parts = append(parts, fmt.Sprint(a))
		}
	}
	if runtime.GOOS == "windows" {
		// PowerShell: the call operator runs a quoted path.
		for i, a := range parts {
			parts[i] = "'" + strings.ReplaceAll(a, "'", "''") + "'"
		}
		return "& " + strings.Join(parts, " ")
	}
	return shellJoin(parts)
}

// desktopEntryJSON is the "whatsapp" entry alone, as it goes in mcpServers.
func desktopEntryJSON(entry map[string]any) string {
	body, _ := json.MarshalIndent(map[string]any{ServerName: entry}, "", "  ")
	return string(body)
}

// describeEntry says where a Desktop server entry points.
func describeEntry(entry map[string]any) string {
	// Antigravity's address goes under serverUrl.
	if url, ok := entry["serverUrl"].(string); ok {
		return url
	}
	if url, ok := entry["url"].(string); ok {
		return url
	}
	parts := []string{fmt.Sprint(entry["command"])}
	if args, ok := entry["args"].([]any); ok {
		for _, a := range args {
			parts = append(parts, fmt.Sprint(a))
		}
	}
	return strings.Join(parts, " ")
}

// addClaudeCode registers the server with Claude Code. A server of the same
// name pointing elsewhere is replaced only when replace is true.
func (p *Panel) addClaudeCode(ctx context.Context, replace bool, key string) error {
	bin := findClaude()
	if bin == "" {
		return userError{i18n.T("o comando claude não foi encontrado; instale o Claude Code ou rode o comando mostrado")}
	}
	if info := p.codeInfo(ctx, true); info.Other != "" && !replace {
		return errConflict{"Claude Code", info.Other}
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for _, name := range append([]string{ServerName}, legacyNames...) {
		rm := exec.CommandContext(ctx, bin, "mcp", "remove", "--scope", "user", name)
		platform.Background(rm)
		_ = rm.Run()
	}
	add := exec.CommandContext(ctx, bin, p.codeArgsWith(key)...)
	platform.Background(add)
	out, err := add.CombinedOutput()
	p.codeInfo(ctx, true)
	if err != nil {
		return errors.New(i18n.Tf("claude mcp add falhou: %s", strings.TrimSpace(string(out))))
	}
	return nil
}

func (p *Panel) removeClaudeCode(ctx context.Context) error {
	bin := findClaude()
	if bin == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for _, name := range append([]string{ServerName}, legacyNames...) {
		rm := exec.CommandContext(ctx, bin, "mcp", "remove", "--scope", "user", name)
		platform.Background(rm)
		_ = rm.Run()
	}
	p.codeInfo(ctx, true)
	return nil
}

// clientLabel keys the name a person gave another tool's connection.
const clientLabel = "client_label:"

// codexClient and cursorClient are how Codex and Cursor's names start when
// they connect; grokClient, Grok Build's, the Cursor renamed, which the
// panel configures in the same file (~/.cursor/mcp.json, which it reads).
const (
	codexClient  = "codex-mcp-client"
	cursorClient = "cursor"
	grokClient   = "grok"
	// antigravityClient is how Antigravity's name starts: agy 1.5 connects
	// as antigravity-client (the app and the editor, likely the same).
	antigravityClient = "antigravity"
)

// addCursor writes the server into Cursor's mcp.json, which every project
// sees, keeping a copy of the file first.
func (p *Panel) addCursor(replace bool, key string) error {
	if info := p.cursorInfo(); info.Other != "" && !replace {
		return errConflict{"Grok Build", info.Other}
	}
	return editServers(CursorConfigPath(), "Cursor", func(servers map[string]any) {
		for _, name := range legacyNames {
			delete(servers, name)
		}
		servers[ServerName] = p.cursorEntryWith(key)
	})
}

func (p *Panel) removeCursor() error {
	if p.cursorInfo().Other != "" {
		return nil
	}
	if _, err := os.Stat(CursorConfigPath()); err != nil {
		return nil
	}
	return editServers(CursorConfigPath(), "Cursor", func(servers map[string]any) {
		delete(servers, ServerName)
		for _, name := range legacyNames {
			delete(servers, name)
		}
	})
}

// CursorConfigPath is Cursor's configuration for every project.
func CursorConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".cursor", "mcp.json")
}

// addAntigravity writes the server into Antigravity's mcp_config.json,
// which its app, its editor and its command line (agy) share, keeping a copy
// of the file first.
func (p *Panel) addAntigravity(replace bool, key string) error {
	if info := p.antigravityInfo(); info.Other != "" && !replace {
		return errConflict{"Antigravity", info.Other}
	}
	return editAntigravity(func(servers map[string]any) {
		for _, name := range legacyNames {
			delete(servers, name)
		}
		servers[ServerName] = p.antigravityEntryWith(key)
	})
}

func (p *Panel) removeAntigravity() error {
	if p.antigravityInfo().Other != "" {
		return nil
	}
	if _, err := os.Stat(AntigravityConfigPath()); err != nil {
		return nil
	}
	return editAntigravity(func(servers map[string]any) {
		delete(servers, ServerName)
		for _, name := range legacyNames {
			delete(servers, name)
		}
	})
}

// editAntigravity rewrites Antigravity's configuration through f. A link
// is followed (2.0 may leave the file pointing at antigravity-ide), so the
// file it points at changes and the link stays.
func editAntigravity(f func(servers map[string]any)) error {
	return editServers(realConfigPath(AntigravityConfigPath()), "Antigravity", f)
}

// realConfigPath is the file a configuration path names, past any link, or
// the path itself when it does not exist yet.
func realConfigPath(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
}

// AntigravityConfigPath is Antigravity's configuration for every project,
// shared by its app, its editor and agy (antigravity.google/docs/mcp).
func AntigravityConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".gemini", "config", "mcp_config.json")
}

// addCodex registers the server with Codex, whose app, command line and
// editor extension share one configuration. A server of the same name
// pointing elsewhere is replaced only when replace is true.
func (p *Panel) addCodex(ctx context.Context, replace bool, key string) error {
	bin := findCodex()
	if bin == "" {
		return userError{i18n.T("o comando codex não foi encontrado; instale o Codex ou configure à mão")}
	}
	if info := p.codexInfo(ctx, true); info.Other != "" && !replace {
		return errConflict{"Codex", info.Other}
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	p.runCodexRemove(ctx, bin)
	add := exec.CommandContext(ctx, bin, p.codexArgsWith(key)...)
	platform.Background(add)
	out, err := add.CombinedOutput()
	if err == nil && key != "" {
		// codex mcp add writes no header: the key goes into the file, as a
		// header the ChatGPT and Codex apps send too (an environment
		// variable, which the old token uses, they do not see).
		err = addCodexHeader(CodexConfigPath(), "Bearer "+key)
		out = []byte(fmt.Sprint(err))
	}
	p.codexInfo(ctx, true)
	if err != nil {
		return errors.New(i18n.Tf("codex mcp add falhou: %s", strings.TrimSpace(string(out))))
	}
	return nil
}

func (p *Panel) removeCodex(ctx context.Context) error {
	bin := findCodex()
	if bin == "" {
		return nil
	}
	if p.codexInfo(ctx, true).Other != "" {
		return nil // the "whatsapp" there is not this one: leave it alone
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	p.runCodexRemove(ctx, bin)
	p.codexInfo(ctx, true)
	return nil
}

func (p *Panel) runCodexRemove(ctx context.Context, bin string) {
	for _, name := range append([]string{ServerName}, legacyNames...) {
		rm := exec.CommandContext(ctx, bin, "mcp", "remove", name)
		platform.Background(rm)
		_ = rm.Run()
	}
}

// addCodexHeader puts the Authorization header into this server's section
// of Codex's config.toml, right after the section's name, keeping a copy of
// the file first. The rest of the file is left as it is.
func addCodexHeader(path, bearer string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	header := "[mcp_servers." + ServerName + "]"
	at := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == header {
			at = i
			break
		}
	}
	if at < 0 {
		return errors.New(i18n.Tf("o WhatsApp não apareceu em %s", path))
	}
	// Drop a header line left from before, within this section.
	for i := at + 1; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "["); i++ {
		if t := strings.TrimSpace(lines[i]); strings.HasPrefix(t, "http_headers") {
			lines = append(lines[:i], lines[i+1:]...)
			i--
		}
	}
	quoted, _ := json.Marshal(bearer)
	line := `http_headers = { "Authorization" = ` + string(quoted) + ` }`
	lines = append(lines[:at+1], append([]string{line}, lines[at+1:]...)...)
	backup := path + ".bak-" + time.Now().Format("20060102-150405")
	if err := os.WriteFile(backup, raw, 0o600); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// CodexConfigPath is where Codex keeps its configuration.
func CodexConfigPath() string {
	if dir := os.Getenv("CODEX_HOME"); dir != "" {
		return filepath.Join(dir, "config.toml")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".codex", "config.toml")
}

// findCodex looks beyond PATH, for the same reason as findClaude.
func findCodex() string {
	if p, err := exec.LookPath("codex"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	candidates := []string{
		"/opt/homebrew/bin/codex",
		"/usr/local/bin/codex",
		// The ChatGPT app carries its own Codex, which reads the same file.
		"/Applications/ChatGPT.app/Contents/Resources/codex-cli/bin/codex",
		filepath.Join(home, ".local", "bin", "codex"),
		filepath.Join(home, ".npm-global", "bin", "codex"),
	}
	if runtime.GOOS == "windows" {
		candidates = []string{
			filepath.Join(os.Getenv("APPDATA"), "npm", "codex.cmd"),
			filepath.Join(home, ".local", "bin", "codex.exe"),
		}
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

// editDesktop rewrites every Desktop configuration through f.
func editDesktop(f func(servers map[string]any)) error {
	for _, path := range desktopConfigPaths() {
		if err := editServers(path, "Claude Desktop", f); err != nil {
			return err
		}
	}
	return nil
}

// desktopConfigsReadable says whether editDesktop could rewrite every Desktop
// configuration: each one missing or valid JSON.
func desktopConfigsReadable() error {
	for _, path := range desktopConfigPaths() {
		if _, err := readJSONConfig(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return userError{i18n.Tf("a configuração do %s não é um JSON válido; corrija %s antes", "Claude Desktop", path)}
		}
	}
	return nil
}

// editServers rewrites the mcpServers of a JSON configuration through f,
// after keeping a copy of the file as it was.
func editServers(path, tool string, f func(servers map[string]any)) error {
	cfg, err := readJSONConfig(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg = map[string]any{}
	} else if err != nil {
		return userError{i18n.Tf("a configuração do %s não é um JSON válido; corrija %s antes", tool, path)}
	} else if raw, err := os.ReadFile(path); err == nil {
		backup := path + ".bak-" + time.Now().Format("20060102-150405")
		if err := os.WriteFile(backup, raw, 0o600); err != nil {
			return fmt.Errorf("%s: %w", i18n.T("não foi possível salvar uma cópia da configuração"), err)
		}
	}
	servers, _ := cfg["mcpServers"].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	f(servers)
	cfg["mcpServers"] = servers
	body, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(body, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// addClaudeDesktop writes the server into the Desktop configuration, keeping
// a copy of the file first. A server of the same name pointing elsewhere is
// replaced only when replace is true.
func (p *Panel) addClaudeDesktop(replace bool, key string) error {
	if info := p.desktopInfo(); info.Other != "" && !replace {
		return errConflict{"Claude Desktop", info.Other}
	}
	return editDesktop(func(servers map[string]any) {
		for _, name := range legacyNames {
			delete(servers, name)
		}
		servers[ServerName] = p.desktopEntryWith(key)
	})
}

func (p *Panel) removeClaudeDesktop() error {
	if p.desktopInfo().Other != "" {
		return nil // the "whatsapp" there is not this one: leave it alone
	}
	if _, err := os.Stat(DesktopConfigPath()); err != nil {
		return nil
	}
	return editDesktop(func(servers map[string]any) {
		delete(servers, ServerName)
		for _, name := range legacyNames {
			delete(servers, name)
		}
	})
}

// DesktopConfigPath is the Claude Desktop configuration that counts: the one
// the app reads.
func DesktopConfigPath() string {
	return desktopConfigPaths()[0]
}

// desktopConfigPaths are the Claude Desktop configurations on this computer,
// the one the app reads first. On Windows there can be several, from the
// app's different eras: Claude 4 (an MSIX package) moves its data, on first
// launch, to %LOCALAPPDATA%\Claude-Data\claude_<publisher>; before that, the
// package read a virtualised copy of %APPDATA% inside its package folder;
// and the old installer used %APPDATA%\Claude itself. Writing to every one
// that exists keeps the WhatsApp in whichever the app reads.
func desktopConfigPaths() []string {
	home, _ := os.UserHomeDir()
	const file = "claude_desktop_config.json"
	switch runtime.GOOS {
	case "darwin":
		return []string{filepath.Join(home, "Library", "Application Support", "Claude", file)}
	case "windows":
		local := os.Getenv("LOCALAPPDATA")
		first := func(pattern string) string {
			if dirs, _ := filepath.Glob(pattern); len(dirs) > 0 {
				return dirs[0]
			}
			return ""
		}
		return windowsDesktopPaths(file,
			first(filepath.Join(local, "Claude-Data", "claude_*")),
			first(filepath.Join(local, "Packages", "Claude_*", "LocalCache", "Roaming", "Claude")),
			filepath.Join(os.Getenv("APPDATA"), "Claude"))
	}
	return []string{filepath.Join(home, ".config", "Claude", file)}
}

// windowsDesktopPaths orders the Windows candidates, newest era first (an
// empty one is absent): the files that exist; with none, the first folder
// that exists; with none, the last candidate, the classic one. The newest
// era's folder, once there, is what the app reads, with its file or not yet.
func windowsDesktopPaths(file string, dirs ...string) []string {
	exists := func(p string) bool { _, err := os.Stat(p); return err == nil }
	var out []string
	for i, d := range dirs {
		if d != "" && (exists(filepath.Join(d, file)) || (i == 0 && exists(d))) {
			out = append(out, filepath.Join(d, file))
		}
	}
	if len(out) > 0 {
		return out
	}
	for _, d := range dirs {
		if d != "" && exists(d) {
			return []string{filepath.Join(d, file)}
		}
	}
	return []string{filepath.Join(dirs[len(dirs)-1], file)}
}

// readJSONConfig keeps numbers as written, so rewriting the file changes only
// the entry this panel adds.
func readJSONConfig(path string) (map[string]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// Windows editors (older Notepad, PowerShell 5's Set-Content) start the
	// file with a byte order mark, which Claude Desktop reads past.
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	cfg := map[string]any{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return cfg, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// findClaude looks beyond PATH, because an app opened at login, or from the
// Dock, starts with a minimal one.
func findClaude() string {
	if p, err := exec.LookPath("claude"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	candidates := []string{
		filepath.Join(home, ".local", "bin", "claude"),
		filepath.Join(home, ".claude", "local", "claude"),
		"/opt/homebrew/bin/claude",
		"/usr/local/bin/claude",
	}
	if runtime.GOOS == "windows" {
		candidates = []string{
			filepath.Join(home, ".local", "bin", "claude.exe"),
			filepath.Join(os.Getenv("APPDATA"), "npm", "claude.cmd"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "claude", "claude.exe"),
		}
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

func shellJoin(args []string) string {
	out := make([]string, len(args))
	for i, a := range args {
		if strings.ContainsAny(a, " \"'$`\\") {
			out[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		} else {
			out[i] = a
		}
	}
	return strings.Join(out, " ")
}
