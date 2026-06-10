# go-pprof

A Gin-based Go profiling playground with `pprof` enabled by default.

It includes two layers of workloads:

- runtime-oriented routes for CPU, allocations, retained heap, goroutines, mutexes, blocking, I/O, and error paths
- business-like routes that mimic database query/pool/transaction behavior and downstream RPC call/fanout/retry/timeout behavior

## Requirements

- Go 1.26+
- Bash
- curl
- Graphviz (optional, for `pprof web`, `-svg`, and `-pdf` rendering)

## Quick Start

Build a stable binary:

```bash
make build
```

Run the server:

```bash
make run
```

Smoke check:

```bash
curl http://127.0.0.1:8080/ping
```

Run tests:

```bash
go test ./... -count=1
```

Run the real-process E2E flow:

```bash
make e2e
```

## Endpoint Catalog

### Runtime workloads

| Endpoint | Main shape | Best profiles |
| --- | --- | --- |
| `/cpu` | compute-heavy loops | CPU, trace |
| `/alloc` | short-lived allocations | allocs, heap |
| `/retain` | retained heap objects | heap |
| `/goroutine` | goroutine bursts | goroutine, trace |
| `/mutex` | lock contention | mutex, CPU |
| `/block` | channel parking | block, trace |
| `/io` | file I/O plus delay | trace, CPU |
| `/error` | error and panic path | trace, logs |
| `/work` | mixed quick workload | CPU, heap |

### Database-like workloads

| Endpoint | What it mimics | Best profiles |
| --- | --- | --- |
| `/db/query` | query latency plus row scan allocations | allocs, heap, CPU |
| `/db/tx` | serialized transaction work | mutex, CPU, trace |
| `/db/pool` | connection pool starvation | block, mutex, trace |

### RPC-like workloads

| Endpoint | What it mimics | Best profiles |
| --- | --- | --- |
| `/rpc/call` | one downstream call | CPU, trace |
| `/rpc/fanout` | one-to-many downstream fanout | CPU, goroutine, trace |
| `/rpc/retry` | retry on transient failure | CPU, trace |
| `/rpc/timeout` | caller deadline exceeded | trace, goroutine |

## Useful Commands

Run load against the default mixed workload:

```bash
make load
```

Capture a full profile bundle for a core scenario:

```bash
make capture-cpu
make capture-mutex
```

Capture a business-like scenario:

```bash
make capture-db-query
make capture-db-pool
make capture-rpc-fanout
make capture-rpc-timeout
```

## One-Click Capture

`scripts/capture.sh` drives load, records CPU and trace while that load is active, and then grabs snapshot profiles.

Example commands:

```bash
bash scripts/capture.sh -s cpu
bash scripts/capture.sh -s db-query -d 10s -c 8
bash scripts/capture.sh -s db-pool -d 10s -c 4
bash scripts/capture.sh -s rpc-fanout -d 10s -c 4
```

By default each run writes to the current project directory:

```text
./capture-<timestamp>-<scenario>/
```

Each bundle contains:

- `cpu.prof`
- `heap.prof`
- `allocs.prof`
- `goroutine.prof`
- `mutex.prof`
- `block.prof`
- `threadcreate.prof`
- `trace.out`
- load logs and `metadata.txt`

Analyze a captured CPU profile:

```bash
go tool pprof bin/go-pprof ./capture-<timestamp>-<scenario>/cpu.prof
```

Open the browser UI:

```bash
go tool pprof -http=:0 bin/go-pprof ./capture-<timestamp>-<scenario>/cpu.prof
```

Open a trace:

```bash
go tool trace ./capture-<timestamp>-<scenario>/trace.out
```

## Route Examples

```bash
curl "http://127.0.0.1:8080/cpu?loops=50000&size=2048"
curl "http://127.0.0.1:8080/db/query?loops=400&rows=64&row_size=512&query_ms=2&pool_size=8"
curl "http://127.0.0.1:8080/db/pool?workers=256&query_ms=30&pool_size=8"
curl "http://127.0.0.1:8080/rpc/call?delay_ms=10&payload_size=4096"
curl "http://127.0.0.1:8080/rpc/fanout?calls=16&delay_ms=10&payload_size=2048"
curl "http://127.0.0.1:8080/rpc/retry?failures=2&max_attempts=4&delay_ms=5"
curl "http://127.0.0.1:8080/rpc/timeout?downstream_ms=200&timeout_ms=50"
```

## Full Guide

See `docs/profiling-guide.md` for a project-independent study guide covering:

- monitoring vs observability vs profiling
- Golden Signals, RED, and USE
- metrics, logs, traces, and profiles
- how to analyze `cpu`, `heap`, `allocs`, `goroutine`, `mutex`, `block`, and `trace`
- how to use `top`, `top -cum`, `tree`, `list`, `peek`, and flame-graph views
- practical methodology for profiling databases, queues, fanout, retries, and timeouts

Repo-specific notes:

- `scripts/e2e.sh` now captures one mixed bundle per run under `./e2e/<timestamp>/`
- default E2E mode keeps both raw artifacts and text companions; set `KEEP_TEXT_ARTIFACTS=0` for a lean bundle
- `scripts/capture.sh` is still the scenario-oriented manual capture tool
