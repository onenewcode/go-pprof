package server

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func dbQueryHandler(c *gin.Context) {
	loops := parsePositiveInt(c.Query("loops"), defaultLoops/10, maxLoops)
	rows := parsePositiveInt(c.Query("rows"), defaultRows, maxRows)
	rowSize := parsePositiveInt(c.Query("row_size"), defaultSize, maxSize)
	queryMS := parsePositiveInt(c.Query("query_ms"), 5, maxSleepMS)
	poolSize := parsePositiveInt(c.Query("pool_size"), defaultPoolSize, maxPoolSize)

	startedAt := time.Now()
	totalBytes, checksum := runDBQueryWorkload(loops, rows, rowSize, poolSize, time.Duration(queryMS)*time.Millisecond)
	c.JSON(http.StatusOK, gin.H{
		"endpoint":   "db-query",
		"queries":    loops,
		"rows":       rows,
		"row_size":   rowSize,
		"pool_size":  poolSize,
		"query_ms":   queryMS,
		"bytes":      totalBytes,
		"checksum":   checksum,
		"elapsed_ms": time.Since(startedAt).Milliseconds(),
	})
}

func dbTxHandler(c *gin.Context) {
	steps := parsePositiveInt(c.Query("steps"), defaultSteps, maxSteps)
	queryMS := parsePositiveInt(c.Query("query_ms"), 5, maxSleepMS)
	lockMS := parsePositiveInt(c.Query("lock_ms"), 2, maxSleepMS)

	startedAt := time.Now()
	totalBytes, checksum := runDBTransactionWorkload(steps, time.Duration(queryMS)*time.Millisecond, time.Duration(lockMS)*time.Millisecond)
	c.JSON(http.StatusOK, gin.H{
		"endpoint":   "db-tx",
		"steps":      steps,
		"query_ms":   queryMS,
		"lock_ms":    lockMS,
		"bytes":      totalBytes,
		"checksum":   checksum,
		"elapsed_ms": time.Since(startedAt).Milliseconds(),
	})
}

func dbPoolHandler(c *gin.Context) {
	workers := parsePositiveInt(c.Query("workers"), defaultWorkers, maxWorkers)
	queryMS := parsePositiveInt(c.Query("query_ms"), 10, maxSleepMS)
	poolSize := parsePositiveInt(c.Query("pool_size"), defaultPoolSize, maxPoolSize)

	startedAt := time.Now()
	acquired := runDBPoolWorkload(workers, poolSize, time.Duration(queryMS)*time.Millisecond)
	c.JSON(http.StatusOK, gin.H{
		"endpoint":   "db-pool",
		"workers":    workers,
		"pool_size":  poolSize,
		"query_ms":   queryMS,
		"acquired":   acquired,
		"elapsed_ms": time.Since(startedAt).Milliseconds(),
	})
}
