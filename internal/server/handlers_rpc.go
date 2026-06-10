package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

func newRPCCallHandler(router http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		delayMS := parsePositiveInt(c.Query("delay_ms"), 10, maxSleepMS)
		payloadSize := parsePositiveInt(c.Query("payload_size"), defaultSize, maxSize)

		startedAt := time.Now()
		body, err := callDownstream(router, c, c.Request.Context(), "/_internal/rpc/echo", map[string]string{
			"delay_ms":     strconv.Itoa(delayMS),
			"payload_size": strconv.Itoa(payloadSize),
		})
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"endpoint": "rpc-call", "error": err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"endpoint":     "rpc-call",
			"delay_ms":     delayMS,
			"payload_size": payloadSize,
			"response_len": len(body),
			"elapsed_ms":   time.Since(startedAt).Milliseconds(),
		})
	}
}

func newRPCFanoutHandler(router http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		calls := parsePositiveInt(c.Query("calls"), defaultCalls, maxCalls)
		delayMS := parsePositiveInt(c.Query("delay_ms"), 10, maxSleepMS)
		payloadSize := parsePositiveInt(c.Query("payload_size"), defaultSize, maxSize)

		startedAt := time.Now()
		var wg sync.WaitGroup
		errCh := make(chan error, calls)
		lenCh := make(chan int, calls)

		for i := 0; i < calls; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				body, err := callDownstream(router, c, c.Request.Context(), "/_internal/rpc/echo", map[string]string{
					"delay_ms":     strconv.Itoa(delayMS),
					"payload_size": strconv.Itoa(payloadSize),
				})
				if err != nil {
					errCh <- err
					return
				}
				lenCh <- len(body)
			}()
		}

		wg.Wait()
		close(errCh)
		close(lenCh)

		for err := range errCh {
			if err != nil {
				c.JSON(http.StatusBadGateway, gin.H{"endpoint": "rpc-fanout", "error": err.Error()})
				return
			}
		}

		totalLen := 0
		for n := range lenCh {
			totalLen += n
		}

		c.JSON(http.StatusOK, gin.H{
			"endpoint":       "rpc-fanout",
			"calls":          calls,
			"delay_ms":       delayMS,
			"payload_size":   payloadSize,
			"total_response": totalLen,
			"elapsed_ms":     time.Since(startedAt).Milliseconds(),
		})
	}
}

func newRPCRetryHandler(router http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		failures := parsePositiveInt(c.Query("failures"), 2, maxAttempts)
		maxAttemptsValue := parsePositiveInt(c.Query("max_attempts"), defaultAttempts, maxAttempts)
		delayMS := parsePositiveInt(c.Query("delay_ms"), 5, maxSleepMS)

		startedAt := time.Now()
		var lastErr error
		for attempt := 1; attempt <= maxAttemptsValue; attempt++ {
			_, err := callDownstream(router, c, c.Request.Context(), "/_internal/rpc/flaky", map[string]string{
				"attempt":    strconv.Itoa(attempt),
				"fail_until": strconv.Itoa(failures),
				"delay_ms":   strconv.Itoa(delayMS),
			})
			if err == nil {
				c.JSON(http.StatusOK, gin.H{
					"endpoint":     "rpc-retry",
					"attempts":     attempt,
					"failures":     failures,
					"max_attempts": maxAttemptsValue,
					"elapsed_ms":   time.Since(startedAt).Milliseconds(),
				})
				return
			}
			lastErr = err
		}

		c.JSON(http.StatusBadGateway, gin.H{
			"endpoint":     "rpc-retry",
			"attempts":     maxAttemptsValue,
			"failures":     failures,
			"max_attempts": maxAttemptsValue,
			"error":        lastErr.Error(),
			"elapsed_ms":   time.Since(startedAt).Milliseconds(),
		})
	}
}

func newRPCTimeoutHandler(router http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		downstreamMS := parsePositiveInt(c.Query("downstream_ms"), 200, maxSleepMS)
		timeoutMS := parsePositiveInt(c.Query("timeout_ms"), defaultTimeoutMS, maxSleepMS)

		ctx, cancel := context.WithTimeout(c.Request.Context(), time.Duration(timeoutMS)*time.Millisecond)
		defer cancel()

		startedAt := time.Now()
		_, err := callDownstream(router, c, ctx, "/_internal/rpc/echo", map[string]string{
			"delay_ms":     strconv.Itoa(downstreamMS),
			"payload_size": strconv.Itoa(defaultSize),
		})
		if err == nil {
			c.JSON(http.StatusOK, gin.H{
				"endpoint":      "rpc-timeout",
				"downstream_ms": downstreamMS,
				"timeout_ms":    timeoutMS,
				"elapsed_ms":    time.Since(startedAt).Milliseconds(),
			})
			return
		}

		c.JSON(http.StatusGatewayTimeout, gin.H{
			"endpoint":      "rpc-timeout",
			"downstream_ms": downstreamMS,
			"timeout_ms":    timeoutMS,
			"error":         err.Error(),
			"elapsed_ms":    time.Since(startedAt).Milliseconds(),
		})
	}
}

func rpcEchoInternalHandler(c *gin.Context) {
	delayMS := parsePositiveInt(c.Query("delay_ms"), 10, maxSleepMS)
	payloadSize := parsePositiveInt(c.Query("payload_size"), defaultSize, maxSize)

	if err := sleepWithContext(c.Request.Context(), time.Duration(delayMS)*time.Millisecond); err != nil {
		return
	}

	c.String(http.StatusOK, fixedPayload(payloadSize))
}

func rpcFlakyInternalHandler(c *gin.Context) {
	attempt := parsePositiveInt(c.Query("attempt"), 1, maxAttempts)
	failUntil := parsePositiveInt(c.Query("fail_until"), 0, maxAttempts)
	delayMS := parsePositiveInt(c.Query("delay_ms"), 0, maxSleepMS)

	if err := sleepWithContext(c.Request.Context(), time.Duration(delayMS)*time.Millisecond); err != nil {
		return
	}

	if attempt <= failUntil {
		c.JSON(http.StatusBadGateway, gin.H{
			"attempt":    attempt,
			"fail_until": failUntil,
			"error":      "synthetic downstream failure",
		})
		return
	}

	c.String(http.StatusOK, "ok")
}

func downstreamURL(c *gin.Context, path string, params map[string]string) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	}
	if forwarded := c.GetHeader("X-Forwarded-Proto"); forwarded != "" {
		scheme = forwarded
	}

	values := url.Values{}
	for key, value := range params {
		values.Set(key, value)
	}

	return scheme + "://" + c.Request.Host + path + "?" + values.Encode()
}

func callDownstream(router http.Handler, c *gin.Context, ctx context.Context, path string, params map[string]string) ([]byte, error) {
	if shouldUseLocalDispatch(c.Request.Host) {
		return callDownstreamLocal(router, c, ctx, path, params)
	}
	return callDownstreamHTTP(ctx, downstreamURL(c, path, params))
}

func shouldUseLocalDispatch(host string) bool {
	if host == "" || strings.HasPrefix(host, "192.0.2.") {
		return true
	}
	if _, _, err := net.SplitHostPort(host); err != nil {
		return true
	}
	return false
}

func callDownstreamLocal(router http.Handler, c *gin.Context, ctx context.Context, path string, params map[string]string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	values := url.Values{}
	for key, value := range params {
		values.Set(key, value)
	}

	req := httptest.NewRequest(http.MethodGet, path+"?"+values.Encode(), nil).WithContext(ctx)
	req.Host = c.Request.Host
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	body := rec.Body.Bytes()
	if rec.Code >= http.StatusBadRequest {
		return nil, &downstreamError{status: rec.Code, body: string(body)}
	}
	return body, nil
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return nil
		}
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func callDownstreamHTTP(ctx context.Context, target string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, &downstreamError{status: resp.StatusCode, body: string(body)}
	}

	return body, nil
}

type downstreamError struct {
	status int
	body   string
}

func (e *downstreamError) Error() string {
	return "downstream status " + strconv.Itoa(e.status) + ": " + e.body
}
