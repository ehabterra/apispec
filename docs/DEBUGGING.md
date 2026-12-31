# My route is missing — how to debug

apispec finds routes by statically tracing the call graph from `main()` and
`init()` to a route-registration call it recognises, then walking into the
handler. When a route is missing from the generated spec, one of four things
happened:

1. the **registration call never made it into the metadata** (package not
   loaded, file excluded, build tags),
2. the **call path from `main()` to the registration is broken** for the
   tracer (reflection, data-driven route tables, unresolved indirection),
3. **no pattern matched the registration** (unsupported wiring style, wrong
   framework config), or
4. the walk was **truncated by a safety limit** on a very large graph.

Each stage of the pipeline has an inspectable artifact. Work through them in
order — each step tells you which of the four cases you are in.

## Step 0 — read the stage log

Every run prints per-stage progress:

```
[engine] loaded 5 packages in 980ms
[engine] framework dependencies analysed (5 pkgs: 4 direct, 1 indirect) in 0s
[engine] metadata generated (164 call edges, 5 pkgs) in 14ms
[engine] tracker tree ready in 1ms
[engine] spec mapped (13 paths) in 23ms
```

- **Suspiciously few packages loaded?** Your route may live in a package that
  wasn't loaded (separate module, build tags, cgo). See `--skip-cgo`,
  `--include-package`, and make sure you point `--dir` at the module root.
- **Fewer paths than expected?** Continue below.
- A stderr warning like `MaxNodesPerTree limit (50000) reached, truncating the
  walk that finds routes` means case 4: raise `--max-nodes`. The sibling warning
  `MaxNodesPerRoute limit (…) reached` is a different symptom — the routes are
  all there, but the named one is documented in less detail; raise
  `--max-nodes-per-route`.

## Step 1 — check which config actually ran

```bash
apispec -d . -o openapi.yaml --output-config used-config.yaml
```

`used-config.yaml` is the **effective** config after framework auto-detection
(plus the always-merged, receiver-scoped net/http patterns). Check:

- Is the detected framework the one registering your route? A project that
  imports several router packages gets one primary framework config.
- Do the `routePatterns` cover the call you use to register the route?
  Patterns match on the **method name and receiver type** — e.g. chi's
  `r.Get(...)` and `r.Method(...)` match different patterns. If your wiring
  style has no pattern, that's case 3: copy the closest built-in pattern from
  `used-config.yaml` into a small file of your own, adapt it, and re-run with
  `--config` that file to confirm, then open an issue with the wiring style.
  Don't pass the whole dump back as your config: it freezes every built-in
  pattern at this release (see
  [CONFIGURATION.md](CONFIGURATION.md#how-config-is-loaded-and-merged)).

## Step 2 — is the registration in the metadata at all?

```bash
apispec -d . -o openapi.yaml --write-metadata        # writes metadata.yaml
# very large projects: add --split-metadata (-s) to shard it
```

`metadata.yaml` (at the module root) is everything apispec extracted before
any spec decision: functions, types, string-pooled call-graph edges. Search it
for your handler and for the registration call:

- **Handler function absent** → case 1. The package or file wasn't analysed:
  check `--include-*`/`--exclude-*` flags, `--auto-exclude-tests`/`-mocks`,
  build tags, and whether the code is generated into a directory you exclude.
- **Handler present but no call edge from your router-setup function to the
  registration** → case 2. Typical culprits:
  - routes registered from a **data-driven table** (`for _, r := range routes
    { mux.Handle(r.path, r.h) }`) — the path/method are runtime values;
  - registration behind **reflection** or code generation at runtime;
  - the router reaching the registration through an **interface** whose
    implementation apispec could not resolve (it resolves declared
    implementations, but stays honest when several are possible).
- **Everything present** → the tracker/extractor side; continue.

## Step 3 — look at the call graph visually

```bash
apispec -d . -o openapi.yaml --diagram diagram.html
# huge graphs: add --paginated-diagram (and --diagram-page-size 50 for 3000+ edges)
```

Open `diagram.html` and find your route-registration call. Follow the chain
back toward `main()`. A missing link in the middle (the registration node is
there but disconnected from the entry point) is case 2 — apispec only walks
routes it can reach from the roots. Wrapper functions, routers passed as
function parameters and handler factories are supported; if your link breaks
at a construct not listed there, that's the minimal repro to report.

## Step 4 — per-route drill-down with the insight report

For routes that ARE in the spec but look wrong (missing body, params,
responses), use the web UI:

```bash
apispecui -d .          # serves on localhost:8088
```

Every route gets an **insight report**: the resolved handler and its position
(`handlerFound: false` means the spec has the route but the handler body
could not be located in the call graph — bodies/responses will be missing),
a step-by-step trace of the walk (tracker- or callgraph-backed), detected
issues, and a Markdown export you can attach to a bug report as-is.

## Common causes, quickest fixes

| Symptom | Likely cause | Fix / workaround |
|---|---|---|
| Whole package of routes missing | package not loaded or excluded | check include/exclude flags, `--skip-cgo`, module root |
| One wiring style missing (e.g. `r.Method(...)`) | no route pattern for it | extend config (Step 1), report the style |
| Second framework's routes missing in a mixed binary | should work — all detected frameworks merge in (scoped patterns), and `net/http` is always layered underneath | confirm `used-config.yaml` contains both frameworks' patterns (Step 1); if it doesn't, report it |
| One operation at the mount path (`POST /v1/`) instead of the routes of a router mounted on a `net/http` mux | a function returns that router as `http.Handler` | return its own type (`*http.ServeMux`, `chi.Router`); see [LIMITATIONS.md](LIMITATIONS.md#what-apispec-does-not-state) |
| Routes at the wrong path, or missing, and nothing is reported | a wiring style whose prefix or router is not followed: a function kept in a local variable, a group in a struct field, a chi sub-router variable mounted inside a callback | look the shape up in [LIMITATIONS.md](LIMITATIONS.md#what-apispec-does-not-state); most have a small rewrite that is read |
| Routes missing or at a wrong path, and a `MaxChildrenPerNode` warning | `--max-children` | raise it, or split the function |
| Route present without its responses, and a `MaxArgsPerFunction` warning | `--max-args`: a call has more than 100 arguments, and one that is left out matters. It can be the route registration or a call inside the handler | look at the call the warning names; raise the limit, or shorten that call |
| A protected route has no `security` | the middleware is not mapped, is held where it is not followed, or is wrapped around the handler (`auth(h)`) in chi, gin, echo or fiber | add a [`securityMappings`](CONFIGURATION.md#security-security-securityschemes-securitymappings) entry for its name, and pass a wrapper as middleware instead ([why](LIMITATIONS.md#what-apispec-does-not-state)); `--verbose` lists middleware that was seen and not taken for authentication |
| Routes behind `for … range routeTable` missing | runtime values, statically unknowable | the registration is named on stderr (`[routes] …: path is not statically resolvable`) and listed by `Generator.UnresolvedPaths()`; register statically, or accept the gap |
| Verb-less registrations show POST | historic default for unknown method | handlers that `switch r.Method` split automatically; otherwise the default applies |
| Deep/dense project: some routes missing + truncation warning | the budget for the walk that *finds* registrations is spent | raise `--max-nodes` |
| Named route present but under-detailed + `MaxNodesPerRoute` warning | that one route's own allowance is spent; no other route is affected | raise `--max-nodes-per-route` |
| Route present, body/params empty | handler not located / binding style unrecognised | insight report (Step 4), check `handlerFound` |
| Path shows `{someFunc}` / `{someVar}` placeholder | *part* of the path is built at runtime | statically unknowable; the name comes from the called function or the variable, and the rest of the path is real. A variable IS traced when its assignments agree (`p := "/users"`), a conversion is looked through, and a helper's prefix parameter is read from its call sites — so a placeholder here means a call, a request-time value, or values that disagree (two branches, or two callers passing different prefixes). A path that is **nothing but** a placeholder is not documented at all — see the row above |

## What to include in a bug report

1. apispec version (`apispec --version`) and the framework used
2. `used-config.yaml` (Step 1)
3. The relevant `metadata.yaml` excerpt, or the whole file if small (Step 2)
4. The insight report Markdown export for a nearby working route (Step 4)
5. A minimal `main.go` reproducing the wiring style — the fixtures in
   `testdata/` are good templates

With those five items the gap is usually diagnosable without access to
your code base.
