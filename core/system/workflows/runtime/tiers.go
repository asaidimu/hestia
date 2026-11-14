package workflowsruntime

import (
	"sync"

	"github.com/asaidimu/hestia/core/system/workflows/identity"
)

// TierPool is a fixed-capacity reservation pool for one workflow tier (spec
// §3.7): T0 shared/small, T1 shared/medium, T2 reserved/large, T3 dedicated.
// A run acquires its tier's slot at OnPrepare and releases it at the terminal
// hook, so a flood of T0 runs can never starve T2/T3 capacity — tier
// isolation is structural, not advisory.
type TierPool struct {
	capacity int
	mu       sync.Mutex
	inUse    int
}

// TryAcquire reserves a slot; false means the pool is saturated.
func (p *TierPool) TryAcquire() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inUse >= p.capacity {
		return false
	}
	p.inUse++
	return true
}

// Release returns a slot.
func (p *TierPool) Release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.inUse > 0 {
		p.inUse--
	}
}

// Saturation reports the pool's current usage (0..1) for health views.
func (p *TierPool) Saturation() (inUse, capacity int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.inUse, p.capacity
}

// TierPools holds one pool per tier with the configured capacities.
type TierPools struct {
	pools map[identity.Tier]*TierPool
}

// DefaultTierCapacities are the pool sizes for shared (T0/T1) vs reserved
// (T2) vs dedicated (T3) capacity. Deliberately small: workflow runs are
// background work and Hestia's own request load shares the process.
var DefaultTierCapacities = map[identity.Tier]int{
	identity.TierT0: 16,
	identity.TierT1: 12,
	identity.TierT2: 6,
	identity.TierT3: 2,
}

func NewTierPools(capacities map[identity.Tier]int) *TierPools {
	if capacities == nil {
		capacities = DefaultTierCapacities
	}
	pools := map[identity.Tier]*TierPool{}
	for _, t := range []identity.Tier{identity.TierT0, identity.TierT1, identity.TierT2, identity.TierT3} {
		cap := capacities[t]
		if cap <= 0 {
			cap = DefaultTierCapacities[t]
		}
		pools[t] = &TierPool{capacity: cap}
	}
	return &TierPools{pools: pools}
}

// TryAcquire reserves a slot in the tier's pool.
func (tp *TierPools) TryAcquire(t identity.Tier) bool {
	if p, ok := tp.pools[t]; ok {
		return p.TryAcquire()
	}
	return false
}

// Release returns a slot to the tier's pool.
func (tp *TierPools) Release(t identity.Tier) {
	if p, ok := tp.pools[t]; ok {
		p.Release()
	}
}

// PoolView is the health-view projection of one pool.
type PoolView struct {
	Tier      identity.Tier `json:"tier"`
	InUse     int           `json:"in_use"`
	Capacity  int           `json:"capacity"`
	Saturated bool          `json:"saturated"`
}

// Saturation exposes per-tier saturation for the health handler (spec
// Phase 6).
func (tp *TierPools) Saturation() []PoolView {
	out := make([]PoolView, 0, len(tp.pools))
	for _, t := range []identity.Tier{identity.TierT0, identity.TierT1, identity.TierT2, identity.TierT3} {
		p := tp.pools[t]
		inUse, capacity := p.Saturation()
		out = append(out, PoolView{Tier: t, InUse: inUse, Capacity: capacity, Saturated: inUse >= capacity})
	}
	return out
}
