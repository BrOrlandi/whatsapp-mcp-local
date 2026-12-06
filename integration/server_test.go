//go:build integration_server

// The server mode end to end, on this computer, with Docker and no WhatsApp
// account: the image up through compose.yml (the "proxy you already run"
// option, its public listener on this computer's loopback), then what a
// person and an agent do through the public address: sign in, make a key, the
// OAuth login, tool calls, a file uploaded and drafted, and the data surviving
// a restart. wacli is the
// real one in the image, not paired: whatsapp_status answers all the same.
//
//	go test -tags integration_server -count=1 -v ./integration/
//
// It builds the image from this checkout unless WMCP_SERVER_IMAGE names one
// already built (repository:tag). Its own build tag keeps it out of the
// suite against the test Mac (-tags integration).
package integration

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

const srvOrigin = "https://wa.example.com"

type srvStack struct {
	t        *testing.T
	dir      string
	base     string // where the test reaches the public listener
	password string
	client   *http.Client
}

func srvRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func srvRun(t *testing.T, dir string, stdin []byte, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out)
}

func srvFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// srvUp starts the stack in a folder of its own, as install-docker.sh leaves
// it for a proxy you already run.
func srvUp(t *testing.T) *srvStack {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("Docker is not installed")
	}
	repo := srvRepo(t)
	image := os.Getenv("WMCP_SERVER_IMAGE")
	if image == "" {
		image = strings.TrimSpace(srvRun(t, repo, nil, "scripts/image-name.sh")) + ":integration"
		t.Logf("building %s", image)
		srvRun(t, repo, nil, "docker", "build", "-q", "-f", "build/docker/Dockerfile", "--build-arg", "VERSION=integration", "-t", image, ".")
	}
	name, tag, _ := strings.Cut(image, ":")
	dir := t.TempDir()
	compose, err := os.ReadFile(filepath.Join(repo, "compose.yml"))
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "compose.yml"), compose, 0o644)
	_ = os.WriteFile(filepath.Join(dir, "compose.override.yml"), []byte(`services:
  whatsapp-mcp:
    ports:
      - 127.0.0.1:${WHATSAPP_MCP_PUBLIC_PORT}:47822
`), 0o644)
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	password := hex.EncodeToString(b)
	hash := strings.TrimSpace(srvRun(t, dir, []byte(password+"\n"), "docker", "run", "--rm", "-i", image, "password", "hash"))
	port := srvFreePort(t)
	// A subnet of its own, so it does not meet another stack's.
	n := 200 + port%50
	project := "wamcp-it-" + strconv.Itoa(port)
	env := fmt.Sprintf("COMPOSE_PROJECT_NAME=%s\nCOMPOSE_PROFILES=\nWHATSAPP_MCP_IMAGE=%s\nWHATSAPP_MCP_VERSION=%s\n"+
		"WHATSAPP_MCP_PUBLIC_URL=%s\nWHATSAPP_MCP_PANEL_PASSWORD_HASH='%s'\nWHATSAPP_MCP_TRUSTED_PROXY=172.30.%d.1\n"+
		"WHATSAPP_MCP_SUBNET=172.30.%d.0/24\nWHATSAPP_MCP_GATEWAY=172.30.%d.1\nWHATSAPP_MCP_PUBLIC_PORT=%d\n",
		project, name, tag, srvOrigin, hash, n, n, n, port)
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &srvStack{t: t, dir: dir, base: "http://127.0.0.1:" + strconv.Itoa(port), password: password,
		client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	t.Cleanup(func() {
		out, _ := exec.Command("docker", "compose", "--project-directory", dir, "down", "-v").CombinedOutput()
		t.Logf("down: %s", strings.TrimSpace(lastLine(string(out))))
	})
	s.up()
	return s
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

func (s *srvStack) up() {
	s.t.Helper()
	srvRun(s.t, s.dir, nil, "docker", "compose", "up", "-d")
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		if strings.TrimSpace(srvRun(s.t, s.dir, nil, "docker", "compose", "ps", "--format", "{{.Health}}", "whatsapp-mcp")) == "healthy" {
			return
		}
		time.Sleep(time.Second)
	}
	s.t.Fatalf("the container never became healthy:\n%s", srvRun(s.t, s.dir, nil, "docker", "compose", "logs", "whatsapp-mcp"))
}

// do sends a request as the proxy in front would forward it.
func (s *srvStack) do(method, path string, body string, header map[string]string) (*http.Response, string) {
	s.t.Helper()
	req, _ := http.NewRequest(method, s.base+path, strings.NewReader(body))
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Host = "wa.example.com"
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func (s *srvStack) tool(credential, name string) map[string]any {
	s.t.Helper()
	resp, body := s.do("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":{}}}`,
		map[string]string{"Authorization": "Bearer " + credential, "Content-Type": "application/json"})
	var out struct {
		Result map[string]any `json:"result"`
	}
	if resp.StatusCode != 200 || json.Unmarshal([]byte(body), &out) != nil || out.Result == nil {
		s.t.Fatalf("%s: %d %.300s", name, resp.StatusCode, body)
	}
	return out.Result
}

// call is a tool call with arguments; it returns the answer's JSON text and
// whether it is an error.
func (s *srvStack) call(credential, name string, args map[string]any) (map[string]any, bool) {
	s.t.Helper()
	a, _ := json.Marshal(args)
	resp, body := s.do("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":`+string(a)+`}}`,
		map[string]string{"Authorization": "Bearer " + credential, "Content-Type": "application/json"})
	var out struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if resp.StatusCode != 200 || json.Unmarshal([]byte(body), &out) != nil || len(out.Result.Content) == 0 {
		s.t.Fatalf("%s: %d %.300s", name, resp.StatusCode, body)
	}
	var res map[string]any
	_ = json.Unmarshal([]byte(out.Result.Content[0].Text), &res)
	return res, out.Result.IsError
}

// upload posts a file to path, with a credential or none.
func (s *srvStack) upload(path, credential string, file []byte) (int, map[string]any) {
	s.t.Helper()
	req, _ := http.NewRequest("POST", s.base+path, bytes.NewReader(file))
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Host = "wa.example.com"
	if credential != "" {
		req.Header.Set("Authorization", "Bearer "+credential)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

// login goes through the OAuth flow as a client registered under name, the
// panel's password typed on the consent page, and is the access token.
func (s *srvStack) login(t *testing.T, name, access string) string {
	t.Helper()
	const redirect = "https://client.example.com/callback"
	resp, body := s.do("POST", "/oauth/register", `{"client_name":"`+name+`","redirect_uris":["`+redirect+`"]}`, map[string]string{"Content-Type": "application/json"})
	var reg struct {
		ClientID string `json:"client_id"`
	}
	if resp.StatusCode != http.StatusCreated || json.Unmarshal([]byte(body), &reg) != nil {
		t.Fatalf("registration: %d %s", resp.StatusCode, body)
	}
	verifier := strings.Repeat("v", 64)
	sum := sha256.Sum256([]byte(verifier))
	form := url.Values{"response_type": {"code"}, "client_id": {reg.ClientID}, "redirect_uri": {redirect}, "state": {"s"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
		"resource": {srvOrigin + "/mcp"}}
	// The consent's first step asks only for the password; the right
	// one signs the browser in and comes back to the same request.
	if resp, body := s.do("GET", "/oauth/authorize?"+form.Encode(), "", nil); resp.StatusCode != 200 ||
		!strings.Contains(body, `name="step" value="password"`) || strings.Contains(body, `name="access"`) {
		t.Fatalf("the consent's first step: %d %.300s", resp.StatusCode, body)
	}
	step := url.Values{"step": {"password"}, "password": {s.password}}
	for k, v := range form {
		step[k] = v
	}
	resp, _ = s.do("POST", "/oauth/authorize", step.Encode(), map[string]string{"Origin": srvOrigin, "Content-Type": "application/x-www-form-urlencoded"})
	var session string
	for _, c := range resp.Cookies() {
		if c.Name == "whatsapp_mcp_session" {
			session = c.Name + "=" + c.Value
		}
	}
	if resp.StatusCode != http.StatusSeeOther || session == "" || !strings.HasPrefix(resp.Header.Get("Location"), "/oauth/authorize?") {
		t.Fatalf("the consent's password: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	// The second step, with that session: the choices, and the code.
	if resp, body := s.do("GET", resp.Header.Get("Location"), "", map[string]string{"Cookie": session}); resp.StatusCode != 200 ||
		!strings.Contains(body, `name="access"`) || strings.Contains(body, `type="password"`) {
		t.Fatalf("the consent's second step: %d %.300s", resp.StatusCode, body)
	}
	form.Set("access", access)
	form.Set("decision", "allow")
	resp, _ = s.do("POST", "/oauth/authorize", form.Encode(), map[string]string{"Origin": srvOrigin, "Content-Type": "application/x-www-form-urlencoded", "Cookie": session})
	loc, _ := url.Parse(resp.Header.Get("Location"))
	if loc == nil || loc.Query().Get("code") == "" || loc.Query().Get("iss") != srvOrigin {
		t.Fatalf("consent: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	ex := url.Values{"grant_type": {"authorization_code"}, "code": {loc.Query().Get("code")}, "client_id": {reg.ClientID},
		"redirect_uri": {redirect}, "code_verifier": {verifier}, "resource": {srvOrigin + "/mcp"}}
	resp, body = s.do("POST", "/oauth/token", ex.Encode(), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if resp.StatusCode != 200 || json.Unmarshal([]byte(body), &tok) != nil || tok.AccessToken == "" {
		t.Fatalf("token: %d %s", resp.StatusCode, body)
	}
	return tok.AccessToken
}

func TestServerMode(t *testing.T) {
	s := srvUp(t)
	var cookie, key string

	t.Run("the panel asks for the password", func(t *testing.T) {
		resp, _ := s.do("GET", "/status", "", nil)
		if resp.StatusCode != http.StatusSeeOther || !strings.HasPrefix(resp.Header.Get("Location"), "/entrar") {
			t.Fatalf("%d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		form := url.Values{"password": {"wrong password!"}}.Encode()
		if resp, _ := s.do("POST", "/entrar", form, map[string]string{"Origin": srvOrigin, "Content-Type": "application/x-www-form-urlencoded"}); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("a wrong password: %d", resp.StatusCode)
		}
	})

	t.Run("sign-in", func(t *testing.T) {
		form := url.Values{"password": {s.password}, "next": {"/conexoes"}}.Encode()
		resp, _ := s.do("POST", "/entrar", form, map[string]string{"Origin": srvOrigin, "Content-Type": "application/x-www-form-urlencoded"})
		for _, c := range resp.Cookies() {
			if c.Name == "whatsapp_mcp_session" && c.Secure && c.HttpOnly {
				cookie = c.Name + "=" + c.Value
			}
		}
		if resp.StatusCode != http.StatusSeeOther || cookie == "" {
			t.Fatalf("%d, cookie %v", resp.StatusCode, cookie != "")
		}
	})

	t.Run("Configurações shows the version and the addresses", func(t *testing.T) {
		resp, body := s.do("GET", "/configuracoes", "", map[string]string{"Cookie": cookie})
		if resp.StatusCode != 200 {
			t.Fatalf("/configuracoes: %d", resp.StatusCode)
		}
		for _, want := range []string{`id="atualizacoes"`, "docker compose pull", `id="enderecos"`, srvOrigin, "http://whatsapp-mcp:47822"} {
			if !strings.Contains(body, want) {
				t.Errorf("Configurações lacks %q", want)
			}
		}
		for _, unwanted := range []string{"data-update-install", `id="dados"`, "/configuracoes/porta"} {
			if strings.Contains(body, unwanted) {
				t.Errorf("Configurações on a server shows %q", unwanted)
			}
		}
		if resp, body := s.do("GET", "/api/atualizacao", "", map[string]string{"Cookie": cookie}); resp.StatusCode != 200 || !strings.Contains(body, `"state"`) {
			t.Errorf("/api/atualizacao signed in: %d %s", resp.StatusCode, body)
		}
		if resp, _ := s.do("GET", "/api/atualizacao", "", nil); resp.StatusCode == 200 {
			t.Error("/api/atualizacao answers without a session")
		}
	})

	t.Run("a key from the Conexões page", func(t *testing.T) {
		resp, body := s.do("POST", "/conexoes/chaves", url.Values{"name": {"integration"}}.Encode(), map[string]string{
			"Origin": srvOrigin, "Sec-Fetch-Site": "same-origin", "Cookie": cookie, "Content-Type": "application/x-www-form-urlencoded"})
		key = regexp.MustCompile(`wamcp_key_[A-Za-z0-9_-]{43}`).FindString(body)
		if resp.StatusCode != 200 || key == "" {
			t.Fatalf("%d, key %v", resp.StatusCode, key != "")
		}
	})

	t.Run("a tool call with the key", func(t *testing.T) {
		if resp, _ := s.do("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, map[string]string{"Content-Type": "application/json"}); resp.StatusCode != http.StatusUnauthorized ||
			!strings.Contains(resp.Header.Get("WWW-Authenticate"), "resource_metadata=") {
			t.Fatalf("/mcp without a credential: %d", resp.StatusCode)
		}
		res := s.tool(key, "whatsapp_status")
		text := res["content"].([]any)[0].(map[string]any)["text"].(string)
		if res["isError"] == true || !strings.Contains(text, srvOrigin+"/mcp") {
			t.Fatalf("whatsapp_status: %.300s", text)
		}
	})

	var uploaded string
	t.Run("a file uploaded with the key, then sent by reference", func(t *testing.T) {
		// Larger than the public address's 2 MiB bound for other bodies.
		png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 3<<20)...)
		if code, _ := s.upload("/mcp/files", "", png); code != http.StatusUnauthorized {
			t.Fatalf("an upload without a credential: %d", code)
		}
		code, up := s.upload("/mcp/files?name=foto", key, png)
		uploaded, _ = up["url"].(string)
		if code != http.StatusCreated || !strings.HasPrefix(uploaded, "upload:") || up["mime_type"] != "image/png" || up["bytes"] != float64(len(png)) {
			t.Fatalf("the upload: %d %v", code, up)
		}
		res, isErr := s.call(key, "send_media_message", map[string]any{"to": "+55 11 90000-0001", "type": "image", "url": uploaded, "dry_run": true})
		draft, _ := res["draft"].(map[string]any)
		if isErr || draft["bytes"] != float64(len(png)) || draft["file"] != "foto.png" {
			t.Fatalf("the draft of the upload: %v", res)
		}
		// Media the content sniffer does not know (a QuickTime video, an MP3
		// without tags) still goes as what it is, on a server with no system
		// table of types; a PDF does not go as a picture.
		for _, c := range []struct {
			name, as string
			body     []byte
			ok       bool
		}{
			{"clip.mov", "video", append([]byte("\x00\x00\x00\x14ftypqt  "), bytes.Repeat([]byte{0}, 64)...), true},
			{"a.mp3", "audio", append([]byte("\xff\xfb\x90\x44"), bytes.Repeat([]byte{0}, 64)...), true},
			{"x.pdf", "image", []byte("%PDF-1.4 not a picture"), false},
		} {
			code, up := s.upload("/mcp/files?name="+c.name, key, c.body)
			if code != http.StatusCreated {
				t.Fatalf("%s: %d %v", c.name, code, up)
			}
			res, isErr := s.call(key, "send_media_message", map[string]any{"to": "+55 11 90000-0001", "type": c.as, "url": up["url"], "dry_run": true})
			if isErr == c.ok {
				t.Errorf("%s as %s: %v", c.name, c.as, res)
			}
		}
		// A path on the agent's computer: a one-time address to upload it.
		res, isErr = s.call(key, "send_media_message", map[string]any{"to": "+55 11 90000-0001", "type": "document", "url": "/home/ana/nota.pdf"})
		cmd, _ := res["upload"].(string)
		address := regexp.MustCompile(srvOrigin + `(/mcp/files/[0-9a-f]{48})`).FindStringSubmatch(cmd)
		if isErr || address == nil {
			t.Fatalf("a path from outside: %v", res)
		}
		if code, up := s.upload(address[1], "", []byte("%PDF-1.4 integration")); code != http.StatusCreated || up["name"] != "nota.pdf" || up["mime_type"] != "application/pdf" {
			t.Fatalf("the upload by address: %d %v", code, up)
		}
		if code, _ := s.upload(address[1], "", []byte("again")); code != http.StatusUnauthorized {
			t.Fatalf("the address used twice: %d", code)
		}

		// A slow upload outlasts the 30 seconds other requests get to arrive.
		pr, pw := io.Pipe()
		go func() {
			_, _ = pw.Write([]byte("%PDF-1.4 "))
			for i := 0; i < 8; i++ {
				time.Sleep(5 * time.Second)
				_, _ = pw.Write(bytes.Repeat([]byte("x"), 1024))
			}
			pw.Close()
		}()
		req, _ := http.NewRequest("POST", s.base+"/mcp/files?name=lento.pdf", pr)
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("Authorization", "Bearer "+key)
		req.Host = "wa.example.com"
		resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
		if err != nil {
			t.Fatalf("a slow upload: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("a slow upload: %d", resp.StatusCode)
		}
	})

	t.Run("the OAuth login and a tool call with its token", func(t *testing.T) {
		token := s.login(t, "Integration", "read")
		if res := s.tool(token, "whatsapp_status"); res["isError"] == true {
			t.Fatalf("whatsapp_status: %v", res)
		}
		// Read-only: a send is refused, and so is an upload.
		res := s.tool(token, "send_text_message")
		if b, _ := json.Marshal(res); res["isError"] != true || !strings.Contains(string(b), "not allowed for this connection") {
			t.Fatalf("a send with a read-only login: %s", b)
		}
		if code, _ := s.upload("/mcp/files", token, []byte("x")); code != http.StatusForbidden {
			t.Fatalf("an upload with a read-only login: %d", code)
		}
	})

	t.Run("the connect flow's wait sees a login by its first request", func(t *testing.T) {
		// The page opened after the earlier steps' logins were last used
		// (the wait counts whole seconds), and before the tool signed in.
		// The tool registers under its product's name, which no initialize
		// name starts with, and asks only for the tools list.
		time.Sleep(1100 * time.Millisecond)
		since := strconv.FormatInt(time.Now().Unix(), 10)
		wait := func(tool string) (bool, string) {
			resp, body := s.do("GET", "/api/wait?tool="+tool+"&since="+since, "", map[string]string{"Cookie": cookie})
			var w struct {
				Connected bool   `json:"connected"`
				ID        string `json:"id"`
			}
			if resp.StatusCode != 200 || json.Unmarshal([]byte(body), &w) != nil {
				t.Fatalf("/api/wait: %d %s", resp.StatusCode, body)
			}
			return w.Connected, w.ID
		}
		if ok, _ := wait("antigravity"); ok {
			t.Fatal("the wait ended before the tool came")
		}
		token := s.login(t, "Google Antigravity", "full")
		if ok, _ := wait("antigravity"); ok {
			t.Fatal("the wait ended on the sign-in alone, before any request")
		}
		resp, _ := s.do("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
			map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "Authorization": "Bearer " + token})
		if resp.StatusCode != 200 {
			t.Fatalf("tools/list: %d", resp.StatusCode)
		}
		ok, id := wait("antigravity")
		if !ok || !strings.HasPrefix(id, "login:") {
			t.Fatalf("the wait did not see the login: %v %q", ok, id)
		}
		// Any new connection used with the page open counts, whatever tool.
		if ok, _ := wait("claude-code"); !ok {
			t.Error("a new login did not end another flow's wait")
		}
		if resp, _ := s.do("GET", "/api/wait?tool=antigravity&since="+since, "", nil); resp.StatusCode == 200 {
			t.Error("/api/wait answers without a session")
		}
	})

	t.Run("a key's level changed and cut in Suas conexões", func(t *testing.T) {
		form := map[string]string{"Origin": srvOrigin, "Sec-Fetch-Site": "same-origin", "Cookie": cookie, "Content-Type": "application/x-www-form-urlencoded"}
		_, body := s.do("POST", "/conexoes/chaves", url.Values{"name": {"nivel"}, "access": {"read"}}.Encode(), form)
		other := regexp.MustCompile(`wamcp_key_[A-Za-z0-9_-]{43}`).FindString(body)
		var listed struct {
			Keys []struct{ ID, Name string } `json:"keys"`
		}
		out := srvRun(t, s.dir, nil, "docker", "compose", "exec", "-T", "whatsapp-mcp", "whatsapp-mcp", "apikey", "list", "--json")
		_ = json.Unmarshal([]byte(out), &listed)
		id := ""
		for _, k := range listed.Keys {
			if k.Name == "nivel" {
				id = k.ID
			}
		}
		if other == "" || id == "" {
			t.Fatalf("the key: %v, id %q (%s)", other != "", id, out)
		}
		refused := func() bool {
			b, _ := json.Marshal(s.tool(other, "send_text_message"))
			return strings.Contains(string(b), "not allowed for this connection")
		}
		if !refused() {
			t.Fatal("a Só leitura key sends")
		}
		if resp, _ := s.do("POST", "/conexoes/salvar", url.Values{"client": {"key:" + id}, "name": {"Nível"}, "access": {"full"}}.Encode(), form); resp.StatusCode != http.StatusSeeOther || strings.Contains(resp.Header.Get("Location"), "erro") {
			t.Fatalf("saving: %d %q", resp.StatusCode, resp.Header.Get("Location"))
		}
		if refused() {
			t.Fatal("a key made Completo is still refused, without reconnecting")
		}
		s.do("POST", "/conexoes/remover", url.Values{"client": {"key:" + id}}.Encode(), form)
		if resp, _ := s.do("POST", "/mcp", `{"jsonrpc":"2.0","id":1,"method":"ping"}`, map[string]string{"Authorization": "Bearer " + other, "Content-Type": "application/json"}); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("a cut key: %d", resp.StatusCode)
		}
	})

	t.Run("the data survives a restart", func(t *testing.T) {
		srvRun(t, s.dir, nil, "docker", "compose", "down")
		s.up()
		if res := s.tool(key, "whatsapp_status"); res["isError"] == true {
			t.Fatalf("the key after down and up: %v", res)
		}
		// Uploads do not survive it.
		if uploaded != "" {
			if res, isErr := s.call(key, "send_media_message", map[string]any{"to": "+55 11 90000-0001", "type": "image", "url": uploaded, "dry_run": true}); !isErr {
				t.Fatalf("an upload after a restart: %v", res)
			}
		}
	})
}
