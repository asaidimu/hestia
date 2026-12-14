package store

import (
	"sync"
	"testing"
	"time"
)

func TestKeyLockerSerializesSameKey(t *testing.T) {
	locker := newKeyLocker(4)
	var (
		mu      sync.Mutex
		active  int
		maxSeen int
		wg      sync.WaitGroup
	)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock := locker.lock("ns", "key")
			defer unlock()
			mu.Lock()
			active++
			if active > maxSeen {
				maxSeen = active
			}
			mu.Unlock()
			mu.Lock()
			active--
			mu.Unlock()
		}()
	}
	wg.Wait()
	if maxSeen != 1 {
		t.Errorf("max concurrent holders for one key = %d, want 1", maxSeen)
	}
}

func TestKeyLockerAllowsDifferentKeys(t *testing.T) {
	locker := newKeyLocker(64)
	// Pick a key that hashes to a different stripe than "a"; with 64 stripes a
	// collision is possible but the deterministic FNV hash keeps this stable.
	first := locker.lock("ns", "a")
	done := make(chan struct{})
	go func() {
		second := locker.lock("ns", "b")
		second()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		first()
		t.Fatal("different keys blocked each other")
	}
	first()
}
