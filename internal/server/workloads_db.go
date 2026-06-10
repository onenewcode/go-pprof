package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

func runDBQueryWorkload(loops int, rows int, rowSize int, poolSize int, queryDelay time.Duration) (int, string) {
	pool := make(chan struct{}, poolSize)
	seedPool(pool, poolSize)

	digest := sha256.New()
	totalBytes := 0

	for i := 0; i < loops; i++ {
		<-pool
		time.Sleep(queryDelay)
		for row := 0; row < rows; row++ {
			record := bytes.Repeat([]byte{byte('a' + ((i + row) % 26))}, rowSize)
			_, _ = digest.Write(record)
			totalBytes += len(record)
		}
		pool <- struct{}{}
	}

	return totalBytes, hex.EncodeToString(digest.Sum(nil))
}

func runDBTransactionWorkload(steps int, queryDelay time.Duration, lockDelay time.Duration) (int, string) {
	var txMu sync.Mutex
	digest := sha256.New()
	totalBytes := 0

	txMu.Lock()
	defer txMu.Unlock()

	for step := 0; step < steps; step++ {
		time.Sleep(lockDelay)
		time.Sleep(queryDelay)
		record := []byte("tx-step-" + strconv.Itoa(step))
		_, _ = digest.Write(record)
		totalBytes += len(record)
	}

	return totalBytes, hex.EncodeToString(digest.Sum(nil))
}

func runDBPoolWorkload(workers int, poolSize int, queryDelay time.Duration) int {
	pool := make(chan struct{}, poolSize)
	seedPool(pool, poolSize)

	var (
		wg       sync.WaitGroup
		acquired atomic.Int64
	)

	wg.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func() {
			defer wg.Done()
			<-pool
			acquired.Add(1)
			time.Sleep(queryDelay)
			pool <- struct{}{}
		}()
	}
	wg.Wait()

	return int(acquired.Load())
}

func seedPool(pool chan struct{}, poolSize int) {
	for i := 0; i < poolSize; i++ {
		pool <- struct{}{}
	}
}
