package context

import (
	"context"

	"github.com/asaidimu/hestia/core/abstract"
)

// blobSourceKey is unexported so no other package can collide with it.
type blobSourceKey struct{}

// ContextWithBlobSource attaches a streaming upload source to a message
// context. Transports that can hand the dispatcher a reader (a native file
// handle on the desktop, a request body on HTTP) use this instead of encoding
// the bytes into the input document's payload field.
func ContextWithBlobSource(ctx context.Context, src abstract.BlobSource) context.Context {
	return context.WithValue(ctx, blobSourceKey{}, src)
}

// BlobSourceFromContext returns the streaming upload source attached to ctx,
// if any. The upload handler prefers it over the buffered payload field.
func BlobSourceFromContext(ctx context.Context) (abstract.BlobSource, bool) {
	src, ok := ctx.Value(blobSourceKey{}).(abstract.BlobSource)
	return src, ok && src != nil
}
