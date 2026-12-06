// Package panel is the local control page: pair WhatsApp by QR code, check
// the sync against the phone, and connect Claude, step by step, the way the
// hosted v1's panel does.
//
// Its actions run commands and edit client configuration on this machine, so
// every state-changing request must come from the page itself: same-origin,
// never from another site or another localhost app open in the browser.
package panel

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/diag"
	"html/template"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/account"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/appconfig"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/brand"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/caller"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/history"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/httpserver"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/i18n"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/index"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/localasr"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/localkey"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/mcp"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/public"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/state"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/wacli"
)

//go:embed assets
var assets embed.FS

type Panel struct {
	Server     *mcp.Server
	Supervisor *wacli.Supervisor
	Index      *index.Index
	State      *state.State
	// History asks, after another number is paired, what happens to the
	// previous number's conversations; nil asks nothing.
	History *history.Guard
	Token   string
	// Endpoint is the MCP's address now: it changes when the port does.
	Endpoint func() string
	// Desktop is what Claude Desktop runs to reach the MCP: the command
	// line's bridge subcommand, or the app's bridge program.
	Desktop DesktopCommand
	// LogPath is where the daemon writes its log, shown when sync stops.
	LogPath string
	// MCPProblem says why the MCP is not answering, or nil when it is.
	MCPProblem func() *PortProblem
	// Host is the desktop app around the panel; nil on the command line.
	Host Host
	// Release is the version card outside the desktop app; nil shows none.
	Release *Release
	// DataDir is the data folder, whose config.json keeps the language
	// picked on the command line, where there is no Host to keep it.
	DataDir string
	// Diag is the diagnostic log the Configurações page exports, or nil.
	Diag *diag.Log
	// PublicURL is the server mode's public address (scheme and host), or
	// empty without it.
	PublicURL string
	// InternalURL is where the public listener answers inside the server's
	// own network, the address a proxy in front of it points at; shown in
	// Configurações, never changed there.
	InternalURL string
	// Logins are the server mode's OAuth logins still valid.
	Logins func(context.Context) ([]state.Connection, error)

	pages *template.Template
	// oauth holds the codes of the local sign-in (localoauth.go).
	oauth *localOAuth
	code  codeCache
	codex codeCache
	// local is the local token's sign-in (localtoken.go).
	local localGate
}

// PortProblem is the MCP's port taken by another program: WhatsApp keeps
// running, and the MCP waits for a free port.
type PortProblem struct {
	Port int `json:"port"`
	// OtherGateway is set when what holds the port is another WhatsApp MCP,
	// such as the command-line service.
	OtherGateway bool `json:"other_gateway"`
	// Suggest is a free port, already tried, or 0 when none was found.
	Suggest int `json:"suggest,omitempty"`
}

// DesktopCommand is the stdio server entry written into Claude Desktop.
type DesktopCommand struct {
	Command string
	Args    []string
	Env     map[string]string
}

func (p *Panel) endpoint() string { return p.Endpoint() }

// endpointFor is the MCP's address as a caller sees it: the public one for
// someone on the server mode's public address, this computer's otherwise.
func (p *Panel) endpointFor(ctx context.Context) string {
	if o := caller.From(ctx).Origin; o != "" {
		return o + "/mcp"
	}
	return p.endpoint()
}

// Internal marks every request as coming from the app's own window: the
// local caller, with its Window flag set. The window reaches the panel in
// memory rather than over the network: no other page can send a request down
// that path, and the window's webview sends neither Sec-Fetch-Site nor, on a
// fetch, Origin.
//
// The window's webview does not follow an HTTP redirect from the app, so a
// redirect is answered with a page that navigates there itself.
func Internal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := &redirectWriter{ResponseWriter: w}
		next.ServeHTTP(rw, r.WithContext(caller.With(r.Context(), caller.Caller{Kind: caller.Local, Window: true})))
	})
}

type redirectWriter struct {
	http.ResponseWriter
	redirected bool
}

func (w *redirectWriter) WriteHeader(code int) {
	to := w.Header().Get("Location")
	if code < 300 || code >= 400 || to == "" {
		w.ResponseWriter.WriteHeader(code)
		return
	}
	w.redirected = true
	h := w.Header()
	h.Del("Location")
	h.Del("Content-Length")
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.ResponseWriter.WriteHeader(http.StatusOK)
	to = template.HTMLEscapeString(to)
	_, _ = io.WriteString(w.ResponseWriter, `<!doctype html><meta http-equiv="refresh" content="0;url=`+to+`"><a href="`+to+`">…</a>`)
}

func (w *redirectWriter) Write(b []byte) (int, error) {
	if w.redirected {
		return len(b), nil // the redirect's own body
	}
	return w.ResponseWriter.Write(b)
}

func isInternal(r *http.Request) bool { return caller.From(r.Context()).Window }

// routeAccess is the class of the panel route a request matched: PanelAccess,
// or LocalOnly for what only makes sense on this computer
// (internal/httpserver/routes.go says which).
func routeAccess(r *http.Request) caller.Access {
	if a, ok := httpserver.RouteAccess(r.Pattern); ok && a == caller.LocalOnly {
		return a
	}
	return caller.PanelAccess
}

// mayUsePanel reports whether the request's caller reaches the panel route
// it matched.
func mayUsePanel(r *http.Request) bool { return caller.From(r.Context()).May(routeAccess(r)) }

// callerRefused answers 403 when the request's caller does not reach the
// route, and reports whether it did.
func callerRefused(w http.ResponseWriter, r *http.Request) bool {
	if mayUsePanel(r) {
		return false
	}
	if routeAccess(r) == caller.LocalOnly {
		msg := i18n.T("Isto só pode ser feito no próprio servidor, onde o WhatsApp MCP está instalado.")
		// The panel's scripts read an API error from JSON, and show it.
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
			return true
		}
		http.Error(w, msg, http.StatusForbidden)
		return true
	}
	http.Error(w, "forbidden", http.StatusForbidden)
	return true
}

const (
	setupSetting     = "setup_step" // "done" once the first run is over
	recentChats      = 10
	conversationSize = 10
)

func (p *Panel) Register(mux httpserver.Mux) {
	p.pages = parseTemplates()

	mux.HandleFunc("GET /{$}", p.page(p.conectar))
	mux.HandleFunc("GET /instalacao", p.page(p.instalacao))
	mux.HandleFunc("POST /instalacao/avancar", p.form(p.advance))
	mux.HandleFunc("GET /conectar", p.page(p.connectChoose))
	mux.HandleFunc("GET /conectar/{tool}", p.page(p.connectTool))
	mux.HandleFunc("GET /whatsapp", p.page(p.whatsapp))
	mux.HandleFunc("POST /whatsapp/sair", p.form(p.logout))
	mux.HandleFunc("POST /whatsapp/nome", p.form(p.nameNumber))
	mux.HandleFunc("POST /whatsapp/historico/visto", p.form(p.historySeen))
	mux.HandleFunc("GET /status", p.page(p.status))
	mux.HandleFunc("GET /api/asr", p.api(p.apiASR))
	mux.HandleFunc("POST /api/asr/install", p.api(p.apiASRInstall))
	mux.HandleFunc("POST /api/asr/remote", p.api(p.apiASRRemote))
	mux.HandleFunc("POST /configuracoes/transcricao/contexto", p.form(p.saveContext))
	mux.HandleFunc("POST /api/asr/contexto", p.api(p.apiASRContext))
	mux.HandleFunc("GET /funcoes", p.page(p.funcoes))
	mux.HandleFunc("GET /receitas", p.page(p.receitas))
	mux.HandleFunc("GET /ajuda", p.page(p.ajuda))
	mux.HandleFunc("GET /configuracoes", p.page(p.configuracoes))
	// The pages' former addresses, still in links and in older answers of
	// the MCP: transcription is a section of Configurações now.
	for from, to := range map[string]string{"/estado": "/status", "/documentacao": "/funcoes", "/transcricao": "/configuracoes#transcricao"} {
		mux.Handle("GET "+from, http.RedirectHandler(to, http.StatusFound))
	}
	mux.HandleFunc("POST /conexoes/remover", p.form(p.removeConnection))
	mux.HandleFunc("POST /conexoes/renomear", p.form(p.renameConnection))
	mux.HandleFunc("POST /conexoes/salvar", p.form(p.saveConnection))
	mux.HandleFunc("POST /conexoes/chave-propria", p.ownKey)

	mux.HandleFunc("GET /api/status", p.api(p.apiStatus))
	mux.HandleFunc("GET /api/state", p.api(p.apiState))
	mux.HandleFunc("GET /api/wait", p.api(p.apiWait))
	mux.HandleFunc("GET /api/pulse", p.api(p.apiPulse))
	mux.HandleFunc("GET /api/chats", p.api(p.apiChats))
	mux.HandleFunc("GET /api/chats/{jid}", p.api(p.apiConversation))
	mux.HandleFunc("POST /api/history", p.api(p.apiHistory))
	mux.HandleFunc("GET /api/pair/qr.png", p.qr)
	mux.HandleFunc("POST /api/pair", p.api(p.apiPair))
	mux.HandleFunc("POST /api/pair/cancel", p.api(p.apiCancelPair))
	mux.HandleFunc("POST /api/logout", p.api(p.apiLogout))
	mux.HandleFunc("POST /api/clients/{client}", p.api(p.apiAddClient))
	mux.HandleFunc("POST /api/idioma", p.api(p.apiLanguage))
	mux.HandleFunc("POST /configuracoes/idioma", p.form(p.languageForm))
	if p.Host != nil {
		p.registerApp(mux)
	} else if p.Release != nil {
		p.registerRelease(mux)
	}
	p.registerDiagnostic(mux)
	p.registerRemoteAccess(mux)
	p.registerLocalToken(mux)
	p.registerLocalOAuth(mux)
	mux.HandleFunc("POST /configuracoes/acesso", p.form(p.saveAskNewTools))
	registerAssets(mux)
}

// registerAssets serves the scripts and icons every page loads.
func registerAssets(mux httpserver.Mux) {
	sub, _ := fs.Sub(assets, "assets")
	mux.HandleFunc("GET /assets/i18n.js", translations)
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", revalidated(sub)))
	icon := func(ctype string, body []byte) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", ctype)
			w.Header().Set("Cache-Control", "public, max-age=86400")
			_, _ = w.Write(body)
		}
	}
	mux.HandleFunc("GET /favicon.svg", icon("image/svg+xml", brand.FaviconSVG()))
	mux.HandleFunc("GET /favicon.ico", icon("image/x-icon", brand.FaviconICO()))
	mux.HandleFunc("GET /apple-touch-icon.png", icon("image/png", brand.AppleTouchIcon()))
}

func parseTemplates() *template.Template {
	return template.Must(template.New("panel").Funcs(funcs()).Parse(pageSource))
}

// ---- plumbing ----

// sameOrigin reports whether a request was made by this page. Browsers mark
// every fetch and form post with Sec-Fetch-Site and send Origin on POST; a
// request from any other site, or from another app on another localhost port,
// fails one of the two. A POST carrying neither is not from a browser page of
// ours, so it is refused too.
func sameOrigin(r *http.Request) bool {
	if isInternal(r) {
		return true
	}
	site := r.Header.Get("Sec-Fetch-Site")
	origin := r.Header.Get("Origin")
	if site != "" && site != "same-origin" && !(site == "none" && r.Method == http.MethodGet) {
		return false
	}
	// On the public listener the page's origin is the public address, which
	// the proxy in front may not pass on as the Host.
	who := caller.From(r.Context())
	own := who.Origin
	if own == "" {
		own = "http://" + r.Host
	}
	if origin != "" && origin != own {
		return false
	}
	if r.Method == http.MethodPost && site == "" && origin == "" {
		return false
	}
	// From outside this computer, anything that changes something must name
	// its origin, which a browser always does.
	if who.Kind != caller.Local && r.Method != http.MethodGet && r.Method != http.MethodHead && origin == "" {
		return false
	}
	return true
}

type userError struct{ msg string }

func (e userError) Error() string { return e.msg }

func (p *Panel) page(f func(http.ResponseWriter, *http.Request) (string, any)) http.HandlerFunc {
	// A page is a plain navigation, which may come from anywhere (the
	// installer opening the browser, a link in the README): another origin can
	// neither read nor frame it, so only the requests that act are guarded.
	return func(w http.ResponseWriter, r *http.Request) {
		if callerRefused(w, r) {
			return
		}
		// With a token, a browser types it once before the panel opens, so
		// the page's actions carry it (localtoken.go).
		if !p.tokenProved(r) {
			askForToken(w, r, r.URL.RequestURI())
			return
		}
		name, data := f(w, r)
		if name == "" {
			return // f answered already, with a redirect
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-ancestors 'none'")
		// Render first, so a template error is a clean 500 rather than half a
		// page followed by an error.
		var body bytes.Buffer
		if err := p.pages.ExecuteTemplate(&body, name, data); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(body.Bytes())
	}
}

// form handles a plain HTML form post and redirects to where f says.
func (p *Panel) form(f func(*http.Request) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if callerRefused(w, r) {
			return
		}
		if !sameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !p.mayAct(r) {
			askForToken(w, r, returnTo(r))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		to, err := f(r)
		if err != nil {
			to = withError(to, err.Error())
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
	}
}

// withError adds an error to the address a form goes back to. When the
// address opens a dialog (#…-dialog), the error is shown inside it.
func withError(to, msg string) string {
	path, frag, _ := strings.Cut(to, "#")
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	path += sep + "erro=" + url.QueryEscape(msg)
	if strings.HasSuffix(frag, "-dialog") {
		return path + "&erro_em=" + url.QueryEscape(frag) + "#" + frag
	}
	if frag != "" {
		return path + "#" + frag
	}
	return path
}

func (p *Panel) api(f func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if callerRefused(w, r) {
			return
		}
		if !p.fromOwnPage(r) && !p.fromAgent(r) {
			if sameOrigin(r) {
				// The page, but without the token's session (it expired).
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": i18n.T("Recarregue a página e digite o token deste computador.")})
				return
			}
			http.Error(w, "this API answers its own page and programs on this computer", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		v, err := f(r)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			status := http.StatusInternalServerError
			var ue userError
			if errors.As(err, &ue) {
				status = http.StatusConflict
			}
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(v)
	}
}

// ---- shared page data ----

type layout struct {
	Title      string
	Active     string
	HealthTone string
	// LiveKey is the connection the page was made with: the page follows it
	// in the background, more closely while LiveBusy. Empty, it does not.
	LiveKey  string
	LiveBusy bool
	Error    string
	OK       string
	// App is set inside the desktop app, whose window has no address bar and
	// opens links in the browser.
	App bool
	// Language is the language the person picked, empty when the panel
	// follows the system's.
	Language   string
	MCPProblem *PortProblem
	Settings   HostSettings
	Update     UpdateState
	// PublicURL and InternalURL are the server's two addresses, for the
	// card that shows them in Configurações.
	PublicURL   string
	InternalURL string
	// InsecurePublic is set when the public address is http://, which the
	// card of addresses warns about.
	InsecurePublic bool
	// DialogError is an error to show inside the dialog ErrorIn names (its
	// id), which the page opens again, instead of at the top.
	DialogError string
	ErrorIn     string
	// Release is set outside the desktop app, when the program knows its
	// version: the page then says how to update instead of doing it.
	Release *Release
	// Remote is set when the page is seen from outside the server, signed in
	// on its public address: it offers to sign out, and the steps that only
	// work on the server itself say so.
	Remote bool
	// ServerMode is set for a page seen on the server mode's public
	// address (the local listener stays as it always was), and PublicMCP is
	// then the MCP's public address.
	ServerMode bool
	PublicMCP  string
	// SupportEmail is where the logs go (brand.SupportEmail); empty, the
	// logs dialog offers only the download.
	SupportEmail string
	// FeedbackEmail is where the feedback card's e-mails go
	// (brand.FeedbackEmail); empty, the card is not shown.
	FeedbackEmail string
	// NumberChanged is set after another number was paired and the previous
	// number's conversations were deleted, until the person has seen it.
	NumberChanged bool
	// Here is the page's path, where a form on every page comes back to.
	Here string
}

// snapshot is what most pages need about the account, gathered once.
type snapshot struct {
	Account wacli.Account
	Name    string
	Phone   string
	// Label is the name the person gave this number, such as Trabalho.
	Label     string
	Sync      wacli.Status
	SyncTone  string
	SyncLabel string
	// SyncBusy is a state that passes on its own (loading, reconnecting, a
	// pause of seconds): the page shows a spinner and refreshes itself.
	SyncBusy bool
	Health   mcp.Health
	// Tone is the health the panel shows: a connection still settling is no
	// cause for alarm.
	Tone     string
	Checks   []check
	Activity index.Activity
	Coverage index.Coverage
	Gaps     []index.Gap
	Pairing  wacli.Pairing
	History  *mcp.HistoryJob
	// Arriving says the phone is still sending the history it sends after
	// pairing, with how many messages have come in so far.
	Arriving      bool
	ArrivingCount int64
	Endpoint      string
	LogPath       string
	InApp         bool
	// Server is a page of the server mode, seen on its public address: the
	// texts say "this server" instead of "this computer".
	Server bool
}

type check struct {
	Name   string
	Status string
	Title  string
	Text   string
}

func (p *Panel) snapshot(ctx context.Context) snapshot {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	s := snapshot{Endpoint: p.endpointFor(ctx), LogPath: p.LogPath, InApp: p.Host != nil, Pairing: p.Supervisor.Pairing(), History: p.Server.HistoryStatus()}
	s.Server = p.PublicURL != "" && caller.From(ctx).Kind != caller.Local
	s.Account, _ = p.Supervisor.Account(ctx)
	s.Label, _ = p.State.Setting(ctx, account.LabelSetting)
	s.Sync = p.Supervisor.Status()
	s.Health = p.Server.Health(ctx, 0)
	s.Activity = s.Health.Activity
	s.Coverage, _ = p.Index.Coverage(ctx)
	s.Gaps, _ = p.Index.Gaps(ctx, 10*time.Hour, 7*24*time.Hour, 20)
	if s.Account.Authenticated {
		s.Name = p.Index.OwnName(ctx, s.Account.JID)
		s.Phone = account.FormatPhone(s.Account.Phone)
	}
	s.SyncTone, s.SyncLabel = syncLabel(s.Sync)
	switch s.Sync.State {
	case "starting", "paused", "reconnecting":
		s.SyncBusy = true
	}
	if s.Pairing.State == "syncing" || (!s.Sync.History.LastAt.IsZero() && time.Since(s.Sync.History.LastAt) < 90*time.Second) {
		s.Arriving = true
		s.ArrivingCount = s.Pairing.Synced + s.Sync.History.Messages
	}
	s.readChecks()
	return s
}

// readChecks says the health checks for the page, and how worried to be.
func (s *snapshot) readChecks() {
	s.Tone = tone(s.Health.Checks, s.Sync)
	for _, c := range s.Health.Checks {
		title, text := describeCheck(c, *s)
		status := c.Status
		if quietCheck(c, s.Sync) {
			status = "busy"
		}
		s.Checks = append(s.Checks, check{Name: c.Name, Status: status, Title: title, Text: text})
	}
}

// settling is a connection on its way up, or paused for seconds while
// WhatsApp does something: there is nothing for the person to do.
func settling(s wacli.Status) bool {
	switch s.State {
	case "starting", "paused":
		return true
	case "connected":
		// Receiving already; sending is ready a few seconds later.
		return !s.Delegate
	}
	return false
}

// quietCheck is the connection's warning while it settles, which the panel
// shows as on its way rather than as a problem.
func quietCheck(c mcp.Check, sync wacli.Status) bool {
	return c.Name == "sync" && c.Status == "warn" && settling(sync)
}

// tone is the worst of the health checks, leaving out a settling connection.
func tone(checks []mcp.Check, sync wacli.Status) string {
	t := "ok"
	for _, c := range checks {
		if quietCheck(c, sync) {
			continue
		}
		switch c.Status {
		case "fail":
			return "fail"
		case "warn":
			t = "warn"
		}
	}
	return t
}

// syncKey changes whenever the connection a page shows does.
func syncKey(s wacli.Status) string {
	return s.State + "/" + s.PausedFor + "/" + strconv.FormatBool(s.Delegate)
}

func (p *Panel) layout(r *http.Request, title, active string, s snapshot) layout {
	l := layout{Title: title, Active: active, HealthTone: s.Tone, Error: r.URL.Query().Get("erro"), OK: r.URL.Query().Get("ok"), Language: p.chosenLanguage()}
	// An error from a dialog's form is shown inside that dialog, which the
	// address opens again, not at the top of the page.
	if in := r.URL.Query().Get("erro_em"); in != "" && l.Error != "" {
		l.DialogError, l.ErrorIn, l.Error = l.Error, in, ""
	}
	l.SupportEmail = brand.SupportEmail
	l.FeedbackEmail = brand.FeedbackEmail
	l.Here = r.URL.Path
	l.NumberChanged = p.History != nil && p.History.Cleared(r.Context())
	if s.Sync.State != "" {
		l.LiveKey, l.LiveBusy = syncKey(s.Sync), settling(s.Sync) || s.Sync.State == "reconnecting"
	}
	if p.MCPProblem != nil {
		l.MCPProblem = p.MCPProblem()
	}
	if p.Host != nil {
		l.App = true
		l.Settings = p.Host.Settings()
		l.Update = p.Host.Update()
	} else if p.Release != nil {
		l.Release = p.Release
		l.Settings.Version, l.Settings.WacliVersion = p.Release.Version, p.Release.WacliVersion
		l.Update = p.Release.Update()
	}
	l.Remote = caller.From(r.Context()).Kind != caller.Local
	if p.PublicURL != "" && l.Remote {
		l.ServerMode, l.PublicMCP = true, p.PublicURL+"/mcp"
		l.PublicURL, l.InternalURL = p.PublicURL, p.InternalURL
		l.InsecurePublic = public.Unencrypted(p.PublicURL)
	}
	return l
}

func syncLabel(s wacli.Status) (tone, label string) {
	switch s.State {
	case "connected":
		return "ok", i18n.N("Conectado")
	case "paused":
		if s.PausedFor == "pairing" {
			return "warn", i18n.N("Conectando")
		}
		return "warn", i18n.N("Pausado por instantes")
	case "starting":
		return "warn", i18n.N("Carregando")
	case "reconnecting":
		return "warn", i18n.N("Reconectando")
	case "not_paired":
		return "off", i18n.N("Não conectado")
	case "logged_out":
		return "off", i18n.N("Desconectado pelo WhatsApp")
	}
	return "off", i18n.N("Parado")
}

// describeCheck says each health check in the person's language, from the
// report's own data, so the panel does not show the model-facing English.
func describeCheck(c mcp.Check, s snapshot) (string, string) {
	title, text := describeCheckPT(c, s)
	return i18n.T(title), text
}

// describeCheckPT is the check's title, still the Portuguese key, and its text
// already in the person's language.
func describeCheckPT(c mcp.Check, s snapshot) (string, string) {
	a := s.Activity
	switch c.Name {
	case "daemon":
		if s.Server {
			return i18n.N("WhatsApp MCP"), i18n.T("Funcionando neste servidor.")
		}
		return i18n.N("WhatsApp MCP"), i18n.T("Funcionando neste computador.")
	case "wacli":
		if s.InApp {
			return i18n.N("Componente do WhatsApp"), i18n.T("A parte do app que conecta ao WhatsApp não respondeu. Reinstale o WhatsApp MCP.")
		}
		return i18n.N("Componente do WhatsApp"), i18n.T("A parte que conecta ao WhatsApp não respondeu. Reinicie o WhatsApp MCP; se continuar, instale-o de novo.")
	case "paired":
		if c.Status == "ok" {
			if s.Server {
				return i18n.N("WhatsApp pareado"), i18n.T("Este servidor é um dispositivo conectado da sua conta.")
			}
			return i18n.N("WhatsApp pareado"), i18n.T("Este computador é um dispositivo conectado da sua conta.")
		}
		return i18n.N("WhatsApp pareado"), i18n.T("Nenhuma conta conectada. Conecte o seu WhatsApp pelo QR code.")
	case "sync":
		switch s.Sync.State {
		case "connected":
			if !s.Sync.Delegate {
				return i18n.N("Conexão"), i18n.T("Conectado e recebendo. O envio de mensagens fica pronto em instantes.")
			}
			return i18n.N("Conexão"), i18n.T("Conectado ao WhatsApp e recebendo em tempo real.")
		case "paused":
			return i18n.N("Conexão"), i18n.Tf("Pausada por alguns segundos para %s. Volta sozinha.", pauseReason(s.Sync.PausedFor))
		case "starting":
			return i18n.N("Conexão"), i18n.T("Carregando.")
		case "reconnecting":
			if s.Server {
				return i18n.N("Conexão"), i18n.T("Reconectando ao WhatsApp. Confira a internet do servidor.")
			}
			return i18n.N("Conexão"), i18n.T("Reconectando ao WhatsApp. Confira a internet deste computador.")
		case "not_paired":
			return i18n.N("Conexão"), i18n.T("Aguardando o WhatsApp ser conectado.")
		case "logged_out":
			if s.Server {
				return i18n.N("Conexão"), i18n.T("O WhatsApp desconectou este servidor. Conecte de novo pelo QR code.")
			}
			return i18n.N("Conexão"), i18n.T("O WhatsApp desconectou este computador. Conecte de novo pelo QR code.")
		}
		var text string
		switch {
		case s.Sync.LastError != "" && s.LogPath != "":
			text = i18n.Tf("Parada: %s. Veja o log em %s.", s.Sync.LastError, s.LogPath)
		case s.Sync.LastError != "":
			text = i18n.Tf("Parada: %s.", s.Sync.LastError)
		case s.LogPath != "":
			text = i18n.Tf("Parada. Veja o log em %s.", s.LogPath)
		default:
			text = i18n.T("Parada.")
		}
		return i18n.N("Conexão"), text
	case "receiving":
		if a.NewestIncoming == nil && a.NewestReceipt == nil {
			return i18n.N("Recebendo mensagens"), i18n.T("Nenhuma mensagem guardada ainda. A primeira sincronização pode estar em andamento.")
		}
		text := i18n.T("Nenhuma mensagem recebida ainda.")
		if a.NewestIncoming != nil {
			text = i18n.Tf("Última mensagem recebida %s; %d na última hora, %d em 24 horas.", relativeSince(*a.NewestIncoming), a.LastHour, a.LastDay)
		}
		// A delivery confirmation newer than any message is what shows the
		// connection receives, on an account nobody writes to.
		if r := a.NewestReceipt; r != nil && (a.NewestIncoming == nil || r.After(*a.NewestIncoming)) {
			text += " " + i18n.Tf("O WhatsApp confirmou a entrega de uma mensagem sua %s.", relativeSince(*r))
		}
		switch {
		case c.Status == "warn" && mcp.QuietAccount(a):
			text += " " + i18n.T("Esta conta recebe pouco, então um silêncio longo é normal. Para conferir, peça para alguém mandar uma mensagem.")
		case c.Status == "warn":
			text += " " + i18n.T("Mais quieto que o normal: comum de madrugada. Para ter certeza, peça para alguém mandar uma mensagem.")
		case c.Status == "fail":
			text += " " + i18n.T("Um dia inteiro sem mensagens costuma indicar que não está recebendo.")
		}
		return i18n.N("Recebendo mensagens"), text
	case "coverage":
		if mcp.QuietAccount(a) {
			return i18n.N("Cobertura"), i18n.T("Esta conta recebe pouco, então períodos sem nenhuma mensagem são normais.")
		}
		if c.Status == "ok" {
			return i18n.N("Cobertura"), i18n.T("Sem lacunas nos últimos 7 dias.")
		}
		if s.Server {
			return i18n.N("Cobertura"), i18n.T("Houve períodos nos últimos 7 dias sem mensagem em nenhuma conversa, o rastro de um servidor desligado ou sem internet.")
		}
		return i18n.N("Cobertura"), i18n.T("Houve períodos nos últimos 7 dias sem mensagem em nenhuma conversa, o rastro de um computador desligado.")
	case "history_request":
		return i18n.N("Pedido de histórico"), i18n.T("O último pedido de histórico falhou em algumas conversas. O celular precisa estar com internet.")
	}
	return c.Name, c.Detail
}

func pauseReason(r string) string {
	if strings.HasPrefix(r, "history backfill") {
		return i18n.T("buscar histórico antigo no celular")
	}
	if v, ok := pauseReasons[r]; ok {
		return i18n.T(v)
	}
	return i18n.T("uma operação")
}

// pairingErrors are the pairing's own errors, which wacli reports in
// English, in the person's language; any other error is wacli's and shows as
// it came.
var pairingErrors = map[string]string{
	"pairing took longer than 30 minutes and was stopped": i18n.N("a conexão levou mais de 30 minutos e foi interrompida"),
	"wacli auth ended without pairing; try again":         i18n.N("a conexão terminou sem completar; tente de novo"),
}

// pairingError is what the page says when a pairing fails, as a whole
// sentence. wacli is an inner part the person never ran: its own words (and
// its advice to run a command) stay in the log, and anything the page does
// not know becomes a plain "try again".
func pairingError(err string) string {
	switch pt, known := pairingErrors[err]; {
	case err == "":
		return ""
	case strings.Contains(err, "QR code timed out"):
		return i18n.T("O QR code expirou. Clique em Tentar de novo para gerar outro.")
	case known:
		return i18n.Tf("Não foi possível conectar: %s", i18n.T(pt))
	}
	return i18n.T("Não foi possível conectar agora. Clique em Tentar de novo.")
}

// pauseReasons says what wacli pauses for, completing "Pausada por alguns
// segundos para …".
var pauseReasons = map[string]string{"revoke message": i18n.N("apagar uma mensagem"), "check numbers": i18n.N("verificar números"), "profile picture": i18n.N("buscar uma foto de perfil"),
	"group info": i18n.N("atualizar um grupo"), "logout": i18n.N("desconectar"), "pairing": i18n.N("conectar o WhatsApp"),
	"archive chat": i18n.N("arquivar uma conversa"), "unarchive chat": i18n.N("desarquivar uma conversa"), "pin chat": i18n.N("fixar uma conversa"),
	"unpin chat": i18n.N("desafixar uma conversa"), "mute chat": i18n.N("silenciar uma conversa"), "unmute chat": i18n.N("reativar uma conversa")}

// ---- the setup flow ----

type wizardStep struct {
	Number int
	Label  string
	State  string // done, now, todo
}

// setupStep is where the first run stands: 1 until WhatsApp is paired, 2
// while a client is connected, 0 once it is over. The history keeps arriving
// in the background meanwhile; it does not need a step of its own.
func (p *Panel) setupStep(ctx context.Context, s snapshot) int {
	if !s.Account.Authenticated {
		return 1
	}
	if v, _ := p.State.Setting(ctx, setupSetting); v == "done" {
		return 0
	}
	return 2
}

func steps(now int) []wizardStep {
	labels := []string{i18n.N("WhatsApp"), i18n.N("Ferramenta de IA")}
	out := make([]wizardStep, len(labels))
	for i, l := range labels {
		st := "todo"
		switch {
		case i+1 < now:
			st = "done"
		case i+1 == now:
			st = "now"
		}
		out[i] = wizardStep{Number: i + 1, Label: l, State: st}
	}
	return out
}

func (p *Panel) instalacao(w http.ResponseWriter, r *http.Request) (string, any) {
	s := p.snapshot(r.Context())
	step := p.setupStep(r.Context(), s)
	if step == 0 {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return "", nil
	}
	set := p.setup(r.Context())
	conns := p.connections(r.Context(), set)
	live := 0
	for _, c := range conns {
		if c.Live {
			live++
		}
	}
	l := p.layout(r, i18n.N("Instalação"), "", s)
	// Setting up is not a problem to be alarmed about, and the wizard follows
	// the pairing on its own.
	l.HealthTone, l.LiveKey = "", ""
	return "instalacao", struct {
		layout
		snapshot
		Step         int
		Steps        []wizardStep
		Setup        setup
		Connections  []Connection
		LiveCount    int
		Verification string
		Tools        []toolChoice
	}{l, s, step, steps(step), set, conns, live, verificationPrompt, toolChoices(conns)}
}

func (p *Panel) advance(r *http.Request) (string, error) {
	if r.FormValue("to") == "done" {
		return "/", p.State.SetSetting(r.Context(), setupSetting, "done")
	}
	return "/instalacao", nil
}

// ---- pages ----

func (p *Panel) conectar(w http.ResponseWriter, r *http.Request) (string, any) {
	s := p.snapshot(r.Context())
	if p.setupStep(r.Context(), s) != 0 {
		http.Redirect(w, r, "/instalacao", http.StatusSeeOther)
		return "", nil
	}
	set := p.setup(r.Context())
	conns := p.connections(r.Context(), set)
	live := 0
	var last time.Time
	for _, c := range conns {
		if c.Live {
			live++
			if c.LastUsed.After(last) {
				last = c.LastUsed
			}
		}
	}
	return "conectar", struct {
		layout
		snapshot
		Setup       setup
		Connections []Connection
		LiveCount   int
		LastUse     time.Time
		Prompts     []string
		Newcomer    bool
		ListBack    string
	}{p.layout(r, i18n.N("Conectar"), "conectar", s), s, set, conns, live, last, suggestedPrompts, p.newcomer(r.Context(), time.Now()), ""}
}

// newcomerDays is how long the first page keeps its examples, counted from
// the first time an AI tool used the MCP.
const newcomerDays = 3

func (p *Panel) newcomer(ctx context.Context, now time.Time) bool {
	seen, err := p.State.Clients(ctx)
	if err != nil {
		return false
	}
	var first time.Time
	for _, c := range seen {
		if first.IsZero() || c.FirstSeen.Before(first) {
			first = c.FirstSeen
		}
	}
	return !first.IsZero() && now.Sub(first) < newcomerDays*24*time.Hour
}

// ajudaPage is Ajuda: the suggested prompts and where voice notes are
// transcribed right now.
type ajudaPage struct {
	layout
	Prompts []string
	ASR     ajudaASR
}

// ajudaASR is the transcription as Ajuda says it: the place in use, in one
// sentence, and the one button that changes it, in Configurações.
type ajudaASR struct {
	Line   string
	Action string
	Href   string
}

func (p *Panel) ajuda(w http.ResponseWriter, r *http.Request) (string, any) {
	s := p.snapshot(r.Context())
	var st localasr.Status
	set := localasr.Settings{Mode: localasr.ModeLocal}
	if asr := p.Server.ASR(); asr != nil {
		st, set = asr.Status(), asr.Settings()
	}
	return "ajuda", ajudaPage{p.layout(r, i18n.N("Ajuda"), "ajuda", s), suggestedPrompts, ajudaASROf(set, st, p.serverPage(r))}
}

func ajudaASROf(s localasr.Settings, st localasr.Status, serverMode bool) ajudaASR {
	v := ajudaASR{Action: i18n.T("Trocar onde transcrever"), Href: "/configuracoes#asr-dialog"}
	switch {
	case s.Mode == localasr.ModeOpenAI:
		v.Line = i18n.T("Os áudios vão para a OpenAI.")
	case s.Mode == localasr.ModeRemote:
		host := s.URL
		if u, err := url.Parse(s.URL); err == nil && u.Host != "" {
			host = u.Host
		}
		v.Line = i18n.Tf("Os áudios vão para o servidor de transcrição em %s.", host)
	case st.Unavailable != "":
		v.Line = i18n.T("O programa de transcrição não abriu neste computador. Instale a transcrição de novo para baixá-lo outra vez.")
		v.Action, v.Href = i18n.T("Instalar a transcrição"), "/configuracoes#transcricao"
	case st.Ready && serverMode:
		v.Line = i18n.T("Os áudios são transcritos neste servidor, sem sair dele.")
	case st.Ready:
		v.Line = i18n.T("Os áudios são transcritos neste computador, sem sair dele.")
	case st.Supported:
		v.Line = i18n.T("A transcrição ainda não está instalada.")
		v.Action, v.Href = i18n.T("Instalar a transcrição"), "/configuracoes#transcricao"
	default:
		v.Line = i18n.T("A transcrição ainda não está disponível para este sistema.")
	}
	if s.FromEnv && v.Href == "/configuracoes#asr-dialog" {
		// Set at installation: the settings say so, there is nothing to switch.
		v.Action, v.Href = i18n.T("Abrir as configurações de transcrição"), "/configuracoes#transcricao"
	}
	return v
}

// guide is an AI tool the connect flow walks through.
type guide struct {
	Key  string // its page, and its row in Suas conexões
	Name string
	Hint string
	Mark string // its logo, or an icon for any other tool
	// Client is how the tool's name starts when it connects; empty for any
	// other tool.
	Client    string
	Title     string // the page's heading
	Who       string // the tool in a sentence: "o Codex"
	Connected string // the heading once it is: "Codex conectado"
}

var guides = []guide{
	{"claude-desktop", i18n.N("Claude Desktop"), i18n.N("Chat e Cowork, no app do Claude para computador."), "claude", "claude-ai",
		i18n.N("Conectar o Claude Desktop"), i18n.N("o Claude Desktop"), i18n.N("Claude Desktop conectado")},
	{"claude-code", i18n.N("Claude Code"), i18n.N("No terminal ou no editor de código."), "claude-code", "claude-code",
		i18n.N("Conectar o Claude Code"), i18n.N("o Claude Code"), i18n.N("Claude Code conectado")},
	{"codex", i18n.N("ChatGPT / Codex"), i18n.N("O Codex no app do ChatGPT, no app do Codex, no terminal ou no editor."), "openai", codexClient,
		i18n.N("Conectar o ChatGPT / Codex"), i18n.N("o Codex"), i18n.N("Codex conectado")},
	{"cursor", i18n.N("Grok Build"), i18n.N("O app de IA para programar da xAI."), "cursor", cursorClient,
		i18n.N("Conectar o Grok Build"), i18n.N("o Grok Build"), i18n.N("Grok Build conectado")},
	{"antigravity", i18n.N("Antigravity"), i18n.N("O app de IA para programar do Google."), "antigravity", antigravityClient,
		i18n.N("Conectar o Antigravity"), i18n.N("o Antigravity"), i18n.N("Antigravity conectado")},
	{"outra", i18n.N("Outra ferramenta"), i18n.N("Windsurf e outras que aceitem MCP."), "grid", "",
		i18n.N("Conectar outra ferramenta"), i18n.N("a ferramenta"), i18n.N("Ferramenta conectada")},
}

// SignsIn is whether the tool, on another computer, reaches the server mode
// by its login (the panel's password, in the browser) rather than a key: only
// the Claude connector. Every other tool chooses in the flow's first step
// between the panel's password and a key made right there (MaySignIn).
func (g guide) SignsIn() bool { return g.Key == "claude-desktop" }

// MaySignIn is a tool that can sign in instead of using a key: the first step
// asks how it comes in ("Com a senha do painel", checked, or "Com uma
// chave"), and the next one shows the command, the file's entry or the text
// for that way. Every tool but the Claude connector (which only signs in):
// Claude Code and Codex sign in with this app's login (dynamic registration,
// a loopback return address), Grok Build and Antigravity say they do the
// standard MCP sign-in too, and so may any other tool. The key stays as the
// way back when no page opens (Bruno's call, 2026-12-06: the panel's
// password first, for every tool).
func (g guide) MaySignIn() bool { return !g.SignsIn() }

// toolChoice is a guide with where its tool stands: live, configured or "".
type toolChoice struct {
	guide
	State string
}

func toolChoices(conns []Connection) []toolChoice {
	out := make([]toolChoice, len(guides))
	for i, g := range guides {
		out[i] = toolChoice{guide: g, State: toolState(g, conns)}
	}
	return out
}

func toolState(g guide, conns []Connection) string {
	st := ""
	for _, c := range conns {
		if c.Key != g.Key && !(g.Key == "outra" && strings.HasPrefix(c.Key, "client:")) {
			continue
		}
		if c.Live {
			return "live"
		}
		if c.Configured {
			st = "configured"
		}
	}
	return st
}

// connectChoose is the start of the connect flow: which tool.
func (p *Panel) connectChoose(w http.ResponseWriter, r *http.Request) (string, any) {
	s := p.snapshot(r.Context())
	step := p.setupStep(r.Context(), s)
	if step == 1 {
		http.Redirect(w, r, "/instalacao", http.StatusSeeOther)
		return "", nil
	}
	conns := p.connections(r.Context(), p.setup(r.Context()))
	l := p.layout(r, i18n.N("Conectar ferramenta de IA"), "conectar", s)
	l.LiveKey = ""
	return "conectarescolha", struct {
		layout
		Tools   []toolChoice
		InSetup bool
	}{l, toolChoices(conns), step == 2}
}

// connectTool is the steps for one tool, which end when it connects.
func (p *Panel) connectTool(w http.ResponseWriter, r *http.Request) (string, any) {
	var g guide
	for _, c := range guides {
		if c.Key == r.PathValue("tool") {
			g = c
		}
	}
	s := p.snapshot(r.Context())
	step := p.setupStep(r.Context(), s)
	if g.Key == "" || step == 1 {
		to := "/conectar"
		if step == 1 {
			to = "/instalacao"
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
		return "", nil
	}
	set := p.setup(r.Context())
	conns := p.connections(r.Context(), set)
	l := p.layout(r, g.Title, "conectar", s)
	l.LiveKey = ""
	live := toolState(g, conns) == "live"
	// The wait ended on a row (apiWait), which may not say this tool's name:
	// a login under a name no tool is known by.
	done := false
	if r.URL.Query().Get("conectado") == "1" {
		done = live
		for _, c := range conns {
			done = done || (c.ID == r.URL.Query().Get("via") && c.Live)
		}
	}
	return "conectarferramenta", struct {
		layout
		Tool  guide
		Setup setup
		Live  bool
		// Done is the page coming back once the tool connected: only the
		// good news then, and the way back.
		Done         bool
		InSetup      bool
		Since        int64
		Verification string
	}{l, g, set, live, done, step == 2, time.Now().Unix(), verificationPrompt}
}

func (p *Panel) whatsapp(w http.ResponseWriter, r *http.Request) (string, any) {
	s := p.snapshot(r.Context())
	if !s.Account.Authenticated {
		http.Redirect(w, r, "/instalacao", http.StatusSeeOther)
		return "", nil
	}
	return "whatsapp", struct {
		layout
		snapshot
	}{p.layout(r, i18n.N("WhatsApp"), "whatsapp", s), s}
}

func (p *Panel) status(w http.ResponseWriter, r *http.Request) (string, any) {
	s := p.snapshot(r.Context())
	return "status", struct {
		layout
		snapshot
	}{p.layout(r, i18n.N("Status"), "status", s), s}
}

// configuracoes is the settings page. Appearance and audio transcription are
// there everywhere; the rest only in the desktop app.
func (p *Panel) configuracoes(w http.ResponseWriter, r *http.Request) (string, any) {
	s := p.snapshot(r.Context())
	var local localasr.Status
	asrView := transcriptionView{Mode: localasr.ModeLocal, OpenAIModels: localasr.OpenAIModels}
	if asr := p.Server.ASR(); asr != nil {
		// The page opening is when the engine is tested again: one that
		// failed for a reason now gone is seen working again.
		asr.Recheck()
		local = asr.Status()
		asrView = viewOf(asr.Settings(), p.DataDir)
	}
	asrView.Ctx = contextOf(asrView.settings, p.serverPage(r))
	total, corrected, _ := p.State.TranscriptCount(r.Context())
	set := p.setup(r.Context())
	var access accessCard
	if p.PublicURL == "" {
		access = p.accessCard(r.Context(), set)
	}
	return "configuracoes", struct {
		layout
		Setup       setup
		Port        int
		PortChanged bool
		Local       localasr.Status
		ASR         transcriptionView
		Total       int
		Corrected   int
		Access      accessCard
	}{p.layout(r, i18n.N("Configurações"), "configuracoes", s), set, portOf(p.endpoint()), r.URL.Query().Get("porta") == "1", local,
		asrView, total, corrected, access}
}

// transcriptionView is the transcription mode as the settings page shows
// it, without the token or the key: what each mode keeps, so switching
// between them shows what is there.
type transcriptionView struct {
	Mode           string
	Offsite        bool
	FromEnv        bool
	URL            string // where voice notes go, in the mode in use
	RemoteURL      string
	RemoteModel    string
	HasRemoteToken bool
	OpenAIModel    string
	HasOpenAIKey   bool
	OpenAIModels   []string
	// Ctx is the conversation context sent with each voice note.
	Ctx      contextView
	settings localasr.Settings
}

// contextView is the conversation context as the card and its dialog say
// it: the level in use, the card's line (Leaves when that text goes to
// another computer or to OpenAI, said as a notice) and where it goes.
type contextView struct {
	Level   string `json:"level"`
	FromEnv bool   `json:"from_env"`
	Line    string `json:"line"`
	Leaves  bool   `json:"leaves"`
	Where   string `json:"where"`
	// Offsite says voice notes go to a server or to OpenAI: only then is the
	// context a choice, and the card shows it.
	Offsite bool `json:"offsite"`
}

func contextOf(s localasr.Settings, serverMode bool) contextView {
	v := contextView{Level: s.ContextLevel(), FromEnv: s.ContextFromEnv, Offsite: s.Offsite()}
	stays, leaves := i18n.T("Nada sai deste computador."), i18n.T("Esse texto sai do computador.")
	v.Where = i18n.T("Vai junto com o áudio para este computador, onde ele é transcrito.")
	if serverMode {
		stays, leaves = i18n.T("Nada sai deste servidor."), i18n.T("Esse texto sai do servidor.")
		v.Where = i18n.T("Vai junto com o áudio para este servidor, onde ele é transcrito.")
	}
	switch s.Mode {
	case localasr.ModeOpenAI:
		v.Where = i18n.T("Vai junto com o áudio para a OpenAI.")
	case localasr.ModeRemote:
		v.Where = i18n.T("Vai junto com o áudio para o servidor de transcrição.")
	}
	var line string
	switch v.Level {
	case localasr.ContextNone:
		v.Line = i18n.T("Só o áudio vai para a transcrição, sem nada da conversa.")
		return v
	case localasr.ContextNames:
		switch s.Mode {
		case localasr.ModeOpenAI:
			line = i18n.T("O nome da conversa e os das pessoas vão junto com o áudio para a OpenAI.")
		case localasr.ModeRemote:
			line = i18n.T("O nome da conversa e os das pessoas vão junto com o áudio para o servidor de transcrição.")
		default:
			line = i18n.T("O nome da conversa e os das pessoas vão junto com o áudio, para acertar os nomes.")
		}
	default:
		switch s.Mode {
		case localasr.ModeOpenAI:
			line = i18n.T("O nome da conversa, os das pessoas e as últimas mensagens vão junto com o áudio para a OpenAI.")
		case localasr.ModeRemote:
			line = i18n.T("O nome da conversa, os das pessoas e as últimas mensagens vão junto com o áudio para o servidor de transcrição.")
		default:
			line = i18n.T("O nome da conversa, os das pessoas e as últimas mensagens vão junto com o áudio.")
		}
	}
	if s.Offsite() {
		v.Line, v.Leaves = line+" "+leaves, true
	} else {
		v.Line = line + " " + stays
	}
	return v
}

// serverPage says the page is the server mode's, seen through its public
// address, where "this computer" is said "this server".
func (p *Panel) serverPage(r *http.Request) bool {
	return p.PublicURL != "" && caller.From(r.Context()).Kind != caller.Local
}

func viewOf(s localasr.Settings, dataDir string) transcriptionView {
	v := transcriptionView{Mode: s.Mode, Offsite: s.Offsite(), FromEnv: s.FromEnv, URL: s.URL, OpenAIModels: localasr.OpenAIModels, settings: s}
	if c, err := appconfig.Load(dataDir); err == nil && c.Transcription != nil && !s.FromEnv {
		t := c.Transcription
		v.RemoteURL, v.RemoteModel, v.HasRemoteToken = t.RemoteURL, t.RemoteModel, t.RemoteToken != ""
		v.OpenAIModel, v.HasOpenAIKey = t.OpenAIModel, t.OpenAIKey != ""
	}
	return v
}

func (p *Panel) apiASR(r *http.Request) (any, error) {
	asr := p.Server.ASR()
	if asr == nil {
		return localasr.Status{}, nil
	}
	out := map[string]any{"status": asr.Status(), "backend": asr.Backend(), "mode": asr.Settings().Mode}
	if r.URL.Query().Get("remote") == "1" {
		out["remote"] = asr.RemoteStatus(r.Context(), true)
	}
	return out, nil
}

// apiASRRemote keeps the transcription mode, with the address, token and
// model of a remote server or the key and model for OpenAI, and checks it at
// once. An empty token or key keeps the one kept.
func (p *Panel) apiASRRemote(r *http.Request) (any, error) {
	asr := p.Server.ASR()
	if asr == nil {
		return nil, userError{i18n.T("a transcrição local não está disponível")}
	}
	var body struct {
		Mode  string `json:"mode"`
		URL   string `json:"url"`
		Token string `json:"token"`
		Model string `json:"model"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		log.Printf("transcription: the setting did not read: %v", err)
		return nil, userError{i18n.T("Não foi possível salvar agora. Tente de novo.")}
	}
	if body.Mode == "" { // 1.9.0-beta's page: an address or none
		body.Mode = localasr.ModeLocal
		if strings.TrimSpace(body.URL) != "" {
			body.Mode = localasr.ModeRemote
		}
	}
	if err := asr.Configure(localasr.Change{Mode: body.Mode, URL: body.URL, Token: body.Token, Model: body.Model}); err != nil {
		if errors.Is(err, localasr.ErrFromEnv) {
			return nil, userError{i18n.T("A transcrição foi definida na instalação e não pode ser trocada por aqui.")}
		}
		// What the person can fix is said as it is; anything else (a mode
		// this page does not know, a config.json that cannot be written)
		// only goes to the log.
		switch {
		case errors.Is(err, localasr.ErrNoOpenAIKey):
			return nil, userError{i18n.T("Cole a chave da API da OpenAI no campo Chave da API.")}
		case errors.Is(err, localasr.ErrNoServerURL):
			return nil, userError{i18n.T("Escreva o endereço do servidor de transcrição.")}
		case errors.Is(err, localasr.ErrBadServerURL):
			return nil, userError{i18n.T("Escreva o endereço completo do servidor, como https://transcricao.exemplo.com.")}
		}
		var input localasr.InputError
		if errors.As(err, &input) {
			return nil, userError{input.Error()}
		}
		log.Printf("transcription: the setting was not saved: %v", err)
		return nil, userError{i18n.T("Não foi possível salvar agora. Tente de novo.")}
	}
	st := asr.RemoteStatus(r.Context(), true)
	if st.Error != "" { // the page says it in its own words; the original goes to the log
		log.Printf("transcription: %s", st.Error)
	}
	return map[string]any{"mode": asr.Settings().Mode, "remote": st, "backend": asr.Backend(), "status": asr.Status(),
		"context": contextOf(asr.Settings(), p.serverPage(r))}, nil
}

// saveContext keeps how much of the conversation goes with each voice note
// to the transcription: none, names or messages. It is the form of a page
// without scripts; apiASRContext is the same for the page's script.
func (p *Panel) saveContext(r *http.Request) (string, error) {
	const back = "/configuracoes#transcricao"
	if inDialog, err := p.setContext(r.FormValue("context")); err != nil {
		if inDialog {
			return "/configuracoes#asr-contexto-dialog", err
		}
		return back, err
	}
	return back, nil
}

// apiASRContext saves the context and answers with what the card shows of
// it, which the script puts in place without loading the page again.
func (p *Panel) apiASRContext(r *http.Request) (any, error) {
	var body struct {
		Context string `json:"context"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if _, err := p.setContext(body.Context); err != nil {
		return nil, err
	}
	return contextOf(p.Server.ASR().Settings(), p.serverPage(r)), nil
}

// setContext keeps the context's level; inDialog says whether the error
// belongs in the dialog, where the person can choose again.
func (p *Panel) setContext(value string) (inDialog bool, err error) {
	asr := p.Server.ASR()
	if asr == nil {
		return false, userError{i18n.T("a transcrição local não está disponível")}
	}
	level, ok := localasr.ParseContext(value)
	if !ok {
		return true, userError{i18n.T("Escolha o que vai junto com o áudio.")}
	}
	if err := asr.SetContext(level); err != nil {
		if errors.Is(err, localasr.ErrContextFromEnv) {
			return false, userError{i18n.T("O contexto da conversa foi definido na instalação e não pode ser trocado por aqui.")}
		}
		if errors.Is(err, localasr.ErrContextLocal) {
			return false, userError{i18n.T("Transcrevendo aqui, vão sempre só os nomes. O contexto da conversa só se escolhe para um servidor compatível com a OpenAI ou para a OpenAI.")}
		}
		log.Printf("transcription: the context was not saved: %v", err)
		return true, userError{i18n.T("Não foi possível salvar agora. Tente de novo.")}
	}
	return false, nil
}

func (p *Panel) apiASRInstall(r *http.Request) (any, error) {
	asr := p.Server.ASR()
	if asr == nil {
		return nil, userError{i18n.T("a transcrição local não está disponível")}
	}
	if err := asr.StartInstall(); err != nil && !errors.Is(err, localasr.ErrInstalling) {
		return nil, err
	}
	return asr.Status(), nil
}

func (p *Panel) funcoes(w http.ResponseWriter, r *http.Request) (string, any) {
	s := p.snapshot(r.Context())
	tools := mcp.Catalogue()
	return "funcoes", struct {
		layout
		Tools []mcp.Tool
		Count int
	}{p.layout(r, i18n.N("Funções"), "funcoes", s), tools, len(tools)}
}

func (p *Panel) receitas(w http.ResponseWriter, r *http.Request) (string, any) {
	s := p.snapshot(r.Context())
	return "receitas", struct {
		layout
		Recipes []recipe
	}{p.layout(r, i18n.N("Receitas"), "receitas", s), recipeBook(s.Server)}
}

func (p *Panel) logout(r *http.Request) (string, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	if err := p.Supervisor.Logout(ctx); err != nil {
		return "/whatsapp", err
	}
	_ = p.State.SetSetting(r.Context(), setupSetting, "")
	return "/instalacao", nil
}

// historySeen hides the note that another number's pairing deleted the
// previous number's conversations.
func (p *Panel) historySeen(r *http.Request) (string, error) {
	to := backTo(r)
	if p.History != nil {
		if err := p.History.Seen(r.Context()); err != nil {
			slog.Warn("could not hide the note about the previous number", "error", err)
		}
	}
	return to, nil
}

// backTo is the page a form was sent from, on this panel, or the first one.
func backTo(r *http.Request) string {
	if to := r.FormValue("back"); strings.HasPrefix(to, "/") && !strings.HasPrefix(to, "//") {
		return to
	}
	return "/"
}

// nameNumber gives the WhatsApp number a short name, such as Pessoal or
// Trabalho; an empty one clears it.
func (p *Panel) nameNumber(r *http.Request) (string, error) {
	label := account.CleanLabel(r.FormValue("label"))
	if err := p.State.SetSetting(r.Context(), account.LabelSetting, label); err != nil {
		return "/whatsapp", err
	}
	ok := i18n.T("Nome do número salvo.")
	if label == "" {
		ok = i18n.T("Nome do número removido.")
	}
	return "/whatsapp?ok=" + url.QueryEscape(ok), nil
}

// renameConnection names another tool's connection as the person calls it;
// an empty name brings back the one the tool gave.
func (p *Panel) renameConnection(r *http.Request) (string, error) {
	name, ok := strings.CutPrefix(r.FormValue("client"), "client:")
	if !ok || name == "" {
		return "/", userError{i18n.T("só dá para renomear a conexão de outra ferramenta")}
	}
	label := strings.Join(strings.Fields(r.FormValue("name")), " ")
	if runes := []rune(label); len(runes) > 40 {
		label = string(runes[:40])
	}
	if label == toolName(name) {
		label = ""
	}
	return "/", p.State.SetSetting(r.Context(), clientLabel+name, label)
}

// ---- API ----

func (p *Panel) apiState(r *http.Request) (any, error) {
	s := p.snapshot(r.Context())
	set := setup{Desktop: p.desktopInfo(), Code: p.code.info, Codex: p.codex.info, Cursor: p.cursorInfo(), Antigravity: p.antigravityInfo()}
	live := 0
	for _, c := range p.connections(r.Context(), set) {
		if c.Live {
			live++
		}
	}
	clients, _ := p.State.Clients(r.Context())
	if clients == nil {
		clients = []state.Client{}
	}
	sync := s.Sync
	sync.Recent = nil
	return map[string]any{
		"arriving": s.Arriving, "arriving_count": s.ArrivingCount,
		"account": s.Account, "name": s.Name, "phone": s.Phone,
		"sync": sync, "pairing": s.Pairing, "health": s.Health,
		"history": s.History, "clients_live": live, "clients": clients, "endpoint": p.endpointFor(r.Context()), "version": mcp.Version,
		"pairing_error": pairingError(s.Pairing.Error),
	}, nil
}

// apiPulse is what every page asks, over and over, to follow the connection
// and the Status tab's alert: far less than the whole state.
func (p *Panel) apiPulse(r *http.Request) (any, error) {
	sync := p.Supervisor.Status()
	h := p.Server.Health(r.Context(), 0)
	return map[string]any{
		"key": syncKey(sync), "tone": tone(h.Checks, sync),
		"busy": settling(sync) || sync.State == "reconnecting",
	}, nil
}

func (p *Panel) apiChats(r *http.Request) (any, error) {
	chats, err := p.Index.RecentChats(r.Context(), recentChats)
	if err != nil {
		return nil, err
	}
	if chats == nil {
		chats = []index.ChatPreview{}
	}
	for i := range chats {
		chats[i].Name = index.ShownName(chats[i].Name)
	}
	return map[string]any{"chats": chats, "history": p.Server.HistoryStatus()}, nil
}

func (p *Panel) apiConversation(r *http.Request) (any, error) {
	jid := r.PathValue("jid")
	msgs, err := p.Index.Conversation(r.Context(), jid, conversationSize)
	if err != nil {
		return nil, err
	}
	type bubble struct {
		index.Bubble
		Transcript string `json:"transcript,omitempty"`
		Corrected  bool   `json:"transcript_corrected,omitempty"`
	}
	out := make([]bubble, len(msgs))
	for i, m := range msgs {
		out[i] = bubble{Bubble: m}
		if m.Media == "audio" {
			if t, err := p.State.Transcript(r.Context(), jid, m.ID); err == nil {
				out[i].Transcript = t.Text
				out[i].Corrected = t.Raw != "" && t.Raw != t.Text
			}
		}
	}
	oldest, _ := p.Index.ChatOldest(r.Context(), jid)
	return map[string]any{"messages": out, "oldest": oldest}, nil
}

func (p *Panel) apiHistory(r *http.Request) (any, error) {
	var body struct {
		ChatJID string `json:"chat_jid"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	rounds := 1
	if body.ChatJID != "" {
		rounds = 3
	}
	job, started, err := p.Server.RequestHistory(r.Context(), body.ChatJID, 50, rounds, recentChats)
	if err != nil {
		if p.serverPage(r) {
			return nil, userError{i18n.T("não há de onde partir: a busca começa pela mensagem mais antiga que este servidor já tem")}
		}
		return nil, userError{i18n.T("não há de onde partir: a busca começa pela mensagem mais antiga que este computador já tem")}
	}
	return map[string]any{"started": started, "job": job}, nil
}

func (p *Panel) apiPair(r *http.Request) (any, error) {
	var body struct {
		Phone string `json:"phone"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	account, _ := p.Supervisor.Account(r.Context())
	if account.Authenticated {
		if p.serverPage(r) {
			return nil, userError{i18n.T("este servidor já está conectado a um WhatsApp; desconecte antes de conectar outro")}
		}
		return nil, userError{i18n.T("este computador já está conectado a um WhatsApp; desconecte antes de conectar outro")}
	}
	phone := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, body.Phone)
	if body.Phone != "" && (len(phone) < 8 || len(phone) > 15) {
		return nil, userError{i18n.T("informe o número com DDI e DDD, por exemplo +55 11 91234-5678")}
	}
	// A code asked for while a QR code (or a code for another number) is up
	// takes its place; a QR code never replaces a pairing under way, so a
	// window opening does not undo what an agent asked for.
	if cur := p.Supervisor.Pairing(); phone != "" && phone != cur.Phone && (cur.State == "starting" || cur.State == "qr" || cur.State == "code") {
		p.Supervisor.CancelPairing()
	}
	if err := p.Supervisor.StartPairing(phone); err != nil && !errors.Is(err, wacli.ErrPairingRunning) {
		return nil, err
	}
	return p.pairResponse(r.Context()), nil
}

// pairResponse is the pairing as the API gives it: with the QR code's text
// and image while there is one.
func (p *Panel) pairResponse(ctx context.Context) any {
	pairing := p.Supervisor.Pairing()
	out := struct {
		wacli.Pairing
		QR    string `json:"qr,omitempty"`
		QRPNG string `json:"qr_png,omitempty"`
	}{Pairing: pairing}
	if pairing.State == "qr" {
		out.QR, out.QRPNG = pairing.QR, p.qrURL(ctx)
	}
	return out
}

func (p *Panel) apiCancelPair(r *http.Request) (any, error) {
	p.Supervisor.CancelPairing()
	return p.pairResponse(r.Context()), nil
}

// apiLogout unlinks this computer from WhatsApp, as the WhatsApp tab's
// button does.
func (p *Panel) apiLogout(r *http.Request) (any, error) {
	if _, err := p.logout(r); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

func (p *Panel) apiAddClient(r *http.Request) (any, error) {
	var body struct {
		Replace bool   `json:"replace"`
		Access  string `json:"access"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	tool := r.PathValue("client")
	if toolTitle(tool) == "" {
		return nil, userError{i18n.T("cliente desconhecido")}
	}
	// Without a choice (the port's "Atualizar agora"), the tool keeps the
	// access it had.
	readOnly := body.Access == "read"
	if body.Access == "" {
		if keys, err := p.State.LocalKeys(r.Context()); err == nil {
			for _, k := range keys {
				if k.Tool == tool {
					readOnly = k.ReadOnly
					break
				}
			}
		}
	}
	reopened, err := p.configureTool(r.Context(), tool, readOnly, body.Replace, true)
	var conflict errConflict
	if errors.As(err, &conflict) {
		// Not a failure: a question for the person, which the page asks.
		return map[string]any{"ok": false, "conflict": conflict.other, "client": conflict.client}, nil
	}
	if err != nil {
		return nil, err
	}
	// Read back what was written: the page says it is in only when it is.
	where, ok := p.configuredIn(r.Context(), tool)
	if !ok {
		return nil, userError{i18n.T("a configuração foi gravada, mas ao ler de novo o WhatsApp não aparece nela; tente de novo ou configure à mão")}
	}
	return map[string]any{"ok": true, "where": where, "reopened": reopened}, nil
}

// toolTitle is the name of a tool the panel configures, or "".
func toolTitle(tool string) string {
	return map[string]string{"claude-desktop": "Claude Desktop", "claude-code": "Claude Code", "codex": "Codex", "cursor": "Grok Build", "antigravity": "Antigravity"}[tool]
}

// configureTool writes this WhatsApp into a tool's configuration with a key
// of its own, made now with the access chosen: the key before, if any, is
// cut, and the tool's uses without a key leave the list, since the tool
// comes back with the key once restarted. reopen lets Claude Desktop be
// closed and opened again by the panel.
func (p *Panel) configureTool(ctx context.Context, tool string, readOnly, replace, reopen bool) (bool, error) {
	key, k, err := localkey.Create(ctx, p.State, toolTitle(tool), tool, readOnly, time.Now())
	if err != nil {
		return false, err
	}
	reopened := false
	switch tool {
	case "claude-code":
		err = p.addClaudeCode(ctx, replace, key)
	case "claude-desktop":
		if reopen {
			reopened, err = p.addDesktopReopening(ctx, replace, key)
		} else {
			err = p.addClaudeDesktop(replace, key)
		}
	case "codex":
		err = p.addCodex(ctx, replace, key)
	case "cursor":
		err = p.addCursor(replace, key)
	case "antigravity":
		err = p.addAntigravity(replace, key)
	}
	if err != nil {
		_ = p.State.RevokeLocalKey(ctx, k.ID, time.Now())
		return false, err
	}
	if keys, e := p.State.LocalKeys(ctx); e == nil {
		for _, old := range keys {
			if old.Tool == tool && old.ID != k.ID {
				_ = p.State.RevokeLocalKey(ctx, old.ID, time.Now())
				_ = p.State.ForgetClientUses(ctx, "local:"+old.ID)
			}
		}
	}
	p.foldBare(ctx, tool)
	return reopened, nil
}

// configuredIn reads a client's configuration again, after adding the
// server: where it is kept, and whether the server is there.
func (p *Panel) configuredIn(ctx context.Context, client string) (string, bool) {
	switch client {
	case "claude-code":
		return "", p.codeInfo(ctx, true).Configured
	case "claude-desktop":
		return DesktopConfigPath(), p.desktopInfo().Configured
	case "codex":
		return CodexConfigPath(), p.codexInfo(ctx, true).Configured
	case "cursor":
		return CursorConfigPath(), p.cursorInfo().Configured
	case "antigravity":
		return AntigravityConfigPath(), p.antigravityInfo().Configured
	}
	return "", false
}

func (p *Panel) qr(w http.ResponseWriter, r *http.Request) {
	if callerRefused(w, r) {
		return
	}
	if !p.fromOwnPage(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	pairing := p.Supervisor.Pairing()
	if pairing.State != "qr" || pairing.QR == "" {
		http.Error(w, "no QR code right now", http.StatusNotFound)
		return
	}
	png, err := qrcode.Encode(pairing.QR, qrcode.Medium, 520)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

// ---- template helpers ----

func funcs() template.FuncMap {
	return template.FuncMap{
		"css":           func(app bool) template.CSS { return template.CSS(pageStylesheet(app)) },
		"t":             translate,
		"tf":            translatef,
		"lang":          i18n.Lang,
		"languages":     func() []i18n.Language { return i18n.Languages },
		"flag":          flag,
		"languageHint":  languageHint,
		"icon":          icon,
		"toolmark":      toolmark,
		"logo":          brand.LogoSVG,
		"repositoryURL": func() string { return brand.RepositoryURL },
		"supportURL":    func() string { return brand.SupportURL },
		"changelogURL":  func() string { return brand.ChangelogURL },
		"version":       func() string { return strings.TrimPrefix(mcp.Version, "v") },
		"serverName":    func() string { return ServerName },
		"feedbackMail":  feedbackMail,
		"gmailCompose":  gmailCompose,
		// keyname is the name a key made in the connect flow starts with: the
		// tool's, or none for "Outra ferramenta", which the person names.
		"keyname": func(g guide) string {
			if g.Key == "outra" {
				return ""
			}
			return i18n.T(g.Name)
		},
		"tray": trayName,
		"mac":  func() bool { return runtime.GOOS == "darwin" },
		"accel": func(a string) string {
			switch a {
			case "metal":
				return i18n.T("na GPU do seu Mac")
			case "cuda":
				return i18n.T("na placa de vídeo NVIDIA")
			}
			return i18n.T("no processador")
		},
		"baseOf":        func(endpoint string) string { return strings.TrimSuffix(endpoint, "/mcp") },
		"relativeSince": relativeSinceAny,
		"moment":        momentAny,
		"count":         countFormat,
		"newMessages":   newMessages,
		"chatCount":     chatCount,
		"liveTools":     liveTools,
		"join":          strings.Join,
		"toolKnown":     func(id string) bool { return toolTitle(id) != "" },
		"initial": func(s string) string {
			for _, r := range s {
				if unicode.IsLetter(r) || unicode.IsDigit(r) {
					return strings.ToUpper(string(r))
				}
			}
			return "W"
		},
		"hours": func(h float64) string {
			if h >= 48 {
				return i18n.Tf("%d dias", int(math.Round(h/24)))
			}
			return i18n.Tf("%d horas", int(math.Round(h)))
		},
	}
}

// translate is s in the person's language. The catalogues are the project's
// own text, so their markup is trusted, as the Portuguese in the templates is.
// feedbackText is the subject and the body of a feedback e-mail, in the
// person's language: a short prompt, then the version, the system and the
// mode, and nothing else about them. kind is "feature" for a feature
// request, anything else for feedback.
func feedbackText(kind string, server bool) (subject, body string) {
	v := strings.TrimPrefix(mcp.Version, "v")
	if v == "" {
		v = "dev"
	}
	subject = i18n.Tf("WhatsApp MCP %s: feedback", v)
	prompt := i18n.T("Escreva aqui a sua opinião, o que funcionou bem e o que pode melhorar:")
	if kind == "feature" {
		subject = i18n.Tf("WhatsApp MCP %s: pedido de funcionalidade", v)
		prompt = i18n.T("Conte o que você gostaria que o WhatsApp MCP fizesse e para que você usaria:")
	}
	system := map[string]string{"darwin": "macOS", "windows": "Windows", "linux": "Linux"}[runtime.GOOS]
	if system == "" {
		system = runtime.GOOS
	}
	mode := i18n.T("computador")
	if server {
		mode = i18n.T("servidor")
	}
	body = prompt + "\r\n\r\n\r\n\r\n---\r\n" +
		i18n.Tf("Versão: %s", v) + "\r\n" +
		i18n.Tf("Sistema: %s (%s)", system, runtime.GOARCH) + "\r\n" +
		i18n.Tf("Modo: %s", mode) + "\r\n"
	return subject, body
}

// queryEscape escapes s for a link's query with spaces as %20: a "+" shows
// as a "+" in a mail program (RFC 6068 wants %20 there).
func queryEscape(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

// feedbackMail is the mailto: link of the feedback card's buttons: to
// address, with feedbackText's subject and body.
func feedbackMail(address, kind string, server bool) template.URL {
	subject, body := feedbackText(kind, server)
	return template.URL("mailto:" + address + "?subject=" + queryEscape(subject) + "&body=" + queryEscape(body))
}

// gmailCompose is Gmail's compose page on the web, filled in like the
// feedback button's e-mail: for whoever has no mail program, the address in
// the feedback card links to it.
func gmailCompose(address string, server bool) template.URL {
	subject, body := feedbackText("feedback", server)
	return template.URL(gmailComposeURL + "?view=cm&fs=1&to=" + queryEscape(address) + "&su=" + queryEscape(subject) + "&body=" + queryEscape(body))
}

// gmailComposeURL is the page gmailCompose links to.
const gmailComposeURL = "https://mail.google.com/mail/"

func translate(s string) template.HTML { return template.HTML(i18n.T(s)) }

// translatef is translate of a format, with the values filled in escaped.
func translatef(format string, args ...any) template.HTML {
	for i, a := range args {
		switch v := a.(type) {
		case template.HTML:
		case string:
			args[i] = template.HTMLEscapeString(v)
		case fmt.Stringer:
			args[i] = template.HTMLEscapeString(v.String())
		case int, int64, float64:
		default:
			// An error, or anything else that prints as text.
			args[i] = template.HTMLEscapeString(fmt.Sprint(v))
		}
	}
	return template.HTML(i18n.Tf(format, args...))
}

// translations serves the catalogue of the language in use to the panel's
// scripts, as window.I18N, with t(s, ...args) to look a text up.
func translations(w http.ResponseWriter, _ *http.Request) {
	body, _ := json.Marshal(i18n.Catalogue())
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, "window.I18N={lang:%q,text:%s};\n%s", i18n.Lang(), body, translateScript)
}

// translateScript is t for the scripts: the same lookup as T, with %s and %d
// filled in order.
const translateScript = `window.t=function(s){var r=(window.I18N.text||{})[s]||s,a=arguments,i=1;return r.replace(/%[sd]/g,function(m){return i<a.length?String(a[i++]):m})};
`

// trayName is what each system calls the place the app's icon lives.
func trayName() string {
	switch runtime.GOOS {
	case "darwin":
		return i18n.T("barra de menus")
	case "windows":
		return i18n.T("área de notificação")
	}
	return i18n.T("bandeja do sistema")
}

func timeOf(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		return t, !t.IsZero()
	case *time.Time:
		if t == nil {
			return time.Time{}, false
		}
		return *t, !t.IsZero()
	}
	return time.Time{}, false
}

func relativeSinceAny(v any) string {
	t, ok := timeOf(v)
	if !ok {
		return "—"
	}
	return relativeSince(t)
}

func relativeSince(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return i18n.T("agora há pouco")
	case d < time.Hour:
		return i18n.Tf("há %d min", int(d.Minutes()))
	case d < 48*time.Hour:
		return i18n.Tf("há %d h", int(d.Hours()))
	}
	return i18n.Tf("há %d dias", int(d.Hours()/24))
}

func momentAny(v any) string {
	t, ok := timeOf(v)
	if !ok {
		return "—"
	}
	// Day first in Portuguese and Spanish; in English, the month by name,
	// which no reader takes for the day.
	if i18n.Lang() == "en" {
		return t.Local().Format("Jan 2, 2006, 3:04 PM")
	}
	return t.Local().Format("02/01/2006 15:04")
}

// newMessages is a count of new messages, in the singular for one.
func newMessages(v any) string {
	if n, _ := v.(int); n == 1 || v == int64(1) {
		return i18n.T("1 mensagem nova")
	}
	return i18n.Tf("%s mensagens novas", countFormat(v))
}

// chatCount is a count of chats, in the singular for one.
func chatCount(n int) string {
	if n == 1 {
		return i18n.T("1 conversa")
	}
	return i18n.Tf("%d conversas", n)
}

// liveTools names the AI tools already using WhatsApp, as a list in the
// person's language: "Claude Code", "Claude Code e Cursor", "A, B e C".
func liveTools(conns []Connection) template.HTML {
	var names []string
	for _, c := range conns {
		if c.Live {
			names = append(names, "<strong>"+template.HTMLEscapeString(c.Tool)+"</strong>")
		}
	}
	if len(names) < 2 {
		return template.HTML(strings.Join(names, ""))
	}
	return template.HTML(i18n.Tf("%s e %s", strings.Join(names[:len(names)-1], ", "), names[len(names)-1]))
}

func countFormat(v any) string {
	var n int64
	switch x := v.(type) {
	case int:
		n = int64(x)
	case int64:
		n = x
	}
	s := strconv.FormatInt(n, 10)
	// English groups thousands with a comma; Portuguese and Spanish, a point.
	sep := byte('.')
	if i18n.Lang() == "en" {
		sep = ','
	}
	var out []byte
	for i := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, sep)
		}
		out = append(out, s[i])
	}
	return string(out)
}
