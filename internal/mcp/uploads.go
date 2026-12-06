package mcp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/BrOrlandi/whatsapp-mcp-local/internal/caller"
)

// An agent on another computer cannot hand the server a path: the server
// does not read the agent's files. It uploads the file instead, and sends
// the reference the upload returns (upload:<id>) in send_media_message's url.
//
// Two ways in, both POST with the file as the body (or as the file of a
// multipart form):
//
//   - /mcp/files, with the credential the caller uses for /mcp (an API key
//     or an OAuth token on the public address, the optional token on the
//     local one): for scripts and tools that hold the key.
//   - /mcp/files/<ticket>, a one-time address a send hands an agent outside
//     that gave a path on its computer. The model behind an MCP client never
//     sees the key or the token its client sends, so the ticket (192 random
//     bits, 15 minutes, one use, bound to that connection) is the credential,
//     like a download_media link.
//
// Either way only a connection that may send uploads (read-only ones may
// not), an upload belongs to the connection that made it, and nothing is
// ever served back. Files wait in the data folder's uploads/, which is
// emptied when the server starts, and go away after a successful send or
// after an hour.

// UploadPath is where files are uploaded.
const UploadPath = "/mcp/files"

// MaxUploadBody bounds an upload request: the largest file WhatsApp takes and
// a multipart form's overhead.
const MaxUploadBody = maxMedia + 1<<20

const (
	uploadRef          = "upload:"
	uploadTTL          = time.Hour
	ticketTTL          = 15 * time.Minute
	maxUploadsPerOwner = 10
	maxTicketsPerOwner = 20
	maxPendingBytes    = 1 << 30
	maxUploadsInFlight = 2
)

var (
	errUploadUnknown = errors.New("this upload: reference is not a file uploaded by this connection, or it was already sent or expired (uploads last an hour): upload the file again")
	errUploadsFull   = errors.New("too many files uploaded and not sent yet: send them, or wait for them to expire after an hour")
	errUploadEmpty   = errors.New("the upload is empty: send the file as the request body (curl --data-binary @file) or as the file of a form (curl -F file=@file)")
	errUploadTooBig  = errors.New("the file is larger than WhatsApp's 100 MiB limit")
	errUploadBusy    = errors.New("this upload is being sent right now by another call: wait for that send's answer instead of sending it again")
)

type uploads struct {
	mu       sync.Mutex
	dir      string
	files    map[string]*upload
	tickets  map[string]uploadTicket
	inFlight map[string]int
	// total is what the kept files take; reserved, what uploads under way
	// may still take. Together they never pass maxPendingBytes.
	total, reserved int64
	now             func() time.Time
	// ttl is how long an upload is kept unsent; tests shorten it.
	ttl time.Duration
}

type upload struct {
	// name is the file's on the server, kept to safe characters; display
	// is the name as the agent gave it, which a document carries on
	// WhatsApp.
	id, owner, name, display, path, mime string
	size                                 int64
	expires                              time.Time
	timer                                *time.Timer
	// sending is set while a send has the file: another send of it waits
	// for that one's answer, and expiry leaves the file until it ends
	// (expired).
	sending, expired bool
}

type uploadTicket struct {
	owner, name string
	expires     time.Time
}

// newUploads keeps uploads in dir, emptied now: what an earlier run left is
// never sent. With no dir, a temporary folder is made at the first upload.
func newUploads(dir string) *uploads {
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
	return &uploads{dir: dir, files: map[string]*upload{}, tickets: map[string]uploadTicket{}, inFlight: map[string]int{}, now: time.Now, ttl: uploadTTL}
}

// folder is where uploads are kept, or "" before the first one.
func (u *uploads) folder() string {
	if u == nil {
		return ""
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.dir
}

// UploadTicketLive reports whether a path is an upload address that still
// works (uploads.go).
func (s *Server) UploadTicketLive(path string) bool { return s.uploads.TicketLive(path) }

// uploadOwner is whom an upload belongs to: the local caller, or one key or
// login. A caller with neither may not upload.
func uploadOwner(c caller.Caller) (string, bool) {
	switch c.Kind {
	case caller.Local:
		return "local", true
	case caller.OAuth, caller.APIKey:
		if c.ConnectionID == "" {
			return "", false
		}
		return string(c.Kind) + ":" + c.ConnectionID, true
	}
	return "", false
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ticket hands out a one-time upload address for owner; name is the file
// name the upload gets unless the request gives one.
func (u *uploads) ticket(owner, name string) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.now()
	mine := 0
	for k, t := range u.tickets {
		if now.After(t.expires) {
			delete(u.tickets, k)
		} else if t.owner == owner {
			mine++
		}
	}
	if mine >= maxTicketsPerOwner {
		return "", errUploadsFull
	}
	token := randomHex(24)
	u.tickets[token] = uploadTicket{owner: owner, name: name, expires: now.Add(ticketTTL)}
	return token, nil
}

// TicketLive reports whether a path is an upload address that still works,
// for the public listener, which lets it through by its own secret.
func (u *uploads) TicketLive(path string) bool {
	token, ok := strings.CutPrefix(path, UploadPath+"/")
	if !ok || token == "" {
		return false
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	t, ok := u.tickets[token]
	return ok && u.now().Before(t.expires)
}

// useTicket spends an upload address.
func (u *uploads) useTicket(token string) (uploadTicket, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	t, ok := u.tickets[token]
	delete(u.tickets, token)
	return t, ok && u.now().Before(t.expires)
}

// receive stores a file for owner, of a size not yet known.
func (u *uploads) receive(owner, name string, body io.Reader) (*upload, error) {
	return u.receiveSized(owner, name, body, 0)
}

// receiveSized stores a file for owner, whose request is at most size bytes
// (0 when not known). The size is enforced while it streams, the type is
// read from the content, never from what the client says, and a file that
// does not make it whole leaves nothing behind. Room for it is reserved
// before it streams, so uploads at the same time cannot together pass the
// limit on what waits to be sent.
func (u *uploads) receiveSized(owner, name string, body io.Reader, size int64) (*upload, error) {
	reserve := int64(maxMedia)
	if size > 0 && size < reserve {
		reserve = size
		body = io.LimitReader(body, size)
	}
	u.mu.Lock()
	mine := 0
	for _, f := range u.files {
		if f.owner == owner {
			mine++
		}
	}
	if mine+u.inFlight[owner] >= maxUploadsPerOwner || u.inFlight[owner] >= maxUploadsInFlight || u.total+u.reserved+reserve > maxPendingBytes {
		u.mu.Unlock()
		return nil, errUploadsFull
	}
	if u.dir == "" {
		dir, err := os.MkdirTemp("", "whatsapp-mcp-uploads-")
		if err != nil {
			u.mu.Unlock()
			return nil, err
		}
		u.dir = dir
	}
	u.inFlight[owner]++
	u.reserved += reserve
	root := u.dir
	u.mu.Unlock()
	defer func() {
		u.mu.Lock()
		if u.inFlight[owner]--; u.inFlight[owner] <= 0 {
			delete(u.inFlight, owner)
		}
		u.reserved -= reserve
		u.mu.Unlock()
	}()

	head := make([]byte, 512)
	n, err := io.ReadFull(body, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, readError(err)
	}
	head = head[:n]
	if n == 0 {
		return nil, errUploadEmpty
	}
	kind := sniffType(head, name)
	display := displayName(name)
	name = uploadName(name, kind)
	if display == "" {
		display = name
	} else if filepath.Ext(display) == "" {
		display += filepath.Ext(name)
	}

	id := randomHex(16)
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	written, err := io.Copy(f, io.LimitReader(io.MultiReader(bytes.NewReader(head), body), maxMedia+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && written > maxMedia {
		err = errUploadTooBig
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, readError(err)
	}

	up := &upload{id: id, owner: owner, name: name, display: display, path: path, mime: kind, size: written}
	u.mu.Lock()
	defer u.mu.Unlock()
	up.expires = u.now().Add(u.ttl)
	up.timer = time.AfterFunc(u.ttl, func() { u.expire(id) })
	u.files[id] = up
	u.total += written
	return up, nil
}

// readError says what went wrong reading the request.
func readError(err error) error {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) || errors.Is(err, errUploadTooBig) {
		return errUploadTooBig
	}
	return err
}

// uploadID is the id in a reference, which must be one this server makes
// (32 hex digits): anything else is never looked up.
func uploadID(ref string) (string, bool) {
	id := strings.TrimSpace(ref)
	if len(id) >= len(uploadRef) && strings.EqualFold(id[:len(uploadRef)], uploadRef) {
		id = strings.TrimSpace(id[len(uploadRef):])
	}
	if len(id) != 32 {
		return "", false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return "", false
		}
	}
	return id, true
}

// take is an upload of owner's, by its reference, to look at (a draft); one
// of another connection's is answered as one that does not exist.
func (u *uploads) take(owner, ref string) (*upload, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f, err := u.lookup(owner, ref)
	if err != nil {
		return nil, err
	}
	copied := *f
	return &copied, nil
}

func (u *uploads) lookup(owner, ref string) (*upload, error) {
	id, ok := uploadID(ref)
	if !ok {
		return nil, errUploadUnknown
	}
	f, ok := u.files[id]
	if !ok || f.owner != owner || f.expired || u.now().After(f.expires) {
		return nil, errUploadUnknown
	}
	return f, nil
}

// claim takes an upload to send it: one send at a time per upload, so two
// calls with the same reference never send it twice at once. release must
// follow.
func (u *uploads) claim(owner, ref string) (*upload, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	f, err := u.lookup(owner, ref)
	if err != nil {
		return nil, err
	}
	if f.sending {
		return nil, errUploadBusy
	}
	f.sending = true
	copied := *f
	return &copied, nil
}

// release ends a send of an upload: sent, the file is deleted; not sent, or
// not known to be (an uncertain send), it stays until its hour is up, for a
// deliberate retry, unless it expired meanwhile.
func (u *uploads) release(id string, sent bool) {
	u.mu.Lock()
	f, ok := u.files[id]
	if ok {
		f.sending = false
	}
	var gone *upload
	if ok && (sent || f.expired) {
		// Forgotten before the lock is let go, so no other send can claim
		// a file about to be deleted.
		gone = u.forget(id)
	}
	u.mu.Unlock()
	gone.deleteFile()
}

// expire is an upload's hour ending: deleted, unless a send has it, which
// deletes it when it ends.
func (u *uploads) expire(id string) {
	u.mu.Lock()
	var gone *upload
	if f, ok := u.files[id]; ok && f.sending {
		f.expired = true
	} else if ok {
		gone = u.forget(id)
	}
	u.mu.Unlock()
	gone.deleteFile()
}

// remove deletes an upload.
func (u *uploads) remove(id string) {
	u.mu.Lock()
	gone := u.forget(id)
	u.mu.Unlock()
	gone.deleteFile()
}

// forget takes an upload out of the table and the count; u.mu is held. The
// file is deleted after, with deleteFile, outside the lock.
func (u *uploads) forget(id string) *upload {
	f, ok := u.files[id]
	if !ok {
		return nil
	}
	delete(u.files, id)
	u.total -= f.size
	f.timer.Stop()
	return f
}

// deleteFile removes a forgotten upload's file and folder.
func (f *upload) deleteFile() {
	if f != nil {
		_ = os.RemoveAll(filepath.Dir(f.path))
	}
}

// fitsType reports whether an upload's content is the kind of media it is
// sent as: a PDF is not sent as a picture. A document may be anything, and
// a sticker is checked as WebP on its own.
func fitsType(as, kind string) bool {
	base, _, _ := strings.Cut(kind, ";")
	if base == "application/octet-stream" {
		// Content the sniffer does not know (a QuickTime video, an MP3
		// without tags, AAC) goes through, as from a path or a URL.
		return true
	}
	switch as {
	case "image":
		return strings.HasPrefix(base, "image/")
	case "video":
		return strings.HasPrefix(base, "video/")
	case "audio":
		// An m4a reads as MP4, an Opus voice note as Ogg.
		return strings.HasPrefix(base, "audio/") || base == "video/mp4" || base == "application/ogg" || base == "video/webm"
	}
	return true
}

// sniffType is a file's type read from its first bytes; when they say
// nothing specific (an Office document, a plain text), the name's extension.
// Content read as text or as a zip is never taken for a picture, video or
// audio by its name: a text called foto.jpg stays text. Bytes the sniffer
// does not know at all (a QuickTime video, an MP3 without tags) go by the
// extension, as a path or a URL would.
func sniffType(head []byte, name string) string {
	kind := http.DetectContentType(head)
	unknown := kind == "application/octet-stream"
	if !unknown && !strings.HasPrefix(kind, "text/plain") && kind != "application/zip" {
		return kind
	}
	byExt := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	if byExt == "" {
		return kind
	}
	if !unknown && (strings.HasPrefix(byExt, "image/") || strings.HasPrefix(byExt, "video/") || strings.HasPrefix(byExt, "audio/")) {
		return kind
	}
	return byExt
}

// uploadName is a safe name for an upload (it becomes a file name on the
// server, and a document's name on WhatsApp), with an extension that says
// its type.
func uploadName(name, kind string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	clean := "file"
	if name != "" {
		clean = safeFileName(name)
	}
	if filepath.Ext(clean) == "" {
		if ext := extensionFor(kind); ext != "" {
			clean += ext
		}
	}
	return clean
}

// displayName is the name as given, without folders, control characters
// and the ones that turn text around (which disguise an extension), and of
// a sane length.
func displayName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
	clean = strings.TrimSpace(clean)
	if r := []rune(clean); len(r) > 200 {
		clean = string(r[len(r)-200:])
	}
	if strings.Trim(clean, ".") == "" {
		return ""
	}
	return clean
}

// extensions are the ones given to a name without one, by its content's
// type: fixed here, since the system's own table differs from one computer
// to another (a slim container has none).
var extensions = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif", "image/webp": ".webp", "image/bmp": ".bmp",
	"video/mp4": ".mp4", "video/webm": ".webm", "video/avi": ".avi",
	"audio/mpeg": ".mp3", "audio/wave": ".wav", "audio/aiff": ".aiff", "audio/basic": ".au", "audio/midi": ".mid",
	"application/ogg": ".ogg", "application/pdf": ".pdf", "application/zip": ".zip", "text/plain": ".txt",
	"text/html": ".html", "text/xml": ".xml", "application/json": ".json",
}

func extensionFor(kind string) string {
	base, _, _ := strings.Cut(kind, ";")
	return extensions[base]
}

// clientPath reports whether a send's source is a path on the agent's own
// computer: absolute on macOS, Linux or Windows, or a file:// URL.
func clientPath(src string) bool {
	src = strings.TrimPrefix(strings.TrimSpace(src), "file://")
	if strings.HasPrefix(src, "/") || strings.HasPrefix(src, "~") || strings.HasPrefix(src, `\\`) {
		return true
	}
	return len(src) >= 3 && (src[0]|0x20 >= 'a' && src[0]|0x20 <= 'z') && src[1] == ':' && (src[2] == '\\' || src[2] == '/')
}

// uploadInstead answers an agent outside that gave a path on its computer:
// a one-time address and the command that uploads the file there. It is not
// an error, which would have the server's folders taken out of the text
// (remotepaths.go) and with them, maybe, a part of the agent's own path.
func (s *Server) uploadInstead(ctx context.Context, src string) map[string]any {
	src = strings.TrimPrefix(strings.TrimSpace(src), "file://")
	if strings.HasPrefix(src, "~") {
		return toolError("the server cannot read files on your computer. Give the file's full path, not one starting with ~, and the answer will say how to upload it")
	}
	owner, ok := uploadOwner(caller.From(ctx))
	if !ok {
		return toolError("%v", errRemotePath)
	}
	name := src
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	token, err := s.uploads.ticket(owner, name)
	if err != nil {
		return toolError("%v", err)
	}
	address := shellWord(s.baseFor(ctx) + UploadPath + "/" + token)
	result := map[string]any{
		"sent":    false,
		"upload":  "curl -sS --data-binary " + shellWord("@"+src) + " " + address,
		"next":    "nothing was sent: the server cannot read files on your computer. Run the upload command on the computer that has the file (in Windows PowerShell, as curl.exe); it prints a url like upload:…. Then call send_media_message again with that as url instead of the path. The command works once, within 15 minutes; the upload is kept for an hour. If you cannot run commands, the file has to be at an https URL on the internet instead.",
		"expires": int(ticketTTL / time.Minute),
	}
	if strings.Contains(src, "'") && !strings.HasPrefix(src, "/") {
		// A Windows path with an apostrophe: PowerShell quotes it as ''
		// where a POSIX shell (Git Bash) takes '\''.
		result["upload_powershell"] = "curl.exe -sS --data-binary '@" + strings.ReplaceAll(src, "'", "''") + "' " + address
		result["next"] = "nothing was sent: the server cannot read files on your computer. Run the upload command on the computer that has the file: upload_powershell in Windows PowerShell, upload in a POSIX shell such as Git Bash; it prints a url like upload:…. Then call send_media_message again with that as url instead of the path. The command works once, within 15 minutes; the upload is kept for an hour. If you cannot run commands, the file has to be at an https URL on the internet instead."
	}
	return textResult(result, false)
}

// ServeUpload answers POST /mcp/files, with the caller's credential, and
// POST /mcp/files/{ticket}, whose secret is the credential.
func (s *Server) ServeUpload(w http.ResponseWriter, r *http.Request) {
	var owner, name string
	if token := r.PathValue("ticket"); token != "" {
		t, ok := s.uploads.useTicket(token)
		if !ok {
			uploadJSON(w, http.StatusNotFound, map[string]any{"error": "this upload address expired or was already used: call send_media_message with the path again for a new one"})
			return
		}
		owner, name = t.owner, t.name
	} else {
		who := caller.From(r.Context())
		var ok bool
		owner, ok = uploadOwner(who)
		if !ok || !who.May(caller.MCP) || !who.MayUseTool("send_media_message", toolCategories["send_media_message"]) {
			uploadJSON(w, http.StatusForbidden, map[string]any{"error": "this connection may not send files"})
			return
		}
	}
	if q := strings.TrimSpace(r.URL.Query().Get("name")); q != "" {
		name = q
	}
	// A large file over a slow link takes longer than the listener's
	// usual bound for reading a request.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(20 * time.Minute))
	var body io.Reader = http.MaxBytesReader(w, r.Body, MaxUploadBody)
	if ct, params, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err == nil && ct == "multipart/form-data" {
		mr := multipart.NewReader(body, params["boundary"])
		for {
			part, err := mr.NextPart()
			if err != nil {
				uploadJSON(w, http.StatusBadRequest, map[string]any{"error": errUploadEmpty.Error()})
				return
			}
			if part.FileName() == "" {
				continue
			}
			// The name a ticket carries is the path's the agent gave.
			if name == "" {
				name = part.FileName()
			}
			body = part
			break
		}
	}
	up, err := s.uploads.receiveSized(owner, name, body, r.ContentLength)
	switch {
	case errors.Is(err, errUploadTooBig):
		uploadJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": err.Error()})
		return
	case errors.Is(err, errUploadsFull):
		uploadJSON(w, http.StatusTooManyRequests, map[string]any{"error": err.Error()})
		return
	case errors.Is(err, errUploadEmpty):
		uploadJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	case err != nil:
		s.logger.Warn("an upload failed", "error", err)
		uploadJSON(w, http.StatusBadRequest, map[string]any{"error": "the upload did not arrive whole: try again"})
		return
	}
	s.diag.Event("mcp", "upload", map[string]any{"bytes": up.size, "mime": up.mime})
	uploadJSON(w, http.StatusCreated, map[string]any{
		"url": uploadRef + up.id, "name": up.display, "bytes": up.size, "mime_type": up.mime,
		"expires_at": up.expires.UTC().Format(time.RFC3339),
		"next":       "call send_media_message with this url; the file is deleted once sent, or after an hour",
	})
}

func uploadJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// uploadSource resolves an upload:<id> reference of the caller's; to send
// it, it is claimed, and the send must release it.
func (s *Server) uploadSource(ctx context.Context, ref string, send bool) (*upload, error) {
	owner, ok := uploadOwner(caller.From(ctx))
	if !ok {
		return nil, errUploadUnknown
	}
	if send {
		return s.uploads.claim(owner, ref)
	}
	return s.uploads.take(owner, ref)
}

func isUploadRef(src string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(src)), uploadRef)
}
