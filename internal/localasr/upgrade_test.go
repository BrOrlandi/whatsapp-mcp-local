package localasr

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/sidecar"
)

// pinnedPackage serves an archive with a whisper-cli whose -h works and
// pins it for this system through WHATSAPP_MCP_SIDECARS, as a new
// sidecars-N does; it returns the archive's URL.
func pinnedPackage(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake programs are shell scripts")
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{"whisper-cli": "#!/bin/sh\necho new\n", "ffmpeg": "#!/bin/sh\n"} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	archive := buf.Bytes()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(archive) }))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(archive)
	url := srv.URL + "/sidecars-2/transcription.zip"
	key := runtime.GOOS + "/" + runtime.GOARCH
	if runtime.GOOS == "darwin" {
		key = "darwin/universal"
	}
	m := map[string]any{"version": "sidecars-2", "packages": map[string]any{key: map[string]any{"url": url, "sha256": hex.EncodeToString(sum[:]), "size": len(archive), "accel": "cpu"}}}
	body, _ := json.Marshal(m)
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WHATSAPP_MCP_SIDECARS", path)
	return url
}

// installedFrom puts programs in bin/ as an install from url left them, with
// whisper-cli's -h exiting with exit.
func installedFrom(t *testing.T, data, url, exit string) {
	t.Helper()
	dir := sidecar.Dir(data)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for name, body := range map[string]string{"whisper-cli": "#!/bin/sh\nexit " + exit + "\n", "ffmpeg": "#!/bin/sh\n", "ggml.dll": "old"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body))
		files[name] = hex.EncodeToString(sum[:])
	}
	rec, _ := json.Marshal(map[string]any{"url": url, "accel": "cpu", "files": files, "installed_at": time.Now()})
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), rec, 0o644); err != nil {
		t.Fatal(err)
	}
}

func waitInstall(t *testing.T, e *Engine) Install {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if st := e.Status().Install; st.State != "running" {
			return st
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the install did not end")
	return Install{}
}

// After an update that pins a new sidecars-N, the app replaces the
// programs by itself, without fetching a model nobody asked for; with the
// pinned ones in place there is nothing to do.
func TestUpgradeReplacesProgramsFromAnotherRelease(t *testing.T) {
	pinnedPackage(t)
	hits := modelServer(t)
	e := engine(t, false)
	if e.UpgradeIfOutdated() {
		t.Fatal("upgraded with nothing installed")
	}
	installedFrom(t, e.data, "https://github.com/BrOrlandi/whatsapp-mcp-local/releases/download/sidecars-1/transcription.zip", "0")
	if !e.Outdated() || !e.UpgradeIfOutdated() {
		t.Fatal("did not upgrade programs from sidecars-1")
	}
	if st := waitInstall(t, e); st.State != "done" {
		t.Fatalf("upgrade: %+v", st)
	}
	if e.Outdated() {
		t.Error("still outdated")
	}
	if b, _ := os.ReadFile(filepath.Join(sidecar.Dir(e.data), "whisper-cli")); string(b) != "#!/bin/sh\necho new\n" {
		t.Errorf("whisper-cli is %q", b)
	}
	if _, err := os.Stat(filepath.Join(sidecar.Dir(e.data), "ggml.dll")); !os.IsNotExist(err) {
		t.Errorf("the old library is still there: %v", err)
	}
	if hits.Load() != 0 {
		t.Errorf("the model was requested %d times", hits.Load())
	}
	if e.UpgradeIfOutdated() {
		t.Error("upgraded the pinned programs again")
	}
}

// Programs of ours that do not start here are fetched again when the
// person installs, even from the pinned release (a damaged copy); before
// 1.10 installing again kept them.
func TestInstallAgainReplacesProgramsThatDoNotStart(t *testing.T) {
	url := pinnedPackage(t)
	on := selfTestOn
	selfTestOn = true
	t.Cleanup(func() { selfTestOn = on })
	e := engine(t, true)
	installedFrom(t, e.data, url, "1")
	if st := e.Status(); st.Unavailable == "" || e.Outdated() {
		t.Fatalf("before: %+v, outdated %v", st, e.Outdated())
	}
	if err := e.installAll(context.Background()); err != nil {
		t.Fatalf("install: %v", err)
	}
	if st := e.Status(); !st.Ready || st.Unavailable != "" {
		t.Errorf("after: %+v", st)
	}
}
