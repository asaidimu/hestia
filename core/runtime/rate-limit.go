// @note #arch-20260821-004 issue : Separate rate store instances per dispatcher
// @status resolved
// @priority medium
// @tags #arch #duplication
// @assignee opencode
// @see #arch-20260821-003
// Shared single ratestore.InMemoryStore between RateLimitDispatcher and ThrottleDispatcher via ProviderSet.RateStore. Created once in DispatcherChain, closed on Stop().
//
// RateLimitDispatcher creates its own ratestore.New() instance at line 61.
// ThrottleDispatcher (throttle.go:78) creates a separate ratestore.New() instance.
//
// Each dispatcher creates an independent InMemoryStore instance with its own
// eviction goroutine and shard array. This doubles memory usage and means
// rate limits and throttles are tracked in separate stores even when they
// could share infrastructure.
//
// Resolution: Pass the RateLimitStore via DI or constructor instead of creating
// new instances internally in each dispatcher. This allows sharing a single
// store instance across dispatchers.
package runtime

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"go.uber.org/zap"

	"github.com/asaidimu/hestia/core/abstract"
	"github.com/asaidimu/hestia/core/runtime/ratestore"
)

// RateLimitError carries rate-limit state for the transport layer to set
// headers on 429 responses.
type RateLimitError struct {
	Remaining int
	ResetAt   int64
}

func (e *RateLimitError) Error() string { return "rate limit exceeded" }
func (e *RateLimitError) Unwrap() error { return ErrRateLimited }
func (e *RateLimitError) RetryAfter() int {
	d := time.Until(time.Unix(e.ResetAt, 0))
	if d < 0 {
		return 0
	}
	return int(d.Seconds())
}

type RateLimitStore interface {
	CheckAndConsume(ctx context.Context, key string, burst int64, tokensPerPeriod int64, period time.Duration) (int, bool, error)
	Increment(ctx context.Context, key string, window time.Duration) (int, error)
	Reset(ctx context.Context, key string) error
}

type MatchIdentity string

const (
	MatchIdentityUser   MatchIdentity = "user"
	MatchIdentityIP     MatchIdentity = "ip"
	MatchIdentityAPIKey MatchIdentity = "apikey"
	MatchIdentityTenant MatchIdentity = "tenant"
	MatchIdentityGlobal MatchIdentity = "global"
)

// IsValidMatchIdentity reports whether s names a supported actor dimension.
// The empty string is valid and means global. Validation exists because an
// unknown value used to fall through to the global branch silently, turning a
// typo into a shared bucket.
func IsValidMatchIdentity(s string) bool {
	switch MatchIdentity(s) {
	case "", MatchIdentityUser, MatchIdentityIP, MatchIdentityAPIKey, MatchIdentityTenant, MatchIdentityGlobal:
		return true
	default:
		return false
	}
}

// NormalizeMatchIdentity maps the empty identity to global.
func NormalizeMatchIdentity(s string) string {
	if s == "" {
		return string(MatchIdentityGlobal)
	}
	return s
}

type RateLimitLookup func(operation string) *RateLimitPolicy

type RateLimitDispatcher struct {
	next     abstract.Dispatcher
	lookup   RateLimitLookup
	store    RateLimitStore
	logger   *zap.Logger
	storeErrs atomic.Int64
}

func NewRateLimitDispatcher(lookup RateLimitLookup, store RateLimitStore, logger ...*zap.Logger) *RateLimitDispatcher {
	if lookup == nil {
		lookup = func(string) *RateLimitPolicy { return nil }
	}
	if store == nil {
		store = ratestore.New()
	}
	var log *zap.Logger
	if len(logger) > 0 && logger[0] != nil {
		log = logger[0]
	} else {
		log = zap.NewNop()
	}
	return &RateLimitDispatcher{
		lookup: lookup,
		store:  store,
		logger: log,
	}
}

func (d *RateLimitDispatcher) Wrap(next abstract.Dispatcher) abstract.Dispatcher {
	return &RateLimitDispatcher{
		next:   next,
		lookup: d.lookup,
		store:  d.store,
		logger: d.logger,
	}
}

func (d *RateLimitDispatcher) Send(ctx context.Context, msg abstract.Message, onComplete abstract.CompletionFunc) error {
	rate := d.lookup(msg.Name())
	limits, hasKey := GetAPIKeyLimits(msg.Context())
	keyLimited := hasKey && limits.Set()
	if rate == nil && !keyLimited {
		return d.next.Send(ctx, msg, onComplete)
	}

	var meta *RateLimitMeta

	// Per-key quotas are an independent ceiling from the operation policy.
	// They are checked first so a request denied by the key quota does not
	// consume an operation-policy token.
	if keyLimited {
		keyMeta, deny, err := d.checkAPIKeyQuotas(msg.Context(), GetAPIKeyID(msg.Context()), limits)
		if err != nil {
			d.logStoreFailure(err)
		} else {
			d.storeErrs.Store(0)
			meta = tighterRateMeta(meta, keyMeta)
			if deny != nil {
				return deny
			}
		}
	}

	if rate == nil {
		return d.completeWithMeta(ctx, msg, onComplete, meta)
	}

	key := buildRateLimitKey(rate.Identity, msg)
	remaining, ok, err := d.store.CheckAndConsume(msg.Context(), key, rate.Capacity, rate.Refill, time.Duration(rate.Period)*time.Second)
	if err != nil {
		// S-21: silent fail-open meant an attacker who can induce store
		// errors disables rate limiting with no signal. The request still
		// proceeds (fail-closed here would turn a store outage into a
		// full outage), but consecutive failures are counted and logged
		// loudly so operators can alert on them.
		d.logStoreFailure(err)
		return d.next.Send(ctx, msg, onComplete)
	}
	d.storeErrs.Store(0)
	if !ok {
		return &RateLimitError{
			Remaining: 0,
			ResetAt:   time.Now().Add(time.Duration(rate.Period) * time.Second).Unix(),
		}
	}

	meta = tighterRateMeta(meta, &RateLimitMeta{
		Remaining: remaining,
		Limit:     int(rate.Capacity),
		ResetAt:   time.Now().Add(time.Duration(rate.Period) * time.Second).Unix(),
	})
	return d.completeWithMeta(ctx, msg, onComplete, meta)
}

// completeWithMeta forwards the message and attaches rate metadata to a
// successful result. A nil meta is a plain pass-through.
func (d *RateLimitDispatcher) completeWithMeta(ctx context.Context, msg abstract.Message, onComplete abstract.CompletionFunc, meta *RateLimitMeta) error {
	if meta == nil {
		return d.next.Send(ctx, msg, onComplete)
	}
	return d.next.Send(ctx, msg, func(cctx context.Context, res *abstract.Result, handlerErr error) {
		if handlerErr == nil && res != nil {
			if res.Metadata == nil {
				res.Metadata = make(map[string]any)
			}
			res.Metadata[MetaKeyRates] = meta
		}
		onComplete(cctx, res, handlerErr)
	})
}

func (d *RateLimitDispatcher) logStoreFailure(err error) {
	n := d.storeErrs.Add(1)
	d.logger.Error("rate limit store error; failing open",
		zap.Int64("consecutive_failures", n), zap.Error(err))
}

// checkAPIKeyQuotas applies the key's rpm/rph quotas as fixed windows. Every
// request is counted against both configured windows before either is
// evaluated, so a rejection by the minute quota still consumes the hour quota
// (the caller made the request). Returns the tightest remaining meta, a denial
// error, or a transport failure to be handled fail-open by the caller.
func (d *RateLimitDispatcher) checkAPIKeyQuotas(ctx context.Context, keyID string, limits APIKeyLimits) (*RateLimitMeta, *RateLimitError, error) {
	var (
		meta               *RateLimitMeta
		rpmCount, rphCount int
		err                error
	)
	if limits.RPM > 0 {
		rpmCount, err = d.store.Increment(ctx, "rate:key:"+keyID+":rpm", time.Minute)
		if err != nil {
			return nil, nil, err
		}
		meta = tighterRateMeta(meta, &RateLimitMeta{
			Remaining: max(0, int(limits.RPM)-rpmCount),
			Limit:     int(limits.RPM),
			ResetAt:   time.Now().Add(time.Minute).Unix(),
		})
	}
	if limits.RPH > 0 {
		rphCount, err = d.store.Increment(ctx, "rate:key:"+keyID+":rph", time.Hour)
		if err != nil {
			return nil, nil, err
		}
		meta = tighterRateMeta(meta, &RateLimitMeta{
			Remaining: max(0, int(limits.RPH)-rphCount),
			Limit:     int(limits.RPH),
			ResetAt:   time.Now().Add(time.Hour).Unix(),
		})
	}
	if limits.RPM > 0 && int64(rpmCount) > limits.RPM {
		return meta, &RateLimitError{ResetAt: time.Now().Add(time.Minute).Unix()}, nil
	}
	if limits.RPH > 0 && int64(rphCount) > limits.RPH {
		return meta, &RateLimitError{ResetAt: time.Now().Add(time.Hour).Unix()}, nil
	}
	return meta, nil, nil
}

// tighterRateMeta picks the quota with the smaller fraction of its limit left,
// so the transport advertises the ceiling that will bind first.
func tighterRateMeta(a, b *RateLimitMeta) *RateLimitMeta {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	aFrac, bFrac := 1.0, 1.0
	if a.Limit > 0 {
		aFrac = float64(a.Remaining) / float64(a.Limit)
	}
	if b.Limit > 0 {
		bFrac = float64(b.Remaining) / float64(b.Limit)
	}
	if bFrac < aFrac {
		return b
	}
	return a
}

func buildRateLimitKey(identity string, msg abstract.Message) string {
	return buildScopedKey("rate", identity, msg.Name(), msg)
}

func buildThrottleKey(identity string, msg abstract.Message) string {
	return buildScopedKey("throttle", identity, msg.Name(), msg)
}

// buildScopedKey joins a limit prefix, an actor dimension, an operation and its
// resolved value. An unresolvable dimension falls back to the source IP and
// then to a single global bucket, so anonymous traffic cannot exhaust a shared
// bucket merely because it has no user or key id.
func buildScopedKey(prefix, identity, operation string, msg abstract.Message) string {
	identity = NormalizeMatchIdentity(identity)
	if MatchIdentity(identity) == MatchIdentityGlobal {
		return prefix + ":global:" + operation
	}
	if dimension := identityDimension(identity, msg); dimension != "" {
		return prefix + ":" + identity + ":" + operation + ":" + dimension
	}
	if ip := msg.SourceIP(); ip != "" {
		return prefix + ":ip:" + operation + ":" + ip
	}
	return prefix + ":global:" + operation
}

func identityDimension(identity string, msg abstract.Message) string {
	switch MatchIdentity(identity) {
	case MatchIdentityUser:
		return extractUserID(msg.Context())
	case MatchIdentityIP:
		return msg.SourceIP()
	case MatchIdentityAPIKey:
		return extractAPIKeyID(msg.Context())
	case MatchIdentityTenant:
		return msg.TenantID()
	default:
		return ""
	}
}

func extractUserID(ctx context.Context) string {
	return GetUserID(ctx)
}

func extractAPIKeyID(ctx context.Context) string {
	return GetAPIKeyID(ctx)
}

func matchOperation(pattern, operation string) bool {
	if pattern == "" || pattern == "*" {
		return true
	}
	if strings.HasSuffix(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		return strings.HasPrefix(operation, prefix)
	}
	return pattern == operation
}

var _ abstract.Dispatcher = (*RateLimitDispatcher)(nil)
var _ abstract.DispatcherLink = (*RateLimitDispatcher)(nil)
