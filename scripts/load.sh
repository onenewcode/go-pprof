#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage:
  scripts/load.sh [-n total_requests] [-c concurrency] [-u url]
  scripts/load.sh [-d duration] [-c concurrency] [-u url]

Examples:
  scripts/load.sh -n 5000 -c 100
  scripts/load.sh -d 30s -c 50 -u "http://127.0.0.1:8080/work?loops=5000&size=1024"

Options:
  -n  Total request count mode.
  -d  Duration mode, accepts values like 30s, 2m, 1h.
  -c  Concurrent workers. Default: 50
  -u  Target URL. Default: http://127.0.0.1:8080/work?loops=5000&size=1024
  -h  Show this help.
EOF
}

now_ms() {
  echo $(( $(date +%s%N) / 1000000 ))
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

print_summary() {
  local mode=$1
  local configured_total=$2
  local configured_duration=$3
  local concurrency=$4
  local url=$5
  local results_file=$6
  local started_ms=$7

  local ended_ms elapsed_ms success failed total qps
  ended_ms=$(now_ms)
  elapsed_ms=$((ended_ms - started_ms))
  if [[ $elapsed_ms -le 0 ]]; then
    elapsed_ms=1
  fi

  success=$(grep -c '^ok$' "$results_file" || true)
  failed=$(grep -c '^fail$' "$results_file" || true)
  total=$((success + failed))
  qps=$(awk -v total="$total" -v elapsed_ms="$elapsed_ms" 'BEGIN { printf "%.2f", (total * 1000) / elapsed_ms }')

  echo "mode: $mode"
  if [[ -n $configured_total ]]; then
    echo "configured_total: $configured_total"
  fi
  if [[ -n $configured_duration ]]; then
    echo "configured_duration: $configured_duration"
  fi
  echo "concurrency: $concurrency"
  echo "url: $url"
  echo "success: $success"
  echo "failed: $failed"
  echo "total: $total"
  echo "elapsed_ms: $elapsed_ms"
  echo "qps: $qps"
}

run_total_mode() {
  local total_requests=$1
  local concurrency=$2
  local url=$3
  local results_file=$4

  seq "$total_requests" | xargs -n 1 -P "$concurrency" bash -c '
    if curl -fsS -o /dev/null --max-time 10 "$1"; then
      echo ok
    else
      echo fail
    fi
  ' _ "$url" > "$results_file"
}

run_duration_mode() {
  local duration_seconds=$1
  local concurrency=$2
  local url=$3
  local results_file=$4

  local tmpdir deadline_ms worker_file
  tmpdir=$(mktemp -d)
  trap 'rm -rf "$tmpdir"' RETURN
  deadline_ms=$(( $(now_ms) + (duration_seconds * 1000) ))

  for worker_id in $(seq 1 "$concurrency"); do
    worker_file="$tmpdir/worker.$worker_id"
    : > "$worker_file"
    bash -c '
      deadline_ms=$1
      url=$2
      worker_file=$3
      now_ms() {
        echo $(( $(date +%s%N) / 1000000 ))
      }
      while [[ $(now_ms) -lt $deadline_ms ]]; do
        if curl -fsS -o /dev/null --max-time 10 "$url"; then
          echo ok >> "$worker_file"
        else
          echo fail >> "$worker_file"
        fi
      done
    ' _ "$deadline_ms" "$url" "$worker_file" &
  done

  wait
  cat "$tmpdir"/worker.* > "$results_file"
}

total_requests=1000
concurrency=50
duration_raw=""
target_url="http://127.0.0.1:8080/work?loops=5000&size=1024"

while getopts ":n:c:d:u:h" opt; do
  case "$opt" in
    n) total_requests=$OPTARG ;;
    c) concurrency=$OPTARG ;;
    d) duration_raw=$OPTARG ;;
    u) target_url=$OPTARG ;;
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

if ! [[ $total_requests =~ ^[0-9]+$ ]] || [[ $total_requests -le 0 ]]; then
  echo "total requests must be a positive integer" >&2
  exit 1
fi

if ! [[ $concurrency =~ ^[0-9]+$ ]] || [[ $concurrency -le 0 ]]; then
  echo "concurrency must be a positive integer" >&2
  exit 1
fi

results_file=$(mktemp)
trap 'rm -f "$results_file"' EXIT
started_ms=$(now_ms)

if [[ -n $duration_raw ]]; then
  duration_seconds=$(parse_duration_seconds "$duration_raw")
  run_duration_mode "$duration_seconds" "$concurrency" "$target_url" "$results_file"
  print_summary "duration" "" "$duration_raw" "$concurrency" "$target_url" "$results_file" "$started_ms"
else
  run_total_mode "$total_requests" "$concurrency" "$target_url" "$results_file"
  print_summary "total" "$total_requests" "" "$concurrency" "$target_url" "$results_file" "$started_ms"
fi
