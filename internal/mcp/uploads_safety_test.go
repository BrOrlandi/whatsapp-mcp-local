package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// Two sends of the same upload at once never both send it: the second is
// told to wait for the first. A send that did not go out leaves it for a
// deliberate retry; one that went out deletes it.
func TestOneSendAtATimePerUpload(t *testing.T) {
	u := newUploads(t.TempDir())
	up, _ := u.receive("apikey:a", "a.png", strings.NewReader("\x89PNG\r\n\x1a\nxxxx"))
	ref := uploadRef + up.id
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, err := u.claim("apikey:a", ref); results <- err }()
	}
	wg.Wait()
	close(results)
	claimed := 0
	for err := range results {
		switch {
		case err == nil:
			claimed++
		case !errors.Is(err, errUploadBusy):
			t.Errorf("a concurrent claim: %v", err)
		}
	}
	if claimed != 1 {
		t.Fatalf("%d sends had the upload at once", claimed)
	}
	u.release(up.id, false)
	if _, err := u.claim("apikey:a", ref); err != nil {
		t.Fatalf("a retry after a failed send: %v", err)
	}
	u.release(up.id, true)
	if _, err := u.take("apikey:a", ref); !errors.Is(err, errUploadUnknown) {
		t.Errorf("an upload sent is still there: %v", err)
	}
	if _, err := os.Stat(up.path); !os.IsNotExist(err) {
		t.Errorf("its file is still there: %v", err)
	}
}

// Its hour up, an upload is deleted; if a send has it then, when the send
// ends.
func TestUploadsExpire(t *testing.T) {
	u := newUploads(t.TempDir())
	u.ttl = 50 * time.Millisecond
	idle, _ := u.receive("oauth:a", "a.txt", strings.NewReader("x"))
	busy, _ := u.receive("oauth:a", "b.txt", strings.NewReader("y"))
	if _, err := u.claim("oauth:a", uploadRef+busy.id); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := os.Stat(idle.path); !os.IsNotExist(err) {
		t.Errorf("an expired upload is still on disk: %v", err)
	}
	if _, err := os.Stat(busy.path); err != nil {
		t.Errorf("an upload being sent was deleted under the send: %v", err)
	}
	u.release(busy.id, false)
	if _, err := os.Stat(busy.path); !os.IsNotExist(err) {
		t.Errorf("an expired upload outlived its send: %v", err)
	}
	if u.total != 0 {
		t.Errorf("%d bytes still counted", u.total)
	}
}

type brokenBody struct{ sent int }

func (b *brokenBody) Read(p []byte) (int, error) {
	if b.sent > 4096 {
		return 0, io.ErrUnexpectedEOF
	}
	n := copy(p, strings.Repeat("z", len(p)))
	b.sent += n
	return n, nil
}

// An upload cut off halfway (the client hung up) leaves nothing behind and
// counts for nothing.
func TestAnInterruptedUploadLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	u := newUploads(dir)
	if _, err := u.receive("apikey:a", "a.bin", &brokenBody{}); err == nil {
		t.Fatal("a broken upload was kept")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left %v", left)
	}
	if len(u.files) != 0 || u.total != 0 || len(u.inFlight) != 0 {
		t.Errorf("still counted: %d files, %d bytes, %v in flight", len(u.files), u.total, u.inFlight)
	}
}

// The limit is WhatsApp's, to the byte.
func TestUploadSizeBoundary(t *testing.T) {
	if testing.Short() {
		t.Skip("writes 200 MiB")
	}
	u := newUploads(t.TempDir())
	if up, err := u.receive("apikey:a", "max.bin", io.LimitReader(zeroReader{}, maxMedia)); err != nil || up.size != maxMedia {
		t.Fatalf("exactly 100 MiB: %v", err)
	}
	if _, err := u.receive("apikey:a", "over.bin", io.LimitReader(zeroReader{}, maxMedia+1)); !errors.Is(err, errUploadTooBig) {
		t.Fatalf("one byte over: %v", err)
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// A connection uploads at most two files at a time and keeps at most ten;
// many connections uploading together each get their own.
func TestConcurrentUploads(t *testing.T) {
	u := newUploads(t.TempDir())
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for c := 0; c < 4; c++ {
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := u.receive(fmt.Sprintf("apikey:%d", c), "a.txt", strings.NewReader("hello"))
				errs <- err
			}()
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil && !errors.Is(err, errUploadsFull) {
			t.Errorf("a concurrent upload: %v", err)
		}
	}
	per := map[string]int{}
	for _, f := range u.files {
		per[f.owner]++
	}
	for owner, n := range per {
		if n > maxUploadsPerOwner {
			t.Errorf("%s keeps %d", owner, n)
		}
	}
	if len(u.inFlight) != 0 {
		t.Errorf("in flight after all ended: %v", u.inFlight)
	}
}

// References are only ever ids this server makes; files and folders are
// private to the server's user; a link left in the folder is removed at
// start without anything it points to being touched.
func TestUploadPathsAndPermissions(t *testing.T) {
	for _, ref := range []string{"upload:../../etc/passwd", "upload:/etc/passwd", "upload:" + strings.Repeat("A", 32), "upload:", "x"} {
		if _, ok := uploadID(ref); ok {
			t.Errorf("%q taken as an id", ref)
		}
	}
	if id, ok := uploadID(" UPLOAD: " + strings.Repeat("ab", 16)); !ok || id != strings.Repeat("ab", 16) {
		t.Errorf("a real reference: %q %v", id, ok)
	}

	dir := filepath.Join(t.TempDir(), "uploads")
	outside := filepath.Join(t.TempDir(), "keep.txt")
	_ = os.WriteFile(outside, []byte("keep"), 0o600)
	_ = os.MkdirAll(dir, 0o700)
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil && runtime.GOOS == "windows" {
		t.Skip("no symlinks here")
	}
	u := newUploads(dir)
	if b, err := os.ReadFile(outside); err != nil || string(b) != "keep" {
		t.Fatalf("emptying the folder touched what a link pointed to: %v", err)
	}
	up, err := u.receive("local", "../../a.txt", strings.NewReader("x"))
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(filepath.Dir(up.path)) != dir {
		t.Errorf("stored outside the folder: %s", up.path)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(up.path)
		di, _ := os.Stat(filepath.Dir(up.path))
		if fi.Mode().Perm() != 0o600 || di.Mode().Perm() != 0o700 {
			t.Errorf("permissions %v %v", fi.Mode().Perm(), di.Mode().Perm())
		}
	}
}

// What is uploaded is what is sent: a PDF is not sent as a picture.
func TestTheContentFitsTheType(t *testing.T) {
	for _, c := range []struct {
		as, kind string
		ok       bool
	}{
		{"image", "image/png", true}, {"image", "application/pdf", false}, {"video", "video/mp4", true},
		{"video", "image/jpeg", false}, {"audio", "video/mp4", true}, {"audio", "application/ogg", true},
		{"audio", "text/plain; charset=utf-8", false}, {"document", "application/x-msdownload", true},
		{"video", "application/octet-stream", true}, {"audio", "application/octet-stream", true}, {"image", "application/pdf", false},
	} {
		if got := fitsType(c.as, c.kind); got != c.ok {
			t.Errorf("%s as %s: %v", c.kind, c.as, got)
		}
	}
}

// A send wacli may have made without the answer coming back is reported as
// uncertain, never as plainly failed (which invites sending it again).
func TestUncertainSends(t *testing.T) {
	for _, err := range []error{
		fmt.Errorf("wacli send file did not finish in time: %w", context.DeadlineExceeded),
		fmt.Errorf("wacli send file did not finish in time: %w", context.Canceled),
		errors.New("could not read wacli's answer to send file"),
	} {
		res := sendResult(nil, err)
		text := res["content"].([]any)[0].(map[string]any)["text"].(string)
		if res["isError"] != true || !strings.Contains(text, `"sent": "uncertain"`) || !strings.Contains(text, "get_chat_messages") {
			t.Errorf("%v: %s", err, text)
		}
	}
	res := sendResult(nil, errors.New("not connected to WhatsApp"))
	if text := res["content"].([]any)[0].(map[string]any)["text"].(string); strings.Contains(text, "uncertain") {
		t.Errorf("a definite failure reported as uncertain: %s", text)
	}
}
