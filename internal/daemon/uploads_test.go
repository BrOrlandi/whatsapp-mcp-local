package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/public"
)

// uploadRequest is an upload through the tunnel, with a body of any size.
func uploadRequest(path string, body io.Reader, header map[string]string) *http.Request {
	r := httptest.NewRequest("POST", "http://127.0.0.1:47822"+path, body)
	r.RemoteAddr = "127.0.0.1:50000"
	r.Header.Set("X-Forwarded-Proto", "https")
	r.Header.Set("X-Forwarded-For", "198.51.100.7")
	for k, v := range header {
		r.Header.Set(k, v)
	}
	return r
}

func uploadAnswer(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	return out
}

func sendMediaCall(t *testing.T, h http.Handler, credential, file string, dry bool) (map[string]any, bool) {
	t.Helper()
	args, _ := json.Marshal(map[string]any{"to": testMae, "type": "image", "url": file, "dry_run": dry})
	out := toolsCall(t, h, credential, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"send_media_message","arguments":`+string(args)+`}}`)
	result := out["result"].(map[string]any)
	var res map[string]any
	_ = json.Unmarshal([]byte(result["content"].([]any)[0].(map[string]any)["text"].(string)), &res)
	return res, result["isError"] == true
}

// An agent outside uploads a file to the server, with its key or through the
// one-time address a send with a path hands it, then sends it by reference.
func TestAnAgentOutsideUploadsAFileAndSendsIt(t *testing.T) {
	d := startServerMode(t, true)
	seedStore(t, d.cfg.StoreDir)
	h := d.PublicHandler()
	ctx := context.Background()
	key, _, _ := public.CreateKey(ctx, d.primary.st, "Writer", false, time.Now())
	other, _, _ := public.CreateKey(ctx, d.primary.st, "Another", false, time.Now())
	reader, _, _ := public.CreateKey(ctx, d.primary.st, "Reader", true, time.Now())
	argsLog := func() string { b, _ := os.ReadFile(filepath.Join(d.cfg.StoreDir, "args.log")); return string(b) }

	// A picture larger than the public address's usual 2 MiB bound for a body.
	png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 3<<20)...)
	up := uploadAnswer(t, serveAgent(h, uploadRequest("/mcp/files?name=foto", bytes.NewReader(png), map[string]string{"Authorization": "Bearer " + key})))
	ref, _ := up["url"].(string)
	if !regexp.MustCompile(`^upload:[0-9a-f]{32}$`).MatchString(ref) || up["mime_type"] != "image/png" || up["name"] != "foto.png" || up["bytes"] != float64(len(png)) {
		t.Fatalf("the upload's answer: %v", up)
	}

	// Without a credential, with a wrong one or a read-only one, nothing.
	for name, header := range map[string]map[string]string{
		"no credential": nil, "a wrong key": {"Authorization": "Bearer wamcp_key_" + strings.Repeat("x", 43)},
	} {
		if rec := serveAgent(h, uploadRequest("/mcp/files", strings.NewReader("x"), header)); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d", name, rec.Code)
		}
	}
	for name, credential := range map[string]string{"a read-only key": reader, "a read-only login": accessToken(t, h, "read")} {
		if rec := serveAgent(h, uploadRequest("/mcp/files", strings.NewReader("x"), map[string]string{"Authorization": "Bearer " + credential})); rec.Code != http.StatusForbidden {
			t.Errorf("%s uploaded: %d %s", name, rec.Code, rec.Body)
		}
	}

	// Another key cannot send it, nor learn that it exists.
	if res, isErr := sendMediaCall(t, h, other, ref, true); !isErr || !strings.Contains(res["error"].(string), "not a file uploaded by this connection") {
		t.Errorf("another key's send: %v", res)
	}
	// A draft does not use it up; the send does.
	if res, isErr := sendMediaCall(t, h, key, ref, true); isErr || res["draft"].(map[string]any)["bytes"] != float64(len(png)) {
		t.Fatalf("the draft: %v", res)
	}
	if res, isErr := sendMediaCall(t, h, key, ref, false); isErr {
		t.Fatalf("the send: %v", res)
	}
	uploads := filepath.Join(d.cfg.DataDir, "uploads")
	if log := argsLog(); !strings.Contains(log, "send file --to "+testMae+" --file "+uploads) || !strings.Contains(log, "foto.png --as image") {
		t.Errorf("not sent from the upload:\n%s", log)
	}
	if res, isErr := sendMediaCall(t, h, key, ref, false); !isErr {
		t.Errorf("an upload sent twice: %v", res)
	}
	if left, _ := os.ReadDir(uploads); len(left) != 0 {
		t.Errorf("the sent upload is still on disk: %v", left)
	}

	// A path on the agent's computer: the answer is a command that uploads
	// it to a one-time address, which needs no credential.
	res, isErr := sendMediaCall(t, h, key, `C:\Users\ana\Fotos\praia.jpg`, false)
	cmd, _ := res["upload"].(string)
	address := regexp.MustCompile(`https://\S+/mcp/files/[0-9a-f]{48}`).FindString(cmd)
	if isErr || res["sent"] != false || !strings.Contains(cmd, `--data-binary '@C:\Users\ana\Fotos\praia.jpg'`) || !strings.HasPrefix(address, publicURL) {
		t.Fatalf("a path from outside: %v", res)
	}
	path := strings.TrimPrefix(address, publicURL)
	jpeg := append([]byte("\xff\xd8\xff\xe0"), bytes.Repeat([]byte{1}, 100)...)
	up = uploadAnswer(t, serveAgent(h, uploadRequest(path, bytes.NewReader(jpeg), nil)))
	if up["name"] != "praia.jpg" || up["mime_type"] != "image/jpeg" {
		t.Errorf("the upload by address: %v", up)
	}
	if rec := serveAgent(h, uploadRequest(path, bytes.NewReader(jpeg), nil)); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "already used") {
		t.Errorf("a one-time address used twice: %d", rec.Code)
	}
	if res, isErr := sendMediaCall(t, h, other, up["url"].(string), false); !isErr {
		t.Errorf("another key sent an upload made through this key's address: %v", res)
	}
	if res, isErr := sendMediaCall(t, h, key, up["url"].(string), false); isErr {
		t.Errorf("the send of the upload by address: %v", res)
	}
	if res, _ := sendMediaCall(t, h, key, "file:///home/ana/a.pdf", true); !strings.Contains(res["upload"].(string), "'@/home/ana/a.pdf'") {
		t.Errorf("a file:// path from outside: %v", res)
	}
	// A path that is also one of the server's folders (its temporary one, its
	// home) reaches the agent whole: it is the agent's, not the server's.
	home, _ := os.UserHomeDir()
	for _, p := range []string{filepath.Join(os.TempDir(), "x.png"), filepath.Join(home, "Fotos", "y.png")} {
		if res, _ := sendMediaCall(t, h, key, p, false); !strings.Contains(res["upload"].(string), p) {
			t.Errorf("the upload command for %s: %v", p, res)
		}
	}
	// A Windows path with an apostrophe also gets a command PowerShell can
	// read, which quotes it as '' and not as a POSIX shell does.
	if res, _ := sendMediaCall(t, h, key, `C:\Users\ana\it's.png`, false); !strings.Contains(fmt.Sprint(res["upload_powershell"]), `curl.exe -sS --data-binary '@C:\Users\ana\it''s.png' `) {
		t.Errorf("the PowerShell command for a path with an apostrophe: %v", res)
	}
	if res, isErr := sendMediaCall(t, h, key, "foto.png", false); !isErr || !strings.Contains(res["error"].(string), "full path") {
		t.Errorf("a relative path from outside: %v", res)
	}
	// A document goes with the name it had, accents and spaces included.
	code := uploadAnswer(t, serveAgent(h, uploadRequest("/mcp/files?name="+url.QueryEscape("relatório final.pdf"), strings.NewReader("%PDF-1.4 x"), map[string]string{"Authorization": "Bearer " + key})))
	args, _ := json.Marshal(map[string]any{"to": testMae, "type": "document", "url": code["url"]})
	out := toolsCall(t, h, key, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"send_media_message","arguments":`+string(args)+`}}`)
	if b, _ := json.Marshal(out); strings.Contains(string(b), `"isError":true`) {
		t.Fatalf("the document's send: %s", b)
	}
	if log := argsLog(); !strings.Contains(log, "--as document --filename relatório final.pdf") {
		t.Errorf("the document's name:\n%s", log)
	}
	if rec := serveAgent(h, uploadRequest("/mcp/files/"+strings.Repeat("0", 48), strings.NewReader("x"), nil)); rec.Code != http.StatusUnauthorized {
		t.Errorf("a made-up address: %d", rec.Code)
	}
	// An uploaded voice note must be OGG/Opus, in a dry run too; one that is
	// goes out as a voice note.
	voice := func(name, body string, dry bool) (map[string]any, bool) {
		up := uploadAnswer(t, serveAgent(h, uploadRequest("/mcp/files?name="+name, strings.NewReader(body), map[string]string{"Authorization": "Bearer " + key})))
		args, _ := json.Marshal(map[string]any{"to": testMae, "type": "audio", "url": up["url"], "voice_note": true, "dry_run": dry})
		out := toolsCall(t, h, key, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"send_media_message","arguments":`+string(args)+`}}`)
		result := out["result"].(map[string]any)
		var res map[string]any
		_ = json.Unmarshal([]byte(result["content"].([]any)[0].(map[string]any)["text"].(string)), &res)
		return res, result["isError"] == true
	}
	for _, dry := range []bool{true, false} {
		if res, isErr := voice("voz-flac.ogg", "OggS\x00\x02\x00\x00\x7fFLAC\x01\x00", dry); !isErr || !strings.Contains(fmt.Sprint(res["error"]), "OGG/Opus") {
			t.Errorf("an uploaded Ogg that is not Opus as a voice note (dry_run %v): %v", dry, res)
		}
	}
	if res, isErr := voice("voz.ogg", "OggS\x00\x02\x00\x00OpusHead", false); isErr {
		t.Errorf("an uploaded OGG/Opus voice note: %v", res)
	}
	if log := argsLog(); !strings.Contains(log, "--as audio --ptt") {
		t.Errorf("the uploaded voice note did not go as one:\n%s", log)
	}
}

// A file over WhatsApp's 100 MiB is refused while it streams, and leaves
// nothing behind.
func TestAnUploadOverTheLimitIsRefused(t *testing.T) {
	d := startServerMode(t, true)
	h := d.PublicHandler()
	key, _, _ := public.CreateKey(context.Background(), d.primary.st, "Writer", false, time.Now())
	big := io.LimitReader(zeros{}, 101<<20)
	if rec := serveAgent(h, uploadRequest("/mcp/files", big, map[string]string{"Authorization": "Bearer " + key})); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("101 MiB: %d %s", rec.Code, rec.Body)
	}
	if left, _ := os.ReadDir(filepath.Join(d.cfg.DataDir, "uploads")); len(left) != 0 {
		t.Errorf("a refused upload left %v", left)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// On the local address an upload takes the optional token like /mcp, and
// the file's form name when it comes as a form.
func TestALocalUpload(t *testing.T) {
	d := startServerMode(t, false)
	seedStore(t, d.cfg.StoreDir)
	var body bytes.Buffer
	body.WriteString("--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"nota.pdf\"\r\nContent-Type: text/plain\r\n\r\n%PDF-1.4 hello\r\n--b--\r\n")
	req, _ := http.NewRequest("POST", d.MCPURL()+"/files", bytes.NewReader(body.Bytes()))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var up map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&up)
	if resp.StatusCode != http.StatusCreated || up["name"] != "nota.pdf" || up["mime_type"] != "application/pdf" {
		t.Fatalf("a local upload: %d %v", resp.StatusCode, up)
	}
	port := mustPort(t, d.MCPURL())
	if res, isErr := callTool(t, port, "send_media_message", map[string]any{"to": testMae, "type": "document", "url": up["url"]}); isErr {
		t.Fatalf("the local send: %v", res)
	}
}

// A send that may have gone out without its confirmation is reported as
// uncertain, is not tried again on its own, and keeps the upload for a
// deliberate retry. An upload cut off halfway leaves nothing.
func TestAnUncertainSendOfAnUpload(t *testing.T) {
	d := startServerMode(t, true)
	seedStore(t, d.cfg.StoreDir)
	h := d.PublicHandler()
	key, _, _ := public.CreateKey(context.Background(), d.primary.st, "Writer", false, time.Now())
	up := uploadAnswer(t, serveAgent(h, uploadRequest("/mcp/files?name=a.png", bytes.NewReader([]byte("\x89PNG\r\n\x1a\nxxxx")), map[string]string{"Authorization": "Bearer " + key})))
	_ = os.WriteFile(filepath.Join(d.cfg.StoreDir, "SEND_UNREADABLE"), nil, 0o600)
	res, isErr := sendMediaCall(t, h, key, up["url"].(string), false)
	if !isErr || res["sent"] != "uncertain" {
		t.Fatalf("an unconfirmed send: %v", res)
	}
	b, _ := os.ReadFile(filepath.Join(d.cfg.StoreDir, "args.log"))
	if n := strings.Count(string(b), "send file"); n != 1 {
		t.Errorf("wacli was asked to send %d times", n)
	}
	if res, isErr := sendMediaCall(t, h, key, up["url"].(string), true); isErr {
		t.Errorf("the upload is gone after an uncertain send: %v", res)
	}

	cut := &cutBody{}
	rec := serveAgent(h, uploadRequest("/mcp/files?name=b.bin", cut, map[string]string{"Authorization": "Bearer " + key}))
	if rec.Code == http.StatusCreated {
		t.Fatalf("a cut upload was kept: %s", rec.Body)
	}
	left, _ := os.ReadDir(filepath.Join(d.cfg.DataDir, "uploads"))
	if len(left) != 1 {
		t.Errorf("after a cut upload the folder holds %d uploads, want the one kept", len(left))
	}
}

// cutBody is a client that hangs up after a few kilobytes.
type cutBody struct{ n int }

func (c *cutBody) Read(p []byte) (int, error) {
	if c.n > 8192 {
		return 0, io.ErrUnexpectedEOF
	}
	n := copy(p, bytes.Repeat([]byte{1}, len(p)))
	c.n += n
	return n, nil
}

// With a local token, an upload on the local address needs it, like /mcp.
func TestALocalUploadTakesTheToken(t *testing.T) {
	d := startWithToken(t, localToken)
	for token, want := range map[string]int{"": http.StatusUnauthorized, "wrong": http.StatusUnauthorized, localToken: http.StatusCreated} {
		req, _ := http.NewRequest("POST", d.MCPURL()+"/files?name=a.txt", strings.NewReader("hello"))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var answer map[string]any
		jsonErr := json.NewDecoder(resp.Body).Decode(&answer)
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("token %q: %d, want %d", token, resp.StatusCode, want)
		}
		if want == http.StatusUnauthorized && (jsonErr != nil || answer["error"] == nil) {
			t.Errorf("token %q: the refusal is not {\"error\": …} JSON: %v %v", token, answer, jsonErr)
		}
	}
}

func mustPort(t *testing.T, mcpURL string) int {
	t.Helper()
	u, err := url.Parse(mcpURL)
	if err != nil {
		t.Fatal(err)
	}
	var port int
	for _, c := range u.Port() {
		port = port*10 + int(c-'0')
	}
	return port
}
