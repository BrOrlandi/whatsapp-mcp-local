package daemon

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Another number paired over a store with the first one's conversations: sync
// waits, the status tells an agent to have the person choose, every page asks,
// and keeping them lets sync go on.
func TestAnotherNumberIsAskedAbout(t *testing.T) {
	port := freePort(t)
	d, store := startDaemon(t, port, true)
	waitSync(t, d, "connected") // the number paired now owns the history
	seedStore(t, store)

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if err := d.Supervisor().Logout(ctx); err != nil {
		t.Fatal(err)
	}
	waitSync(t, d, "not_paired")
	if err := os.WriteFile(filepath.Join(store, "PAIR_AS"), []byte("5511900000099"), 0o600); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post("http://127.0.0.1:"+strconv.Itoa(port)+"/api/pair", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	waitSync(t, d, "held")

	_, body, err := get(port, "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	var st struct {
		Next     string
		WhatsApp struct{ State string }
	}
	if err := json.Unmarshal([]byte(body), &st); err != nil || st.Next != "choose" || st.WhatsApp.State != "held" {
		t.Fatalf("status while asking: %v %s", err, body)
	}
	_, page, err := get(port, "/status")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Outro número foi conectado.", `href="#numero-trocado"`, `id="numero-trocado"`,
		"+55 (11) 90000-0099", `action="/whatsapp/historico/manter"`, `data-confirm="#numero-apagar-confirmar"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not ask: no %q", want)
		}
	}
	if out, failed := callTool(t, port, "send_text_message", map[string]any{"to": testMae, "text": "oi"}); !failed || !strings.Contains(clipJSON(out), "another number") {
		t.Errorf("a send while asking went through: %v", out)
	}

	if err := d.primary.history.Keep(ctx); err != nil {
		t.Fatal(err)
	}
	waitSync(t, d, "connected")
	if _, page, _ = get(port, "/status"); strings.Contains(page, `id="numero-trocado"`) {
		t.Error("still asking after the answer")
	}
}

func clipJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
