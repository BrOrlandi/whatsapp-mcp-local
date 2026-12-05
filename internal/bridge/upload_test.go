package bridge

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLocalPaths(t *testing.T) {
	home, _ := os.UserHomeDir()
	abs := filepath.Join(home, "a.png")
	cases := map[string]string{"https://example.com/a.png": "", "upload:abc": "", "a.png": "", "~/a.png": abs, "~x/a.png": ""}
	if runtime.GOOS != "windows" {
		cases["/tmp/a b.png"] = "/tmp/a b.png"
		cases["file:///tmp/x.pdf"] = "/tmp/x.pdf"
	}
	for src, want := range cases {
		got, ok := localPath(src)
		if ok != (want != "") || got != want {
			t.Errorf("%q: %q %v, want %q", src, got, ok, want)
		}
	}
}

// Without UploadFiles (the bridge to the app on this computer, which reads
// paths itself), a path goes through as it is.
func TestTheLocalBridgeLeavesPathsAlone(t *testing.T) {
	var got []byte
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/mcp" {
			t.Errorf("asked %s", r.URL.Path)
		}
		got, _ = io.ReadAll(r.Body)
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
	}))
	defer daemon.Close()
	line := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"send_media_message","arguments":{"to":"x","type":"image","url":"/tmp/a.png"}}}`
	var out bytes.Buffer
	if err := Run(context.Background(), Options{URL: func() string { return daemon.URL + "/mcp" }}, strings.NewReader(line+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	if string(got) != line {
		t.Errorf("forwarded %s", got)
	}
}
