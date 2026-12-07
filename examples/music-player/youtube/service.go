package youtube

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
	"github.com/asaidimu/go-anansi/v8/core/data"
	"github.com/asaidimu/go-anansi/v8/core/persistence/base"
	"github.com/asaidimu/go-anansi/v8/core/query"
	blobutil "github.com/asaidimu/hestia/core/system/blobs/store"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

const (
	nsAudio    = "audio"
	nsArtwork  = "artwork"
	collArtist = "artists"
	collAlbum  = "albums"
	collTrack  = "tracks"

	contentTypeJPEG = "image/jpeg"
	contentTypeMP3  = "audio/mpeg"

	jobTimeout = 30 * time.Minute
)

var (
	ErrURLRequired            = common.NewSystemError("YOUTUBE_URL_REQUIRED", "a YouTube URL is required")
	ErrURLUnsupported         = common.NewSystemError("YOUTUBE_URL_UNSUPPORTED", "only YouTube URLs are supported")
	ErrToolUnavailable        = common.NewSystemError("YOUTUBE_TOOL_UNAVAILABLE", "yt-dlp is not available")
	ErrJobNotFound            = common.NewSystemError("YOUTUBE_JOB_NOT_FOUND", "import job not found")
	ErrPersistenceUnavailable = common.NewSystemError("YOUTUBE_PERSISTENCE_UNAVAILABLE", "persistence is not available")
	ErrBlobStoreUnavailable   = common.NewSystemError("YOUTUBE_BLOB_STORE_UNAVAILABLE", "blob store is not available")
)

// Service provides YouTube playlist import. It auto-fetches the correct
// yt-dlp binary into the app data directory and writes results into Hestia
// collections + blob namespaces.
type Service struct {
	persist base.Persistence
	blobs   *blobutil.Service
	dataDir string
	logger  *zap.Logger

	binMu   sync.Mutex
	binPath string

	mu   sync.Mutex
	jobs map[string]*Job
}

// Job tracks an import.
type Job struct {
	ID       string  `json:"id"`
	URL      string  `json:"url"`
	Status   string  `json:"status"`
	Progress float64 `json:"progress"`
	Message  string  `json:"message"`
	AlbumID  string  `json:"albumId,omitempty"`
	Error    string  `json:"error,omitempty"`
	Created  int64   `json:"created"`

	cancel context.CancelFunc
}

type trackFile struct {
	Title    string
	Path     string
	Thumb    string
	Duration float64
	TrackNum int
}

// New creates the service with the persistence and blob services it needs.
func New(persist base.Persistence, blobs *blobutil.Service, dataDir string, logger *zap.Logger) *Service {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Service{
		persist: persist,
		blobs:   blobs,
		dataDir: dataDir,
		logger:  logger,
		jobs:    make(map[string]*Job),
	}
}

// Warmup fetches the yt-dlp binary without blocking application start. The
// first import retries if the background attempt failed.
func (s *Service) Warmup() {
	if err := s.EnsureReady(); err != nil {
		s.logger.Warn("youtube: yt-dlp not ready yet (will retry on first import)", zap.Error(err))
	}
}

// EnsureReady downloads the platform yt-dlp binary if needed.
func (s *Service) EnsureReady() error {
	s.binMu.Lock()
	defer s.binMu.Unlock()
	if s.binPath != "" {
		return nil
	}
	p, err := EnsureBinary(s.dataDir)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("ensure yt-dlp")
	}
	s.binPath = p
	return nil
}

// StartImport begins importing a YouTube playlist or video as an album.
func (s *Service) StartImport(url string) (*Job, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return nil, ErrURLRequired
	}
	if !strings.Contains(url, "youtube.com") && !strings.Contains(url, "youtu.be") {
		return nil, ErrURLUnsupported
	}

	ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)

	id := uuid.New().String()
	job := &Job{
		ID:      id,
		URL:     url,
		Status:  "queued",
		Message: "Queued",
		Created: time.Now().Unix(),
		cancel:  cancel,
	}
	s.mu.Lock()
	s.jobs[id] = job
	s.mu.Unlock()

	go s.run(ctx, id)

	return s.GetJob(id)
}

// GetJob returns a snapshot of the job.
func (s *Service) GetJob(id string) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return nil, ErrJobNotFound
	}
	cp := *j
	return &cp, nil
}

// Cancel stops a running job. Terminal jobs are returned unchanged.
func (s *Service) Cancel(id string) (*Job, error) {
	s.mu.Lock()
	j, ok := s.jobs[id]
	if !ok {
		s.mu.Unlock()
		return nil, ErrJobNotFound
	}
	cancel := j.cancel
	terminal := j.Status == "done" || j.Status == "error" || j.Status == "cancelled"
	s.mu.Unlock()

	if terminal {
		return s.GetJob(id)
	}
	if cancel != nil {
		cancel()
	}
	s.set(id, "cancelled", "Import cancelled", 0, "", "")
	return s.GetJob(id)
}

// ListJobs returns recent jobs (newest first).
func (s *Service) ListJobs() []*Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		cp := *j
		out = append(out, &cp)
	}
	for i := 0; i < len(out); i++ {
		for k := i + 1; k < len(out); k++ {
			if out[k].Created > out[i].Created {
				out[i], out[k] = out[k], out[i]
			}
		}
	}
	return out
}

func (s *Service) set(jobID, status, msg string, progress float64, errMsg, albumID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[jobID]; ok {
		j.Status = status
		j.Message = msg
		j.Progress = progress
		if errMsg != "" {
			j.Error = errMsg
		}
		if albumID != "" {
			j.AlbumID = albumID
		}
	}
}

// cancelled marks the job as cancelled when its context is done.
func (s *Service) cancelled(ctx context.Context, jobID string) bool {
	if ctx.Err() == nil {
		return false
	}
	s.set(jobID, "cancelled", "Import cancelled", 0, "", "")
	return true
}

// fail records a stage error unless the job was cancelled first.
func (s *Service) fail(ctx context.Context, jobID, message string, err error) {
	if s.cancelled(ctx, jobID) {
		return
	}
	s.set(jobID, "error", message, 0, err.Error(), "")
}

func (s *Service) bin() string {
	s.binMu.Lock()
	defer s.binMu.Unlock()
	return s.binPath
}

func (s *Service) run(ctx context.Context, jobID string) {
	if s.cancelled(ctx, jobID) {
		return
	}

	// yt-dlp may still be downloading from the background warm-up. Keep that
	// inside the job so creating an import returns immediately and the dialog
	// can render the "preparing" stage instead of freezing on "Starting…".
	s.set(jobID, "preparing", "Preparing downloader…", 1, "", "")
	if err := s.EnsureReady(); err != nil {
		s.fail(ctx, jobID, "yt-dlp is unavailable", ErrToolUnavailable.WithCause(err))
		return
	}
	if s.cancelled(ctx, jobID) {
		return
	}
	s.set(jobID, "extracting", "Extracting playlist info…", 3, "", "")

	job, err := s.GetJob(jobID)
	if err != nil {
		return
	}

	extractCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	cmd := exec.CommandContext(extractCtx, s.bin(),
		"--flat-playlist", "-J", "--no-warnings", job.URL)
	out, err := cmd.Output()
	cancel()
	if err != nil {
		s.fail(ctx, jobID, "Failed to extract playlist info", err)
		return
	}

	var info struct {
		Title      string `json:"title"`
		ID         string `json:"id"`
		Uploader   string `json:"uploader"`
		Channel    string `json:"channel"`
		WebpageURL string `json:"webpage_url"`
		Entries    []struct {
			ID         string  `json:"id"`
			Title      string  `json:"title"`
			URL        string  `json:"url"`
			Duration   float64 `json:"duration"`
			WebpageURL string  `json:"webpage_url"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(out, &info); err != nil {
		s.fail(ctx, jobID, "Invalid playlist data", err)
		return
	}

	type entry struct {
		ID, Title, URL string
		Duration       float64
	}
	var entries []entry
	if len(info.Entries) > 0 {
		for _, e := range info.Entries {
			u := e.URL
			if u == "" {
				u = e.WebpageURL
			}
			if u == "" && e.ID != "" {
				u = "https://www.youtube.com/watch?v=" + e.ID
			}
			if u == "" {
				continue
			}
			entries = append(entries, entry{ID: e.ID, Title: e.Title, URL: u, Duration: e.Duration})
		}
	} else if info.ID != "" {
		u := info.WebpageURL
		if u == "" {
			u = "https://www.youtube.com/watch?v=" + info.ID
		}
		entries = append(entries, entry{ID: info.ID, Title: info.Title, URL: u})
	}

	if len(entries) == 0 {
		s.fail(ctx, jobID, "No videos found in the link", common.NewSystemError("YOUTUBE_EMPTY_PLAYLIST", "empty playlist"))
		return
	}

	albumTitle := info.Title
	if albumTitle == "" {
		albumTitle = "YouTube Import"
	}
	artistName := info.Uploader
	if artistName == "" {
		artistName = info.Channel
	}
	if artistName == "" {
		artistName = "YouTube"
	}

	s.set(jobID, "downloading", "Downloading "+strconv.Itoa(len(entries))+" tracks…", 5, "", "")

	tmpDir, err := os.MkdirTemp(s.dataDir, "yt-import-*")
	if err != nil {
		s.fail(ctx, jobID, "Temp dir failed", err)
		return
	}
	defer os.RemoveAll(tmpDir)

	var tracks []trackFile
	total := len(entries)
	progressRe := regexp.MustCompile(`(\d+(?:\.\d+)?)%`)

	for i, e := range entries {
		if s.cancelled(ctx, jobID) {
			return
		}
		baseProg := 5 + float64(i)/float64(total)*65
		s.set(jobID, "downloading",
			"Downloading "+strconv.Itoa(i+1)+"/"+strconv.Itoa(total)+": "+e.Title,
			baseProg, "", "")

		outTmpl := filepath.Join(tmpDir, e.ID+".%(ext)s")
		cmd := exec.CommandContext(ctx, s.bin(),
			"-f", "bestaudio/best",
			"--extract-audio",
			"--audio-format", "mp3",
			"--audio-quality", "0",
			"--write-thumbnail",
			"--convert-thumbnails", "jpg",
			"-o", outTmpl,
			"--no-warnings",
			"--newline",
			"--no-playlist",
			e.URL,
		)
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			continue
		}
		if err := cmd.Start(); err != nil {
			continue
		}
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			line := sc.Text()
			if m := progressRe.FindStringSubmatch(line); len(m) > 1 {
				if p, err := strconv.ParseFloat(m[1], 64); err == nil {
					s.set(jobID, "downloading",
						"Downloading "+strconv.Itoa(i+1)+"/"+strconv.Itoa(total)+" ("+strconv.FormatFloat(p, 'f', 0, 64)+"%): "+e.Title,
						baseProg+p/100*(65/float64(total)), "", "")
				}
			}
		}
		_ = cmd.Wait()
		if s.cancelled(ctx, jobID) {
			return
		}

		matches, _ := filepath.Glob(filepath.Join(tmpDir, e.ID+"*.mp3"))
		if len(matches) == 0 {
			matches, _ = filepath.Glob(filepath.Join(tmpDir, e.ID+".*"))
			var filtered []string
			for _, m := range matches {
				ext := strings.ToLower(filepath.Ext(m))
				if ext == ".mp3" || ext == ".m4a" || ext == ".opus" || ext == ".webm" || ext == ".ogg" {
					filtered = append(filtered, m)
				}
			}
			matches = filtered
		}
		if len(matches) == 0 {
			continue
		}
		thumb := ""
		if tm, _ := filepath.Glob(filepath.Join(tmpDir, e.ID+"*.jpg")); len(tm) > 0 {
			thumb = tm[0]
		}
		tracks = append(tracks, trackFile{
			Title:    e.Title,
			Path:     matches[0],
			Thumb:    thumb,
			Duration: e.Duration,
			TrackNum: i + 1,
		})
	}

	if len(tracks) == 0 {
		s.fail(ctx, jobID, "No tracks could be downloaded", common.NewSystemError("YOUTUBE_NO_AUDIO", "yt-dlp produced no audio"))
		return
	}

	s.set(jobID, "importing", "Creating album and uploading files…", 75, "", "")

	albumID, err := s.importIntoHestia(ctx, jobID, artistName, albumTitle, tracks)
	if err != nil {
		s.fail(ctx, jobID, "Failed to save to library", err)
		return
	}

	s.set(jobID, "done",
		"Imported “"+albumTitle+"” — "+strconv.Itoa(len(tracks))+" tracks",
		100, "", albumID)
}

func (s *Service) importIntoHestia(ctx context.Context, jobID, artistName, albumTitle string, tracks []trackFile) (string, error) {
	if s.persist == nil {
		return "", ErrPersistenceUnavailable
	}
	if s.blobs == nil {
		return "", ErrBlobStoreUnavailable
	}
	if err := s.ensureNamespace(ctx, nsArtwork); err != nil {
		return "", err
	}
	if err := s.ensureNamespace(ctx, nsAudio); err != nil {
		return "", err
	}

	artistID, err := s.findOrCreateArtist(ctx, artistName)
	if err != nil {
		return "", common.SystemErrorFrom(err).WithOperation("find or create artist")
	}

	var coverRef map[string]any
	for _, t := range tracks {
		if t.Thumb == "" {
			continue
		}
		key := "yt-" + uuid.New().String() + ".jpg"
		if err := s.putBlobFile(ctx, nsArtwork, key, t.Thumb, contentTypeJPEG); err == nil {
			coverRef = map[string]any{"namespace": nsArtwork, "key": key}
			break
		}
	}

	albumData := map[string]any{
		"title":    albumTitle,
		"artistId": artistID,
		"year":     time.Now().Year(),
	}
	if coverRef != nil {
		albumData["cover"] = coverRef
	}

	albums, err := s.persist.Collection(ctx, collAlbum)
	if err != nil {
		return "", common.SystemErrorFrom(err).WithOperation("open albums collection")
	}
	albumRes, err := albums.CreateOne(ctx, data.MustNewDocument(albumData, ctx))
	if err != nil {
		return "", common.SystemErrorFrom(err).WithOperation("create album")
	}
	albumID := extractID(albumRes)

	tracksCol, err := s.persist.Collection(ctx, collTrack)
	if err != nil {
		return "", common.SystemErrorFrom(err).WithOperation("open tracks collection")
	}

	for i, t := range tracks {
		if s.cancelled(ctx, jobID) {
			return "", context.Canceled
		}
		prog := 75 + float64(i)/float64(len(tracks))*20
		s.set(jobID, "importing",
			"Uploading track "+strconv.Itoa(i+1)+"/"+strconv.Itoa(len(tracks))+"…", prog, "", "")

		audioKey := "yt-" + uuid.New().String() + ".mp3"
		if err := s.putBlobFile(ctx, nsAudio, audioKey, t.Path, contentTypeMP3); err != nil {
			continue
		}

		doc := data.MustNewDocument(map[string]any{
			"title":       t.Title,
			"artistId":    artistID,
			"albumId":     albumID,
			"trackNumber": t.TrackNum,
			"durationSec": int(t.Duration + 0.5),
			"playCount":   0,
			"audio":       map[string]any{"namespace": nsAudio, "key": audioKey},
		}, ctx)
		if _, err := tracksCol.CreateOne(ctx, doc); err != nil {
			continue
		}
	}

	return albumID, nil
}

func (s *Service) findOrCreateArtist(ctx context.Context, name string) (string, error) {
	col, err := s.persist.Collection(ctx, collArtist)
	if err != nil {
		return "", err
	}

	q := query.NewQueryBuilder().
		Where("name").Eq(name).
		Limit(1).
		Build()

	res, err := col.Read(ctx, &q)
	if err != nil {
		return "", err // propagate, don't silently fall through
	}
	if res != nil && len(res.Data) > 0 {
		id := extractIDFromDoc(res.Data[0])
		if id == "" {
			return "", common.NewSystemError("YOUTUBE_ARTIST_INVALID", "artist exists but has no id").WithPath(name)
		}
		return id, nil
	}

	doc := data.MustNewDocument(map[string]any{"name": name}, ctx)
	created, err := col.CreateOne(ctx, doc)
	if err != nil {
		return "", err
	}
	return extractID(created), nil
}

// ensureNamespace checks that the importer's blob namespaces exist. They are
// part of the app's provisioning, so a missing one is a setup error rather
// than something the importer should silently create behind the blob service.
func (s *Service) ensureNamespace(ctx context.Context, ns string) error {
	if _, err := s.blobs.GetNamespace(ctx, ns); err != nil {
		return common.SystemErrorFrom(err).
			WithOperation("check blob namespace").
			WithPath(ns).
			WithMessage("blob namespace is missing; create it from Studio → Backend setup")
	}
	return nil
}

// putBlobFile writes a local file into a namespace through the blob service,
// so it lands in the same index the download and streaming routes read.
func (s *Service) putBlobFile(ctx context.Context, namespace, key, srcPath, contentType string) error {
	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = s.blobs.Namespace(namespace).Put(ctx, key, contentType, f)
	return err
}

func extractID(res any) string {
	switch v := res.(type) {
	case string:
		return v
	case base.CreateResult:
		return extractIDFromDoc(v.Data)
	case data.Documenter:
		return extractIDFromDoc(v)
	case interface{ ID() string }:
		return v.ID()
	default:
		s := fmt.Sprint(res)
		if len(s) > 8 && !strings.Contains(s, " ") {
			return s
		}
	}
	return uuid.New().String()
}

func extractIDFromDoc(d data.Documenter) string {
	if d == nil {
		return ""
	}
	return d.ID()
}
