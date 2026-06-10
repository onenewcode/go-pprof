package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPingRoute(t *testing.T) {
	router := NewRouter()

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("expected JSON response, got error: %v", err)
	}

	if payload["message"] != "pong" {
		t.Fatalf("expected message pong, got %q", payload["message"])
	}
}

func TestWorkRoute(t *testing.T) {
	router := NewRouter()

	req := httptest.NewRequest(http.MethodGet, "/work?loops=32&size=64", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var payload struct {
		Iterations int    `json:"iterations"`
		Bytes      int    `json:"bytes"`
		Checksum   string `json:"checksum"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("expected JSON response, got error: %v", err)
	}

	if payload.Iterations != 32 {
		t.Fatalf("expected iterations 32, got %d", payload.Iterations)
	}
	if payload.Bytes <= 0 {
		t.Fatalf("expected bytes to be positive, got %d", payload.Bytes)
	}
	if payload.Checksum == "" {
		t.Fatal("expected checksum to be populated")
	}
}

func TestPprofRoute(t *testing.T) {
	router := NewRouter()

	req := httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "profile") {
		t.Fatalf("expected pprof index response, got body %q", body)
	}
}

func TestPprofSnapshotRoutes(t *testing.T) {
	router := NewRouter()

	for _, path := range []string{
		"/debug/pprof/heap",
		"/debug/pprof/allocs",
		"/debug/pprof/goroutine",
		"/debug/pprof/mutex",
		"/debug/pprof/block",
		"/debug/pprof/threadcreate",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status %d for %s, got %d", http.StatusOK, path, rec.Code)
		}
	}
}

func TestProfilingRoutes(t *testing.T) {
	router := NewRouter()

	cases := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{name: "cpu", path: "/cpu?loops=2000", wantStatus: http.StatusOK},
		{name: "alloc", path: "/alloc?loops=50&size=128", wantStatus: http.StatusOK},
		{name: "retain", path: "/retain?objects=4&size=64&hold_ms=10", wantStatus: http.StatusOK},
		{name: "goroutine", path: "/goroutine?workers=4&sleep_ms=10", wantStatus: http.StatusOK},
		{name: "mutex", path: "/mutex?workers=4&loops=10&hold_ms=1", wantStatus: http.StatusOK},
		{name: "block", path: "/block?workers=4&sleep_ms=10", wantStatus: http.StatusOK},
		{name: "io", path: "/io?loops=2&size=128&sleep_ms=1", wantStatus: http.StatusOK},
		{name: "error", path: "/error?mode=error", wantStatus: http.StatusInternalServerError},
		{name: "panic", path: "/error?mode=panic", wantStatus: http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, rec.Code)
			}
		})
	}
}

func TestBusinessLikeRoutes(t *testing.T) {
	router := NewRouter()

	cases := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{name: "db-query", path: "/db/query?loops=5&rows=4&row_size=64&query_ms=1", wantStatus: http.StatusOK},
		{name: "db-tx", path: "/db/tx?steps=3&query_ms=1&lock_ms=1", wantStatus: http.StatusOK},
		{name: "db-pool", path: "/db/pool?workers=6&query_ms=5&pool_size=2", wantStatus: http.StatusOK},
		{name: "rpc-call", path: "/rpc/call?delay_ms=5&payload_size=64", wantStatus: http.StatusOK},
		{name: "rpc-fanout", path: "/rpc/fanout?calls=3&delay_ms=5&payload_size=64", wantStatus: http.StatusOK},
		{name: "rpc-retry", path: "/rpc/retry?failures=2&max_attempts=4&delay_ms=1", wantStatus: http.StatusOK},
		{name: "rpc-timeout", path: "/rpc/timeout?downstream_ms=50&timeout_ms=10", wantStatus: http.StatusGatewayTimeout},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d, body=%s", tc.wantStatus, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestRPCTimeoutUsesContextDeadlineInLocalDispatch(t *testing.T) {
	router := NewRouter()

	req := httptest.NewRequest(http.MethodGet, "/rpc/timeout?downstream_ms=200&timeout_ms=20", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("expected status %d, got %d, body=%s", http.StatusGatewayTimeout, rec.Code, rec.Body.String())
	}

	var payload struct {
		ElapsedMS int    `json:"elapsed_ms"`
		Error     string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("expected JSON response, got error: %v", err)
	}

	if payload.ElapsedMS >= 100 {
		t.Fatalf("expected timeout to stop local dispatch early, got elapsed_ms=%d", payload.ElapsedMS)
	}
	if !strings.Contains(payload.Error, "context deadline exceeded") {
		t.Fatalf("expected context deadline error, got %q", payload.Error)
	}
}
