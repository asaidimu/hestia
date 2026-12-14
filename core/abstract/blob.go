package abstract

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"
)

var ErrChecksumMismatch = errors.New("blob: chunk checksum mismatch")

// ByteRange is an inclusive [Start, End] slice of a blob whose complete
// length is Total. A non-nil Range on a Blob marks a partial (206) payload.
type ByteRange struct {
	Start int64
	End   int64
	Total int64
}

// Blob represents a payload chunk or stream moving through the pipeline.
type Blob struct {
	Data []byte

	ContentType   string
	Checksum      string
	TotalChecksum string
	Stream        io.Reader

	// Name is the original blob key, used as the download filename in a
	// Content-Disposition header.
	Name string

	// ETag and LastModified are response cache validators. ETag is unquoted;
	// transports quote it (falling back to TotalChecksum when empty).
	ETag         string
	LastModified time.Time

	// NotModified marks a conditional GET that matched the stored validators.
	// The transport answers 304 with the cache headers and no body.
	NotModified bool

	// Range is set when Data is only a slice of the stored blob. The HTTP
	// transport turns it into 206 + Content-Range; a nil Range means a full body.
	Range *ByteRange

	Offset    int64
	Size      int64
	TotalSize int64
	Release   func()
}

// Reader returns an io.Reader over the chunk payload.
func (b *Blob) Reader() io.Reader {
	if b.Stream != nil {
		return b.Stream
	}
	if len(b.Data) > 0 {
		return bytes.NewReader(b.Data)
	}
	return bytes.NewReader(nil)
}

// ChunkSize returns the actual byte length of this chunk.
func (b *Blob) ChunkSize() int64 {
	if b.Size > 0 {
		return b.Size
	}
	return int64(len(b.Data))
}

// Verify validates b.Data against b.Checksum if a checksum is present.
func (b *Blob) Verify() error {
	if b.Checksum == "" || len(b.Data) == 0 {
		return nil
	}
	hash := sha256.Sum256(b.Data)
	sum := hex.EncodeToString(hash[:])
	if !equalFold(sum, b.Checksum) {
		return fmt.Errorf("%w: expected %s, got %s", ErrChecksumMismatch, b.Checksum, sum)
	}
	return nil
}

// Free executes the Release hook if set, then clears references to free memory.
func (b *Blob) Free() {
	if b.Release != nil {
		b.Release()
		b.Release = nil
	}
	b.Data = nil
	b.Stream = nil
}

func equalFold(s1, s2 string) bool {
	return len(s1) == len(s2) && (s1 == s2 || bytes.EqualFold([]byte(s1), []byte(s2)))
}
