// Package httpserver serves the MCP endpoint over Streamable HTTP on the
// loopback interface only.
//
// Listening on 127.0.0.1 keeps the network out, but not the browser: any page
// open on this machine can send requests to localhost. The Host check stops
// DNS rebinding and the Origin check stops cross-site requests, so only a
// local program, not a web page, can reach the tools. An optional bearer
// token closes the endpoint to other local programs as well.
package httpserver

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/caller"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/mcp"
)

const maxBody = 1 << 20

type Options struct {
	Addr   string // host:port, loopback
	Token  string // optional bearer token
	Logger *slog.Logger
	// Register adds further routes, such as the control panel. Each one
	// must be classified in routeAccess.
	Register func(Mux)
	// LocalKey resolves a bearer sent by a program on this computer: found
	// when it is shaped like a local key, valid when that key is live
	// (localkey.Checker.Check). Nil when there are no local keys.
	LocalKey func(ctx context.Context, bearer string) (who caller.Caller, found, valid bool)
	// AskPermission reports whether a tool here without a key of its own
	// must sign in first ("Pedir permissão para novas ferramentas"); its
	// 401 then points at ResourceMetadata, where the sign-in starts.
	AskPermission    func(ctx context.Context) bool
	ResourceMetadata func(r *http.Request) string
}

// asking reports whether the request's tool must sign in first.
func (o Options) asking(r *http.Request) bool {
	return o.AskPermission != nil && o.AskPermission(r.Context())
}

// challenge is the WWW-Authenticate of a refused local request: with
// "Pedir permissão" on, where an OAuth client starts its sign-in.
func (o Options) challenge(w http.ResponseWriter, r *http.Request) {
	if o.asking(r) && o.ResourceMetadata != nil {
		w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+o.ResourceMetadata(r)+`"`)
		return
	}
	w.Header().Set("WWW-Authenticate", `Bearer realm="whatsapp-mcp-local"`)
}

// localCaller settles who a request on the local listener is, before the
// MCP, an upload or the health report answer it. A live local key makes
// the caller that key's tool, with what it may do, and stands for the old
// token too; a local key that was cut, or is unknown, is refused; anything
// else keeps the rule from before local keys: the old token, when one is
// set. With "Pedir permissão" on (tools only, not the health report), a
// tool without a key or the old token is refused too. A caller from the
// public listener passes unchanged: its key or login was checked there. ok
// is false when the request is refused.
func (o Options) localCaller(r *http.Request, tool bool) (*http.Request, bool) {
	who := caller.From(r.Context())
	if who.Kind != caller.Local || who.Window {
		return r, true
	}
	bearer, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	bearer = strings.TrimSpace(bearer)
	if o.LocalKey != nil && bearer != "" {
		if key, found, valid := o.LocalKey(r.Context(), bearer); found {
			if !valid {
				return r, false
			}
			return r.WithContext(caller.With(r.Context(), key)), true
		}
	}
	if o.Token != "" {
		return r, validToken(r, o.Token)
	}
	if tool && o.asking(r) {
		return r, false
	}
	return r, true
}

// Mux is where routes are registered: an *http.ServeMux, or the recorder
// that lists them.
type Mux interface {
	Handle(pattern string, handler http.Handler)
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}

// Handler is every route behind the loopback guard: what the HTTP listener
// serves.
func Handler(server *mcp.Server, opts Options) http.Handler {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return Guard(Routes(server, opts), logger)
}

// Routes is every route without the guard: the MCP endpoint, its media links,
// health, and whatever Register adds. The app serves them to its own window in
// memory, where there is no network for a foreign page to come from.
func Routes(server *mcp.Server, opts Options) *http.ServeMux {
	mux, _ := RoutesWithPatterns(server, opts)
	return mux
}

// RoutesWithPatterns is Routes, and the pattern of every route registered,
// for the test that requires each one to be classified.
func RoutesWithPatterns(server *mcp.Server, opts Options) (*http.ServeMux, []string) {
	mux := &recorder{ServeMux: http.NewServeMux()}
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			server.Diag().Event("mcp", "http_refused", map[string]any{"method": r.Method, "user_agent": truncate(r.UserAgent(), 80)})
			// Streamable HTTP allows a GET for a server-initiated stream; this
			// server never pushes, so it says so instead of holding a connection.
			w.Header().Set("Allow", "POST")
			http.Error(w, "this MCP endpoint accepts POST", http.StatusMethodNotAllowed)
			return
		}
		// The token and the local keys are the local listener's; on the
		// public address the caller was already checked by its key or login.
		r, ok := opts.localCaller(r, true)
		if !ok {
			server.Diag().Event("mcp", "token_refused", map[string]any{"user_agent": truncate(r.UserAgent(), 80)})
			opts.challenge(w, r)
			http.Error(w, "missing or wrong bearer token", http.StatusUnauthorized)
			return
		}
		who := caller.From(r.Context())
		if !who.May(caller.MCP) {
			http.Error(w, "this connection does not reach the MCP", http.StatusForbidden)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		if err != nil || len(body) > maxBody {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		// Tool calls that pause sync (history, live lookups) can take minutes;
		// the context ends when the client hangs up.
		// The bridge names the client it speaks for; a direct HTTP client is
		// known by its User-Agent.
		hint := r.Header.Get("X-MCP-Client")
		if hint == "" {
			hint = "ua:" + r.UserAgent()
		}
		// An agent from outside keeps the tag of its key or login; a tool
		// here, with its own key or not, is told by its transport.
		if who.Kind == caller.Local {
			who.Client = hint
		}
		response := server.Handle(caller.With(r.Context(), who), body)
		if response == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(response)
	})
	mux.Handle("/media/", require(caller.Media, server.Links()))
	// Files an agent uploads to send: with the caller's credential, or at a
	// one-time address a send handed it, whose secret is the credential.
	mux.HandleFunc("POST "+mcp.UploadPath, func(w http.ResponseWriter, r *http.Request) {
		// Errors here are JSON, like every other answer of the upload.
		r, ok := opts.localCaller(r, true)
		if !ok {
			opts.challenge(w, r)
			uploadError(w, http.StatusUnauthorized, "missing or wrong bearer token")
			return
		}
		if !caller.From(r.Context()).May(caller.MCP) {
			uploadError(w, http.StatusForbidden, "this connection does not reach the MCP")
			return
		}
		server.ServeUpload(w, r)
	})
	mux.Handle("POST "+mcp.UploadPath+"/{ticket}", require(caller.Upload, http.HandlerFunc(server.ServeUpload)))
	if opts.Register != nil {
		opts.Register(mux)
	}
	// /health is the same report as the health tool, for scripts and curl;
	// it answers 503 when a check fails, so a monitor needs no JSON parsing.
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if !caller.From(r.Context()).May(caller.Health) {
			http.Error(w, "this connection does not reach the health report", http.StatusForbidden)
			return
		}
		r, ok := opts.localCaller(r, false)
		if !ok {
			http.Error(w, "missing or wrong bearer token", http.StatusUnauthorized)
			return
		}
		h := server.Health(r.Context(), 0)
		w.Header().Set("Content-Type", "application/json")
		if h.Status == "fail" {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		_ = enc.Encode(h)
	})
	// /healthz only says the process is up.
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "ok\n")
	})
	return mux.ServeMux, mux.patterns
}

// recorder registers routes and keeps their patterns.
type recorder struct {
	*http.ServeMux
	patterns []string
}

func (m *recorder) Handle(pattern string, handler http.Handler) {
	m.patterns = append(m.patterns, pattern)
	m.ServeMux.Handle(pattern, handler)
}

func (m *recorder) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.patterns = append(m.patterns, pattern)
	m.ServeMux.HandleFunc(pattern, handler)
}

// require answers 403 to a caller that does not reach a.
// uploadError is an upload's refusal, as {"error": "…"}.
func uploadError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func require(a caller.Access, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !caller.From(r.Context()).May(a) {
			http.Error(w, "this connection does not reach this address", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Guard rejects any request that did not come from a local program, and
// marks the rest as the local caller.
func Guard(next http.Handler, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopbackHost(r.Host) {
			logger.Warn("rejected request with foreign Host", "host", r.Host)
			http.Error(w, "this server answers only on localhost", http.StatusForbidden)
			return
		}
		// Another localhost app open in the browser is still a foreign origin:
		// the Origin must be this server itself.
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || !loopbackHost(u.Host) || u.Host != r.Host {
				logger.Warn("rejected cross-origin request", "origin", origin)
				http.Error(w, "cross-origin requests are not accepted", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(caller.With(r.Context(), caller.Caller{Kind: caller.Local})))
	})
}

func loopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func truncate(v string, n int) string {
	if len(v) > n {
		return v[:n]
	}
	return v
}

func validToken(r *http.Request, token string) bool {
	got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	return ok && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(got)), []byte(token)) == 1
}

// NewServer is the HTTP server for a listener. Tool calls that pause sync can
// take minutes, so only reading the request head is bounded.
func NewServer(handler http.Handler) *http.Server {
	return &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
}

// Shutdown stops a server, giving requests in flight a few seconds.
func Shutdown(srv *http.Server) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
