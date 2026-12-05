package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/caller"
)

func TestClientPaths(t *testing.T) {
	for src, want := range map[string]bool{
		"/Users/ana/a.png": true, "file:///home/ana/a.pdf": true, `C:\Users\ana\a.jpg`: true, "d:/x.pdf": true,
		`\\nas\share\a.pdf`: true, "~/a.png": true,
		"https://example.com/a.png": false, "upload:abc": false, "a.png": false, "c:a.png": false,
	} {
		if got := clientPath(src); got != want {
			t.Errorf("%q: %v", src, got)
		}
	}
}

func TestUploadNames(t *testing.T) {
	for _, c := range []struct{ name, kind, want string }{
		{"foto", "image/png", "foto.png"},
		{"", "image/jpeg", "file.jpg"},
		{"../../etc/passwd", "text/plain; charset=utf-8", "passwd.txt"},
		{`C:\x\..\relatorio final.pdf`, "application/pdf", "relatorio_final.pdf"},
		{"-rf", "application/octet-stream", "rf"},
		{"..", "image/png", "download.png"},
	} {
		if got := uploadName(c.name, c.kind); got != c.want {
			t.Errorf("%q: %q, want %q", c.name, got, c.want)
		}
	}
	// The content says the type; the client's word is not asked.
	if got := sniffType([]byte("\x89PNG\r\n\x1a\n...."), "fake.pdf"); got != "image/png" {
		t.Errorf("a PNG named .pdf: %s", got)
	}
	// Text or a zip is never a picture, video or audio by its name; bytes
	// the sniffer does not know go by the extension, as a path would.
	for name, want := range map[string]string{"foto.jpg": "text/plain; charset=utf-8", "voz.ogg": "text/plain; charset=utf-8", "notas.csv": "text/csv; charset=utf-8"} {
		if got := sniffType([]byte("hello, world"), name); got != want {
			t.Errorf("text named %s: %s, want %s", name, got, want)
		}
	}
	if got := sniffType([]byte("PK\x03\x04...."), "video.mp4"); got != "application/zip" {
		t.Errorf("a zip named .mp4: %s", got)
	}
	if got := sniffType([]byte("\x00\x00\x00\x14ftypqt  "), "filme.mov"); got != "video/quicktime" {
		t.Errorf("a QuickTime video: %s", got)
	}
	if fitsType("image", sniffType([]byte("hello"), "foto.jpg")) {
		t.Error("text named foto.jpg fits as an image")
	}
	// A name without an extension gets the content's, whatever the
	// system's table holds.
	if got := uploadName("foto", sniffType([]byte("\xff\xd8\xff\xe0...."), "foto")); got != "foto.jpg" {
		t.Errorf("a JPEG without an extension: %s", got)
	}
}

func TestUploadsBelongToTheirConnection(t *testing.T) {
	u := newUploads(filepath.Join(t.TempDir(), "uploads"))
	up, err := u.receive("apikey:a", "a.txt", strings.NewReader("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := u.take("apikey:b", uploadRef+up.id); err != errUploadUnknown {
		t.Errorf("another connection took it: %v", err)
	}
	if got, err := u.take("apikey:a", uploadRef+up.id); err != nil || got.size != 5 {
		t.Fatalf("its own: %v %v", got, err)
	}
	// Ids never become paths.
	if _, err := u.take("apikey:a", uploadRef+"../"+up.id); err != errUploadUnknown {
		t.Errorf("a path in a reference: %v", err)
	}
	// Expired, it is refused; removed, it is gone from disk too.
	u.now = func() time.Time { return time.Now().Add(2 * uploadTTL) }
	if _, err := u.take("apikey:a", uploadRef+up.id); err != errUploadUnknown {
		t.Errorf("an expired upload: %v", err)
	}
	u.remove(up.id)
	if _, err := os.Stat(up.path); !os.IsNotExist(err) {
		t.Errorf("the removed file is still there: %v", err)
	}
}

func TestUploadQuotas(t *testing.T) {
	u := newUploads(t.TempDir())
	for i := 0; i < maxUploadsPerOwner; i++ {
		if _, err := u.receive("oauth:a", "a.txt", strings.NewReader("x")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := u.receive("oauth:a", "a.txt", strings.NewReader("x")); err != errUploadsFull {
		t.Errorf("past the quota: %v", err)
	}
	if _, err := u.receive("oauth:b", "a.txt", strings.NewReader("x")); err != nil {
		t.Errorf("another connection's quota: %v", err)
	}
	if _, err := u.receive("oauth:b", "a.txt", strings.NewReader("")); err != errUploadEmpty {
		t.Errorf("an empty upload: %v", err)
	}
}

// What an earlier run left is deleted when the server starts.
func TestUploadsAreEmptiedOnStart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "uploads")
	_ = os.MkdirAll(filepath.Join(dir, "old"), 0o700)
	_ = os.WriteFile(filepath.Join(dir, "old", "a.png"), []byte("x"), 0o600)
	newUploads(dir)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the earlier uploads survived: %v", err)
	}
}

// Uploads belong to the local caller or to one key or login; a remote
// caller with no identity owns none.
func TestUploadOwners(t *testing.T) {
	if o, ok := uploadOwner(caller.Caller{Kind: caller.APIKey, ConnectionID: "k1"}); !ok || o != "apikey:k1" {
		t.Errorf("a key: %q %v", o, ok)
	}
	for _, c := range []caller.Caller{{Kind: caller.APIKey}, {Kind: caller.Panel}, {Kind: caller.Anonymous}} {
		if _, ok := uploadOwner(c); ok {
			t.Errorf("%+v owns uploads", c)
		}
	}
	s := New(Config{})
	ctx := caller.With(context.Background(), caller.Caller{Kind: caller.APIKey, ConnectionID: "k1", Origin: "https://wa.example.com"})
	res := s.uploadInstead(ctx, "/Users/ana/it's.png")
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, `--data-binary '@/Users/ana/it'\\''s.png' https://wa.example.com/mcp/files/`) {
		t.Errorf("the upload command: %s", text)
	}
}
