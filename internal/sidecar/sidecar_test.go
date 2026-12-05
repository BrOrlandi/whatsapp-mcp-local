package sidecar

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
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/platform"
)

// zipOf is an archive with these files, as package.sh makes for Windows.
func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pin serves the archive and points the manifest (WHATSAPP_MCP_SIDECARS) at
// it for this system, as a new sidecars-N would.
func pin(t *testing.T, archive []byte) Package {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(archive) }))
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(archive)
	pkg := Package{URL: srv.URL + "/sidecars-2/transcription.zip", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(archive)), Accel: "cpu"}
	m := manifest{Version: "sidecars-2", Packages: map[string]Package{key(): pkg}}
	body, _ := json.Marshal(m)
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WHATSAPP_MCP_SIDECARS", path)
	old := hasNVIDIA
	hasNVIDIA = func() bool { return false }
	t.Cleanup(func() { hasNVIDIA = old })
	return pkg
}

// An install from before 1.10 recorded only the URL; one that differs from
// the pinned archive is outdated, and installing replaces it: the new
// programs, the archive's sha256 in the record, and nothing left of the old
// archive (the DLLs of the sidecars-1 Windows build).
func TestInstallReplacesAnOutdatedPackage(t *testing.T) {
	whisper, ffmpeg := platform.ExeName("whisper-cli"), platform.ExeName("ffmpeg")
	pkg := pin(t, zipOf(t, map[string]string{whisper: "new whisper", ffmpeg: "new ffmpeg", "whisper.cpp-LICENSE.txt": "MIT"}))
	data := t.TempDir()
	if Outdated(data) {
		t.Fatal("nothing installed is not outdated")
	}

	dir := Dir(data)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	old := installed{URL: "https://github.com/BrOrlandi/whatsapp-mcp-local/releases/download/sidecars-1/transcription_windows_amd64.zip", Accel: "cpu", Files: map[string]string{}, At: time.Now()}
	for name, body := range map[string]string{whisper: "old whisper", ffmpeg: "old ffmpeg", "ggml-base.dll": "dll", "whisper.dll": "dll"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body))
		old.Files[name] = hex.EncodeToString(sum[:])
	}
	raw, _ := json.Marshal(old)
	if err := os.WriteFile(recordPath(data), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if !Outdated(data) {
		t.Fatal("a package from another release is not outdated")
	}

	if err := Install(context.Background(), data, pkg, nil); err != nil {
		t.Fatal(err)
	}
	if Outdated(data) {
		t.Error("still outdated after installing the pinned package")
	}
	rec, err := readRecord(data)
	if err != nil || rec.SHA256 != pkg.SHA256 || rec.URL != pkg.URL {
		t.Errorf("record %+v, %v", rec, err)
	}
	for _, gone := range []string{"ggml-base.dll", "whisper.dll"} {
		if _, err := os.Stat(filepath.Join(dir, gone)); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", gone, err)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dir, whisper)); string(b) != "new whisper" {
		t.Errorf("whisper-cli is %q", b)
	}
	if _, err := Installed(data); err != nil {
		t.Errorf("Installed: %v", err)
	}

	// The record has the archive's sha256 now: the same archive at another
	// address (a mirror) is not outdated, another archive is.
	rec.URL = "https://example.com/elsewhere.zip"
	raw, _ = json.Marshal(rec)
	_ = os.WriteFile(recordPath(data), raw, 0o644)
	if Outdated(data) {
		t.Error("the same archive by sha256 is outdated")
	}
	rec.SHA256 = "00"
	raw, _ = json.Marshal(rec)
	_ = os.WriteFile(recordPath(data), raw, 0o644)
	if !Outdated(data) {
		t.Error("another archive by sha256 is not outdated")
	}
}
