package bridge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// A bridge to a server (whatsapp-mcp bridge --url) runs on the computer
// that has the user's files, and holds the key: when the AI asks
// send_media_message for a path on this computer, the bridge uploads the
// file to the server's /mcp/files and sends the reference it gets
// (upload:<id>) instead. Claude Desktop, which cannot run the upload
// command the server would answer with, then sends local files as it does
// with the app on this computer.

// maxUpload is WhatsApp's limit, which the server enforces too.
const maxUpload = 100 << 20

// uploadCacheTTL keeps a draft's upload for the send that follows it, a
// little under the server's hour.
const uploadCacheTTL = 50 * time.Minute

// uploader uploads the files a bridge's calls name.
type uploader struct {
	client *http.Client
	opts   Options
	mu     sync.Mutex
	// drafts are uploads made for a dry run, by file, for the real send.
	drafts map[fileKey]draftUpload
}

type fileKey struct {
	path  string
	size  int64
	mtime time.Time
}

type draftUpload struct {
	ref     string
	sum     [sha256.Size]byte
	expires time.Time
}

// rewrite returns the line to forward: a send_media_message with a local
// path has the path swapped for an uploaded file's reference. When the
// upload fails, it returns the answer to give the client instead.
func (u *uploader) rewrite(ctx context.Context, hint string, line []byte) (forward []byte, answer []byte) {
	var msg map[string]any
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber()
	if dec.Decode(&msg) != nil || msg["method"] != "tools/call" {
		return line, nil
	}
	params, _ := msg["params"].(map[string]any)
	if params == nil || params["name"] != "send_media_message" {
		return line, nil
	}
	args, _ := params["arguments"].(map[string]any)
	src, _ := args["url"].(string)
	path, ok := localPath(src)
	if !ok {
		return line, nil
	}
	dry, _ := args["dry_run"].(bool)
	ref, err := u.upload(ctx, hint, path, dry)
	if err != nil {
		return nil, toolError(msg["id"], err)
	}
	args["url"] = ref
	out, err := json.Marshal(msg)
	if err != nil {
		return line, nil
	}
	return out, nil
}

// localPath is a send's source as a file on this computer, if it is one.
func localPath(src string) (string, bool) {
	src = strings.TrimPrefix(strings.TrimSpace(src), "file://")
	if rest, ok := strings.CutPrefix(src, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", false
		}
		src = home + rest
	}
	if !filepath.IsAbs(src) {
		return "", false
	}
	return filepath.Clean(src), true
}

func (u *uploader) upload(ctx context.Context, hint, path string, dry bool) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("cannot read %s on this computer: %v", path, err)
	}
	if !info.Mode().IsRegular() || info.Size() > maxUpload {
		return "", fmt.Errorf("%s is not a file of at most 100 MiB", path)
	}
	key := fileKey{path, info.Size(), info.ModTime()}
	u.mu.Lock()
	now := time.Now()
	for k, d := range u.drafts {
		if now.After(d.expires) {
			delete(u.drafts, k)
		}
	}
	cached, ok := u.drafts[key]
	if ok {
		// A draft's upload serves the one call after it, the send; used, it
		// is forgotten, so one the server no longer has (it restarted) fails
		// at most once.
		delete(u.drafts, key)
	}
	u.mu.Unlock()
	if ok {
		// Same path, size and time can still be other content (a copy that
		// kept the dates): the draft's upload is used only for the same bytes.
		if sum, err := fileSum(path); err == nil && sum == cached.sum {
			return cached.ref, nil
		}
	}

	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("cannot read %s on this computer: %v", path, err)
	}
	defer f.Close()
	endpoint := strings.TrimSuffix(u.opts.URL(), "/") + "/files?name=" + url.QueryEscape(filepath.Base(path))
	hash := sha256.New()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, io.TeeReader(f, hash))
	if err != nil {
		return "", err
	}
	req.ContentLength = info.Size()
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-MCP-Client", hint)
	if u.opts.Token != "" {
		req.Header.Set("Authorization", "Bearer "+u.opts.Token)
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not upload %s to the server: %v", filepath.Base(path), err)
	}
	defer resp.Body.Close()
	var out struct {
		URL   string `json:"url"`
		Error string `json:"error"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != http.StatusCreated || !strings.HasPrefix(out.URL, "upload:") {
		if out.Error == "" {
			out.Error = resp.Status
		}
		return "", fmt.Errorf("the server did not take %s: %s", filepath.Base(path), out.Error)
	}
	if dry {
		u.mu.Lock()
		d := draftUpload{ref: out.URL, expires: time.Now().Add(uploadCacheTTL)}
		hash.Sum(d.sum[:0])
		u.drafts[key] = d
		u.mu.Unlock()
	}
	return out.URL, nil
}

// fileSum is the SHA-256 of a file's content.
func fileSum(path string) (sum [sha256.Size]byte, err error) {
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return sum, err
	}
	h.Sum(sum[:0])
	return sum, nil
}

// toolError is a tools/call answer that failed, as the server writes one.
func toolError(id any, err error) []byte {
	if id == nil {
		return nil
	}
	text, _ := json.Marshal(map[string]string{"error": err.Error()})
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id,
		"result": map[string]any{"content": []any{map[string]any{"type": "text", "text": string(text)}}, "isError": true}})
	return body
}
