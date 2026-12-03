package wails

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"

	"github.com/asaidimu/hestia/core/abstract"
	runtimecontext "github.com/asaidimu/hestia/core/runtime/context"
	dispatch "github.com/asaidimu/hestia/core/runtime/dispatch"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// BlobStreamName is the Wails stream native blob transfers ride on. It is a
// bidirectional byte channel owned by the asset server, so no local port is
// opened and no filesystem path ever crosses into JavaScript.
const BlobStreamName = "hestia:blob"

// LocalBlobRoute is where the host serves picked files back to JavaScript.
// Bytes are addressed by an opaque token and support HTTP Range so media
// elements can seek without copying the whole file into the webview.
const LocalBlobRoute = "/_hestia/local"

// localFileTokenTTL bounds how long a native pick stays usable. Tokens are
// released after upload, on explicit release, or when this TTL elapses; a
// stale token cannot silently read or re-upload a file the user picked for a
// different operation.
const localFileTokenTTL = 30 * time.Minute

// progressReportInterval throttles progress frames. Reading is far faster than
// a webview can render, so sending one frame per read would flood the stream.
const progressReportInterval = 100 * time.Millisecond

// FileFilter is a native-dialog filter. Patterns are semicolon-separated
// globs, e.g. "*.png;*.jpg".
type FileFilter struct {
	DisplayName string `json:"display_name"`
	Pattern     string `json:"pattern"`
}

// PickFileRequest configures the native open dialog.
type PickFileRequest struct {
	Title   string       `json:"title,omitempty"`
	Filters []FileFilter `json:"filters,omitempty"`
}

// PickedFile is the only thing JavaScript learns about a native pick: an
// opaque token plus display metadata. The path stays in Go.
type PickedFile struct {
	Token        string `json:"token"`
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	ContentType  string `json:"content_type"`
	LastModified int64  `json:"last_modified"`
	Cancelled    bool   `json:"cancelled"`
}

type localFileEntry struct {
	path        string
	name        string
	size        int64
	contentType string
	modTime     time.Time
	pickedAt    time.Time
}

type localFiles struct {
	mu      sync.Mutex
	entries map[string]localFileEntry
}

func newLocalFiles() *localFiles {
	return &localFiles{entries: make(map[string]localFileEntry)}
}

func (r *localFiles) put(e localFileEntry) (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", common.SystemErrorFrom(err).WithOperation("PickFile").WithMessage("generate file token")
	}
	token := hex.EncodeToString(raw[:])
	e.pickedAt = time.Now()
	r.mu.Lock()
	r.pruneLocked()
	r.entries[token] = e
	r.mu.Unlock()
	return token, nil
}

func (r *localFiles) expired(e localFileEntry) bool {
	return time.Since(e.pickedAt) > localFileTokenTTL
}

// pruneLocked drops expired tokens. Callers must hold r.mu.
func (r *localFiles) pruneLocked() {
	for token, entry := range r.entries {
		if r.expired(entry) {
			delete(r.entries, token)
		}
	}
}

// get returns a token without consuming it. Reads through the local file URL
// and uploads both use this; upload calls take() to make the token single-use.
func (r *localFiles) get(token string) (localFileEntry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.entries[token]
	if !ok {
		return localFileEntry{}, false
	}
	if r.expired(entry) {
		delete(r.entries, token)
		return localFileEntry{}, false
	}
	return entry, true
}

// take consumes a token. Expired or unknown tokens are reported as missing so
// the frontend can ask the user to pick again.
func (r *localFiles) take(token string) (localFileEntry, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry, ok := r.entries[token]
	if !ok {
		return localFileEntry{}, false
	}
	delete(r.entries, token)
	if r.expired(entry) {
		return localFileEntry{}, false
	}
	return entry, true
}

// release forgets a token. Idempotent.
func (r *localFiles) release(token string) {
	r.mu.Lock()
	delete(r.entries, token)
	r.mu.Unlock()
}

// fileSource is the local-mode abstract.BlobSource: the store copies bytes
// straight from the OS file the dialog selected.
type fileSource struct {
	path        string
	name        string
	size        int64
	contentType string
}

func (s fileSource) Name() string        { return s.name }
func (s fileSource) Size() int64         { return s.size }
func (s fileSource) ContentType() string { return s.contentType }

func (s fileSource) Open() (io.ReadCloser, error) {
	return os.Open(s.path)
}

// validatePickedFile rejects a token whose file changed after the pick. Size
// and modification time are cheap, and both must still match: anything else
// means the user edited or replaced the file between picking and uploading.
func validatePickedFile(entry localFileEntry) error {
	info, err := os.Stat(entry.path)
	if err != nil {
		return common.SystemErrorFrom(err).
			WithOperation("UploadBlob").
			WithPath(entry.path).
			WithMessage("the selected file is no longer available; pick it again")
	}
	if info.IsDir() || info.Size() != entry.size || !info.ModTime().Equal(entry.modTime) {
		return common.NewSystemError("PICK_STALE", "the selected file changed after it was picked; pick it again")
	}
	return nil
}

// progressSource wraps a BlobSource so every handler Open gets a reader that
// reports progress and stops when the operation context is cancelled.
type progressSource struct {
	inner  abstract.BlobSource
	ctx    context.Context
	report func(sent, total int64)
}

func (s progressSource) Name() string        { return s.inner.Name() }
func (s progressSource) Size() int64         { return s.inner.Size() }
func (s progressSource) ContentType() string { return s.inner.ContentType() }

func (s progressSource) Open() (io.ReadCloser, error) {
	rc, err := s.inner.Open()
	if err != nil {
		return nil, err
	}
	return newProgressReader(s.ctx, rc, s.inner.Size(), s.report), nil
}

type progressReader struct {
	rc         io.ReadCloser
	ctx        context.Context
	total      int64
	sent       int64
	lastReport time.Time
	report     func(sent, total int64)
}

func newProgressReader(ctx context.Context, rc io.ReadCloser, total int64, report func(sent, total int64)) *progressReader {
	return &progressReader{rc: rc, ctx: ctx, total: total, report: report}
}

func (p *progressReader) Read(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := p.rc.Read(b)
	if n > 0 {
		p.sent += int64(n)
		now := time.Now()
		if p.report != nil && (now.Sub(p.lastReport) >= progressReportInterval || (p.total > 0 && p.sent >= p.total)) {
			p.lastReport = now
			p.report(p.sent, p.total)
		}
	}
	return n, err
}

func (p *progressReader) Close() error {
	return p.rc.Close()
}

// blobStreamRequest is one control frame from the frontend.
type blobStreamRequest struct {
	Op          string `json:"op"`
	ID          string `json:"id"`
	Token       string `json:"token,omitempty"`
	Namespace   string `json:"ns,omitempty"`
	Key         string `json:"key,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Title       string `json:"title,omitempty"`
	Overwrite   bool   `json:"overwrite,omitempty"`
}

// blobStreamEvent is one frame sent to the frontend.
type blobStreamEvent struct {
	Op      string `json:"op"` // progress | done | error | cancelled
	ID      string `json:"id"`
	Sent    int64  `json:"sent,omitempty"`
	Total   int64  `json:"total,omitempty"`
	Data    any    `json:"data,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// blobSender is the slice of *application.StreamConn the protocol needs. It
// keeps the frame handling testable without a live webview.
type blobSender interface {
	SendJSON(v any) error
}

// blobStreamHandler serves the hestia:blob stream. Each operation runs on its
// own goroutine so a cancel frame can arrive while an upload is still copying.
func (a *Adapter) blobStreamHandler() application.StreamHandler {
	return func(c *application.StreamConn) {
		defer c.Close()
		conn := &blobConn{
			adapter: a,
			ctx:     c.Context(),
			send:    c,
			ops:     make(map[string]context.CancelFunc),
		}
		for {
			var req blobStreamRequest
			if err := c.ReceiveJSON(&req); err != nil {
				// Reload, window close or shutdown. Closing the connection
				// cancels every operation through c.Context().
				conn.abortAll()
				return
			}
			conn.handle(req)
		}
	}
}

type blobConn struct {
	adapter *Adapter
	ctx     context.Context
	send    blobSender

	mu  sync.Mutex
	ops map[string]context.CancelFunc
}

func (b *blobConn) handle(req blobStreamRequest) {
	if req.Op == "cancel" {
		b.cancel(req.ID)
		return
	}
	if req.ID == "" {
		b.emit(blobStreamEvent{Op: "error", Code: "INVALID_REQUEST", Message: "id is required"})
		return
	}

	opCtx, cancel := context.WithCancel(b.ctx)
	b.mu.Lock()
	b.ops[req.ID] = cancel
	b.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			b.mu.Lock()
			delete(b.ops, req.ID)
			b.mu.Unlock()
		}()
		switch req.Op {
		case "upload":
			b.upload(opCtx, req)
		case "download":
			b.download(opCtx, req)
		default:
			b.emit(blobStreamEvent{Op: "error", ID: req.ID, Code: "INVALID_REQUEST", Message: fmt.Sprintf("unknown op %q", req.Op)})
		}
	}()
}

func (b *blobConn) cancel(id string) {
	b.mu.Lock()
	cancel, ok := b.ops[id]
	b.mu.Unlock()
	if ok {
		cancel()
	}
}

func (b *blobConn) abortAll() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, cancel := range b.ops {
		cancel()
		delete(b.ops, id)
	}
}

func (b *blobConn) emit(ev blobStreamEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	_ = b.send.SendJSON(ev)
}

func (b *blobConn) emitProgress(id string, sent, total int64) {
	b.emit(blobStreamEvent{Op: "progress", ID: id, Sent: sent, Total: total})
}

func (b *blobConn) emitError(id string, err error) {
	code := "INTERNAL_ERROR"
	message := err.Error()
	var sysErr *common.SystemError
	switch {
	case errors.As(err, &sysErr):
		code = sysErr.Code
	case errors.Is(err, context.Canceled):
		code = "CANCELLED"
	case errors.Is(err, context.DeadlineExceeded):
		code = "TIMEOUT"
	}
	if errors.Is(err, context.Canceled) {
		b.emit(blobStreamEvent{Op: "cancelled", ID: id})
		return
	}
	b.emit(blobStreamEvent{Op: "error", ID: id, Code: code, Message: message})
}

// upload copies a previously picked file into the blob store. The bytes never
// enter JavaScript: Go opens the path the user chose, the store streams from
// that handle, and only progress plus the resulting metadata cross the stream.
func (b *blobConn) upload(ctx context.Context, req blobStreamRequest) {
	if err := ctx.Err(); err != nil {
		b.emitError(req.ID, err)
		return
	}
	if req.Namespace == "" || req.Key == "" {
		b.emitError(req.ID, common.NewSystemError("VALIDATION_ERROR", "namespace and key are required"))
		return
	}

	entry, ok := b.adapter.files.take(req.Token)
	if !ok {
		b.emitError(req.ID, common.NewSystemError("PICK_EXPIRED", "the selected file token is unknown, expired or already used; pick the file again"))
		return
	}
	if err := validatePickedFile(entry); err != nil {
		b.emitError(req.ID, err)
		return
	}

	contentType := req.ContentType
	if contentType == "" {
		contentType = entry.contentType
	}

	doc := data.MustNewDocument(map[string]any{}, ctx)
	doc.Set("arguments", map[string]any{"ns": req.Namespace, "key": req.Key})
	mods := map[string]any{}
	if req.Overwrite {
		mods["overwrite"] = "true"
	}
	doc.Set("modifiers", mods)
	if contentType != "" {
		doc.Set("context", map[string]any{"content_type": contentType})
	}

	if schema := b.adapter.lookupSchema("system:blobs:blob:upload"); schema != nil {
		if issues, valid := dispatch.ValidateInputDocument(schema, doc); !valid {
			b.emitError(req.ID, common.NewSystemError("VALIDATION_ERROR", "input validation failed").WithIssues(issues))
			return
		}
	}

	ctx = b.adapter.nativeContext(ctx)
	src := progressSource{
		inner: fileSource{
			path:        entry.path,
			name:        entry.name,
			size:        entry.size,
			contentType: contentType,
		},
		ctx: ctx,
		report: func(sent, total int64) {
			b.emitProgress(req.ID, sent, total)
		},
	}
	b.emitProgress(req.ID, 0, entry.size)

	ctx = runtimecontext.ContextWithBlobSource(ctx, src)
	msg := dispatch.NewMessage("system:blobs:blob:upload", ctx, doc)
	result, err := dispatch.Await(ctx, b.adapter.opts.Dispatcher, msg)
	if err != nil {
		b.emitError(req.ID, err)
		return
	}
	defer result.Release()

	var payload any
	if result.Document != nil {
		if sane, err := result.Document.Sanitize(); err == nil && sane != nil {
			payload = sane.ToMap()
		}
	}
	b.emit(blobStreamEvent{Op: "done", ID: req.ID, Data: payload})
}

// download streams a blob straight into a path chosen with the native save
// dialog. The partial file is removed if the copy is cancelled or fails, so a
// cancelled save never leaves a truncated blob behind.
func (b *blobConn) download(ctx context.Context, req blobStreamRequest) {
	if err := ctx.Err(); err != nil {
		b.emitError(req.ID, err)
		return
	}
	if req.Namespace == "" || req.Key == "" {
		b.emitError(req.ID, common.NewSystemError("VALIDATION_ERROR", "namespace and key are required"))
		return
	}

	meta, err := b.adapter.DispatchResultWithContext(ctx, Request{
		Name:      "system:blobs:blob:head",
		Arguments: map[string]string{"ns": req.Namespace, "key": req.Key},
	})
	if err != nil {
		b.emitError(req.ID, err)
		return
	}
	name := filepath.Base(req.Key)
	var size int64
	if meta.Document != nil {
		if v, err := meta.Document.GetString("key"); err == nil && v != "" {
			name = filepath.Base(v)
		}
		if v, err := meta.Document.GetInt("size"); err == nil && v > 0 {
			size = int64(v)
		}
	}
	meta.Release()

	app := application.Get()
	if app == nil {
		b.emitError(req.ID, common.NewSystemError("APP_UNAVAILABLE", "the Wails application is not running"))
		return
	}
	title := req.Title
	if title == "" {
		title = "Save blob"
	}
	save := app.Dialog.SaveFile()
	save.SetOptions(&application.SaveFileDialogOptions{
		Title:    title,
		Filename: name,
	})
	target, err := save.PromptForSingleSelection()
	if err != nil {
		b.emitError(req.ID, common.SystemErrorFrom(err).WithOperation("SaveFile").WithMessage("choose save location"))
		return
	}
	if target == "" {
		b.emit(blobStreamEvent{Op: "cancelled", ID: req.ID})
		return
	}

	result, err := b.adapter.DispatchResultWithContext(ctx, Request{
		Name:      "system:blobs:blob:download",
		Arguments: map[string]string{"ns": req.Namespace, "key": req.Key},
	})
	if err != nil {
		b.emitError(req.ID, err)
		return
	}
	defer result.Release()

	if result.Blob.Stream == nil && result.Blob.Data == nil {
		b.emitError(req.ID, common.NewSystemError("NOT_FOUND", "blob body is unavailable"))
		return
	}
	total := result.Blob.Size
	if total <= 0 {
		total = size
	}
	b.emitProgress(req.ID, 0, total)

	file, err := os.Create(target)
	if err != nil {
		b.emitError(req.ID, common.SystemErrorFrom(err).WithOperation("CreateFile").WithPath(target).WithMessage("create destination file"))
		return
	}

	reader := newProgressReader(ctx, io.NopCloser(result.Blob.Reader()), total, func(sent, _ int64) {
		b.emitProgress(req.ID, sent, total)
	})
	written, copyErr := io.Copy(file, reader)
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(target)
		if copyErr == nil {
			copyErr = closeErr
		}
		b.emitError(req.ID, copyErr)
		return
	}

	b.emit(blobStreamEvent{Op: "done", ID: req.ID, Data: map[string]any{
		"name":  filepath.Base(target),
		"bytes": written,
	}})
}

// PickFile opens the native file dialog in local mode and returns a single-use
// token plus display metadata. The path is retained in Go's registry only.
func (a *Adapter) PickFile(req PickFileRequest) (PickedFile, error) {
	files, err := a.pickFiles(req, false)
	if err != nil {
		return PickedFile{}, err
	}
	if len(files) == 0 {
		return PickedFile{Cancelled: true}, nil
	}
	return files[0], nil
}

// PickFiles opens the native file dialog with multi-selection enabled and
// returns a single-use token per file. Callers upload each token as its own
// `upload` operation on the hestia:blob stream.
func (a *Adapter) PickFiles(req PickFileRequest) ([]PickedFile, error) {
	return a.pickFiles(req, true)
}

func (a *Adapter) pickFiles(req PickFileRequest, multiple bool) ([]PickedFile, error) {
	if !a.localMode() {
		return nil, common.NewSystemError("LOCAL_MODE_ONLY", "native file dialogs are only available in local run mode")
	}
	app := application.Get()
	if app == nil {
		return nil, common.NewSystemError("APP_UNAVAILABLE", "the Wails application is not running")
	}

	dialog := app.Dialog.OpenFile()
	dialog.CanChooseFiles(true)
	dialog.CanChooseDirectories(false)
	if req.Title != "" {
		dialog.SetTitle(req.Title)
	}
	for _, f := range req.Filters {
		if f.DisplayName == "" && f.Pattern == "" {
			continue
		}
		dialog.AddFilter(f.DisplayName, f.Pattern)
	}

	var paths []string
	if multiple {
		selected, err := dialog.PromptForMultipleSelection()
		if err != nil {
			return nil, common.SystemErrorFrom(err).WithOperation("PickFiles").WithMessage("open file dialog")
		}
		paths = selected
	} else {
		path, err := dialog.PromptForSingleSelection()
		if err != nil {
			return nil, common.SystemErrorFrom(err).WithOperation("PickFile").WithMessage("open file dialog")
		}
		if path != "" {
			paths = []string{path}
		}
	}

	picked := make([]PickedFile, 0, len(paths))
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, common.SystemErrorFrom(err).WithOperation("PickFile").WithPath(path).WithMessage("stat selected file")
		}
		if info.IsDir() {
			return nil, common.NewSystemError("VALIDATION_ERROR", "a directory was selected; choose files")
		}

		entry := localFileEntry{
			path:        path,
			name:        filepath.Base(path),
			size:        info.Size(),
			contentType: detectFileContentType(path),
			modTime:     info.ModTime(),
		}
		token, err := a.files.put(entry)
		if err != nil {
			return nil, err
		}
		picked = append(picked, PickedFile{
			Token:        token,
			Name:         entry.name,
			Size:         entry.size,
			ContentType:  entry.contentType,
			LastModified: entry.modTime.UnixMilli(),
		})
	}
	return picked, nil
}

// ReleaseFile forgets a native pick token. The SDK calls it after an upload or
// when a picked source is discarded; the TTL remains a backstop. Idempotent.
func (a *Adapter) ReleaseFile(token string) error {
	a.files.release(token)
	return nil
}

// localFileHandler serves a picked file to the webview under an opaque token.
// It supports Range, HEAD, conditional requests and Last-Modified through
// http.ServeContent, so audio/video previews can seek without copying the file
// into JavaScript.
func (a *Adapter) localFileHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.localMode() {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !sameOrigin(r) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}

		token := strings.TrimPrefix(r.URL.Path, LocalBlobRoute)
		token = strings.TrimPrefix(token, "/")
		if token == "" || strings.Contains(token, "/") {
			http.NotFound(w, r)
			return
		}

		entry, ok := a.files.get(token)
		if !ok {
			http.Error(w, "the picked file is unknown or expired; pick it again", http.StatusGone)
			return
		}

		file, err := os.Open(entry.path)
		if err != nil {
			http.Error(w, "the picked file is no longer available", http.StatusGone)
			return
		}
		defer file.Close()

		info, err := file.Stat()
		if err != nil || info.IsDir() {
			http.Error(w, "the picked file is no longer available", http.StatusGone)
			return
		}
		if info.Size() != entry.size || !info.ModTime().Equal(entry.modTime) {
			http.Error(w, "the picked file changed after it was selected; pick it again", http.StatusGone)
			return
		}

		contentType := entry.contentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Accept-Ranges", "bytes")
		http.ServeContent(w, r, entry.name, info.ModTime(), file)
	})
}

// sameOrigin is a defence-in-depth check for the local file route. Requests
// with no Origin (navigations, media elements) are allowed; a present Origin
// must match the host serving the asset.
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" {
		return false
	}
	return strings.EqualFold(parsed.Host, r.Host)
}

// detectFileContentType prefers the extension (cheap and stable) and falls
// back to sniffing the first 512 bytes for extensionless files.
func detectFileContentType(path string) string {
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); ct != "" {
		return ct
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	var buf [512]byte
	n, _ := f.Read(buf[:])
	if n == 0 {
		return ""
	}
	return http.DetectContentType(buf[:n])
}

// RegisterBlobStream installs the native blob-transfer stream. It is a no-op
// outside local mode; remote deployments keep bytes on HTTP.
func RegisterBlobStream(app *application.App, a *Adapter) {
	if app == nil || a == nil || !a.localMode() {
		return
	}
	app.HandleStream(BlobStreamName, a.blobStreamHandler())
}
