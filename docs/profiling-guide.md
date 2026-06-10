# Go Profiling Guide: Methodology First

This guide is intentionally methodology-heavy.

It is not just a list of `pprof` commands. The real goal is to build a repeatable way of thinking:

> Do not collect profiles first and hope insight appears later. Start with a question, choose the smallest useful evidence set, and then interpret that evidence against a concrete hypothesis.

This repository gives you two kinds of training targets:

- runtime-shaped problems: CPU saturation, allocation churn, retained heap, goroutine growth, mutex contention, blocking, I/O, and failure paths
- business-shaped problems: database query cost, transaction serialization, connection pool pressure, RPC fanout, retries, and timeouts

The service exposes `pprof` under `/debug/pprof/*`, and the scripts in `scripts/` let the project drive itself: start load, capture profiles, and verify the result.

## 1. Build the Right Mental Model

### 1.1 Question First, Tool Second

The wrong order looks like this:

1. capture many profiles
2. open `top`
3. scan for a hot function
4. start changing code

The right order looks like this:

1. define the symptom
2. form a hypothesis
3. choose the most relevant profile type
4. choose the scenario that amplifies the hypothesis
5. collect evidence
6. decide what the evidence supports or rejects

Examples of useful hypotheses:

- "`/db/pool` is slow because workers are waiting for a small pool, not because the request body is CPU-heavy."
- "`/rpc/fanout` gets slow because fanout width multiplies downstream cost and scheduling overhead."
- "`/db/query` allocates too much because `rows * row_size` creates heavy short-lived objects."
- "`/rpc/timeout` fails because the caller deadline is shorter than downstream latency, and cancellation propagates correctly."

`pprof` and `trace` are evidence collectors. They are not conclusions.

### 1.2 Keep Raw Evidence, Generate Views On Demand

A profile file is source evidence.

A text summary such as `cpu-top.txt` is a derived view of that evidence.

That distinction matters. Derived views can always be regenerated later. Raw evidence cannot.

That is why this project now supports both modes:

- default `capture.sh` behavior keeps text sidecars such as load logs and metadata
- `capture.sh -m` keeps only the minimal raw artifacts
- `scripts/e2e.sh` keeps text artifacts by default and stores every run under `./e2e/`
- `KEEP_TEXT_ARTIFACTS=0 bash scripts/e2e.sh` switches E2E into lean mode when you only want raw profiles

This gives you an explicit choice:

- keep the convenient text summaries by default
- or explicitly switch to the minimum durable evidence set when you want a lean archive

Generate a text summary only when you actually need it:

```bash
go tool pprof -top -nodecount=20 bin/go-pprof ./capture-<timestamp>-<scenario>/cpu.prof
```

### 1.3 Do Not Treat `top` As the Answer

`top` is a starting point, not a verdict.

Common mistakes:

- treating the hottest flat symbol as the root cause
- reading CPU samples as if they directly explained wall-clock latency
- ignoring cumulative cost
- comparing profiles collected under different loads and calling it a conclusion

A better pattern is:

- use `top` to find what looks expensive
- use `top -cum` to find which entry points accumulate the most downstream cost
- use `list` to map samples back to source lines
- use `tree` to understand call structure
- use `trace` when the real problem is waiting, scheduling, cancellation, or timeout behavior

## 2. A Repeatable Profiling Workflow

This workflow works well both in this playground and in real services.

### Step 1: Define the Symptom Precisely

Start by forcing the symptom into a concrete sentence.

Good:

- "Latency spikes when concurrency increases from 16 to 64."
- "Heap does not fall back after a burst."
- "Timeouts increase when downstream latency reaches 200 ms."
- "CPU climbs during fanout traffic."

Weak:

- "It feels slow."
- "Go seems expensive."
- "The framework might be the issue."

### Step 2: Translate the Symptom Into a Performance Axis

Most issues start in one of four buckets:

| Axis | Typical symptom | Primary evidence |
| --- | --- | --- |
| compute-heavy | high CPU, lower throughput | CPU profile |
| allocation-heavy | high GC churn, short-lived objects | allocs, heap |
| wait-heavy | high latency with modest CPU | mutex, block, trace |
| concurrency/call-chain amplification | fanout, retries, timeouts, goroutine growth | trace, goroutine, CPU |

You do not need to be perfectly right here. You just need to choose a strong starting direction.

### Step 3: Form a Falsifiable Hypothesis

A useful hypothesis can be disproved.

Examples:

- "Latency is dominated by pool waiting, not by query execution."
- "Increasing `rows` hurts allocs more than increasing `query_ms`."
- "Retries are multiplying total work even though each attempt is small."
- "The caller context cancels before the downstream sleep finishes."

Avoid vague guesses like:

- "Maybe GC is weird."
- "Maybe Gin is slow."
- "Let's collect some profiles and see."

### Step 4: Choose the Scenario That Amplifies the Hypothesis

The routes in this repo are not trying to be complete production simulations. They are designed to exaggerate one performance shape at a time.

That is exactly what you want for learning and diagnosis.

Examples:

- if you suspect raw compute cost, start with `/cpu`
- if you suspect short-lived allocation churn, start with `/alloc` or `/db/query`
- if you suspect retained memory, start with `/retain`
- if you suspect lock contention, start with `/mutex` or `/db/tx`
- if you suspect connection starvation, start with `/db/pool`
- if you suspect call-chain amplification, start with `/rpc/fanout`
- if you suspect cancellation and deadline propagation, start with `/rpc/timeout`

### Step 5: Change One Variable Per Experiment

This is one of the most important rules in performance work.

Bad experiment:

- increase concurrency
- increase rows
- shrink pool size
- increase payload size
- compare before and after

That experiment tells you almost nothing.

Good experiment:

- keep all parameters fixed except one
- change only the variable tied to the hypothesis
- record the exact command used

Example for `/db/query`:

```bash
curl "http://127.0.0.1:8080/db/query?loops=200&rows=32&row_size=256&query_ms=2&pool_size=8"
curl "http://127.0.0.1:8080/db/query?loops=200&rows=256&row_size=256&query_ms=2&pool_size=8"
```

The only changed variable is `rows`, so the alloc difference is interpretable.

### Step 6: Explain Profiles Together With Request Parameters

A profile without the scenario parameters is incomplete evidence.

If `/rpc/retry` gets slower, you need to explain it with:

- `failures`
- `max_attempts`
- `delay_ms`
- success or failure path

If `/db/pool` degrades, you need to explain it with:

- `workers`
- `pool_size`
- `query_ms`

Always interpret the profile and the request shape together.

## 3. What Each Route Is Teaching You

## 3.1 Runtime-Focused Routes

| Route | Main lesson | Best starting question |
| --- | --- | --- |
| `/cpu` | pure compute hot paths | who is consuming CPU? |
| `/alloc` | short-lived allocations | who is allocating repeatedly? |
| `/retain` | retained objects | why does heap stay high? |
| `/goroutine` | goroutine growth and scheduling | who is creating and parking goroutines? |
| `/mutex` | lock contention | where is time lost on locks? |
| `/block` | channel and parking waits | why is latency high while CPU is not? |
| `/io` | syscall and timing behavior | is time spent in work or waiting? |
| `/error` | unhappy path cost | how expensive is the failure path? |
| `/work` | quick mixed smoke load | what does a mixed path look like? |

## 3.2 Database-Shaped Routes

These routes do not talk to a real database. They isolate the performance shapes that often appear around `database/sql` and query processing.

### `/db/query`

This route trains you to reason about:

- query delay versus row materialization cost
- short-lived allocation pressure from row scans
- how `rows` and `row_size` affect allocs differently
- whether pool size has started to matter

It is a good stand-in for:

- ORM result scanning
- large result sets
- object creation that dies quickly after request completion

### `/db/tx`

This route trains you to reason about:

- serialized work inside a transaction-like critical section
- lock hold time versus actual compute cost
- high latency with relatively modest CPU

It is a good stand-in for:

- hot-row updates
- transaction sections that hold a lock while also doing slower work
- systems where throughput looks fine until contention appears

### `/db/pool`

This route trains you to reason about:

- worker count greatly exceeding pool size
- time spent waiting for a resource rather than executing logic
- why block and trace can be more useful than CPU profiles

It is a good stand-in for:

- too few DB connections
- bursty upstream concurrency
- systems where queries are not individually slow, but queueing dominates latency

## 3.3 RPC-Shaped Routes

These routes train you to reason about call-chain amplification.

### `/rpc/call`

This is the single downstream call baseline.

Use it to study:

- fixed per-call overhead
- payload size effects
- loopback HTTP cost and downstream handler cost together

### `/rpc/fanout`

This route creates one-to-many downstream calls.

Use it to study:

- fanout width
- cumulative downstream cost
- goroutine scheduling overhead
- why an entry handler may not look heavy in flat cost while still dominating cumulatively

### `/rpc/retry`

This route models transient failure followed by retry.

Use it to study:

- repeated work across attempts
- failure-path cost
- why a single cheap attempt can still become an expensive request overall

### `/rpc/timeout`

This route models caller deadline expiration.

Use it to study:

- deadline propagation
- cancellation behavior
- failure as an intentional signal rather than a bug
- why trace is often more explanatory than CPU in timeout scenarios

## 4. Symptom -> Route -> Profile Matrix

Use this as a fast field reference.

| Observed symptom | Best first route | Best first evidence | Strong second evidence |
| --- | --- | --- | --- |
| CPU is high | `/cpu` | CPU | trace |
| GC churn or short-lived allocation spikes | `/alloc`, `/db/query` | allocs | heap |
| heap stays high after traffic | `/retain` | heap | goroutine |
| concurrency causes latency, CPU stays moderate | `/db/pool`, `/block` | block | trace |
| lock-related waiting | `/mutex`, `/db/tx` | mutex | trace |
| too many goroutines | `/goroutine`, `/rpc/fanout` | goroutine | trace |
| downstream width hurts latency | `/rpc/fanout` | trace | CPU |
| retries inflate total work | `/rpc/retry` | trace | CPU |
| deadline exceeded becomes common | `/rpc/timeout` | trace | goroutine |
| I/O-looking latency | `/io` | trace | CPU |

The purpose of this matrix is not perfect truth. Its purpose is to help you choose a strong first move quickly.

## 5. Choosing a Capture Mode

## 5.1 Manual Capture: Best When the Question Is Already Clear

Use manual capture when:

- you already know the target route
- you only need one profile type
- you are comparing a small set of parameter combinations

Examples:

```bash
go tool pprof http://127.0.0.1:8080/debug/pprof/profile?seconds=30
go tool pprof http://127.0.0.1:8080/debug/pprof/heap
go tool pprof http://127.0.0.1:8080/debug/pprof/allocs
go tool pprof http://127.0.0.1:8080/debug/pprof/mutex
go tool pprof http://127.0.0.1:8080/debug/pprof/block
```

## 5.2 `scripts/capture.sh`: Best When You Want a Reusable Artifact Bundle

Use it when:

- you want load to run while CPU and trace are captured
- you want one command that creates a reusable profile bundle
- you want to analyze the same sample repeatedly

Examples:

```bash
bash scripts/capture.sh -s cpu
bash scripts/capture.sh -s db-query -d 10s -c 8
bash scripts/capture.sh -s rpc-fanout -d 10s -c 4
```

If you want text sidecars such as load summaries and metadata, the default behavior already keeps them.

If you want only the minimal raw artifacts, use `-m`:

```bash
bash scripts/capture.sh -s db-pool -d 10s -c 4 -m
```

That mode is useful when:

- you want to archive only source evidence
- you do not want generated text noise
- you prefer to derive reports later on demand

## 5.3 `scripts/e2e.sh`: Best When You Want the Project to Prove Itself

Run it like this:

```bash
bash scripts/e2e.sh
```

It will:

- build `bin/go-pprof`
- start a real server process
- check runtime, DB, and RPC endpoints
- capture three representative bundles: `cpu`, `db-query`, and `rpc-fanout`
- verify that `go tool pprof` can parse those bundles

By default, E2E keeps text artifacts and stores runs under:

```text
./e2e/<timestamp>/
```

If you want E2E to switch to lean mode, use:

```bash
KEEP_TEXT_ARTIFACTS=0 bash scripts/e2e.sh
```

That mode keeps the validation behavior but skips the text sidecars and `pprof -top` output files.

## 6. How To Read Each Profile Type

## 6.1 CPU Profile: Who Is Doing Compute Work

Use it to answer:

- which functions burn CPU
- which call paths accumulate the most compute cost
- whether retries or fanout multiply compute work

Typical session:

```bash
go tool pprof bin/go-pprof ./capture-<timestamp>-<scenario>/cpu.prof
```

Inside `pprof`:

```text
top
top -cum
list runWorkload
tree
peek runDBQueryWorkload
```

Reading rules:

- high flat cost: the function itself is expensive
- high cumulative cost: the function may mostly be an expensive entry point into deeper work
- flat versus cumulative becomes especially important in fanout and downstream call paths

## 6.2 Allocs Profile: Who Keeps Creating New Objects

Use it to answer:

- which paths allocate the most over time
- why GC pressure rises
- why throughput drops even when retained heap is not huge

Best scenarios:

- `/alloc`
- `/db/query`
- `/rpc/fanout`

Reading rule:

- `allocs` is about cumulative allocation traffic, not necessarily retained memory

## 6.3 Heap Profile: Who Is Still Alive

Use it to answer:

- which objects remain reachable
- why memory does not come down after the burst

Best scenarios:

- `/retain`
- retained or referenced result-path experiments around `/db/query`

Practical distinction:

- high `allocs` with modest `heap`: lots of allocation, short lifetime
- high `heap`: objects remain live longer than expected

## 6.4 Mutex and Block Profiles: Who Is Waiting

These are the profiles that explain many "slow but not CPU-hot" systems.

### Mutex

Best scenarios:

- `/mutex`
- `/db/tx`

Ask:

- who holds the lock
- who waits on the lock
- whether lock hold time or frequency is the real problem

### Block

Best scenarios:

- `/block`
- `/db/pool`
- `/rpc/timeout`

Ask:

- who is parking or waiting on a channel or resource
- whether queueing dominates execution time

## 6.5 Goroutine Profile: Who Is Spawning and Parking Concurrency

Best scenarios:

- `/goroutine`
- `/rpc/fanout`
- `/rpc/timeout`

Ask:

- who creates the goroutines
- whether they are running, blocked, or waiting
- whether goroutine count growth matches fanout width or timeout pressure

## 6.6 Trace: Why Wall-Clock Time Is High

Trace is often the best explanation tool when CPU alone is not enough.

Use it to answer:

- where a request spends real elapsed time
- whether time is going to compute, waiting, I/O, retries, or cancellation
- how goroutines are scheduled and resumed
- how timeouts unfold across a request timeline

Best scenarios:

- `/io`
- `/db/pool`
- `/rpc/fanout`
- `/rpc/retry`
- `/rpc/timeout`

Rule of thumb:

- if latency is high but CPU is not, bring trace in early

## 7. Method-Driven Walkthroughs for DB and RPC Scenarios

## 7.1 `/db/query`

Typical questions:

- is row scanning driving allocations?
- does increasing `rows` hurt more than increasing `query_ms`?
- is object creation the real cost?

Recommended workflow:

1. keep `query_ms` and `pool_size` stable
2. change only `rows`
3. then change only `row_size`
4. inspect `allocs` first
5. use `heap` only to answer retained-memory questions
6. bring in CPU if you suspect hashing or copy cost matters too

Commands:

```bash
bash scripts/capture.sh -s db-query -d 10s -c 8
go tool pprof bin/go-pprof ./capture-<timestamp>-db-query/allocs.prof
```

Look for:

- row materialization dominating allocation traffic
- hashing or copy cost becoming visible in CPU
- whether `rows` or `row_size` is the stronger multiplier

## 7.2 `/db/tx`

Typical questions:

- is serialized work inside the transaction the bottleneck?
- is latency being driven more by lock hold time than by compute cost?

Recommended workflow:

1. keep `steps` stable
2. change only `lock_ms`
3. inspect `mutex`
4. use trace to see the waiting pattern in elapsed time

Commands:

```bash
bash scripts/capture.sh -s db-tx -d 10s -c 8
go tool pprof bin/go-pprof ./capture-<timestamp>-db-tx/mutex.prof
```

Look for:

- relatively modest CPU with clearly inflated latency
- contention showing up as waiting rather than compute

## 7.3 `/db/pool`

This is one of the most valuable scenarios in the whole repo.

Typical questions:

- are workers waiting for a scarce connection-like resource?
- is the real issue queueing rather than query execution?

Recommended workflow:

1. keep `query_ms` stable
2. reduce `pool_size`
3. increase `workers`
4. inspect `block` first
5. use trace to explain how time is spent

Commands:

```bash
bash scripts/capture.sh -s db-pool -d 10s -c 4
go tool pprof bin/go-pprof ./capture-<timestamp>-db-pool/block.prof
```

Look for:

- wait cost dominating execution cost
- a strong example of "slow service with modest CPU"

## 7.4 `/rpc/fanout`

Typical questions:

- how much does width amplify total cost?
- when does scheduling overhead start to matter?
- where is the cumulative cost hiding?

Recommended workflow:

1. keep `delay_ms` stable
2. increase only `calls`
3. inspect trace first
4. inspect CPU cumulative cost second
5. inspect goroutines if concurrency shape matters

Commands:

```bash
bash scripts/capture.sh -s rpc-fanout -d 10s -c 4
go tool trace ./capture-<timestamp>-rpc-fanout/trace.out
```

Look for:

- cumulative downstream cost
- a handler whose own flat cost is small but whose cumulative cost is large
- scheduling and aggregation overhead emerging as width grows

## 7.5 `/rpc/retry`

Typical questions:

- how much work is being repeated?
- is the expensive part the final success, or the repeated failures before it?

Recommended workflow:

1. keep `delay_ms` stable
2. change `failures`
3. then change `max_attempts`
4. inspect trace first
5. compare success rate to total elapsed time

Commands:

```bash
bash scripts/capture.sh -s rpc-retry -d 10s -c 4
go tool trace ./capture-<timestamp>-rpc-retry/trace.out
```

Look for:

- repeated work accumulation
- failure paths that are not actually cheap

## 7.6 `/rpc/timeout`

Typical questions:

- is the caller timeout too aggressive?
- is the downstream slow, or is the caller simply giving up early?
- does context cancellation propagate correctly?

Recommended workflow:

1. keep `downstream_ms` stable
2. reduce only `timeout_ms`
3. inspect trace first
4. inspect goroutines second
5. interpret failure rate only after the timing story is clear

Commands:

```bash
bash scripts/capture.sh -s rpc-timeout -d 10s -c 4
go tool trace ./capture-<timestamp>-rpc-timeout/trace.out
```

Look for:

- deadline expiration before downstream completion
- cancellation showing up as the main event rather than as incidental noise

## 8. A Practical Pre-Capture Checklist

Before you capture anything, ask yourself:

1. What exactly is the symptom?
2. Which axis is most likely: compute, allocation, waiting, or call-chain amplification?
3. What is my current hypothesis?
4. Which route amplifies that hypothesis best?
5. What single variable will I change this round?
6. Which evidence type is most likely to answer the question?
7. How will I tell whether I am misreading the result?
8. If the evidence rejects my hypothesis, what is the next experiment?

If you cannot answer those questions yet, do not rush into collecting more profiles.

## 9. Common Profiling Anti-Patterns

### Anti-pattern 1: Defaulting to CPU for Every Slow Request

Many slow systems are wait-bound, not compute-bound.

Classic counterexamples in this repo:

- `/db/pool`
- `/rpc/timeout`
- `/block`

### Anti-pattern 2: Seeing High Heap and Optimizing Allocation First

Heap is about what is still alive.

Allocation churn is about what is being created continuously.

Separate those two questions before changing code.

### Anti-pattern 3: Looking Only at Success Paths

Failure paths, retry paths, and timeout paths often cost more than expected.

That is why this repo deliberately keeps:

- `/error`
- `/rpc/retry`
- `/rpc/timeout`

### Anti-pattern 4: Changing Many Parameters at Once

That removes interpretability.

### Anti-pattern 5: Saving Only Derived Text and Not the Raw Profiles

Text summaries are easy to regenerate.

Raw `.prof` and `trace.out` files are the durable evidence.

## 10. Quick Command Appendix

### Start the service

```bash
make build
make run
```

### Smoke check

```bash
curl http://127.0.0.1:8080/ping
```

### Representative captures

```bash
bash scripts/capture.sh -s cpu
bash scripts/capture.sh -s db-query -d 10s -c 8
bash scripts/capture.sh -s db-pool -d 10s -c 4 -m
bash scripts/capture.sh -s rpc-fanout -d 10s -c 4
bash scripts/capture.sh -s rpc-timeout -d 10s -c 4 -m
```

### Open captured profiles

```bash
go tool pprof bin/go-pprof ./capture-<timestamp>-<scenario>/cpu.prof
go tool pprof bin/go-pprof ./capture-<timestamp>-<scenario>/allocs.prof
go tool pprof bin/go-pprof ./capture-<timestamp>-<scenario>/heap.prof
go tool pprof bin/go-pprof ./capture-<timestamp>-<scenario>/mutex.prof
go tool pprof bin/go-pprof ./capture-<timestamp>-<scenario>/block.prof
go tool trace ./capture-<timestamp>-<scenario>/trace.out
```

### Open the browser UI

```bash
go tool pprof -http=:0 bin/go-pprof ./capture-<timestamp>-<scenario>/cpu.prof
```

### Generate a text report only when needed

```bash
go tool pprof -top -nodecount=20 bin/go-pprof ./capture-<timestamp>-<scenario>/cpu.prof > cpu-top.txt
```

Remember the hierarchy:

- text reports are views
- `.prof` and `trace.out` are evidence
