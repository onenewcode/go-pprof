# Performance Monitoring and Profiling Study Guide

This document is intentionally project-independent.

It is written as a learning guide for studying performance monitoring, observability, and profiling in real systems. You can use it with any service, not just one specific repository.

If you remember only one sentence, remember this:

> Good performance work starts with a precise question, uses the smallest useful evidence set, and moves from symptom to mechanism instead of from tool to guess.

## 1. The Big Picture

Performance work is not one thing. It is a stack of related disciplines:

- monitoring: watching the health and behavior of systems over time
- observability: understanding internal behavior from external outputs
- troubleshooting: finding the cause of latency, errors, or resource waste
- profiling: measuring where code spends CPU time, memory, lock wait, allocation traffic, or scheduling delay
- capacity planning: understanding how systems behave as traffic and load increase

These are connected.

For example:

- monitoring tells you that latency is rising
- tracing shows that the slow time is in a database call
- metrics show DB pool wait is increasing
- profiling shows allocation churn in query processing
- then code or architecture changes become much easier to justify

## 2. Monitoring, Observability, and Profiling Are Not the Same

### Monitoring

Monitoring answers:

- is the service healthy right now?
- did latency, traffic, or error rate change?
- are resources close to saturation?

Typical tools:

- Prometheus
- Grafana
- Datadog
- CloudWatch
- vendor APM dashboards

### Observability

Observability answers:

- why is the system behaving like this?
- which internal component is responsible?
- how did the request move through the system?

Typical signals:

- metrics
- logs
- traces
- profiles

### Profiling

Profiling answers:

- where is CPU actually spent?
- where are allocations happening?
- what stays live in memory?
- where is lock time accumulating?
- how much work is repeated by retries or fanout?

Common Go tools:

- `pprof`
- `go tool trace`
- runtime profiles such as CPU, heap, allocs, goroutine, mutex, and block

## 3. The Core Mental Model

Never start with tools.

Start with a symptom, then build a hypothesis, then choose evidence.

Bad workflow:

1. collect many dashboards and profiles
2. look for something that seems large
3. change code
4. hope the issue goes away

Better workflow:

1. define the symptom precisely
2. choose the likely performance axis
3. form a falsifiable hypothesis
4. collect only the evidence that can confirm or reject it
5. compare before and after under controlled conditions

Example hypotheses:

- latency is dominated by database pool waiting, not query execution
- high CPU comes from JSON encoding rather than business logic
- heap stays high because objects remain referenced too long
- retries multiply total work even though each attempt is cheap
- timeouts come from downstream delay exceeding caller deadlines

## 4. Start With the Four Main Performance Axes

Most problems can be approached through one of four first lenses:

| Axis | Typical symptom | Best first evidence |
| --- | --- | --- |
| compute-heavy | high CPU, reduced throughput | CPU profile, flame graph |
| allocation-heavy | high GC, short-lived object churn | allocs, heap |
| wait-heavy | high latency with modest CPU | mutex, block, trace |
| call-chain amplification | fanout, retries, timeouts, goroutine growth | trace, goroutine, CPU |

You do not need perfect certainty before starting. You only need a strong first hypothesis.

## 5. The Most Important Monitoring Frameworks

### 5.1 The Four Golden Signals

Popularized by SRE practice, these are the first four signals many teams monitor:

- latency: how long requests or operations take
- traffic: how much demand the system receives
- errors: how often requests fail
- saturation: how close resources are to limits

These are useful because they map directly to user experience and infrastructure stress.

### 5.2 RED Method

Useful for request-driven systems:

- Rate: requests per second
- Errors: failed requests per second or percentage
- Duration: latency distribution, especially p50, p95, p99

Great for:

- HTTP APIs
- RPC services
- worker fleets with request-style jobs

### 5.3 USE Method

Useful for infrastructure and shared resources:

- Utilization
- Saturation
- Errors

Great for:

- CPU
- memory
- disks
- network interfaces
- thread pools
- connection pools
- queues

## 6. What to Monitor First

If you were building monitoring from scratch, start here.

### Service-level metrics

- request rate
- success rate
- error rate
- latency percentiles: p50, p95, p99
- timeout rate
- retry rate

### Resource metrics

- CPU usage
- memory usage
- RSS / working set
- disk I/O
- network I/O
- open file descriptors
- container restart count

### Go runtime metrics

- goroutine count
- GC pause time
- allocation rate
- heap inuse / heap alloc
- thread count
- mutex contention when relevant
- block profile when waiting dominates

### Data and dependency metrics

- DB query latency
- DB pool wait time
- DB connection usage
- cache hit rate
- queue lag
- downstream RPC latency
- downstream error rate
- downstream timeout rate

## 7. Metrics Tell You “What Changed,” Not Always “Why”

Metrics are excellent for:

- trend detection
- alerting
- regression comparison
- identifying the start time of a problem

Metrics are weak at:

- showing exact call structure
- explaining which line of code is hot
- proving why two operations differ internally

That is why metrics should lead you to logs, traces, or profiles instead of replacing them.

## 8. Logs: Best for Events, Context, and Failure Details

Logs are strongest when you need:

- the exact error message
- request IDs or correlation IDs
- event ordering within a request
- unusual branches such as retries, fallbacks, or feature flags

Logs are weak when:

- volume is too high
- formatting is inconsistent
- you need statistical summaries across many requests

Good logging discipline:

- log structured fields, not only free text
- include request IDs and trace IDs
- distinguish expected failures from exceptional failures
- avoid noisy logs that drown out useful anomalies

## 9. Traces: Best for Cross-Service Latency and Ordering

Tracing is often the best tool when the question is not “who burned CPU?” but “where did the time go?”

Tracing answers:

- which span or dependency dominates request latency
- how a request flows through services
- where retries, queue waits, or downstream delays occur
- which step timed out first

Tracing is especially valuable for:

- RPC systems
- fanout workflows
- asynchronous workflows
- timeout and cancellation debugging
- database-heavy request paths

Typical trace interpretation questions:

- which span is longest?
- which child span dominates the parent?
- does the critical path match intuition?
- are retries visible as repeated sibling spans?
- is the timeout occurring upstream or downstream?

## 10. Profiling: When You Need Code-Level Cost

Profiles are the best tool when you need to move from “this system is slow” to “this function or path is expensive.”

The most common profile types in Go are:

- CPU profile
- heap profile
- allocs profile
- goroutine profile
- mutex profile
- block profile
- execution trace

### CPU profile

Use it when asking:

- where is CPU time spent?
- which call path accumulates the most compute cost?
- is a hotspot in my code or a library/runtime function?

### Heap profile

Use it when asking:

- what is still live in memory?
- why does memory stay high after the burst?

### Allocs profile

Use it when asking:

- which code paths allocate most over time?
- why is GC pressure high even when heap does not remain huge?

### Goroutine profile

Use it when asking:

- who is creating goroutines?
- what are they blocked on?
- is goroutine growth proportional to fanout or retries?

### Mutex profile

Use it when asking:

- where does lock wait time accumulate?
- is serialized work dominating latency?

### Block profile

Use it when asking:

- where are goroutines parked or waiting?
- is queueing or channel waiting more important than compute?

### Trace

Use `go tool trace` when asking:

- how is wall-clock time distributed?
- when did an event happen?
- what happened before a timeout?
- how were goroutines scheduled?

## 11. A Methodology for Profiling

### Step 1: Make the symptom concrete

Examples:

- p99 latency doubled during a traffic burst
- heap remains high after background jobs complete
- CPU spikes only during fanout traffic
- timeouts appear when downstream latency exceeds 200 ms

### Step 2: Pick one question

Examples:

- is the problem compute, allocation, waiting, or call-chain amplification?
- is the parent expensive, or are the children expensive?
- is the issue in the happy path or the failure path?

### Step 3: Change one variable at a time

Never change all of these at once:

- concurrency
- payload size
- retry count
- pool size
- timeout threshold

Controlled experiments are the difference between evidence and guesswork.

### Step 4: Compare signals, not just one tool

A robust investigation often looks like this:

- metrics show p99 latency increased
- traces show downstream calls dominate critical path
- CPU profile shows encoding cost is low
- block profile shows pool waiting is high
- conclusion: queueing, not compute, is the real bottleneck

## 12. How to Read `pprof` Output

The most common commands inside interactive `pprof` are:

```text
top
top -cum
tree
list <func>
peek <name>
web
```

### What `top` is good for

`top` is a hotspot table.

Use it to answer:

- which functions have the highest self cost
- which functions deserve deeper inspection

It does not directly show hierarchy.

### What `top -cum` is good for

Use `top -cum` to find expensive entry paths.

This helps you distinguish:

- leaf hotspots
- wrapper layers
- business entry points that are cheap themselves but expensive through their children

### What `tree` is good for

Use `tree` to see textual call hierarchy.

Interactive:

```text
tree
```

CLI form:

```bash
go tool pprof -tree binary cpu.prof
```

This is the best text view for answering:

- who called this function?
- which child consumed most of the total cost?
- how does work flow from framework code into application code and then into low-level leaf functions?

### What `list <func>` is good for

Use it when you already know the interesting function and want annotated source lines.

```text
list myFunction
```

### What the common fields mean

When reading `top`, these fields matter most:

- `flat`: cost spent in the function itself, excluding children
- `flat%`: `flat` as a percentage of all samples
- `sum%`: running cumulative sum of `flat%` down the table
- `cum`: cost spent in the function plus everything it called
- `cum%`: `cum` as a percentage of all samples

A very useful rule of thumb:

- high `flat`, high `cum`, and they are close: likely a leaf hotspot
- low `flat`, high `cum`: likely an entry or middle node delegating into expensive children
- near-zero `flat`, high `cum`: likely a framework wrapper or routing path

## 13. Flame Graphs and Visual Analysis

If you want a flame-graph-style view, the browser UI is usually the best option.

Open it like this:

```bash
go tool pprof -http=:0 binary cpu.prof
```

You can use the same pattern for other profile types too:

```bash
go tool pprof -http=:0 binary allocs.prof
go tool pprof -http=:0 binary heap.prof
go tool pprof -http=:0 binary mutex.prof
go tool pprof -http=:0 binary block.prof
```

Once the UI opens:

1. choose the Flame Graph view
2. zoom into the widest regions first
3. compare the result against `top`, `top -cum`, and `tree`

How to read a flame graph:

- box width represents cumulative cost
- vertical nesting represents call depth
- deeper boxes are deeper callees
- neighboring boxes are not a time axis

Important principle:

> A flame graph is an aggregated stack-cost view, not a timeline.

Use flame graphs to answer:

- which broad call path dominates total work?
- is the parent expensive itself, or mostly through children?
- do retries or fanout widen the cost structure?

Do not use a flame graph alone when the question is about event ordering.

For that, use tracing.

### A good reading order for flame graphs

1. run `top`
2. run `top -cum`
3. inspect the flame graph
4. confirm hierarchy with `tree`
5. map back to source with `list <func>`

### What flame graphs do poorly

Flame graphs are weak at showing:

- exact time order
- waiting versus runnable transitions
- why a timeout happened first
- queueing delay without corresponding CPU cost

So a common pairing is:

- flame graph for structure and cost concentration
- trace for elapsed-time ordering and scheduling behavior

## 14. Monitoring Databases, Caches, Queues, and RPCs

### Databases

Important questions:

- is latency in query execution or in pool waiting?
- are slow queries isolated or systemic?
- is lock contention inside the DB becoming visible at the application layer?

Useful signals:

- query latency percentiles
- pool in-use and wait time
- connection count
- error rate
- timeout rate
- allocation churn around scan and decode paths

### Caches

Important questions:

- is hit rate stable?
- are misses causing downstream amplification?
- is serialization/deserialization itself expensive?

Useful signals:

- hit rate
- fill latency
- eviction rate
- payload size
- CPU and alloc cost of encode/decode paths

### Queues and background work

Important questions:

- is work arriving faster than it is drained?
- is queue lag growing?
- are workers blocked or CPU-bound?

Useful signals:

- queue depth
- oldest message age
- processing duration
- retry count
- worker utilization

### RPC systems

Important questions:

- is latency dominated by one downstream or by fanout width?
- are retries multiplying total work?
- are timeouts caused by downstream delay or caller configuration?

Useful signals:

- per-method latency
- timeout rate
- retry rate
- fanout width
- trace critical path
- goroutine growth when concurrency expands

## 15. Dashboards and Alerting

A dashboard should help a human answer a question quickly.

Bad dashboard:

- dozens of panels
- no narrative
- no baselines
- no relation to user experience

Better dashboard:

- top row: traffic, error rate, p95, p99
- second row: CPU, memory, GC, goroutines
- third row: DB pool, downstream latency, retry rate, timeout rate
- fourth row: queue lag, cache hit rate, deployment markers

Alerting principles:

- alert on user-visible impact, not only raw infrastructure change
- alert on sustained symptoms, not single noisy spikes
- prefer ratio-based alerts where possible: error rate, timeout rate, saturation
- include links to dashboards, traces, and runbooks

## 16. Common Anti-Patterns

### Anti-pattern 1: Always starting with CPU

Many problems are wait-bound, not compute-bound.

### Anti-pattern 2: Looking only at averages

Averages hide tail behavior.

Learn to care about:

- p95
- p99
- max where appropriate

### Anti-pattern 3: Changing many variables at once

This destroys interpretability.

### Anti-pattern 4: Treating logs, traces, and profiles as interchangeable

They answer different questions.

### Anti-pattern 5: Saving only screenshots or text reports

Raw evidence matters:

- metrics history
- raw profiles
- raw traces
- reproducible commands

### Anti-pattern 6: Ignoring failure paths

Retries, timeouts, and fallbacks can cost more than success paths.

## 17. A Practical Learning Path

If you are studying performance monitoring deliberately, a strong learning order is:

1. learn the Golden Signals, RED, and USE
2. learn how to read latency percentiles
3. learn how to move from metrics to traces
4. learn how to read `top`, `top -cum`, and `tree`
5. learn flame-graph interpretation
6. learn allocation versus heap-liveness distinction
7. learn wait-heavy diagnosis with mutex, block, and trace
8. learn system-level reasoning: DB pools, queues, fanout, retries, timeouts

## 18. Suggested Hands-On Exercises

You do not need a production environment to learn these ideas.

Try these exercises with any small Go service or sandbox application:

### Exercise 1: CPU hotspot

- create a compute-heavy endpoint
- capture a CPU profile
- identify the leaf hotspot with `top`
- confirm the call path with `tree`
- inspect the flame graph

### Exercise 2: Allocation churn

- create an endpoint that repeatedly allocates short-lived objects
- compare `allocs` versus `heap`
- explain why one can be high while the other remains moderate

### Exercise 3: Retained memory

- deliberately keep references alive
- compare before and after heap captures
- explain why memory does not return immediately

### Exercise 4: Queueing instead of compute

- throttle a worker pool or connection pool
- increase concurrency
- compare CPU profile against block profile and trace
- explain why latency grows without matching CPU growth

### Exercise 5: Fanout and retries

- add parallel downstream calls
- then add retries
- compare traces and CPU profiles
- identify where total work is multiplied

### Exercise 6: Timeout behavior

- set the caller deadline shorter than the downstream latency
- inspect trace and logs
- identify where cancellation begins and how it propagates

## 19. A Short Checklist for Real Investigations

Before you begin:

1. what exactly is the user-visible symptom?
2. what changed?
3. which performance axis is most likely involved?
4. what is your current hypothesis?
5. what single experiment can test it?
6. what evidence would disprove your hypothesis?

During investigation:

1. keep a record of commands and timestamps
2. compare before and after under similar load
3. preserve raw evidence
4. do not overfit one profile view

After investigation:

1. write the mechanism, not just the symptom
2. record what signal would detect this earlier next time
3. decide whether the fix belongs in code, configuration, architecture, or capacity planning

## 20. Final Principle

Performance monitoring is not about producing more dashboards, more logs, or more profiles.

It is about reducing uncertainty.

The best engineers are not the ones who memorize the most commands. They are the ones who can move from:

- symptom
- to hypothesis
- to evidence
- to mechanism
- to a justified fix

with as little wasted motion as possible.
