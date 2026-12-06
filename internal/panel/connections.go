package panel

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/caller"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/i18n"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/localkey"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/public"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/state"
)

// The forms of the connections list's dialog, the same on a computer and on
// a server: renaming a row, changing what an access may do, and the red
// button, which cuts an access or disconnects a tool without one.

// DialogID is the id of the row's dialog: the address opens it, and an
// error from its form comes back inside it.
func (c Connection) DialogID() string {
	var b strings.Builder
	for _, r := range c.ID {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return "conexao-" + b.String() + "-dialog"
}

// listBack is where the list's forms come back to: the first page, or
// /conexoes when the list was shown there.
func listBack(r *http.Request) string {
	if r.FormValue("back") == "/conexoes" {
		return "/conexoes"
	}
	return "/"
}

// splitAccess reads a row's id as an access: its kind and id.
func splitAccess(id string) (kind, rest string) {
	for _, k := range []string{"local", "key", "login"} {
		if v, ok := strings.CutPrefix(id, k+":"); ok && v != "" {
			return k, v
		}
	}
	return "", ""
}

// cleanName is a name as typed, on one line, up to n letters.
func cleanName(v string, n int) string {
	v = strings.Join(strings.Fields(v), " ")
	if runes := []rune(v); len(runes) > n {
		v = string(runes[:n])
	}
	return v
}

// saveConnection renames a row and, for an access, sets what it may do. A
// change of level holds from the access's next request.
func (p *Panel) saveConnection(r *http.Request) (string, error) {
	id, home := r.FormValue("client"), listBack(r)
	back := home + "#" + Connection{ID: id}.DialogID()
	if strings.HasPrefix(id, "client:") {
		if _, err := p.renameConnection(r); err != nil {
			return back, err
		}
		return home + "#suas-conexoes", nil
	}
	kind, key := splitAccess(id)
	if kind == "" {
		return home, userError{i18n.T("pedido inválido")}
	}
	if (kind == "key" || kind == "login") && p.PublicURL == "" {
		return home, userError{i18n.T("o modo servidor não está ligado")}
	}
	ctx := r.Context()
	name := cleanName(r.FormValue("name"), 60)
	readOnly := r.FormValue("access") == "read"
	if a := r.FormValue("access"); a != "full" && a != "read" {
		return back, userError{i18n.T("Escolha o que esta conexão pode fazer: Completo ou Só leitura.")}
	}
	var err error
	switch kind {
	case "local":
		if name == "" {
			return back, userError{i18n.T("Dê um nome a esta conexão.")}
		}
		if err = p.State.RenameLocalKey(ctx, key, name); err == nil {
			err = p.State.SetLocalKeyReadOnly(ctx, key, readOnly)
		}
	case "key":
		err = p.renameKey(r, id, key, name)
		if err == nil {
			err = p.State.SetAPIKeyReadOnly(ctx, key, readOnly)
		}
	case "login":
		var c state.Connection
		if c, err = p.State.Connection(ctx, key); err == nil && c.RevokedAt == nil {
			label := name
			if label == c.ClientName {
				label = ""
			}
			if err = p.State.SetAccessLabel(ctx, id, label); err == nil {
				err = p.State.SetConnectionReadOnly(ctx, key, readOnly)
			}
		} else if err == nil {
			err = state.ErrNoAccess
		}
	}
	if err == state.ErrNoAccess {
		return home + "#suas-conexoes", userError{i18n.T("esta conexão já não existe")}
	}
	if err != nil {
		return back, err
	}
	return home + "#suas-conexoes", nil
}

// renameKey keeps the name a person gave a server key, apart from the one
// it was created with, which 1.9 keeps reading.
func (p *Panel) renameKey(r *http.Request, access, id, name string) error {
	keys, err := p.State.APIKeys(r.Context())
	if err != nil {
		return err
	}
	for _, k := range keys {
		if k.ID == id && k.RevokedAt == nil {
			if name == k.Name {
				name = ""
			}
			return p.State.SetAccessLabel(r.Context(), access, name)
		}
	}
	return state.ErrNoAccess
}

// removeConnection is the dialog's red button. An access is cut at once; a
// tool's own key, when the panel configured the tool with it, takes the
// configuration out too, as disconnecting a tool without a key does. Only a
// caller on this computer touches a tool's configuration; on a server, seen
// from outside, the row just leaves the list.
func (p *Panel) removeConnection(r *http.Request) (string, error) {
	id, home := r.FormValue("client"), listBack(r)
	ctx, now := r.Context(), time.Now()
	here := caller.From(ctx).Kind == caller.Local
	var err error
	switch kind, key := splitAccess(id); {
	case kind == "local":
		k, e := p.State.LocalKey(ctx, key)
		if e != nil || k.RevokedAt != nil {
			return home + "#suas-conexoes", userError{i18n.T("esta conexão já não existe")}
		}
		// The panel keeps one key per tool it configured (a new Conectar cuts
		// the one before), so this key is the one in its configuration.
		if err = p.State.RevokeLocalKey(ctx, key, now); err == nil && here && k.Tool != "" {
			err = p.unconfigure(r, k.Tool)
		}
		_ = p.State.ForgetClientUses(ctx, id)
	case kind == "key" || kind == "login":
		if p.PublicURL == "" {
			return home, userError{i18n.T("o modo servidor não está ligado")}
		}
		if kind == "key" {
			err = public.RevokeKey(ctx, p.State, key, now)
		} else {
			err = p.State.RevokeConnection(ctx, key, now)
		}
		if err != nil {
			return home + "#suas-conexoes", userError{i18n.T("esta conexão já não existe")}
		}
		_ = p.State.ForgetClientUses(ctx, id)
		_ = p.State.SetAccessLabel(ctx, id, "")
		return home + "#suas-conexoes", nil
	case id == "claude-desktop" || id == "claude-code" || id == "codex" || id == "cursor" || id == "antigravity":
		if here {
			err = p.unconfigure(r, id)
		}
		p.forgetBare(r, id)
	case strings.HasPrefix(id, "client:"):
		name := strings.TrimPrefix(id, "client:")
		err = p.State.ForgetClient(ctx, name)
		_ = p.State.ForgetClientUse(ctx, "", name)
		_ = p.State.SetSetting(ctx, clientLabel+name, "")
	}
	if err != nil {
		return home, err
	}
	return home, nil
}

// unconfigure takes this WhatsApp out of a tool's configuration here.
func (p *Panel) unconfigure(r *http.Request, tool string) error {
	switch tool {
	case "claude-desktop":
		return p.removeClaudeDesktop()
	case "claude-code":
		return p.removeClaudeCode(r.Context())
	case "codex":
		return p.removeCodex(r.Context())
	case "cursor":
		return p.removeCursor()
	case "antigravity":
		return p.removeAntigravity()
	}
	return nil
}

// toolPrefixes are how a known tool's name starts when it connects.
func toolPrefixes(tool string) []string {
	return map[string][]string{"claude-desktop": {"claude-ai"}, "claude-code": {"claude-code"}, "codex": {codexClient}, "cursor": {cursorClient, grokClient}, "antigravity": {antigravityClient}}[tool]
}

// isTool reports whether a name a tool gave is that known tool's.
func isTool(name, tool string) bool {
	for _, p := range toolPrefixes(tool) {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// forgetBare takes a known tool without a credential off the list, and out
// of 1.9's list of tools seen.
func (p *Panel) forgetBare(r *http.Request, tool string) {
	ctx := r.Context()
	if len(toolPrefixes(tool)) == 0 {
		return
	}
	if seen, err := p.State.Clients(ctx); err == nil {
		for _, c := range seen {
			if isTool(c.Name, tool) {
				_ = p.State.ForgetClient(ctx, c.Name)
			}
		}
	}
	p.foldBare(ctx, tool)
}

// foldBare takes a known tool's uses without a credential off the list:
// once it has a key of its own, its row is the key's.
func (p *Panel) foldBare(ctx context.Context, tool string) {
	if len(toolPrefixes(tool)) == 0 {
		return
	}
	if uses, err := p.State.ClientUses(ctx); err == nil {
		for _, u := range uses {
			if u.Access == "" && isTool(u.Name, tool) {
				_ = p.State.ForgetClientUse(ctx, "", u.Name)
			}
		}
	}
}

// ownKeyPage shows a tool's new key the one time it is ever seen, with where
// it goes.
type ownKeyPage struct {
	layout
	Tool    string
	Key     string
	Address string
}

// ownKey gives a tool that came without a credential a key of its own, with
// the access chosen. A tool the panel configures gets it written into its
// configuration, and the list says to restart it; any other gets the key
// shown once, with where to paste it. The answer is the page itself, so the
// key never travels in an address.
func (p *Panel) ownKey(w http.ResponseWriter, r *http.Request) {
	if callerRefused(w, r) {
		return
	}
	if !p.fromOwnPage(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	ctx, id := r.Context(), r.PostFormValue("client")
	readOnly := r.PostFormValue("access") == "read"
	back, done := listBack(r)+"#"+Connection{ID: id}.DialogID(), "/#suas-conexoes"
	// From the access card of Configurações, back to its dialog, which
	// lists the tools still without a key.
	if r.PostFormValue("back") == "/configuracoes" {
		back, done = "/configuracoes#acesso-dialog", "/configuracoes#acesso-dialog"
	}
	if toolTitle(id) != "" {
		// An open Claude Desktop writes its configuration back as it was
		// when it closes, and the key would be lost.
		if id == "claude-desktop" && desktopRunning() {
			http.Redirect(w, r, withError(back, i18n.T("Feche o Claude Desktop por completo e tente de novo.")), http.StatusSeeOther)
			return
		}
		if _, err := p.configureTool(ctx, id, readOnly, false, false); err != nil {
			msg := err.Error()
			var conflict errConflict
			if errors.As(err, &conflict) {
				msg = i18n.Tf("o %s tem outro servidor chamado %q; conecte de novo pelo Conectar para escolher", conflict.client, ServerName)
			}
			http.Redirect(w, r, withError(back, msg), http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, done, http.StatusSeeOther)
		return
	}
	name, ok := strings.CutPrefix(id, "client:")
	if !ok || name == "" {
		http.Redirect(w, r, withError("/#suas-conexoes", i18n.T("pedido inválido")), http.StatusSeeOther)
		return
	}
	label := p.toolLabel(ctx, name)
	key, _, err := localkey.Create(ctx, p.State, label, "", readOnly, time.Now())
	if err != nil {
		http.Redirect(w, r, withError(back, i18n.T("Não foi possível criar a chave agora. Tente de novo.")), http.StatusSeeOther)
		return
	}
	_ = p.State.ForgetClientUse(ctx, "", name)
	s := p.snapshot(ctx)
	var body bytes.Buffer
	if err := p.pages.ExecuteTemplate(&body, "chavepropria", ownKeyPage{p.layout(r, i18n.N("Chave própria"), "conectar", s), label, key, p.endpoint()}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-ancestors 'none'")
	_, _ = w.Write(body.Bytes())
}
