# Performance, limits, and profiling

APISpec bounds its own analysis so that a deep or cyclic call graph becomes a
truncation warning instead of a hang. This page explains what each bound does,
how the analysis is bounded, and how to profile a slow run.

## Analysis engine

The [tracker tree](PIPELINE.md) — the expansion of each route down to its real
handler and the calls inside it — is built **lazily**: subtrees are expanded on
demand, only along the paths a query actually touches. Cost scales with what is
*reachable from routes* rather than with the size of the codebase, so it tends
to win on large projects where much of the code never participates in routing,
and it degrades gracefully on dense or cyclic graphs (a cumulative budget, then
leaf stubs) instead of expanding exponentially.

There used to be a second, eager engine behind `--legacy-tracker`, which
materialised the whole tree up front. It was removed in v0.5.9 (issue #425)
after being measured against the default on three real services: identical
output on two, and on the third it documented **194 of 280 routes** — 31%
missing, with no warning — while running 1.6× slower. Across the fixture suite
it resolved four wiring shapes incorrectly. Its one remaining advantage was
memory on small projects, which is not worth carrying a second engine that
silently drops a third of an API.

If the analysis is missing something, please
[open an issue](https://github.com/ehabterra/apispec/issues).

## Limits

Expansion is bounded by node budgets plus an internal per-scope instance cap:

| Parameter            | Default  | CLI flag                | Bounds                                                                     |
|----------------------|----------|-------------------------|----------------------------------------------------------------------------|
| Max nodes / tree     | 50,000   | `--max-nodes`           | distinct callees materialized by the walk that *finds* route registrations |
| Max nodes / route    | 1,000,000 | `--max-nodes-per-route` | nodes expanded *below* one registration                                   |
| Max children / node  | 500      | `--max-children`        | children materialized per node; route registrations after it are left out, and the run logs it and `--strict` fails |
| Max args / function  | 100      | `--max-args`            | arguments read per call; when one after it would have added to the document, the run logs the call and `--strict` fails |
| Max nested arg depth | 100      | `--max-nested-args`     | nothing on the lazy engine: the flag is accepted and not used              |
| Max recursion depth  | 10       | `--max-recursion-depth` | nothing on the lazy engine: the flag is accepted and not used              |
| Max instances / key  | 75       | `--max-instances-per-key` | copies of one callee within an instance scope                             |
| Max response instances / key | 100 | `--max-response-instances-per-key` | the same, for calls that write a response                      |

### The limit on a whole run

The budgets above each bound one loop, and a run that keeps them is complete
enough to publish. The run guard is the limit behind them, for a loop that none
of them covers:

| Parameter  | Default | CLI flag | Library |
|------------|---------|----------|---------|
| Time       | 15 minutes | `--timeout` | `Generator.SetLimits`, `EngineConfig.Timeout` |
| Memory     | three quarters of the physical memory (on Linux, of the control group's limit when that is lower); none where it cannot be read | `--max-memory` | `Generator.SetLimits`, `EngineConfig.MaxMemory` |

A run that takes more than a minute says so on stderr, with its stage and its
limit, and again when the stage changes and every five minutes. A library is told
through `Generator.SetProgress` or `EngineConfig.OnProgress`.

Memory is the heap that survived the last collection plus the goroutine stacks,
of the whole process, so two runs in one process share it. The command also sets
the Go collector's memory limit a little below (unless `GOMEMLIMIT` is set);
a program that uses the library should set `GOMEMLIMIT` itself if memory is
tight.

A run that passes a limit, or is cancelled, produces no document: the error
names the stage and what was being read, and the command exits with code 4
(`--strict` uses 3, a run that failed 1). Should the run not return a few
seconds after the stop, the command exits by itself. The document is written to
a temporary file and renamed into place, so a stop leaves the old file or the
complete new one. A pipe, a device and a file that cannot be replaced are
written directly, and an existing document is only replaced as a whole on Linux
and macOS: elsewhere it is written in place, which keeps its permissions. Diagram, metadata and effective-config files that were
complete before the stop stay.

### Two node budgets, not one

The lazy engine's node budget is **two budgets, and they are independent**. That
split is what keeps truncation local. With one global budget the walk is
depth-first, so whatever expands first spends it and every route not yet
*reached* is lost outright — on a ~900-route project the allowance was gone
inside configuration and logging packages, and the run documented **12 paths**.
Bounding a route's detail separately, and charging its keys only to its own
allowance, took the same project to **640**.

The two flags therefore fail in different ways, and the warnings say which
happened:

- `--max-nodes` spent → routes are **missing**. Raise it.
- `--max-nodes-per-route` spent → a named route is **less detailed** (a schema
  or body may be absent), and no other route is affected. Raise it, or ignore
  it for endpoints you don't need in full.

### The per-scope instance cap

Instead of the recursion-depth / nested-args caps, the lazy engine bounds copies
of one callee **within an instance scope**: it keeps a copy of a shared helper
per route so per-route value tracing stays accurate, but cuts the combinatorial
copies a call diamond inside a single handler would otherwise create.

The scope is the nearest argument ancestor. For a route registered directly — or
inside a group closure (`r.Route("/x", func(r chi.Router) {…})`) — that is the
**handler**, not the closure; `testdata/group_closure_instances` pins this, and
it is why a group of 15 routes sharing one responder keeps every body down to a
cap of 1.

But how high that ancestor sits depends on how the app is wired, which is what
makes a fixed number unsafe. On the 374-route service below, the first scope to
run out was the argument node of a constructor call in the composition root —
above every handler it reaches, so those handlers share one allowance and the
routes that lose their bodies are decided by expansion order rather than by
anything about themselves. Raising `--max-instances-per-key` is the remedy until
the cap is scoped per route
([#224](https://github.com/ehabterra/apispec/issues/224)); it is a real trade,
measured across several services:

| `--max-instances-per-key` | success bodies (330-route service) | time (107-route service) | 374-route service | 163-route service | this repo (34 routes) |
|---|---|---|---|---|---|
| 5   | 77 / 391  | — | — | — | — |
| 25  | 391 / 391 | 66s | 9 bodies empty, 8s | identical spec, 7s | 1 body empty, 8.6s |
| 40  | 391 / 391 | 82s | — | — | — |
| 100 (previous default) | 391 / 391 | — | 0 bodies empty, 9s | identical spec, 13s | 0 bodies empty, 9.2s |

The last three columns are one measurement session on one machine. Absolute wall
clock varies with hardware, and so does the gap between two rows — what carries
across machines is the **ratio**: the 163-route service's 13s / 7s = 1.8× is the
comparable figure, not the "+6s". "Empty" means a response that rendered as
`application/json: {}` — content present, schema missing.

That table is kept because it is what the 25 → 100 decision was made on, but
**it no longer reproduces.** The nine empty bodies were a bug, not a budget: a
nested registration overwrote a resolved path with a placeholder, so a deeper
walk produced *worse* output
([#494](https://github.com/ehabterra/apispec/issues/494),
[#497](https://github.com/ehabterra/apispec/pull/497)), and a re-extraction then
wiped the route outright
([#498](https://github.com/ehabterra/apispec/issues/498),
[#501](https://github.com/ehabterra/apispec/pull/501)). Re-measured after both,
on the same metric — a 2xx whose content is present and whose schema is missing:

| project | cap 25 | cap 50 | cap 75 | cap 100 |
|---|---|---|---|---|
| that service, now 549 paths | 0 / 620 | 0 / 620 | 0 / 620 | 0 / 620 |
| gitea (970 paths) | 0 / 506 | 0 / 508 | 0 / 508 | 0 / 508 |
| photoprism (112 paths) | 0 / 111 | 0 / 111 | 0 / 111 | 0 / 111 |

Zero at every setting, including on the service the raise was made for. What the
cap still buys is a few parameters and request bodies, and it stops buying them
before 100:

| project | 25 → 50 | 50 → 75 | 75 → 100 | cost 25 → 100 |
|---|---|---|---|---|
| 549-path service | +2 `Retry-After` | +1 `Retry-After` | nothing | flat |
| gitea (970 paths) | +2 request bodies, +1 response | +4 operations' params | +3 operations' params, −2 lost to truncation | +34% |
| photoprism (112 paths) | nothing | nothing | nothing | +84% |
| 106-path service | nothing | nothing | nothing | flat |
| 19-path project | nothing | nothing | nothing | flat |

**75 is the smallest value that buys everything measurable across those five
projects, and nothing anywhere gains from 75 → 100.** It is not 25 because 25 is
where both large services measurably lose parameters, and because the original
argument still stands in principle: a number that is safe today stops being safe
when you edit elsewhere.

A higher cap can also be actively worse. Copies are charged against
`--max-nodes-per-route`, so raising it truncates more route subtrees — on gitea
1 / 2 / 6 / 8 at 25 / 50 / 75 / 100 — and the two extra at 100 cost
`/{username}/{reponame}/compare` its `sort` and `template` query parameters.
Re-running at 100 with a 5× per-route budget restores them, which is what
identifies the budget rather than the cap as the mechanism.

**The cost is uneven, and on some projects it is large.** Medium projects (~20
paths) show no measurable change. The 374-route service pays about 1.1× for the
nine bodies it gains, and this repo about 1.07× for one. But a 163-route service
produced a byte-identical spec and took **1.8× as long** (7s → 13s) — it pays
the whole cost for nothing, because its cap fires 3.6M times inside
error-formatting call diamonds that no response body depends on. If your spec
does not change when you set `--max-instances-per-key 25`, set it: the lower cap
is safe *for the code as it stands today*, which is exactly the guarantee the
default gives up in exchange for not depending on where the next endpoint is
added.

Raise it above 75 when success responses are still missing bodies on a project
with very large route groups, and lower it to 25 when the spec is unchanged by
doing so — the lower cap is safe *for the code as it stands today*, which is the
guarantee the default gives up in exchange for not depending on where the next
endpoint is added.

### Truncation warnings

When a node budget runs out, APISpec logs a warning, and `--strict` fails:

```text
Warning: MaxNodesPerTree limit (50000) reached, truncating the walk that finds routes (first at …)
Warning: MaxNodesPerRoute limit (1000000) reached, truncating one route's detail (first at …)
```

```text
Warning: MaxChildrenPerNode limit (500) reached: more calls on one router, or in one function, than are read. First call left out: pkg.setup at main.go:207. Routes may be missing or at a wrong path (raise --max-children)
```

A function that registers more than 500 routes (routes written where the router
is made count together) loses the rest at the default setting, or documents them
at a wrong path when a group call was left out; a call to a helper that registers
routes counts as one. Raise `--max-children`, or move the routes into helpers
with fewer than 500 each. Below a route, calls of a handler beyond 500 are left out without a report ([#1214](https://github.com/ehabterra/apispec/issues/1214)).

```text
Warning: MaxArgsPerFunction limit (100) reached: a call has more arguments than are read. First call cut short: pkg.setup calls GET at main.go:207:4. Responses or parameters may be missing (raise --max-args)
```

The path counts as an argument too, so a gin route with 99 middleware in one call
loses its handler. Look at the call the warning names, and raise `--max-args` or
shorten that call; for a route's middleware, a group does that.
Ignored arguments that change nothing in the document, such as the values of a
long `Printf`, are not reported.

## Profiling

```bash
apispec -d ./my-project --cpu-profile --mem-profile --trace-profile --custom-metrics
go tool pprof profiles/cpu.prof
go tool pprof profiles/mem.prof
go tool trace   profiles/trace.out
```

Supported: CPU, memory, block, mutex, trace, and custom metrics
(`--custom-metrics` writes `metrics.json`).
