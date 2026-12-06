package panel

import (
	"bytes"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/httpserver"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/i18n"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/public"
)

// The server mode's key page (/conexoes, out of the menu since 1.10): where
// an API key is made and shown the one time it is ever seen. The keys and
// logins are listed, changed and cut in Suas conexões, on the first page.
// Without the server mode the page does not exist.

type accessPage struct {
	layout
	Address    string
	NewKey     string
	NewKeyName string
	// Connections is Suas conexões, shown here while the first page is
	// still the setup (a server whose WhatsApp is not connected yet), with
	// ListBack the address its forms come back to.
	Connections []Connection
	ListBack    string
}

func (p *Panel) registerRemoteAccess(mux httpserver.Mux) {
	mux.HandleFunc("GET /conexoes", p.page(func(w http.ResponseWriter, r *http.Request) (string, any) {
		if p.PublicURL == "" {
			http.NotFound(w, r)
			return "", nil
		}
		return "conexoes", p.accessPage(r, "", "")
	}))
	// Creating a key answers with the page itself, which shows the key the
	// one time it is ever seen: a redirect would carry it in an address. The
	// connect flow asks for JSON instead, to fill the key into its steps.
	mux.HandleFunc("POST /conexoes/chaves", func(w http.ResponseWriter, r *http.Request) {
		if callerRefused(w, r) {
			return
		}
		if !p.fromOwnPage(r) || p.PublicURL == "" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
		key, k, err := public.CreateKey(r.Context(), p.State, r.PostFormValue("name"), r.PostFormValue("read_only") != "" || r.PostFormValue("access") == "read", time.Now())
		asJSON := strings.Contains(r.Header.Get("Accept"), "application/json")
		if err != nil {
			msg := err.Error()
			if errors.Is(err, public.ErrKeyName) {
				msg = i18n.T("Dê um nome à chave, com até 60 letras, como o da ferramenta que vai usá-la.")
			}
			if asJSON {
				w.Header().Set("Cache-Control", "no-store")
				oauthJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
				return
			}
			http.Redirect(w, r, withError("/conexoes#chave-dialog", msg), http.StatusSeeOther)
			return
		}
		if asJSON {
			w.Header().Set("Cache-Control", "no-store")
			oauthJSON(w, http.StatusOK, map[string]string{"key": key, "name": k.Name})
			return
		}
		var body bytes.Buffer
		if err := p.pages.ExecuteTemplate(&body, "conexoes", p.accessPage(r, key, k.Name)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin") // a form posted from a no-referrer page sends Origin: null
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; frame-ancestors 'none'")
		_, _ = w.Write(body.Bytes())
	})
	mux.HandleFunc("POST /conexoes/revogar", p.form(func(r *http.Request) (string, error) {
		if p.PublicURL == "" {
			return "/", userError{i18n.T("o modo servidor não está ligado")}
		}
		id, now := r.PostFormValue("id"), time.Now()
		var err error
		switch r.PostFormValue("kind") {
		case "key":
			err = public.RevokeKey(r.Context(), p.State, id, now)
		case "login":
			err = p.State.RevokeConnection(r.Context(), id, now)
		default:
			return "/conexoes", userError{i18n.T("pedido inválido")}
		}
		if err != nil {
			return "/conexoes", userError{i18n.T("esta conexão já não existe")}
		}
		return "/conexoes?ok=" + url.QueryEscape(i18n.T("Acesso cortado.")), nil
	}))
}

func (p *Panel) accessPage(r *http.Request, newKey, newKeyName string) accessPage {
	s := p.snapshot(r.Context())
	pg := accessPage{layout: p.layout(r, i18n.N("Chaves"), "conectar", s), Address: p.PublicURL + "/mcp",
		NewKey: newKey, NewKeyName: newKeyName}
	if p.setupStep(r.Context(), s) != 0 {
		pg.Connections, pg.ListBack = p.connections(r.Context(), p.setup(r.Context())), "/conexoes"
	}
	return pg
}
