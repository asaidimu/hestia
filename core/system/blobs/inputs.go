package blobs

type NsInput struct {
	NS string `input:"arguments.ns"`
}

// NsDeleteInput is namespace deletion plus the explicit force confirmation
// required to destroy a non-empty namespace.
type NsDeleteInput struct {
	NS    string `input:"arguments.ns"`
	Force string `input:"modifiers.force"`
}

type NsCreateInput struct {
	NS          string            `input:"arguments.ns"`
	DisplayName string            `input:"payload.display_name"`
	Public      bool              `input:"payload.public"`
	Custom      map[string]string `input:"payload.custom"`
}

type BlobKeyInput struct {
	NS  string `input:"arguments.ns"`
	Key string `input:"arguments.key"`
}

// BlobDownloadInput is BlobKeyInput plus the HTTP conditional-request headers.
// Kept in sync with model.BlobDownloadInput until the duplicate input types are
// merged (todo/pending/blobs_refactor.md).
type BlobDownloadInput struct {
	NS              string `input:"arguments.ns"`
	Key             string `input:"arguments.key"`
	Range           string `input:"context.range"`
	IfNoneMatch     string `input:"context.if_none_match"`
	IfModifiedSince string `input:"context.if_modified_since"`
}

type BlobListInput struct {
	NS     string `input:"arguments.ns"`
	Prefix string `input:"payload.prefix"`
	Limit  int    `input:"payload.limit"`
}

type BlobUpdateInput struct {
	NS     string            `input:"arguments.ns"`
	Key    string            `input:"arguments.key"`
	Custom map[string]string `input:"payload.custom"`
}

type BlobUploadInput struct {
	NS          string `input:"arguments.ns"`
	Key         string `input:"arguments.key"`
	ContentType string `input:"context.content_type"`
	Overwrite   string `input:"modifiers.overwrite"`
	Payload     []byte `input:"payload"`
}

type BlobBeginInput struct {
	NS          string `input:"arguments.ns"`
	Overwrite   string `input:"modifiers.overwrite"`
	Key         string `input:"payload.key"`
	Size        int64  `input:"payload.size"`
	ContentType string `input:"payload.content_type"`
	BlockSize   int64  `input:"payload.block_size"`
}

type BlobChunkInput struct {
	NS        string `input:"arguments.ns"`
	SessionID string `input:"context.session_id"`
	Offset    string `input:"context.offset"`
	SHA256    string `input:"context.chunk_sha256"`
	Payload   []byte `input:"payload"`
}

type BlobCompleteInput struct {
	NS        string `input:"arguments.ns"`
	SessionID string `input:"context.session_id"`
	Overwrite string `input:"modifiers.overwrite"`
}

type BlobAbortInput struct {
	NS        string `input:"arguments.ns"`
	SessionID string `input:"context.session_id"`
}

type BlobProgressInput struct {
	NS        string `input:"arguments.ns"`
	SessionID string `input:"modifiers.session_id"`
}

type BlobRenameInput struct {
	NS        string `input:"arguments.ns"`
	Key       string `input:"arguments.key"`
	NewKey    string `input:"payload.new_key"`
	Overwrite string `input:"modifiers.overwrite"`
}
