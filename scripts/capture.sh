#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage:
  scripts/capture.sh [-s scenario] [-b base_url] [-d duration] [-c concurrency] [-o output_dir] [-m]

Examples:
  scripts/capture.sh -s cpu
  scripts/capture.sh -s db-query -d 10s -c 8
  scripts/capture.sh -s rpc-fanout -d 10s -c 4
  scripts/capture.sh -s cpu -m
  scripts/capture.sh -s mutex -d 10s -c 20
  scripts/capture.sh -s alloc -b http://127.0.0.1:8080 -o ./manual-alloc

Options:
  -s  Scenario name:
      cpu, alloc, retain, goroutine, mutex, block, io, error
      db-query, db-tx, db-pool
      rpc-call, rpc-fanout, rpc-retry, rpc-timeout
  -b  Base URL. Default: http://127.0.0.1:8080
  -d  Capture duration. Default: 5s
  -c  Load concurrency. Default: 10
  -o  Output directory. Default: ./capture-<timestamp>-<scenario>
  -m  Minimal artifacts: keep only profiles and trace, skip txt sidecar files.
  -h  Show this help.
EOF
}

now_ts() {
  date +%Y%m%d-%H%M%S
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

scenario_url() {
  local base=$1
  local scenario=$2

  case "$scenario" in
    cpu) echo "$base/cpu?loops=50000&size=2048" ;;
    alloc) echo "$base/alloc?loops=5000&size=2048" ;;
    retain) echo "$base/retain?objects=512&size=2048&hold_ms=15000" ;;
    goroutine) echo "$base/goroutine?workers=256&sleep_ms=15000" ;;
    mutex) echo "$base/mutex?workers=64&loops=250&hold_ms=2" ;;
    block) echo "$base/block?workers=256&sleep_ms=1000" ;;
    io) echo "$base/io?loops=32&size=8192&sleep_ms=10" ;;
    error) echo "$base/error?mode=error" ;;
    db-query) echo "$base/db/query?loops=400&rows=64&row_size=512&query_ms=2&pool_size=8" ;;
    db-tx) echo "$base/db/tx?steps=32&query_ms=3&lock_ms=2" ;;
    db-pool) echo "$base/db/pool?workers=256&query_ms=30&pool_size=8" ;;
    rpc-call) echo "$base/rpc/call?delay_ms=10&payload_size=4096" ;;
    rpc-fanout) echo "$base/rpc/fanout?calls=16&delay_ms=10&payload_size=2048" ;;
    rpc-retry) echo "$base/rpc/retry?failures=2&max_attempts=4&delay_ms=5" ;;
    rpc-timeout) echo "$base/rpc/timeout?downstream_ms=200&timeout_ms=50" ;;
    *)
      echo "unknown scenario: $scenario" >&2
      exit 1
      ;;
  esac
}

run_load() {
  local duration=$1
  local concurrency=$2
  local url=$3
  local output_file=$4
  bash scripts/load.sh -d "$duration" -c "$concurrency" -u "$url" > "$output_file"
}

capture_with_load() {
  local duration=$1
  local concurrency=$2
  local url=$3
  local profile_url=$4
  local output_file=$5
  local load_log=$6

  run_load "$duration" "$concurrency" "$url" "$load_log" &
  local load_pid=$!
  curl -fsS "$profile_url" -o "$output_file"
  wait "$load_pid"
}

capture_snapshots() {
  local duration=$1
  local concurrency=$2
  local url=$3
  local base=$4
  local outdir=$5
  local load_log=$6

  run_load "$duration" "$concurrency" "$url" "$load_log" &
  local load_pid=$!
  sleep 1
  curl -fsS "$base/debug/pprof/heap" -o "$outdir/heap.prof"
  curl -fsS "$base/debug/pprof/allocs" -o "$outdir/allocs.prof"
  curl -fsS "$base/debug/pprof/goroutine" -o "$outdir/goroutine.prof"
  curl -fsS "$base/debug/pprof/mutex" -o "$outdir/mutex.prof"
  curl -fsS "$base/debug/pprof/block" -o "$outdir/block.prof"
  curl -fsS "$base/debug/pprof/threadcreate" -o "$outdir/threadcreate.prof"
  wait "$load_pid"
}

scenario="cpu"
base_url="http://127.0.0.1:8080"
duration_raw="5s"
concurrency=10
output_dir=""
minimal_artifacts=0

while getopts ":s:b:d:c:o:mh" opt; do
  case "$opt" in
    s) scenario=$OPTARG ;;
    b) base_url=${OPTARG%/} ;;
    d) duration_raw=$OPTARG ;;
    c) concurrency=$OPTARG ;;
    o) output_dir=$OPTARG ;;
    m) minimal_artifacts=1 ;;
    h)
      usage
      exit 0
      ;;
    :)
      echo "option -$OPTARG requires a value" >&2
      usage
      exit 1
      ;;
    \?)
      echo "unknown option: -$OPTARG" >&2
      usage
      exit 1
      ;;
  esac
done

if ! [[ $concurrency =~ ^[0-9]+$ ]] || [[ $concurrency -le 0 ]]; then
  echo "concurrency must be a positive integer" >&2
  exit 1
fi

duration_seconds=$(parse_duration_seconds "$duration_raw")
if [[ -z $output_dir ]]; then
  output_dir="./capture-$(now_ts)-$scenario"
fi

mkdir -p "$output_dir"

target_url=$(scenario_url "$base_url" "$scenario")
trace_seconds=$duration_seconds
if [[ $trace_seconds -gt 5 ]]; then
  trace_seconds=5
fi

load_cpu_log="$output_dir/load-cpu.txt"
load_trace_log="$output_dir/load-trace.txt"
load_snapshots_log="$output_dir/load-snapshots.txt"

if [[ $minimal_artifacts -eq 1 ]]; then
  load_cpu_log=/dev/null
  load_trace_log=/dev/null
  load_snapshots_log=/dev/null
fi

capture_with_load "$duration_raw" "$concurrency" "$target_url" "$base_url/debug/pprof/profile?seconds=$duration_seconds" "$output_dir/cpu.prof" "$load_cpu_log"
capture_with_load "${trace_seconds}s" "$concurrency" "$target_url" "$base_url/debug/pprof/trace?seconds=$trace_seconds" "$output_dir/trace.out" "$load_trace_log"
capture_snapshots "$duration_raw" "$concurrency" "$target_url" "$base_url" "$output_dir" "$load_snapshots_log"

if [[ $minimal_artifacts -eq 0 ]]; then
  {
    echo "scenario=$scenario"
    echo "base_url=$base_url"
    echo "target_url=$target_url"
    echo "duration=$duration_raw"
    echo "concurrency=$concurrency"
    echo "captured_at=$(date -Iseconds)"
  } > "$output_dir/metadata.txt"
fi

echo "artifacts saved to $output_dir"
