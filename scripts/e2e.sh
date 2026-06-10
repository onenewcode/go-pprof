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
CAPTURE_DURATION=${CAPTURE_DURATION:-2s}
TRACE_DURATION=${TRACE_DURATION:-2s}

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

parse_duration_seconds() {
  local raw=$1
  if [[ $raw =~ ^[0-9]+$ ]]; then
    echo "$raw"
    return
  fi

  if [[ $raw =~ ^([0-9]+)([smh])$ ]]; then
    local value=${BASH_REMATCH[1]}
    local unit=${BASH_REMATCH[2]}
    case "$unit" in
      s) echo "$value" ;;
      m) echo $((value * 60)) ;;
      h) echo $((value * 3600)) ;;
    esac
    return
  fi

  echo "invalid duration: $raw" >&2
  exit 1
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
  local status=0

  sched_profile=$(mktemp)
  go tool trace -pprof=sched "$trace_file" > "$sched_profile"

  {
    echo "Derived from: go tool trace -pprof=sched"
    echo "Source trace: $trace_file"
    echo
    go tool pprof -top -nodecount=20 "$sched_profile" 2>/dev/null
  } > "$output_file" || status=$?

  rm -f "$sched_profile"
  return $status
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

run_load_target() {
  local duration=$1
  local concurrency=$2
  local url=$3

  bash scripts/load.sh -d "$duration" -c "$concurrency" -u "$url" > /dev/null
}

run_mixed_load() {
  local duration=$1
  local cpu_pid
  local db_pid
  local rpc_pid

  run_load_target "$duration" 2 "$BASE_URL/cpu?loops=40000&size=1024" &
  cpu_pid=$!
  run_load_target "$duration" 2 "$BASE_URL/db/query?loops=200&rows=32&row_size=256&query_ms=2&pool_size=8" &
  db_pid=$!
  run_load_target "$duration" 2 "$BASE_URL/rpc/fanout?calls=8&delay_ms=5&payload_size=512" &
  rpc_pid=$!

  wait "$cpu_pid" "$db_pid" "$rpc_pid"
}

capture_with_mixed_load() {
  local duration=$1
  local profile_url=$2
  local output_file=$3

  run_mixed_load "$duration" &
  local load_pid=$!
  curl -fsS "$profile_url" -o "$output_file"
  wait "$load_pid"
}

capture_snapshots_with_mixed_load() {
  local duration=$1

  run_mixed_load "$duration" &
  local load_pid=$!
  sleep 1
  curl -fsS "$BASE_URL/debug/pprof/heap" -o "$ARTIFACT_DIR/heap.prof"
  curl -fsS "$BASE_URL/debug/pprof/allocs" -o "$ARTIFACT_DIR/allocs.prof"
  curl -fsS "$BASE_URL/debug/pprof/goroutine" -o "$ARTIFACT_DIR/goroutine.prof"
  curl -fsS "$BASE_URL/debug/pprof/mutex" -o "$ARTIFACT_DIR/mutex.prof"
  curl -fsS "$BASE_URL/debug/pprof/block" -o "$ARTIFACT_DIR/block.prof"
  curl -fsS "$BASE_URL/debug/pprof/threadcreate" -o "$ARTIFACT_DIR/threadcreate.prof"
  wait "$load_pid"
}

write_metadata() {
  cat > "$ARTIFACT_DIR/metadata.txt" <<EOF
base_url=$BASE_URL
capture_duration=$CAPTURE_DURATION
trace_duration=$TRACE_DURATION
captured_at=$(date -Iseconds)
load_profile=mixed
load_targets=cpu,db-query,rpc-fanout
cpu_url=$BASE_URL/cpu?loops=40000&size=1024
db_query_url=$BASE_URL/db/query?loops=200&rows=32&row_size=256&query_ms=2&pool_size=8
rpc_fanout_url=$BASE_URL/rpc/fanout?calls=8&delay_ms=5&payload_size=512
EOF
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
CAPTURE_SECONDS=$(parse_duration_seconds "$CAPTURE_DURATION")
TRACE_SECONDS=$(parse_duration_seconds "$TRACE_DURATION")
capture_with_mixed_load "$CAPTURE_DURATION" "$BASE_URL/debug/pprof/profile?seconds=$CAPTURE_SECONDS" "$ARTIFACT_DIR/cpu.prof"
capture_with_mixed_load "$TRACE_DURATION" "$BASE_URL/debug/pprof/trace?seconds=$TRACE_SECONDS" "$ARTIFACT_DIR/trace.out"
capture_snapshots_with_mixed_load "$CAPTURE_DURATION"
if [[ "$KEEP_TEXT_ARTIFACTS" == "1" ]]; then
  write_metadata
fi

echo "running basic analysis..."
if [[ "$KEEP_TEXT_ARTIFACTS" == "1" ]]; then
  write_text_companions "$ARTIFACT_DIR"
else
  go tool pprof -top -nodecount=10 bin/go-pprof "$ARTIFACT_DIR/cpu.prof" >/dev/null
  go tool pprof -top -nodecount=10 bin/go-pprof "$ARTIFACT_DIR/allocs.prof" >/dev/null
fi

for file in \
  cpu.prof \
  heap.prof \
  allocs.prof \
  goroutine.prof \
  mutex.prof \
  block.prof \
  threadcreate.prof \
  trace.out; do
  test -f "$ARTIFACT_DIR/$file"
done
if [[ "$KEEP_TEXT_ARTIFACTS" == "1" ]]; then
  for scenario_file in \
    "$ARTIFACT_DIR/metadata.txt" \
    "$ARTIFACT_DIR/cpu.txt" \
    "$ARTIFACT_DIR/heap.txt" \
    "$ARTIFACT_DIR/allocs.txt" \
    "$ARTIFACT_DIR/goroutine.txt" \
    "$ARTIFACT_DIR/mutex.txt" \
    "$ARTIFACT_DIR/block.txt" \
    "$ARTIFACT_DIR/threadcreate.txt" \
    "$ARTIFACT_DIR/trace.txt"; do
    test -f "$scenario_file"
  done
fi
test -f "$SERVER_LOG"

echo "e2e artifacts saved to $ARTIFACT_DIR"
