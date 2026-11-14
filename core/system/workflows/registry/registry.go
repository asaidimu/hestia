// Package registry maps opaque manifest tokens to platform-owned resources
// (spec §3.3). Collection and message names are never accepted from workflow
// authors or run input: a capability token resolves to exactly one concrete
// resource here, the mapping is platform-owned, and overrides hot-reload from
// the settings store without a restart.
package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"github.com/asaidimu/hestia/core/system/workflows/identity"
)

// ResourceKind discriminates what a token resolves to.
type ResourceKind string

const (
	// KindCollection resolves to a collection operation executed through the
	// collections/persistence API with an explicit policy check. Full
	// read/write I/O is supported: read/count/first/create/update/delete.
	KindCollection ResourceKind = "collection"
	// KindMessage resolves to a registered Hestia message dispatched through
	// the normal dispatcher chain (downstream auth/rate-limit/audit apply).
	KindMessage ResourceKind = "message"
	// KindBlob resolves to a blob namespace operation (put/get/head/list/
	// delete) against one platform-owned namespace. The Collection field
	// carries the namespace ID.
	KindBlob ResourceKind = "blob"
)

// Resource is the concrete platform-owned target of a capability token.
type Resource struct {
	Kind       ResourceKind  `json:"kind"`
	Collection string        `json:"collection,omitempty"`
	Op         string        `json:"op,omitempty"`
	Message    string        `json:"message,omitempty"`
	MinTier    identity.Tier `json:"min_tier,omitempty"`
	Disabled   bool          `json:"disabled,omitempty"`
}

// Validate checks the resource shape against its kind.
func (r Resource) Validate() error {
	switch r.Kind {
	case KindCollection:
		if r.Collection == "" {
			return fmt.Errorf("collection resource needs a collection name")
		}
		if r.Op != "" && r.Op != OpAll && !r.ValidOp(r.Op) {
			return fmt.Errorf("unknown collection op %q (want read/count/first/create/update/delete/*)", r.Op)
		}
	case KindBlob:
		if r.Collection == "" {
			return fmt.Errorf("blob resource needs a namespace id")
		}
		if r.Op != "" && r.Op != OpAll && !r.ValidOp(r.Op) {
			return fmt.Errorf("unknown blob op %q (want put/get/head/list/delete/*)", r.Op)
		}
	case KindMessage:
		if r.Message == "" {
			return fmt.Errorf("message resource needs a message name")
		}
	default:
		return fmt.Errorf("unknown resource kind %q", r.Kind)
	}
	return nil
}

// OverrideSource supplies the current platform-owned token mapping
// (hot-reloadable). Implementations must be cheap enough to call on demand;
// the registry caches and only re-reads on Reload.
type OverrideSource func(ctx context.Context) (map[string]Resource, error)

// Registry is the token→resource mapping. Safe for concurrent use.
type Registry struct {
	mu     sync.RWMutex
	tokens map[string]Resource
	source OverrideSource
}

func New() *Registry {
	return &Registry{tokens: map[string]Resource{}}
}

// SetSource wires the hot-reloadable override source (settings-backed).
func (r *Registry) SetSource(src OverrideSource) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.source = src
}

// Upsert stores a platform token mapping (used for code-seeded defaults and
// by Reload for store-backed overrides).
func (r *Registry) Upsert(token string, res Resource) error {
	if token == "" {
		return fmt.Errorf("token must not be empty")
	}
	if err := res.Validate(); err != nil {
		return fmt.Errorf("resource for %q: %w", token, err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tokens[token] = res
	return nil
}

// Disable marks a token unusable without deleting its mapping (revocation
// must be visible, not silently dropped).
func (r *Registry) Disable(token string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, ok := r.tokens[token]
	if !ok {
		r.tokens[token] = Resource{Disabled: true}
		return
	}
	res.Disabled = true
	r.tokens[token] = res
}

// Resolve returns the resource for a token. Unknown and disabled tokens both
// fail — an unresolvable capability can never be granted.
func (r *Registry) Resolve(token string) (Resource, error) {
	r.mu.RLock()
	res, ok := r.tokens[token]
	src := r.source
	r.mu.RUnlock()
	if !ok && src != nil {
		// Token unknown in the cache: try one lazy reload before failing —
		// operators may have added it since boot.
		if err := r.Reload(context.Background()); err == nil {
			r.mu.RLock()
			res, ok = r.tokens[token]
			r.mu.RUnlock()
		}
	}
	if !ok {
		return Resource{}, fmt.Errorf("unknown capability token %q", token)
	}
	if res.Disabled {
		return Resource{}, fmt.Errorf("capability token %q is disabled", token)
	}
	return res, nil
}

// MinTier returns the tier a manifest needs to carry a token (unknown tokens
// require T3, so they can only appear on operator-approved manifests).
func (r *Registry) MinTier(token string) (identity.Tier, error) {
	res, err := r.Resolve(token)
	if err != nil {
		return identity.TierT3, err
	}
	if res.MinTier == "" {
		return identity.TierT0, nil
	}
	return res.MinTier, nil
}

// Reload re-reads the override source and replaces the stored mapping. Called
// at Setup and whenever operators change token settings (hot reload — no
// restart needed).
func (r *Registry) Reload(ctx context.Context) error {
	r.mu.RLock()
	src := r.source
	r.mu.RUnlock()
	if src == nil {
		return nil
	}
	overrides, err := src(ctx)
	if err != nil {
		return fmt.Errorf("reload capability tokens: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tokens = map[string]Resource{}
	for token, res := range overrides {
		r.tokens[token] = res
	}
	return nil
}

// Snapshot returns the current mapping (sorted by token) for health views.
func (r *Registry) Snapshot() map[string]Resource {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]Resource, len(r.tokens))
	for t, res := range r.tokens {
		out[t] = res
	}
	return out
}

// SortedTokens lists known token names deterministically.
func (r *Registry) SortedTokens() []string {
	snap := r.Snapshot()
	out := make([]string, 0, len(snap))
	for t := range snap {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// SettingsKeyPrefix is the settings-store namespace for token overrides.
const SettingsKeyPrefix = "workflow.token."

// SettingsOverride is the JSON payload stored under a settings key.
type SettingsOverride struct {
	Kind       string `json:"kind"`
	Collection string `json:"collection,omitempty"`
	Op         string `json:"op,omitempty"`
	Message    string `json:"message,omitempty"`
	MinTier    string `json:"min_tier,omitempty"`
	Disabled   bool   `json:"disabled,omitempty"`
}

// ParseSettingsOverride decodes a stored override value (JSON object; plain
// strings are rejected — raw collection/message names must never enter the
// registry from unstructured input).
func ParseSettingsOverride(raw any) (Resource, error) {
	b, err := json.Marshal(raw)
	if err != nil {
		return Resource{}, fmt.Errorf("marshal override: %w", err)
	}
	var so SettingsOverride
	if err := json.Unmarshal(b, &so); err != nil {
		return Resource{}, fmt.Errorf("override must be a JSON object with kind/collection/op/message fields: %w", err)
	}
	res := Resource{
		Kind:       ResourceKind(so.Kind),
		Collection: so.Collection,
		Op:         so.Op,
		Message:    so.Message,
		MinTier:    identity.ParseTier(so.MinTier),
		Disabled:   so.Disabled,
	}
	if err := res.Validate(); err != nil {
		return Resource{}, err
	}
	return res, nil
}

// BlobOpAll and the blob operation names — the blob I/O surface granted to
// workflows (put/get/head/list/delete). UpdateMetadata/Rename/Compact/Verify
// stay operator-only (no workflow capability).
const (
	OpAll      = "*"
	BlobPut    = "put"
	BlobGet    = "get"
	BlobHead   = "head"
	BlobList   = "list"
	BlobDelete = "delete"
)

// CollectionOps lists the collection operations a workflow capability may
// carry: reads (read/count/first) and writes (create/update/delete).
var CollectionOps = []string{"read", "count", "first", "create", "update", "delete"}

// BlobOps lists the blob operations a workflow capability may carry.
var BlobOps = []string{BlobPut, BlobGet, BlobHead, BlobList, BlobDelete}

// AllowsOp reports whether the resource grants the requested operation.
// Resource.Op is either a specific op or "*" (all ops of the kind).
func (r Resource) AllowsOp(op string) bool {
	if r.Op == "" {
		// Legacy rows without an op: collection defaults to reads only,
		// blob defaults to nothing — fail closed.
		return false
	}
	if r.Op == OpAll {
		return true
	}
	return r.Op == op
}

// ValidOp checks the op is a known operation for the resource kind.
func (r Resource) ValidOp(op string) bool {
	switch r.Kind {
	case KindCollection:
		for _, o := range CollectionOps {
			if o == op {
				return true
			}
		}
	case KindBlob:
		for _, o := range BlobOps {
			if o == op {
				return true
			}
		}
	}
	return false
}
