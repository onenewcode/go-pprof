#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT_DIR"

PORT=${PORT:-18080}
BASE_URL="http://127.0.0.1:${PORT}"
E2E_ROOT_DIR="./e2e"
ARTIFACT_DIR="$E2E_ROOT_DIR/$(date +%Y%m%d-%H%M%S)"
SERVER_LOG="$ARTIFACT_DIR/server.log"
KEEP_TEXT_ARTIFACTS=${KEEP_TEXT_ARTIFACTS:-1}

mkdir -p "$ARTIFACT_DIR" bin

cleanup() {
  if [[ -n "${SERVER_PID:-}" ]]; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT

wait_for_ready() {
  local attempts=0
  until curl -fsS "$BASE_URL/ping" >/dev/null 2>&1; do
    attempts=$((attempts + 1))
    if [[ $attempts -ge 100 ]]; then
      echo "server did not become ready at $BASE_URL" >&2
      exit 1
    fi
    sleep 0.2
  done
}

assert_status() {
  local url=$1
  local want=$2
  local got
  got=$(curl -sS -o /dev/null -w '%{http_code}' "$url")
  if [[ "$got" != "$want" ]]; then
    echo "unexpected status for $url: want $want got $got" >&2
    exit 1
  fi
}

write_profile_text_companion() {
  local profile_file=$1
  local output_file=$2

  go tool pprof -top -nodecount=20 bin/go-pprof "$profile_file" > "$output_file"
}

write_trace_text_companion() {
  local trace_file=$1
  local output_file=$2
  local sched_profile

  sched_profile=$(mktemp)
  trap 'rm -f "$sched_profile"' RETURN
  go tool trace -pprof=sched "$trace_file" > "$sched_profile"

  {
    echo "Derived from: go tool trace -pprof=sched"
    echo "Source trace: $trace_file"
    echo
    go tool pprof -top -nodecount=20 "$sched_profile"
  } > "$output_file"
}

write_text_companions() {
  local scenario_dir=$1
  local profile_file
  local output_file

  for profile_file in "$scenario_dir"/*.prof; do
    output_file="${profile_file%.prof}.txt"
    write_profile_text_companion "$profile_file" "$output_file"
  done

  write_trace_text_companion "$scenario_dir/trace.out" "$scenario_dir/trace.txt"
}

capture_scenario_bundle() {
  local scenario=$1
  local duration=$2
  local concurrency=$3
  local output_dir=$4

  if [[ "$KEEP_TEXT_ARTIFACTS" == "1" ]]; then
    bash scripts/capture.sh -s "$scenario" -b "$BASE_URL" -d "$duration" -c "$concurrency" -o "$output_dir"
    return
  fi

  bash scripts/capture.sh -s "$scenario" -b "$BASE_URL" -d "$duration" -c "$concurrency" -o "$output_dir" -m
}

echo "building binary..."
go build -o bin/go-pprof .

echo "starting server on $BASE_URL ..."
GIN_MODE=release PORT="$PORT" ./bin/go-pprof >"$SERVER_LOG" 2>&1 &
SERVER_PID=$!
wait_for_ready

echo "checking endpoints..."
assert_status "$BASE_URL/ping" 200
assert_status "$BASE_URL/cpu?loops=1000&size=64" 200
assert_status "$BASE_URL/alloc?loops=10&size=64" 200
assert_status "$BASE_URL/retain?objects=4&size=64&hold_ms=100" 200
assert_status "$BASE_URL/goroutine?workers=4&sleep_ms=100" 200
assert_status "$BASE_URL/mutex?workers=4&loops=10&hold_ms=1" 200
assert_status "$BASE_URL/block?workers=4&sleep_ms=10" 200
assert_status "$BASE_URL/io?loops=1&size=64&sleep_ms=1" 200
assert_status "$BASE_URL/error?mode=error" 500
assert_status "$BASE_URL/error?mode=panic" 500
assert_status "$BASE_URL/db/query?loops=5&rows=4&row_size=64&query_ms=1&pool_size=2" 200
assert_status "$BASE_URL/db/tx?steps=3&query_ms=1&lock_ms=1" 200
assert_status "$BASE_URL/db/pool?workers=8&query_ms=5&pool_size=2" 200
assert_status "$BASE_URL/rpc/call?delay_ms=5&payload_size=64" 200
assert_status "$BASE_URL/rpc/fanout?calls=3&delay_ms=5&payload_size=64" 200
assert_status "$BASE_URL/rpc/retry?failures=2&max_attempts=4&delay_ms=1" 200
assert_status "$BASE_URL/rpc/timeout?downstream_ms=50&timeout_ms=10" 504
assert_status "$BASE_URL/debug/pprof/" 200

echo "capturing profiles..."
capture_scenario_bundle cpu 2s 2 "$ARTIFACT_DIR/cpu"
capture_scenario_bundle db-query 2s 2 "$ARTIFACT_DIR/db-query"
capture_scenario_bundle rpc-fanout 2s 2 "$ARTIFACT_DIR/rpc-fanout"

echo "running basic analysis..."
if [[ "$KEEP_TEXT_ARTIFACTS" == "1" ]]; then
  write_text_companions "$ARTIFACT_DIR/cpu"
  write_text_companions "$ARTIFACT_DIR/db-query"
  write_text_companions "$ARTIFACT_DIR/rpc-fanout"
else
  go tool pprof -top -nodecount=10 bin/go-pprof "$ARTIFACT_DIR/cpu/cpu.prof" >/dev/null
  go tool pprof -top -nodecount=10 bin/go-pprof "$ARTIFACT_DIR/db-query/allocs.prof" >/dev/null
  go tool pprof -top -nodecount=10 bin/go-pprof "$ARTIFACT_DIR/rpc-fanout/cpu.prof" >/dev/null
fi

for scenario in cpu db-query rpc-fanout; do
  for file in \
    cpu.prof \
    heap.prof \
    allocs.prof \
    goroutine.prof \
    mutex.prof \
    block.prof \
    threadcreate.prof \
    trace.out; do
    test -f "$ARTIFACT_DIR/$scenario/$file"
  done
done
if [[ "$KEEP_TEXT_ARTIFACTS" == "1" ]]; then
  for scenario_file in \
    "$ARTIFACT_DIR/cpu/load-cpu.txt" \
    "$ARTIFACT_DIR/cpu/load-trace.txt" \
    "$ARTIFACT_DIR/cpu/load-snapshots.txt" \
    "$ARTIFACT_DIR/cpu/metadata.txt" \
    "$ARTIFACT_DIR/cpu/cpu.txt" \
    "$ARTIFACT_DIR/cpu/heap.txt" \
    "$ARTIFACT_DIR/cpu/allocs.txt" \
    "$ARTIFACT_DIR/cpu/goroutine.txt" \
    "$ARTIFACT_DIR/cpu/mutex.txt" \
    "$ARTIFACT_DIR/cpu/block.txt" \
    "$ARTIFACT_DIR/cpu/threadcreate.txt" \
    "$ARTIFACT_DIR/cpu/trace.txt" \
    "$ARTIFACT_DIR/db-query/load-cpu.txt" \
    "$ARTIFACT_DIR/db-query/load-trace.txt" \
    "$ARTIFACT_DIR/db-query/load-snapshots.txt" \
    "$ARTIFACT_DIR/db-query/metadata.txt" \
    "$ARTIFACT_DIR/db-query/cpu.txt" \
    "$ARTIFACT_DIR/db-query/heap.txt" \
    "$ARTIFACT_DIR/db-query/allocs.txt" \
    "$ARTIFACT_DIR/db-query/goroutine.txt" \
    "$ARTIFACT_DIR/db-query/mutex.txt" \
    "$ARTIFACT_DIR/db-query/block.txt" \
    "$ARTIFACT_DIR/db-query/threadcreate.txt" \
    "$ARTIFACT_DIR/db-query/trace.txt" \
    "$ARTIFACT_DIR/rpc-fanout/load-cpu.txt" \
    "$ARTIFACT_DIR/rpc-fanout/load-trace.txt" \
    "$ARTIFACT_DIR/rpc-fanout/load-snapshots.txt" \
    "$ARTIFACT_DIR/rpc-fanout/metadata.txt" \
    "$ARTIFACT_DIR/rpc-fanout/cpu.txt" \
    "$ARTIFACT_DIR/rpc-fanout/heap.txt" \
    "$ARTIFACT_DIR/rpc-fanout/allocs.txt" \
    "$ARTIFACT_DIR/rpc-fanout/goroutine.txt" \
    "$ARTIFACT_DIR/rpc-fanout/mutex.txt" \
    "$ARTIFACT_DIR/rpc-fanout/block.txt" \
    "$ARTIFACT_DIR/rpc-fanout/threadcreate.txt" \
    "$ARTIFACT_DIR/rpc-fanout/trace.txt"; do
    test -f "$scenario_file"
  done
fi
test -f "$SERVER_LOG"

echo "e2e artifacts saved to $ARTIFACT_DIR"
