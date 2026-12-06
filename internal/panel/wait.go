package panel

import (
	"net/http"
	"strconv"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/i18n"
)

// The connect flow's last step, "Espere a conexão", asks here every few
// seconds whether the tool came. Any request it makes counts (initialize,
// the tools list, a tool call): every one of them reaches its row in Suas
// conexões, a key's or a login's by the access itself, which marks its use
// before the request is even read.
//
// A row counts when it was used since the page opened and either:
//   - it is new, made or first seen since then: any connection that shows
//     up while the page is open is taken as the one being set up, whatever
//     its name or tool, with a key or a login or neither;
//   - or it is this very tool's (a login approved before, a tool coming
//     back).
//
// A URL of its own for each flow (/mcp?c=…) would name the connection too,
// but it would stay in the tool's configuration for good, and a login's
// address is checked to the letter (the resource the token is for), which a
// query string puts at risk with tools that read it differently.

// waitHit is the row that ends the wait for tool (a guide's key; "outra" for
// any tool the flow does not know), or false.
func waitHit(tool string, since time.Time, conns []Connection) (Connection, bool) {
	for _, c := range conns {
		if !c.Live || c.LastUsed.Before(since) {
			continue
		}
		if !c.CreatedAt.Before(since) || (tool != "outra" && c.Key == tool) {
			return c, true
		}
	}
	return Connection{}, false
}

// apiWait answers the connect flow's wait: whether the tool came since the
// page opened, and through which row.
func (p *Panel) apiWait(r *http.Request) (any, error) {
	tool := r.URL.Query().Get("tool")
	known := false
	for _, g := range guides {
		known = known || g.Key == tool
	}
	sec, err := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	if !known || err != nil || sec <= 0 {
		return nil, userError{i18n.T("pedido inválido")}
	}
	c, ok := waitHit(tool, time.Unix(sec, 0), p.connections(r.Context(), p.setup(r.Context())))
	return map[string]any{"connected": ok, "id": c.ID}, nil
}
