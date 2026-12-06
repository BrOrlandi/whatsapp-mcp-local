package daemon

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

// The key-created page lets its own forms post with their origin: under
// no-referrer a browser sends Origin: null, which the panel refuses.
func TestTheKeyPageKeepsItsOrigin(t *testing.T) {
	d := startServerMode(t, true)
	h := d.PublicHandler()
	cookie := signedIn(t, h)
	rec := serveAgent(h, outsideRequest("POST", "/conexoes/chaves", url.Values{"name": {"x"}}.Encode(),
		map[string]string{"Cookie": cookie, "Origin": publicURL, "Sec-Fetch-Site": "same-origin", "Content-Type": "application/x-www-form-urlencoded"}))
	if rec.Code != 200 || rec.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatalf("%d Referrer-Policy %q", rec.Code, rec.Header().Get("Referrer-Policy"))
	}
}

// The connect flow makes a key without leaving its steps: asked for JSON, the
// same handler answers the key and its name, never the page, and a key
// without a name is an error the step can show.
func TestTheConnectFlowMakesAKeyAsJSON(t *testing.T) {
	d := startServerMode(t, true)
	h := d.PublicHandler()
	cookie := signedIn(t, h)
	headers := map[string]string{"Cookie": cookie, "Origin": publicURL, "Sec-Fetch-Site": "same-origin",
		"Content-Type": "application/x-www-form-urlencoded", "Accept": "application/json"}
	rec := serveAgent(h, outsideRequest("POST", "/conexoes/chaves", url.Values{"name": {"Grok Build"}, "access": {"read"}}.Encode(), headers))
	var made struct{ Key, Name, Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(made.Key, "wamcp_key_") || made.Name != "Grok Build" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("made %+v, Cache-Control %q", made, rec.Header().Get("Cache-Control"))
	}
	rec = serveAgent(h, outsideRequest("POST", "/conexoes/chaves", url.Values{"name": {""}}.Encode(), headers))
	made = struct{ Key, Name, Error string }{}
	_ = json.Unmarshal(rec.Body.Bytes(), &made)
	if rec.Code != 400 || made.Error == "" || made.Key != "" {
		t.Fatalf("a key without a name: %d %s", rec.Code, rec.Body.String())
	}
	// Without the panel's own origin it is refused, as the form is.
	delete(headers, "Origin")
	headers["Sec-Fetch-Site"] = "cross-site"
	if rec := serveAgent(h, outsideRequest("POST", "/conexoes/chaves", url.Values{"name": {"x"}}.Encode(), headers)); rec.Code != 403 {
		t.Fatalf("from another site: %d", rec.Code)
	}
}
