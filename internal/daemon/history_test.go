package daemon

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Another number paired over a store with the first one's conversations: they
// are deleted before sync goes on, every page says so once, and sends work.
func TestAnotherNumberDeletesThePreviousConversations(t *testing.T) {
	port := freePort(t)
	d, store := startDaemon(t, port, true)
	t.Cleanup(d.Stop)           // or its sync outlives the test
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
	waitSync(t, d, "connected")
	if _, err := os.Stat(filepath.Join(store, "wacli.db")); !os.IsNotExist(err) {
		t.Fatalf("the previous number's messages are still stored: %v", err)
	}
	const note = "As conversas do número anterior foram apagadas deste computador."
	if _, page, _ := get(port, "/status"); !strings.Contains(page, note) || !strings.Contains(page, `action="/whatsapp/historico/visto"`) {
		t.Error("the page does not say the previous number's conversations were deleted")
	}
	if _, failed := callTool(t, port, "send_text_message", map[string]any{"to": testMae, "text": "oi"}); failed {
		t.Error("sending as the new number fails")
	}
	if err := d.primary.history.Seen(ctx); err != nil {
		t.Fatal(err)
	}
	if _, page, _ := get(port, "/status"); strings.Contains(page, note) {
		t.Error("still saying it after it was seen")
	}
}
