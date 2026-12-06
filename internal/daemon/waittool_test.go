package daemon

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Bruno's case, end to end on a server: the Antigravity flow's page is open,
// Antigravity signs in with the panel's password (it registers as "Google
// Antigravity") and asks only for the tools list. The wait ends on that
// login, the page after it says connected, and the login's row in Suas
// conexões carries Antigravity's logo. Any flow's wait ends on it: a new
// connection counts whatever tool it is.
func TestTheConnectFlowSeesASignInByItsFirstRequest(t *testing.T) {
	d := startServerMode(t, true)
	h := d.PublicHandler()
	cookie := signedIn(t, h)
	page := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, fromTunnel("GET", path, map[string]string{"Cookie": cookie, "Sec-Fetch-Site": "same-origin"}))
		return rec
	}
	rec := page("/conectar/antigravity")
	m := regexp.MustCompile(`data-wait-tool="antigravity" data-wait-since="(\d+)"`).FindStringSubmatch(rec.Body.String())
	if rec.Code != 200 || m == nil {
		t.Fatalf("the flow's page: %d %.300s", rec.Code, rec.Body)
	}
	wait := func(tool string) (bool, string) {
		rec := page("/api/wait?tool=" + tool + "&since=" + m[1])
		var w struct {
			Connected bool   `json:"connected"`
			ID        string `json:"id"`
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &w) != nil {
			t.Fatalf("/api/wait: %d %s", rec.Code, rec.Body)
		}
		return w.Connected, w.ID
	}
	// The wait counts whole seconds: the login comes after the page.
	time.Sleep(1100 * time.Millisecond)
	token := accessTokenAs(t, h, "Google Antigravity", "full")
	if ok, _ := wait("antigravity"); ok {
		t.Fatal("the wait ended on the sign-in alone")
	}
	list := serveAgent(h, outsideRequest("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		map[string]string{"Authorization": "Bearer " + token, "Accept": "application/json, text/event-stream"}))
	if list.Code != http.StatusOK {
		t.Fatalf("tools/list: %d", list.Code)
	}
	ok, id := wait("antigravity")
	if !ok || !strings.HasPrefix(id, "login:") {
		t.Fatalf("the wait did not see the login: %v %q", ok, id)
	}
	if ok, _ := wait("claude-code"); !ok {
		t.Error("a new login did not end another flow's wait")
	}
	if rec := page("/conectar/antigravity?conectado=1&via=" + url.QueryEscape(id)); rec.Code != 200 || !strings.Contains(rec.Body.String(), "data-connected") {
		t.Errorf("the page after the wait: %d", rec.Code)
	}
	home := page("/conexoes").Body.String()
	i := strings.Index(home, "Google Antigravity")
	if i < 0 || !strings.Contains(home[max(0, i-6000):i], `id="ag-`) {
		t.Errorf("the login's row has no Antigravity logo: %q", home[max(0, i-1500):max(0, i+200)])
	}
}
