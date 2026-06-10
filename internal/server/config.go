package server

import (
	"runtime"
	"sync"
	"sync/atomic"
)

const (
	defaultLoops     = 1000
	defaultSize      = 1024
	defaultWorkers   = 16
	defaultObjects   = 64
	defaultSleepMS   = 100
	defaultHoldMS    = 5000
	defaultRows      = 32
	defaultPoolSize  = 8
	defaultSteps     = 4
	defaultCalls     = 8
	defaultAttempts  = 3
	defaultTimeoutMS = 100
	maxLoops         = 50000
	maxSize          = 1 << 20
	maxWorkers       = 5000
	maxObjects       = 5000
	maxSleepMS       = 60000
	maxHoldMS        = 60000
	maxRows          = 5000
	maxPoolSize      = 1024
	maxSteps         = 1024
	maxCalls         = 1024
	maxAttempts      = 32
	maxRetainedItems = 1 << 18
)

var (
	profilesOnce sync.Once
	retainedID   atomic.Uint64
	retainedHeap = struct {
		sync.Mutex
		items map[string][][]byte
	}{
		items: make(map[string][][]byte),
	}
)

func configureRuntimeProfiles() {
	profilesOnce.Do(func() {
		runtime.SetBlockProfileRate(1)
		runtime.SetMutexProfileFraction(1)
	})
}
