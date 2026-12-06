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

// pinCPUAndCUDA serves a CPU archive whose whisper-cli starts and a CUDA one
// that behaves as cuda says (ok: it starts and its GPU backend finds a
// device; nogpu: it starts without one; 1: it does not start), pins both (CUDA as windows' "/cuda" entry
// for this system), and sets what the computer has. It returns their URLs.
func pinCPUAndCUDA(t *testing.T, cuda string, nvidia, vcRuntime bool) (cpuURL, cudaURL string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake programs are shell scripts")
	}
	archive := func(whisper string) []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for name, body := range map[string]string{"whisper-cli": whisper, "ffmpeg": "#!/bin/sh\n"} {
			w, _ := zw.Create(name)
			_, _ = w.Write([]byte(body))
		}
		_ = zw.Close()
		return buf.Bytes()
	}
	files := map[string][]byte{
		"/sidecars-2/cpu.zip":  archive("#!/bin/sh\necho cpu\n"),
		"/sidecars-1/cuda.zip": archive(fakeCUDA(cuda)),
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(files[r.URL.Path]) }))
	t.Cleanup(srv.Close)
	entry := func(path, accel string) map[string]any {
		sum := sha256.Sum256(files[path])
		return map[string]any{"url": srv.URL + path, "sha256": hex.EncodeToString(sum[:]), "size": len(files[path]), "accel": accel}
	}
	key := runtime.GOOS + "/" + runtime.GOARCH
	if runtime.GOOS == "darwin" {
		key = "darwin/universal"
	}
	body, _ := json.Marshal(map[string]any{"version": "sidecars-2", "packages": map[string]any{
		key: entry("/sidecars-2/cpu.zip", "cpu"), key + "/cuda": entry("/sidecars-1/cuda.zip", "cuda")}})
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WHATSAPP_MCP_SIDECARS", path)
	n, r := sidecar.HasNVIDIA, sidecar.HasVCRuntime
	sidecar.HasNVIDIA = func() bool { return nvidia }
	sidecar.HasVCRuntime = func() bool { return vcRuntime }
	t.Cleanup(func() { sidecar.HasNVIDIA, sidecar.HasVCRuntime = n, r })
	on := selfTestOn
	selfTestOn = true
	t.Cleanup(func() { selfTestOn = on })
	// Only what is installed here counts, not a whisper-cli on the PATH.
	tools := systemTools
	systemTools = func() sidecar.Tools { return sidecar.Tools{} }
	t.Cleanup(func() { systemTools = tools })
	return srv.URL + "/sidecars-2/cpu.zip", srv.URL + "/sidecars-1/cuda.zip"
}

// fakeCUDA is the CUDA whisper-cli: what ggml prints when it loads its
// backends, before the arguments are read.
func fakeCUDA(mode string) string {
	switch mode {
	case "ok":
		return "#!/bin/sh\necho 'ggml_cuda_init: found 1 CUDA devices (Total VRAM: 8191 MiB):' >&2\necho usage >&2\n"
	case "nogpu":
		return "#!/bin/sh\necho 'load_backend: loaded CPU backend from ggml-cpu.dll' >&2\necho usage >&2\n"
	}
	return "#!/bin/sh\nexit " + mode + "\n"
}

// installedURL is the archive the programs in bin/ came from.
func installedURL(t *testing.T, data string) string {
	t.Helper()
	raw, _ := os.ReadFile(filepath.Join(sidecar.Dir(data), "manifest.json"))
	var rec struct {
		URL string `json:"url"`
	}
	_ = json.Unmarshal(raw, &rec)
	return rec.URL
}

// A first install with an NVIDIA card takes the CUDA engine; when it does
// not start (the Visual C++ runtime is missing after all), the install moves
// to the CPU one at once instead of stopping.
func TestInstallFallsBackFromCUDAThatDoesNotStart(t *testing.T) {
	cpu, _ := pinCPUAndCUDA(t, "1", true, true)
	modelServer(t)
	e := engine(t, true)
	if err := e.installAll(context.Background()); err != nil {
		t.Fatalf("install: %v", err)
	}
	if got := installedURL(t, e.data); got != cpu {
		t.Errorf("installed %s, want the CPU archive", got)
	}
	if st := e.Status(); !st.Ready || st.Accel != "cpu" {
		t.Errorf("status %+v", st)
	}
}

// With the card and the runtime, a first install takes CUDA, and it stays.
func TestInstallTakesCUDAThatStarts(t *testing.T) {
	_, cuda := pinCPUAndCUDA(t, "ok", true, true)
	e := engine(t, true)
	if err := e.installAll(context.Background()); err != nil {
		t.Fatalf("install: %v", err)
	}
	if got := installedURL(t, e.data); got != cuda {
		t.Errorf("installed %s, want CUDA", got)
	}
}

// What an update does to an install, by what it is and what the computer
// has: a working CUDA install stays CUDA; a CUDA one that no longer starts,
// or whose runtime is gone, moves to the CPU archive; the CPU one of
// sidecars-1 moves to the new CPU archive, never to CUDA.
func TestUpgradeAndCUDA(t *testing.T) {
	for _, c := range []struct {
		name              string
		cuda              string
		nvidia, vcRuntime bool
		installed         string // cuda, or old-cpu
		want              string // cuda or cpu
	}{
		{"working CUDA stays", "ok", true, true, "cuda", "cuda"},
		{"CUDA that does not start moves to CPU", "1", true, true, "cuda", "cpu"},
		{"CUDA without its GPU backend moves to CPU", "nogpu", true, true, "cuda", "cpu"},
		{"CUDA without the runtime moves to CPU", "ok", true, false, "cuda", "cpu"},
		{"old CPU moves to new CPU, not CUDA", "ok", true, true, "old-cpu", "cpu"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cpu, cuda := pinCPUAndCUDA(t, c.cuda, c.nvidia, c.vcRuntime)
			hits := modelServer(t)
			e := engine(t, false)
			switch c.installed {
			case "cuda":
				installedAs(t, e.data, cuda, "cuda", fakeCUDA(c.cuda))
			default:
				installedAs(t, e.data, "https://github.com/BrOrlandi/whatsapp-mcp-local/releases/download/sidecars-1/transcription_windows_amd64.zip", "cpu", "#!/bin/sh\nexit 1\n")
			}
			if e.UpgradeIfOutdated() {
				if st := waitInstall(t, e); st.State != "done" {
					t.Fatalf("upgrade: %+v", st)
				}
			}
			want := map[string]string{"cuda": cuda, "cpu": cpu}[c.want]
			if got := installedURL(t, e.data); got != want {
				t.Errorf("installed %s, want %s", got, want)
			}
			if hits.Load() != 0 {
				t.Errorf("the model was requested")
			}
			if st := e.Status(); st.Unavailable != "" {
				t.Errorf("after: %+v", st)
			}
		})
	}
}

// installedAs puts programs in bin/ as an install of url with this accel
// left them, whisper-cli being the script whisper, with a record of the
// address only, as before 1.10 for sidecars-1.
func installedAs(t *testing.T, data, url, accel, whisper string) {
	t.Helper()
	dir := sidecar.Dir(data)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for name, body := range map[string]string{"whisper-cli": whisper, "ffmpeg": "#!/bin/sh\n", "ggml.dll": "old"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body))
		files[name] = hex.EncodeToString(sum[:])
	}
	rec, _ := json.Marshal(map[string]any{"url": url, "accel": accel, "files": files, "installed_at": time.Now()})
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), rec, 0o644); err != nil {
		t.Fatal(err)
	}
}
