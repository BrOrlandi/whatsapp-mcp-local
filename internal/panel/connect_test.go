package panel

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/caller"
)

// renderTool is a tool's connect page, as connectTool fills it.
func renderTool(t *testing.T, g guide, set setup, l layout) string {
	t.Helper()
	var b strings.Builder
	if err := parseTemplates().ExecuteTemplate(&b, "conectarferramenta", struct {
		layout
		Tool         guide
		Setup        setup
		Live         bool
		Done         bool
		InSetup      bool
		Known        string
		Since        int64
		Verification string
	}{l, g, set, false, false, false, "", 1, verificationPrompt}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// Seen from outside the server, the tool is on the person's computer: every
// step uses the public address and a key from Conexões (the login, for
// Claude), never the server's loopback, its local token, its files or a
// button that would run a program on the server.
func TestConnectStepsSeenFromOutsideTheServer(t *testing.T) {
	// The container's own home and Codex folder, which must not show.
	t.Setenv("HOME", "/data")
	t.Setenv("CODEX_HOME", "/data/.codex")
	p := &Panel{PublicURL: "https://wa.example.com", Token: "local-token-secret",
		Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}
	ctx := caller.With(context.Background(), caller.Caller{Kind: caller.Panel, Origin: "https://wa.example.com"})
	set := p.setup(ctx)
	if !set.Remote || set.Endpoint != "https://wa.example.com/mcp" {
		t.Fatalf("setup seen from outside: remote %v, endpoint %q", set.Remote, set.Endpoint)
	}
	if set.Desktop.Found || set.Code.Found || set.Codex.Found || set.Cursor.Found || set.Antigravity.Found {
		t.Error("seen from outside, the server's own programs and files must not be looked at")
	}
	l := layout{Active: "conectar", Remote: true, ServerMode: true, PublicMCP: "https://wa.example.com/mcp"}
	want := map[string][]string{
		"claude-desktop": {"Adicionar conector personalizado", "<code>https://wa.example.com/mcp</code>", "senha do painel", `data-wait-tool="claude-ai"`},
		"claude-code": {"claude mcp add --scope user --transport http whatsapp https://wa.example.com/mcp --header &#39;Authorization: Bearer SUA_CHAVE&#39;",
			`name="name" maxlength="60" required autocomplete="off" spellcheck="false" value="Claude Code"`},
		"codex": {"~/.codex/config.toml", "url = &#34;https://wa.example.com/mcp&#34;",
			"http_headers = { &#34;Authorization&#34; = &#34;Bearer SUA_CHAVE&#34; }", `value="ChatGPT / Codex"`},
		"cursor": {"~/.cursor/mcp.json", "&#34;url&#34;: &#34;https://wa.example.com/mcp&#34;", "&#34;Authorization&#34;: &#34;Bearer SUA_CHAVE&#34;",
			`value="Grok Build"`},
		"antigravity": {"~/.gemini/config/mcp_config.json", "&#34;serverUrl&#34;: &#34;https://wa.example.com/mcp&#34;", "&#34;Authorization&#34;: &#34;Bearer SUA_CHAVE&#34;",
			`value="Antigravity"`},
		"outra": {"URL: https://wa.example.com/mcp", "Authorization: Bearer SUA_CHAVE", `spellcheck="false" value=""`},
	}
	for _, g := range guides {
		page := renderTool(t, g, set, l)
		for _, w := range want[g.Key] {
			if !strings.Contains(page, w) {
				t.Errorf("%s seen from outside lacks %q", g.Key, w)
			}
		}
		for _, unwanted := range []string{"127.0.0.1", "/data", "local-token-secret", "data-add-client", "claude_desktop_config.json",
			"bearer_token_env_var", "não foi encontrado", "data-wait-help", "/conexoes#chave-dialog"} {
			if strings.Contains(page, unwanted) {
				t.Errorf("%s seen from outside shows %q", g.Key, unwanted)
			}
		}
	}
}

// On this computer (and on the server's own loopback) the steps stay as they
// were: this computer's address, its files and the one-click buttons.
func TestConnectStepsOnThisComputer(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("PATH", "")
	for _, public := range []string{"", "https://wa.example.com"} {
		p := &Panel{PublicURL: public, Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}
		set := p.setup(context.Background())
		if set.Remote || set.Endpoint != "http://127.0.0.1:47821/mcp" || set.CodexPath != filepath.Join(home, ".codex", "config.toml") ||
			set.CursorPath != filepath.Join(home, ".cursor", "mcp.json") || set.Key != "" {
			t.Fatalf("local setup with public address %q changed: %+v", public, set)
		}
		if !strings.Contains(set.CodexTOML, `url = "http://127.0.0.1:47821/mcp"`) || !strings.Contains(set.Command, "http://127.0.0.1:47821/mcp") {
			t.Errorf("local snippets changed: %q / %q", set.CodexTOML, set.Command)
		}
		for _, g := range guides {
			page := renderTool(t, g, set, layout{Active: "conectar"})
			if strings.Contains(page, "chave-dialog") || strings.Contains(page, "SUA_CHAVE") || strings.Contains(page, "conector personalizado") {
				t.Errorf("%s on this computer shows the server's steps", g.Key)
			}
			if g.Key != "outra" && !strings.Contains(page, `data-add-client="`+g.Key+`"`) {
				t.Errorf("%s on this computer lost its button", g.Key)
			}
		}
	}
}

// Seen from outside the server, only the Claude connector signs in, with no
// key anywhere. Every other tool makes its key in the first step, with the
// fields of the "Criar uma chave" modal, and that step holds the next one
// until the key exists; every snippet after it carries the key's place, for
// the page to fill in. Every one of them first chooses how it comes in, the
// panel's password checked; the next step has a keyless version too, shown
// when the panel's password is chosen.
func TestTheKeyIsMadeInTheFlowWhereTheToolDoesNotSignIn(t *testing.T) {
	t.Setenv("HOME", "/data")
	p := &Panel{PublicURL: "https://wa.example.com", Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}
	ctx := caller.With(context.Background(), caller.Caller{Kind: caller.Panel, Origin: "https://wa.example.com"})
	set := p.setup(ctx)
	l := layout{Active: "conectar", Remote: true, ServerMode: true, PublicMCP: "https://wa.example.com/mcp"}
	login := map[string][]string{
		"claude-code": {"<code>claude mcp add --scope user --transport http whatsapp https://wa.example.com/mcp</code>", "/mcp, escolha whatsapp e Authenticate"},
		"codex":       {"<code>codex mcp add whatsapp --url https://wa.example.com/mcp</code>", "codex mcp login whatsapp"},
		"outra": {"<code>https://wa.example.com/mcp</code>", "- URL: https://wa.example.com/mcp",
			"o login OAuth do próprio servidor, sem chave e sem cabeçalho", "volte e escolha Com uma chave"},
		"cursor": {"~/.cursor/mcp.json", `&#34;url&#34;: &#34;https://wa.example.com/mcp&#34;
    }`, "pede a senha do painel", "volte e escolha Com uma chave"},
		"antigravity": {"~/.gemini/config/mcp_config.json", `&#34;serverUrl&#34;: &#34;https://wa.example.com/mcp&#34;
    }`, "pede a senha do painel", "volte e escolha Com uma chave"},
	}
	for _, g := range guides {
		if g.SignsIn() != (g.Key == "claude-desktop") {
			t.Errorf("%s signs in: %v", g.Key, g.SignsIn())
		}
		if g.MaySignIn() != (login[g.Key] != nil) {
			t.Errorf("%s may sign in: %v", g.Key, g.MaySignIn())
		}
		page := renderTool(t, g, set, l)
		steps := page[strings.Index(page, `<ol class="flowsteps">`):]
		if g.SignsIn() {
			if strings.Contains(steps, "SUA_CHAVE") || strings.Contains(steps, "data-create-key") {
				t.Errorf("%s, which signs in, asks for a key", g.Key)
			}
			continue
		}
		first := steps[:strings.Index(steps, "</li>")]
		for _, w := range []string{"data-key-required", `action="/conexoes/chaves"`, `data-placeholder="SUA_CHAVE"`,
			`id="chave-nome"`, `name="access" value="full" checked`, `name="access" value="read"`} {
			if !strings.Contains(first, w) {
				t.Errorf("%s's first step lacks %q", g.Key, w)
			}
		}
		rest := steps[len(first):]
		second := rest[strings.Index(rest, `<li class="flowstep">`)+1:]
		second = second[:strings.Index(second, `<li class="flowstep">`)]
		if !strings.Contains(second, "SUA_CHAVE") || !strings.Contains(second, "data-key-filled") || strings.Contains(rest, "data-create-key") {
			t.Errorf("%s: the next step does not take the key", g.Key)
		}
		pick := strings.Contains(first, "data-entry-pick")
		if pick != g.MaySignIn() || strings.Contains(page, "data-login-alt") {
			t.Errorf("%s asks how it comes in: %v", g.Key, pick)
		}
		if !g.MaySignIn() {
			if strings.Contains(steps, "data-entry=") {
				t.Errorf("%s, key only, has a sign-in version", g.Key)
			}
			continue
		}
		// The choice comes first, the panel's password checked; the key's form is the
		// key's version of the step, and the sign-in has its own words.
		password, key := strings.Index(first, `name="entry" value="login" checked>`), strings.Index(first, `name="entry" value="key">`)
		keyPart, loginPart := strings.Index(first, `data-entry="key"`), strings.Index(first, `data-entry="login"`)
		if password < 0 || key < password || keyPart < key || strings.Index(first, "data-create-key") < keyPart ||
			loginPart < strings.Index(first, "data-key-made") || !strings.Contains(first, "Como a ferramenta vai entrar?") ||
			!strings.Contains(first, "Precisa suportar login.") || !strings.Contains(first, "Funciona com qualquer ferramenta.") {
			t.Errorf("%s: the first step is not the choice, then the key's form, then the sign-in:\n%s", g.Key, first)
		}
		// The next step: the key's version, then the keyless one, which
		// never mentions a key.
		at := strings.Index(second, `<div data-entry="login">`)
		if at < 0 || strings.Index(second, `<div data-entry="key">`) < 0 || strings.Index(second, `<div data-entry="key">`) > at {
			t.Fatalf("%s: the next step lacks its two versions:\n%s", g.Key, second)
		}
		keyless := second[at:]
		for _, w := range login[g.Key] {
			if !strings.Contains(keyless, w) {
				t.Errorf("%s: the sign-in version lacks %q", g.Key, w)
			}
		}
		for _, unwanted := range []string{"SUA_CHAVE", "Authorization", "Bearer", "data-key-"} {
			if strings.Contains(keyless, unwanted) {
				t.Errorf("%s: the sign-in version shows %q", g.Key, unwanted)
			}
		}
	}
}

// Restarting the tool is not a step of its own: the last step waits for the
// connection and says, above the spinner, what makes the tool load the
// WhatsApp. Claude Desktop ends instead with the message to send.
func TestTheLastStepRestartsAndWaits(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CODEX_HOME", "")
	t.Setenv("PATH", "")
	local := (&Panel{Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}).setup(context.Background())
	remote := (&Panel{PublicURL: "https://wa.example.com", Endpoint: func() string { return "http://127.0.0.1:47821/mcp" }}).setup(
		caller.With(context.Background(), caller.Caller{Kind: caller.Panel, Origin: "https://wa.example.com"}))
	restart := map[string]string{
		"claude-code": "Abra uma sessão nova do Claude Code",
		"codex":       "Abra uma conversa nova no Codex",
		"cursor":      "Feche o Grok Build e abra de novo",
		"antigravity": "Feche o Antigravity e abra de novo",
		"outra":       "Quando ela terminar a configuração, feche e abra de novo, ou comece uma conversa nova.",
	}
	for _, c := range []struct {
		set   setup
		l     layout
		steps int
	}{
		{local, layout{Active: "conectar"}, 2},
		{remote, layout{Active: "conectar", Remote: true, ServerMode: true, PublicMCP: "https://wa.example.com/mcp"}, 3},
	} {
		for _, g := range guides {
			if g.Key == "claude-desktop" {
				continue
			}
			page := renderTool(t, g, c.set, c.l)
			list := page[strings.Index(page, `<ol class="flowsteps">`):strings.Index(page, "</ol>")]
			if n := strings.Count(list, `<li class="flowstep">`); n != c.steps {
				t.Errorf("%s (remote %v) has %d steps, want %d", g.Key, c.set.Remote, n, c.steps)
			}
			last := list[strings.LastIndex(list, `<li class="flowstep">`):]
			want := `<h2 class="flowstep__title">Espere a conexão</h2>` + "\n" + `<p class="muted">` + restart[g.Key]
			if !strings.HasPrefix(last, `<li class="flowstep">`+want) || !strings.Contains(last, "data-wait-tool=") ||
				strings.Count(list, "data-wait-tool=") != 1 {
				t.Errorf("%s (remote %v): the last step is not the restart and the wait:\n%s", g.Key, c.set.Remote, last)
			}
		}
	}
}
