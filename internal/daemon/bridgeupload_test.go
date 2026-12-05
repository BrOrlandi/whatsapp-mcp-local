package daemon

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/bridge"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/public"
)

// Claude Desktop through `whatsapp-mcp bridge --url`: a path on the user's
// computer is uploaded by the bridge, with its key, and sent by reference;
// a draft's upload serves the send that follows it.
func TestTheBridgeUploadsALocalFile(t *testing.T) {
	d := startServerMode(t, true)
	seedStore(t, d.cfg.StoreDir)
	key, _, _ := public.CreateKey(context.Background(), d.primary.st, "Claude Desktop", false, time.Now())
	h := d.PublicHandler()
	var uploads atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// As the tunnel in front of the public address forwards it.
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("X-Forwarded-For", "198.51.100.7")
		if r.URL.Path == "/mcp/files" {
			uploads.Add(1)
		}
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()

	file := filepath.Join(t.TempDir(), "praia.jpg")
	_ = os.WriteFile(file, append([]byte("\xff\xd8\xff\xe0"), bytes.Repeat([]byte{7}, 5000)...), 0o600)
	call := func(id int, url string, dry bool) string {
		args, _ := json.Marshal(map[string]any{"to": testMae, "type": "image", "url": url, "dry_run": dry})
		return `{"jsonrpc":"2.0","id":` + string(rune('0'+id)) + `,"method":"tools/call","params":{"name":"send_media_message","arguments":` + string(args) + `}}`
	}
	// One bridge for the whole test, as Claude Desktop keeps it running; each
	// call waits for its answer, as the AI does.
	inR, inW := io.Pipe()
	answers := make(chan string, 8)
	outR, outW := io.Pipe()
	opts := bridge.Options{URL: func() string { return srv.URL + "/mcp" }, Token: key, NotRunning: "down", UploadFiles: true}
	done := make(chan struct{})
	go func() { _ = bridge.Run(context.Background(), opts, inR, outW); outW.Close(); close(done) }()
	go func() {
		sc := bufio.NewScanner(outR)
		for sc.Scan() {
			answers <- sc.Text()
		}
	}()
	defer func() { inW.Close(); <-done }()
	run := func(lines ...string) []map[string]any {
		var results []map[string]any
		for _, line := range lines {
			_, _ = io.WriteString(inW, line+"\n")
			var l string
			select {
			case l = <-answers:
			case <-time.After(30 * time.Second):
				t.Fatal("no answer from the bridge")
			}
			var msg struct {
				Result struct {
					Content []struct {
						Text string `json:"text"`
					} `json:"content"`
					IsError bool `json:"isError"`
				} `json:"result"`
			}
			if json.Unmarshal([]byte(l), &msg) != nil || len(msg.Result.Content) == 0 {
				t.Fatalf("answer: %s", l)
			}
			var res map[string]any
			_ = json.Unmarshal([]byte(msg.Result.Content[0].Text), &res)
			res["isError"] = msg.Result.IsError
			results = append(results, res)
		}
		return results
	}

	draft := run(call(1, file, true))[0]
	if draft["isError"] == true || draft["draft"].(map[string]any)["file"] != "praia.jpg" {
		t.Fatalf("the draft through the bridge: %v", draft)
	}
	sent := run(call(2, "file://"+file, false))[0]
	if sent["isError"] == true || sent["message_id"] == nil && sent["ok"] == nil {
		t.Fatalf("the send through the bridge: %v", sent)
	}
	if n := uploads.Load(); n != 1 {
		t.Errorf("the draft and the send uploaded %d times, want once", n)
	}
	b, _ := os.ReadFile(filepath.Join(d.cfg.StoreDir, "args.log"))
	if !strings.Contains(string(b), "--file "+filepath.Join(d.cfg.DataDir, "uploads")) {
		t.Errorf("not sent from the upload:\n%s", b)
	}

	// A draft, then other bytes put in the file with the same size and time
	// (a copy that kept the dates): the send uploads the new content.
	_ = run(call(5, file, true))
	info, _ := os.Stat(file)
	_ = os.WriteFile(file, append([]byte("\xff\xd8\xff\xe0"), bytes.Repeat([]byte{8}, 5000)...), 0o600)
	_ = os.Chtimes(file, info.ModTime(), info.ModTime())
	if sent := run(call(6, file, false))[0]; sent["isError"] == true {
		t.Fatalf("the send after the file changed: %v", sent)
	}
	if n := uploads.Load(); n != 3 {
		t.Errorf("a changed file was sent from the draft's upload: %d uploads, want 3", n)
	}

	// A file that is not there is answered by the bridge itself; a URL goes
	// through untouched.
	res := run(call(3, filepath.Join(t.TempDir(), "nada.png"), false), call(4, "http://example.com/a.png", false))
	for _, r := range res {
		if r["isError"] != true {
			t.Errorf("want errors: %v", res)
		}
	}
	if !strings.Contains(res[0]["error"].(string)+res[1]["error"].(string), "cannot read") ||
		!strings.Contains(res[0]["error"].(string)+res[1]["error"].(string), "http is not accepted") {
		t.Errorf("the answers: %v", res)
	}
}
