package localasr

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/platform"
	"github.com/BrOrlandi/whatsapp-mcp-local/internal/sidecar"
)

// Why the engine is installed but cannot run here (Status.Unavailable).
const (
	// UnavailableWindowsRuntime: Windows could not load a library the engine
	// needs (exit 0xC0000135). The sidecars-1 package used whisper.cpp's
	// official build, which needs the Microsoft Visual C++ runtime; from
	// sidecars-2 the engine is one static program, and installing again
	// replaces the old one.
	UnavailableWindowsRuntime = "windows-runtime"
	// UnavailableEngine: the engine did not start for another reason.
	UnavailableEngine = "engine-failed"
	// UnavailableCUDA: the CUDA engine starts, but its GPU backend does not
	// (ggml-cuda.dll missing, a driver too old for it, no device): it would
	// run on the processor with the threads meant to feed a GPU. ggml loads
	// the backends before reading the arguments, so whisper-cli -h already
	// says whether CUDA came up ("ggml_cuda_init: found N CUDA devices").
	UnavailableCUDA = "cuda-backend"
)

// cudaFound is what ggml prints when the CUDA backend found a device.
var cudaFound = regexp.MustCompile(`ggml_cuda_init: found [1-9][0-9]* CUDA devices`)

// ErrUnavailable means the engine is installed but cannot run on this
// computer; errors.Is finds it in what Transcribe and the install return.
var ErrUnavailable = errors.New("local transcription is not available on this computer")

// statusDLLNotFound is Windows' STATUS_DLL_NOT_FOUND: a program's library
// is missing, and Windows stops it before it prints anything.
const statusDLLNotFound = 0xC0000135

// selfTestOn says whether the engine is run once before it counts as ready.
// Only on Windows, where the package of sidecars-1 depended on a runtime
// that a clean install lacks, and an antivirus can still stop a program;
// elsewhere nothing changes. A variable so tests can turn it on.
var selfTestOn = runtime.GOOS == "windows"

// selfTestTimeout bounds the test. Past it the answer is unknown (an
// antivirus scanning the program the first time it runs), and the engine
// keeps counting as ready.
var selfTestTimeout = 10 * time.Second

// failedTestTTL is how long a failed test is believed before it runs again
// by itself: installing the runtime fixes the computer without changing the
// program. Opening the settings runs it again at once (Recheck).
var failedTestTTL = 10 * time.Minute

// unknownTestTTL is how long a test that took too long is believed (as
// working) before it runs again, so a slow computer does not wait for it on
// every status.
var unknownTestTTL = time.Minute

type selfTestResult struct {
	key     string // the program's path, size and modification time
	reason  string // empty: it runs
	unknown bool   // it took too long: counted as running, for a while
	at      time.Time
}

// fresh says the result still holds for the program at key.
func (r selfTestResult) fresh(key string) bool {
	switch {
	case r.key != key:
		return false
	case r.unknown:
		return time.Since(r.at) < unknownTestTTL
	case r.reason != "":
		return time.Since(r.at) < failedTestTTL
	}
	return true
}

// unavailable runs the engine once (whisper-cli -h, which only prints the
// options) and says why it cannot run, or "" when it does or the test is
// off. A passing result is kept until the program changes; a failing one
// for failedTestTTL or until Recheck.
func (e *Engine) unavailable(whisper string) string {
	if !selfTestOn || whisper == "" {
		return ""
	}
	fi, err := os.Stat(whisper)
	if err != nil {
		return "" // a missing program is said by Missing
	}
	key := fmt.Sprintf("%s|%d|%d", whisper, fi.Size(), fi.ModTime().UnixNano())
	e.testMu.Lock()
	defer e.testMu.Unlock()
	if e.tested.fresh(key) {
		return e.tested.reason
	}
	// Only the CUDA package of ours is asked for its GPU: a whisper-cli on
	// the PATH, or the CPU one, has none to show.
	cuda := filepath.Dir(whisper) == sidecar.Dir(e.data) && sidecar.InstalledAccel(e.data) == "cuda"
	reason, known := runSelfTest(whisper, cuda)
	e.tested = selfTestResult{key: key, reason: reason, unknown: !known, at: time.Now()}
	return reason
}

// Recheck forgets a test that failed, so the next Status runs the engine
// again: the settings page calls it when it opens. A test that passed holds
// until the program changes, and one that took too long holds for its
// minute: run again at every opening, a slow computer would wait for it
// each time, and every status with it.
func (e *Engine) Recheck() {
	e.testMu.Lock()
	if e.tested.reason != "" {
		e.tested = selfTestResult{}
	}
	e.testMu.Unlock()
}

// markUnavailable keeps what a failed transcription learned, so the status
// says it without waiting for the next test.
func (e *Engine) markUnavailable(whisper, reason string) {
	fi, err := os.Stat(whisper)
	if err != nil || !selfTestOn {
		return
	}
	e.testMu.Lock()
	e.tested = selfTestResult{key: fmt.Sprintf("%s|%d|%d", whisper, fi.Size(), fi.ModTime().UnixNano()), reason: reason, at: time.Now()}
	e.testMu.Unlock()
}

// runSelfTest runs the program with -h; with cuda, it must also say the CUDA
// backend found a device. known is false when the answer is not certain (it
// took too long), and then reason is empty.
func runSelfTest(whisper string, cuda bool) (reason string, known bool) {
	ctx, cancel := context.WithTimeout(context.Background(), selfTestTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, whisper, "-h")
	cmd.WaitDelay = time.Second // a child holding the output open does not hold the test
	platform.Background(cmd)
	out, err := cmd.CombinedOutput()
	if err == nil {
		if cuda && !cudaFound.Match(out) {
			log.Printf("transcription: the CUDA engine starts but its GPU backend does not (no \"ggml_cuda_init: found\" line): %s", cudaLines(out))
			return UnavailableCUDA, true
		}
		return "", true
	}
	if ctx.Err() != nil {
		log.Printf("transcription: the engine test took over %s; counting it as working", selfTestTimeout)
		return "", false
	}
	reason = UnavailableEngine
	if missingRuntime(err) && !sidecar.HasVCRuntime() {
		reason = UnavailableWindowsRuntime
	}
	log.Printf("transcription: the engine does not start on this computer (%s): %s", exitDetail(err), lastLines(string(out), 3))
	return reason, true
}

// missingRuntime says the program stopped because Windows could not load a
// library it needs (the Visual C++ runtime, for whisper.cpp's official
// build). Windows gives the NTSTATUS as the exit code.
func missingRuntime(err error) bool {
	var ee *exec.ExitError
	return errors.As(err, &ee) && isDLLNotFound(ee.ExitCode())
}

func isDLLNotFound(code int) bool { return uint32(code) == statusDLLNotFound }

// exitDetail says how a program ended, for an error that would otherwise
// be empty: a program Windows stops for a missing library prints nothing.
func exitDetail(err error) string {
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		return err.Error()
	}
	code := ee.ExitCode()
	if isDLLNotFound(code) {
		return dllNotFound(sidecar.HasVCRuntime())
	}
	if code > 255 || code < -1 {
		return fmt.Sprintf("exit status 0x%08X", uint32(code))
	}
	return ee.Error()
}

// failureText is what a program printed, or how it ended when it printed
// nothing.
func failureText(out []byte, err error, n int) string {
	if s := lastLines(string(out), n); s != "" {
		return s
	}
	return exitDetail(err)
}

// unavailableError is the error for an engine that cannot run here, for
// the AI and the log; the panel says it in its own words.
func unavailableError(reason string) error {
	if reason == UnavailableWindowsRuntime {
		return fmt.Errorf("%w: the engine cannot start on this Windows (a library is missing: the Microsoft Visual C++ runtime, which the engine of sidecars-1 needed); install transcription again to fetch the current engine", ErrUnavailable)
	}
	if reason == UnavailableCUDA {
		return fmt.Errorf("%w: the CUDA engine's GPU backend does not start here (a library or the NVIDIA driver); install transcription again to switch to the CPU engine", ErrUnavailable)
	}
	return fmt.Errorf("%w: the engine does not start here; install transcription again to fetch it anew", ErrUnavailable)
}

// cudaLines is what the engine said about its GPU backends, for the log.
func cudaLines(out []byte) string {
	var keep []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); strings.Contains(l, "cuda") || strings.Contains(l, "CUDA") || strings.Contains(l, "failed to load") || strings.Contains(l, "ggml_backend") {
			keep = append(keep, l)
		}
	}
	if len(keep) == 0 {
		return "nothing about CUDA"
	}
	if len(keep) > 4 {
		keep = keep[:4]
	}
	return strings.Join(keep, " | ")
}

// dllNotFound says how a program Windows stopped for a missing library
// ended. Windows does not say which library: the Visual C++ runtime is named
// only when it is not installed, and otherwise it is another one (a DLL of
// the engine's own package, such as whisper.dll).
func dllNotFound(runtimeInstalled bool) string {
	if !runtimeInstalled {
		return "exit status 0xC0000135, a library is missing (the Microsoft Visual C++ runtime is not installed)"
	}
	return "exit status 0xC0000135, a library the engine needs is missing"
}
