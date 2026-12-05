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
		// An edit is checked by the message's text, not by whether it is there.
		edit := sendResultNext(nil, err, uncertainEditNext)
		if text := edit["content"].([]any)[0].(map[string]any)["text"].(string); !strings.Contains(text, "get_message_context") || !strings.Contains(text, "old text") {
			t.Errorf("an uncertain edit: %s", text)
		}
	}
	res := sendResult(nil, errors.New("not connected to WhatsApp"))
	if text := res["content"].([]any)[0].(map[string]any)["text"].(string); strings.Contains(text, "uncertain") {
		t.Errorf("a definite failure reported as uncertain: %s", text)
	}
}

// Uploads under way reserve their room first: at the same time they can
// never take more than the limit on what waits to be sent.
func TestUploadsReserveTheirRoom(t *testing.T) {
	u := newUploads(t.TempDir())
	u.total = maxPendingBytes - maxMedia + 1 // as if almost full
	if _, err := u.receive("apikey:a", "a.txt", strings.NewReader("x")); !errors.Is(err, errUploadsFull) {
		t.Errorf("an upload of unknown size with no room for 100 MiB: %v", err)
	}
	// A known size reserves only that, and the reservation ends with it.
	up, err := u.receiveSized("apikey:a", "a.txt", strings.NewReader("hello"), 5)
	if err != nil || up.size != 5 || u.reserved != 0 {
		t.Fatalf("an upload of known size: %v %v, %d still reserved", up, err, u.reserved)
	}
	// Two at once, each of unknown size, when there is room for one.
	u.total = maxPendingBytes - maxMedia - 10
	block := make(chan struct{})
	started := make(chan struct{})
	first := make(chan error, 1)
	go func() {
		_, err := u.receive("apikey:b", "b.txt", io.MultiReader(strings.NewReader("x"), &waitReader{started: started, release: block}))
		first <- err
	}()
	<-started
	if _, err := u.receive("apikey:c", "c.txt", strings.NewReader("y")); !errors.Is(err, errUploadsFull) {
		t.Errorf("a second upload passed while the first holds the room: %v", err)
	}
	// The first upload ends before the test does: it writes its file in
	// the test's folder, which the test's cleanup then removes.
	close(block)
	if err := <-first; err != nil {
		t.Errorf("the first upload: %v", err)
	}
	if u.reserved != 0 {
		t.Errorf("%d bytes still reserved after both ended", u.reserved)
	}
}

type waitReader struct {
	started, release chan struct{}
	once             sync.Once
}

func (w *waitReader) Read(p []byte) (int, error) {
	w.once.Do(func() { close(w.started) })
	<-w.release
	return 0, io.EOF
}

// A sent upload is forgotten before anything else can claim it: no claim
// ever gets a file that is being deleted.
func TestASentUploadCannotBeClaimedAgain(t *testing.T) {
	u := newUploads(t.TempDir())
	for i := 0; i < 50; i++ {
		up, err := u.receive("apikey:a", "a.png", strings.NewReader("\x89PNG\r\n\x1a\nxxxx"))
		if err != nil {
			t.Fatal(err)
		}
		ref := uploadRef + up.id
		if _, err := u.claim("apikey:a", ref); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); u.release(up.id, true) }()
		var got *upload
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				if f, err := u.claim("apikey:a", ref); err == nil {
					got = f
					return
				}
			}
		}()
		wg.Wait()
		if got != nil {
			t.Fatalf("a sent upload was claimed again: %v", got)
		}
	}
}
