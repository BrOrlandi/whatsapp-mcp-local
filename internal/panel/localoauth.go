package panel

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/httpserver"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/i18n"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/localkey"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/public"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/state"
)

// "Pedir permissão para novas ferramentas" (docs/plano-permissoes-local.md,
// section 1): with it on, a tool on this computer without a key of its own
// gets a 401 that points at a sign-in, and a tool that signs in with OAuth
// (Claude Code, Codex) opens this page in the browser, where the person
// allows it, choosing Completo or Só leitura. No password: whoever is at the
// computer is its owner. What the tool gets is a local key, the same as one
// the panel writes into a configuration, so it shows in Suas conexões and is
// changed and cut there.
//
// Clients register themselves (RFC 7591). The server does not offer client
// metadata documents, which would make it fetch a document on the internet
// for each sign-in: everything here stays on the computer. Codes live in
// memory for ten minutes; there are no refresh tokens, since a key does not
// expire: a cut key answers 401 again, and the tool asks again.

// AskNewToolsSetting is on ("1") when a tool without a key must ask.
const AskNewToolsSetting = "ask_new_tools"

// localClientPrefix starts the id of a client registered here.
const localClientPrefix = "wamcp_local_client_"

const localCodeTTL = 10 * time.Minute

type localCode struct {
	client, name, redirect, challenge string
	readOnly                          bool
	expires                           time.Time
}

type localOAuth struct {
	mu    sync.Mutex
	codes map[string]localCode
}

// AskNewTools reports whether a tool without a key must ask first. Never on
// a server, whose agents from outside always sign in, and whose own
// listener is the server's.
func (p *Panel) AskNewTools(ctx context.Context) bool {
	if p.PublicURL != "" {
		return false
	}
	v, _ := p.State.Setting(ctx, AskNewToolsSetting)
	return v == "1"
}

// localOrigin is this listener's own address, as the tool reached it.
func localOrigin(r *http.Request) string { return "http://" + r.Host }

// ResourceMetadata is the address of the document a 401 points at.
func ResourceMetadata(r *http.Request) string {
	return localOrigin(r) + public.ProtectedResourcePath
}

func (p *Panel) registerLocalOAuth(mux httpserver.Mux) {
	p.oauth = &localOAuth{codes: map[string]localCode{}}
	only := func(f http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if callerRefused(w, r) {
				return
			}
			// On a server the public listener answers these itself; the
			// server's own listener has no sign-in. Off, they do not exist
			// either, so a tool that looks for a sign-in finds none and
			// connects as before.
			if !p.AskNewTools(r.Context()) {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			f(w, r)
		}
	}
	mux.HandleFunc("GET "+public.ProtectedResourcePath, only(p.oauthResource))
	mux.HandleFunc("GET "+public.ProtectedResourcePath+"/mcp", only(p.oauthResource))
	mux.HandleFunc("GET "+public.AuthServerPath, only(p.oauthServer))
	mux.HandleFunc("POST "+public.RegisterPath, only(p.oauthRegister))
	mux.HandleFunc("POST "+public.TokenPath, only(p.oauthToken))
	mux.HandleFunc("GET "+public.AuthorizePath, only(p.page(p.oauthAuthorizePage)))
	mux.HandleFunc("POST "+public.AuthorizePath, only(p.oauthAuthorize))
}

func oauthJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func oauthFail(w http.ResponseWriter, status int, code, description string) {
	oauthJSON(w, status, map[string]string{"error": code, "error_description": description})
}

func (p *Panel) oauthResource(w http.ResponseWriter, r *http.Request) {
	o := localOrigin(r)
	oauthJSON(w, http.StatusOK, map[string]any{"resource": o + "/mcp", "authorization_servers": []string{o},
		"bearer_methods_supported": []string{"header"}, "resource_name": "WhatsApp MCP"})
}

func (p *Panel) oauthServer(w http.ResponseWriter, r *http.Request) {
	o := localOrigin(r)
	oauthJSON(w, http.StatusOK, map[string]any{
		"issuer": o, "authorization_endpoint": o + public.AuthorizePath, "token_endpoint": o + public.TokenPath,
		"registration_endpoint": o + public.RegisterPath, "response_types_supported": []string{"code"},
		"response_modes_supported": []string{"query"}, "grant_types_supported": []string{"authorization_code"},
		"code_challenge_methods_supported": []string{"S256"}, "token_endpoint_auth_methods_supported": []string{"none"},
		"authorization_response_iss_parameter_supported": true,
	})
}

// localRedirect is a redirect a client here may register: a program on this
// computer (http on loopback), or an https address.
func localRedirect(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Fragment != "" || u.Host == "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		h := u.Hostname()
		ip := net.ParseIP(h)
		return h == "localhost" || ip != nil && ip.IsLoopback()
	}
	return false
}

// sameRedirect reports whether a redirect is one the client registered; a
// loopback one may come on any port (RFC 8252).
func sameRedirect(registered []string, raw string) bool {
	got, err := url.Parse(raw)
	if err != nil {
		return false
	}
	for _, r := range registered {
		want, err := url.Parse(r)
		if err != nil {
			continue
		}
		if r == raw {
			return true
		}
		if want.Scheme == "http" && got.Scheme == "http" && want.Hostname() == got.Hostname() && want.Path == got.Path && want.RawQuery == got.RawQuery {
			return true
		}
	}
	return false
}

func (p *Panel) oauthRegister(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req struct {
		Name      string   `json:"client_name"`
		Redirects []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Redirects) == 0 || len(req.Redirects) > 10 {
		oauthFail(w, http.StatusBadRequest, "invalid_client_metadata", "send client_name and redirect_uris as JSON")
		return
	}
	for _, u := range req.Redirects {
		if !localRedirect(u) {
			oauthFail(w, http.StatusBadRequest, "invalid_redirect_uri", "redirect_uris must be http on this computer (loopback) or https")
			return
		}
	}
	name := cleanName(req.Name, 60)
	if name == "" {
		name = i18n.T("Ferramenta de IA")
	}
	now := time.Now()
	// Clients that never led to a key are dropped after a day.
	_, _ = p.State.PruneOAuthClients(r.Context(), now.Add(-24*time.Hour))
	c := state.OAuthClient{ID: localClientPrefix + randomToken(12), Name: name, RedirectURIs: req.Redirects, CreatedAt: now.UTC(), From: "local"}
	if err := p.State.AddOAuthClient(r.Context(), c); err != nil {
		oauthFail(w, http.StatusInternalServerError, "server_error", "could not register the client")
		return
	}
	oauthJSON(w, http.StatusCreated, map[string]any{"client_id": c.ID, "client_name": name, "redirect_uris": req.Redirects,
		"token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code"}, "response_types": []string{"code"},
		"client_id_issued_at": now.Unix()})
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// authRequest is an authorization request, as it came.
type localAuthRequest struct {
	ClientID, Redirect, State, Challenge, Method, ResponseType string
}

func readLocalAuth(v url.Values) localAuthRequest {
	return localAuthRequest{ClientID: v.Get("client_id"), Redirect: v.Get("redirect_uri"), State: v.Get("state"),
		Challenge: v.Get("code_challenge"), Method: v.Get("code_challenge_method"), ResponseType: v.Get("response_type")}
}

// check is the client asking, or why the request cannot go on.
func (p *Panel) checkLocalAuth(ctx context.Context, ar localAuthRequest) (state.OAuthClient, bool) {
	if !strings.HasPrefix(ar.ClientID, localClientPrefix) || ar.ResponseType != "code" || ar.Method != "S256" || len(ar.Challenge) < 43 {
		return state.OAuthClient{}, false
	}
	c, err := p.State.OAuthClient(ctx, ar.ClientID)
	if err != nil || !sameRedirect(c.RedirectURIs, ar.Redirect) {
		return state.OAuthClient{}, false
	}
	return c, true
}

// consentPage is the page where a tool is allowed in.
type consentPage struct {
	layout
	Name    string
	Back    string
	Hidden  map[string]string
	Problem string
}

func (p *Panel) oauthAuthorizePage(w http.ResponseWriter, r *http.Request) (string, any) {
	ar := readLocalAuth(r.URL.Query())
	c, ok := p.checkLocalAuth(r.Context(), ar)
	pg := consentPage{layout: p.layout(r, i18n.N("Permitir acesso"), "", p.snapshot(r.Context()))}
	pg.LiveKey = ""
	if !ok {
		pg.Problem = i18n.T("Este pedido de acesso não é válido. Volte para a ferramenta e conecte de novo.")
		return "permitir", pg
	}
	pg.Name, pg.Back = c.Name, redirectHostOf(ar.Redirect)
	pg.Hidden = map[string]string{"client_id": ar.ClientID, "redirect_uri": ar.Redirect, "state": ar.State,
		"code_challenge": ar.Challenge, "code_challenge_method": ar.Method, "response_type": ar.ResponseType}
	return "permitir", pg
}

// redirectHostOf says where the browser goes back to, in words.
func redirectHostOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if h := u.Hostname(); h != "localhost" && (net.ParseIP(h) == nil || !net.ParseIP(h).IsLoopback()) {
		return h
	}
	return ""
}

func (p *Panel) oauthAuthorize(w http.ResponseWriter, r *http.Request) {
	// A browser always names the page it posts from; a program that leaves
	// it out does not approve itself.
	if r.Header.Get("Origin") == "" && !isInternal(r) || !p.fromOwnPage(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ar := readLocalAuth(r.PostForm)
	c, ok := p.checkLocalAuth(r.Context(), ar)
	if !ok {
		http.Error(w, "this access request is not valid", http.StatusBadRequest)
		return
	}
	back := func(v url.Values) {
		v.Set("state", ar.State)
		v.Set("iss", localOrigin(r))
		sep := "?"
		if strings.Contains(ar.Redirect, "?") {
			sep = "&"
		}
		http.Redirect(w, r, ar.Redirect+sep+v.Encode(), http.StatusSeeOther)
	}
	if r.PostFormValue("decision") != "allow" {
		back(url.Values{"error": {"access_denied"}})
		return
	}
	access := r.PostFormValue("access")
	if access != "full" && access != "read" {
		http.Redirect(w, r, withError(public.AuthorizePath+"?"+r.PostForm.Encode(), i18n.T("Escolha o que esta ferramenta pode fazer: Completo ou Só leitura.")), http.StatusSeeOther)
		return
	}
	code := randomToken(32)
	p.oauth.mu.Lock()
	now := time.Now()
	for k, v := range p.oauth.codes {
		if now.After(v.expires) {
			delete(p.oauth.codes, k)
		}
	}
	p.oauth.codes[code] = localCode{client: c.ID, name: c.Name, redirect: ar.Redirect, challenge: ar.Challenge, readOnly: access == "read", expires: now.Add(localCodeTTL)}
	p.oauth.mu.Unlock()
	back(url.Values{"code": {code}})
}

func (p *Panel) oauthToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		oauthFail(w, http.StatusBadRequest, "invalid_request", "the body must be application/x-www-form-urlencoded")
		return
	}
	f := r.PostForm
	if f.Get("grant_type") != "authorization_code" {
		oauthFail(w, http.StatusBadRequest, "unsupported_grant_type", "use authorization_code; a key from here does not expire")
		return
	}
	p.oauth.mu.Lock()
	c, ok := p.oauth.codes[f.Get("code")]
	delete(p.oauth.codes, f.Get("code"))
	p.oauth.mu.Unlock()
	sum := sha256.Sum256([]byte(f.Get("code_verifier")))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	if !ok || time.Now().After(c.expires) || c.client != f.Get("client_id") || c.redirect != f.Get("redirect_uri") ||
		subtle.ConstantTimeCompare([]byte(challenge), []byte(c.challenge)) != 1 {
		oauthFail(w, http.StatusBadRequest, "invalid_grant", "the code is wrong, used or expired")
		return
	}
	key, k, err := localkey.Create(r.Context(), p.State, c.name, "", c.readOnly, time.Now())
	if err != nil {
		oauthFail(w, http.StatusInternalServerError, "server_error", "could not make the key")
		return
	}
	_ = p.State.TouchOAuthClient(r.Context(), c.client, time.Now())
	slog.Info("local sign-in: a key made for a tool", "client", c.name, "key", k.ID, "read_only", c.readOnly)
	oauthJSON(w, http.StatusOK, map[string]any{"access_token": key, "token_type": "Bearer"})
}

// saveAskNewTools turns "Pedir permissão para novas ferramentas" on or off.
func (p *Panel) saveAskNewTools(r *http.Request) (string, error) {
	if p.PublicURL != "" {
		return "/configuracoes", userError{i18n.T("Esta opção é do app no computador.")}
	}
	v := ""
	if r.FormValue("on") == "1" {
		v = "1"
	}
	return "/configuracoes#acesso", p.State.SetSetting(r.Context(), AskNewToolsSetting, v)
}

// accessCard is the access card of Configurações: the switch, and the
// tools without a key of their own, which would have to ask (or stop, the
// ones that cannot sign in) once it is on.
type accessCard struct {
	// Available is the app on a computer: a server has no such option.
	Available bool
	On        bool
	Bare      []Connection
	// Token is the old token set: the tools that send it still get in.
	Token bool
}

func (p *Panel) accessCard(ctx context.Context, set setup) accessCard {
	c := accessCard{Available: p.PublicURL == "", On: p.AskNewTools(ctx), Token: p.Token != ""}
	for _, conn := range p.connections(ctx, set) {
		if conn.Credential == "" {
			c.Bare = append(c.Bare, conn)
		}
	}
	return c
}
