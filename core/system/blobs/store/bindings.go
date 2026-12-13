package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/asaidimu/go-anansi/v8/core/common"
)

// ErrStageBindingNotFound is returned when a resumable upload session has no
// recorded binding (unknown id, or the binding was already consumed/aborted).
var ErrStageBindingNotFound = common.NewSystemError("STAGE_BINDING_NOT_FOUND", "upload session binding not found")

// StageBinding records the authorisation context of a resumable upload at the
// moment it began: which namespace was authorised, which principal began it,
// and whether that caller accepted overwriting an existing key.
//
// The staging manager persists bytes and the target key, but not the
// authorisation decision. Without this record the session id is the only
// capability, so a caller authorised in namespace A could finish a session
// begun in namespace B, and a complete call could silently drop the overwrite
// decision made at begin.
type StageBinding struct {
	SessionID string    `json:"session_id"`
	Namespace string    `json:"namespace"`
	Key       string    `json:"key"`
	Principal string    `json:"principal"`
	Overwrite bool      `json:"overwrite"`
	CreatedAt time.Time `json:"created_at"`
}

// stageBindingMaxAge bounds how long an abandoned binding lingers. It matches
// the staging reaper's idle window (6h) with headroom; bindings are also
// deleted eagerly on complete/abort.
const stageBindingMaxAge = 24 * time.Hour

// StageBindings is a small JSON sidecar store for StageBinding records. It
// lives next to the staging directory so a resumed upload keeps its
// authorisation context across process restarts.
type StageBindings struct {
	dir string
	now func() time.Time
}

// NewStageBindings creates (if needed) the binding directory.
func NewStageBindings(dir string) (*StageBindings, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, common.SystemErrorFrom(err).WithOperation("NewStageBindings").WithMessage("create binding directory")
	}
	return &StageBindings{dir: dir, now: time.Now}, nil
}

// Put records b. The write is atomic (temp file + rename).
func (s *StageBindings) Put(b StageBinding) error {
	if !validStageBindingID(b.SessionID) {
		return common.NewSystemError("INVALID_SESSION_ID", "invalid session id")
	}
	if b.CreatedAt.IsZero() {
		b.CreatedAt = s.now().UTC()
	}
	payload, err := json.Marshal(b)
	if err != nil {
		return common.SystemErrorFrom(err).WithOperation("StageBindings.Put").WithMessage("encode binding")
	}
	tmp := s.path(b.SessionID) + ".tmp"
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		return common.SystemErrorFrom(err).WithOperation("StageBindings.Put").WithMessage("write binding")
	}
	if err := os.Rename(tmp, s.path(b.SessionID)); err != nil {
		_ = os.Remove(tmp)
		return common.SystemErrorFrom(err).WithOperation("StageBindings.Put").WithMessage("commit binding")
	}
	s.prune()
	return nil
}

// Get returns the binding for sessionID, or ErrStageBindingNotFound.
func (s *StageBindings) Get(sessionID string) (StageBinding, error) {
	if !validStageBindingID(sessionID) {
		return StageBinding{}, ErrStageBindingNotFound
	}
	payload, err := os.ReadFile(s.path(sessionID))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return StageBinding{}, ErrStageBindingNotFound
		}
		return StageBinding{}, common.SystemErrorFrom(err).WithOperation("StageBindings.Get").WithMessage("read binding")
	}
	var b StageBinding
	if err := json.Unmarshal(payload, &b); err != nil {
		// A corrupt record must not be treated as absent: fail the request
		// rather than silently dropping the namespace/principal checks.
		return StageBinding{}, common.SystemErrorFrom(err).WithOperation("StageBindings.Get").WithMessage("decode binding")
	}
	return b, nil
}

// Delete removes the binding for sessionID. Missing records are not an error.
func (s *StageBindings) Delete(sessionID string) error {
	if !validStageBindingID(sessionID) {
		return nil
	}
	if err := os.Remove(s.path(sessionID)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return common.SystemErrorFrom(err).WithOperation("StageBindings.Delete").WithMessage("delete binding")
	}
	return nil
}

func (s *StageBindings) path(sessionID string) string {
	return filepath.Join(s.dir, sessionID+".json")
}

// prune opportunistically removes bindings abandoned long ago. Errors are
// ignored: pruning is housekeeping, never a reason to fail an upload.
func (s *StageBindings) prune() {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	cutoff := s.now().Add(-stageBindingMaxAge)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(s.dir, e.Name()))
	}
}

// validStageBindingID mirrors the staging manager's rule: a session id is
// 32 lowercase hex characters. Validating here also keeps a caller-supplied
// header from escaping the binding directory.
func validStageBindingID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		default:
			return false
		}
	}
	return true
}
