package abstract

import "io"

// BlobSource is an already-authorized byte source for a blob upload. It lets a
// transport hand the dispatcher a stream — a native file handle on the desktop,
// the request body over HTTP — without materializing the payload in a
// document or base64 round-tripping it through the message layer.
//
// The source is attached to the message context (see
// runtime/context.ContextWithBlobSource) and read by the upload handler. The
// store receives the reader directly, so nothing above the handler buffers the
// payload and the direct-upload size limit does not apply.
//
// Open returns a fresh reader; the caller owns closing it. Size is the
// declared length in bytes, or -1 when the transport cannot know it up front.
type BlobSource interface {
	Name() string
	Size() int64
	ContentType() string
	Open() (io.ReadCloser, error)
}
