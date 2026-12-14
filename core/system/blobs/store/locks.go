package store

import (
	"hash/fnv"
	"sync"
)

// keyLocker is a fixed stripe of mutexes used to serialize per-(namespace,key)
// read-modify-write sequences that the blobs library performs without a CAS
// primitive. Striping keeps memory constant; a collision only costs
// contention, never correctness.
type keyLocker struct {
	stripes []sync.Mutex
}

func newKeyLocker(stripes int) *keyLocker {
	if stripes <= 0 {
		stripes = 1
	}
	return &keyLocker{stripes: make([]sync.Mutex, stripes)}
}

// lock acquires the stripe for (namespace, key) and returns its unlock func.
func (k *keyLocker) lock(namespace, key string) func() {
	h := fnv.New32a()
	_, _ = h.Write([]byte(namespace))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(key))
	stripe := &k.stripes[h.Sum32()%uint32(len(k.stripes))]
	stripe.Lock()
	return stripe.Unlock
}
