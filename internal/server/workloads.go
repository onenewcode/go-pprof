package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

func runWorkload(loops int, size int) (string, int) {
	digest := sha256.New()
	chunk := make([]byte, size)

	for i := range chunk {
		chunk[i] = byte('a' + (i % 26))
	}

	totalBytes := 0
	for i := 0; i < loops; i++ {
		_, _ = digest.Write(chunk)
		totalBytes += len(chunk)
	}

	return hex.EncodeToString(digest.Sum(nil)), totalBytes
}

func runAllocationWorkload(loops int, size int) (int, string) {
	digest := sha256.New()
	totalBytes := 0

	for i := 0; i < loops; i++ {
		buf := bytes.Repeat([]byte{byte('a' + (i % 26))}, size)
		_, _ = digest.Write(buf)
		totalBytes += len(buf)
	}

	return totalBytes, hex.EncodeToString(digest.Sum(nil))
}

func retainObjects(objects int, size int, hold time.Duration) (string, int) {
	key := fmt.Sprintf("retain-%d", retainedID.Add(1))
	payload := make([][]byte, 0, objects)
	totalBytes := 0

	for i := 0; i < objects; i++ {
		buf := bytes.Repeat([]byte{byte('a' + (i % 26))}, size)
		payload = append(payload, buf)
		totalBytes += len(buf)
	}

	retainedHeap.Lock()
	retainedHeap.items[key] = payload
	if len(retainedHeap.items) > maxRetainedItems {
		for itemKey := range retainedHeap.items {
			delete(retainedHeap.items, itemKey)
			break
		}
	}
	retainedHeap.Unlock()

	time.AfterFunc(hold, func() {
		retainedHeap.Lock()
		delete(retainedHeap.items, key)
		retainedHeap.Unlock()
	})

	return key, totalBytes
}

func runMutexWorkload(workers int, loops int, hold time.Duration) {
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)

	wg.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func() {
			defer wg.Done()
			for i := 0; i < loops; i++ {
				mu.Lock()
				time.Sleep(hold)
				mu.Unlock()
			}
		}()
	}

	wg.Wait()
}

func runBlockingWorkload(workers int, sleep time.Duration) {
	var wg sync.WaitGroup
	ch := make(chan struct{})

	wg.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func() {
			defer wg.Done()
			<-ch
		}()
	}

	time.Sleep(sleep)
	close(ch)
	wg.Wait()
}

func runIOWorkload(loops int, size int, sleep time.Duration) (int, string, error) {
	file, err := os.CreateTemp("", "go-pprof-io-*.bin")
	if err != nil {
		return 0, "", err
	}
	defer os.Remove(file.Name())
	defer file.Close()

	chunk := bytes.Repeat([]byte("z"), size)
	totalBytes := 0

	for i := 0; i < loops; i++ {
		if _, err := file.Write(chunk); err != nil {
			return 0, "", err
		}
		totalBytes += len(chunk)
	}

	if err := file.Sync(); err != nil {
		return 0, "", err
	}
	if _, err := file.Seek(0, 0); err != nil {
		return 0, "", err
	}

	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return 0, "", err
	}

	if sleep > 0 {
		time.Sleep(sleep)
	}

	return totalBytes, hex.EncodeToString(digest.Sum(nil)), nil
}
