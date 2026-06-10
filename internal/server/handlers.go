package server

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func pingHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "pong"})
}

func workHandler(c *gin.Context) {
	loops := parsePositiveInt(c.Query("loops"), defaultLoops, maxLoops)
	size := parsePositiveInt(c.Query("size"), defaultSize, maxSize)

	startedAt := time.Now()
	checksum, totalBytes := runWorkload(loops, size)

	c.JSON(http.StatusOK, gin.H{
		"endpoint":   "work",
		"iterations": loops,
		"bytes":      totalBytes,
		"checksum":   checksum,
		"elapsed_ms": time.Since(startedAt).Milliseconds(),
	})
}

func cpuHandler(c *gin.Context) {
	loops := parsePositiveInt(c.Query("loops"), defaultLoops*10, maxLoops*10)
	size := parsePositiveInt(c.Query("size"), defaultSize, maxSize)

	startedAt := time.Now()
	checksum, totalBytes := runWorkload(loops, size)
	c.JSON(http.StatusOK, gin.H{
		"endpoint":   "cpu",
		"iterations": loops,
		"bytes":      totalBytes,
		"checksum":   checksum,
		"elapsed_ms": time.Since(startedAt).Milliseconds(),
	})
}

func allocHandler(c *gin.Context) {
	loops := parsePositiveInt(c.Query("loops"), defaultLoops, maxLoops)
	size := parsePositiveInt(c.Query("size"), defaultSize, maxSize)

	startedAt := time.Now()
	totalBytes, checksum := runAllocationWorkload(loops, size)
	c.JSON(http.StatusOK, gin.H{
		"endpoint":   "alloc",
		"iterations": loops,
		"bytes":      totalBytes,
		"checksum":   checksum,
		"elapsed_ms": time.Since(startedAt).Milliseconds(),
	})
}

func retainHandler(c *gin.Context) {
	objects := parsePositiveInt(c.Query("objects"), defaultObjects, maxObjects)
	size := parsePositiveInt(c.Query("size"), defaultSize, maxSize)
	holdMS := parsePositiveInt(c.Query("hold_ms"), defaultHoldMS, maxHoldMS)

	key, totalBytes := retainObjects(objects, size, time.Duration(holdMS)*time.Millisecond)
	c.JSON(http.StatusOK, gin.H{
		"endpoint":      "retain",
		"objects":       objects,
		"bytes":         totalBytes,
		"retention_key": key,
		"hold_ms":       holdMS,
	})
}

func goroutineHandler(c *gin.Context) {
	workers := parsePositiveInt(c.Query("workers"), defaultWorkers, maxWorkers)
	sleepMS := parsePositiveInt(c.Query("sleep_ms"), defaultSleepMS, maxSleepMS)

	for worker := 0; worker < workers; worker++ {
		go func(id int) {
			time.Sleep(time.Duration(sleepMS) * time.Millisecond)
			_, _ = runWorkload(id+1, 32)
		}(worker)
	}

	c.JSON(http.StatusOK, gin.H{
		"endpoint": "goroutine",
		"workers":  workers,
		"sleep_ms": sleepMS,
	})
}

func mutexHandler(c *gin.Context) {
	workers := parsePositiveInt(c.Query("workers"), defaultWorkers, maxWorkers)
	loops := parsePositiveInt(c.Query("loops"), defaultLoops/10, maxLoops)
	holdMS := parsePositiveInt(c.Query("hold_ms"), 1, maxSleepMS)

	startedAt := time.Now()
	runMutexWorkload(workers, loops, time.Duration(holdMS)*time.Millisecond)
	c.JSON(http.StatusOK, gin.H{
		"endpoint":   "mutex",
		"workers":    workers,
		"iterations": loops,
		"hold_ms":    holdMS,
		"elapsed_ms": time.Since(startedAt).Milliseconds(),
	})
}

func blockHandler(c *gin.Context) {
	workers := parsePositiveInt(c.Query("workers"), defaultWorkers, maxWorkers)
	sleepMS := parsePositiveInt(c.Query("sleep_ms"), defaultSleepMS, maxSleepMS)

	startedAt := time.Now()
	runBlockingWorkload(workers, time.Duration(sleepMS)*time.Millisecond)
	c.JSON(http.StatusOK, gin.H{
		"endpoint":   "block",
		"workers":    workers,
		"sleep_ms":   sleepMS,
		"elapsed_ms": time.Since(startedAt).Milliseconds(),
	})
}

func ioHandler(c *gin.Context) {
	loops := parsePositiveInt(c.Query("loops"), 4, maxLoops)
	size := parsePositiveInt(c.Query("size"), defaultSize, maxSize)
	sleepMS := parsePositiveInt(c.Query("sleep_ms"), 0, maxSleepMS)

	startedAt := time.Now()
	totalBytes, checksum, err := runIOWorkload(loops, size, time.Duration(sleepMS)*time.Millisecond)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"endpoint": "io",
			"error":    err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"endpoint":   "io",
		"iterations": loops,
		"bytes":      totalBytes,
		"checksum":   checksum,
		"sleep_ms":   sleepMS,
		"elapsed_ms": time.Since(startedAt).Milliseconds(),
	})
}

func errorHandler(c *gin.Context) {
	mode := c.DefaultQuery("mode", "error")
	if mode == "panic" {
		panic("intentional panic for profiling")
	}

	c.JSON(http.StatusInternalServerError, gin.H{
		"endpoint": "error",
		"mode":     mode,
		"error":    "intentional error for profiling",
	})
}
