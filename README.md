# APISpec: Generate OpenAPI from Go code

[![Coverage](https://img.shields.io/badge/coverage-96.0%25-brightgreen.svg)](https://github.com/ehabterra/apispec)
[![Go Version](https://img.shields.io/badge/go-1.26+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](https://github.com/ehabterra/apispec/blob/main/LICENSE)
[![GitHub Actions](https://img.shields.io/github/actions/workflow/status/ehabterra/apispec/ci.yml?branch=main&label=CI&logo=github)](https://github.com/ehabterra/apispec/actions/workflows/ci.yml)
[![Tests](https://img.shields.io/github/actions/workflow/status/ehabterra/apispec/test.yml?branch=main&label=Tests&logo=github)](https://github.com/ehabterra/apispec/actions/workflows/test.yml)
[![Lint](https://img.shields.io/github/actions/workflow/status/ehabterra/apispec/lint.yml?branch=main&label=Lint&logo=github)](https://github.com/ehabterra/apispec/actions/workflows/lint.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ehabterra/apispec.svg)](https://pkg.go.dev/github.com/ehabterra/apispec)
[![GitHub release](https://img.shields.io/github/v/release/ehabterra/apispec?include_prereleases&sort=semver)](https://github.com/ehabterra/apispec/releases)
[![Downloads](https://img.shields.io/github/downloads/ehabterra/apispec/total?logo=github)](https://github.com/ehabterra/apispec/releases)

<!-- markdownlint-disable MD033 -->
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/logo-light.svg">
    <img src="logo.png" alt="apispec" width="360">
  </picture>
</p>
<!-- markdownlint-enable MD033 -->

**APISpec writes the OpenAPI 3.1 spec your Go code already implies, read from
the code itself, and tells you where it can't see.** It is a code-first OpenAPI
generator for Go (Golang): the code is the source, and the spec comes from it.
It detects your router, follows the call graph from every route registration
into the real handler, and reads parameters, request bodies and response schemas
from the types the compiler already resolved.

No annotations to keep in sync. No code to change. Nothing is executed — it is
static analysis, so the spec can be regenerated in CI on every commit, and
`--strict` fails the job when the result comes out incomplete.

```bash
brew install ehabterra/tap/apispec
cd my-go-service && apispec -o openapi.yaml
```

**Routers:** Gin · Echo · Chi · Fiber · Gorilla Mux · httprouter · `net/http` — including
binaries that serve several of them, and projects that put their own router type
in front of one.

📖 **[apispec.ehabterra.com](https://apispec.ehabterra.com)** — installation, CLI
reference and CI drift checking in the [docs](https://apispec.ehabterra.com/docs/),
and a per-framework walkthrough showing the spec APISpec actually produces. Coming from an annotation-based tool? See
[APISpec vs swaggo/swag](https://apispec.ehabterra.com/vs/swaggo/), or the
[comparison of code-first OpenAPI tools for Go](https://apispec.ehabterra.com/alternatives/). What changed
in each release: **[CHANGELOG.md](CHANGELOG.md)**.

Listed on [awesome-go](https://github.com/avelino/awesome-go#generators), under
Generators, as `ehabterra/apispec`.

To keep track of apispec, star the repository to find it again later, or choose
**Watch → Custom → Releases** to hear about new versions.

![A gin handler beside the OpenAPI 3.1 spec apispec generates from it: path, query parameter and response header, no annotations](docs/demo.gif)

▶︎ **[Watch the 77-second demo on YouTube](https://youtu.be/dqW4unmuDNA)** —
handler and spec side by side, the CLI, the browser UI, and what it cannot read.

---

## Tested on real services, not just the sample

Every number below comes from the release notes; follow the link to the entry.

1. **It follows the wiring real services use** — groups made by helpers,
   forwarded routers, mount helpers, and prefixes built by method calls. On
   photoprism, all 142 operations sit under `/api/v1` in v0.5.13, which fixed a
   v0.5.12 regression that had put 137 of 140 under an undeclared `/{path}`
   ([0.5.13](CHANGELOG.md#0513---2026-12-11),
   [#686](https://github.com/ehabterra/apispec/issues/686)). gitea's
   `/{username}/{reponame}/attachments/{uuid}` is documented
   ([0.5.12](CHANGELOG.md#0512---2026-12-03),
   [#614](https://github.com/ehabterra/apispec/issues/614)).
2. **It finds routes that used to slip through.** v0.5.9 recovered 89 silently
   dropped endpoints on a ~900-route project, 899 → 988 paths
   ([0.5.9](CHANGELOG.md#059---2026-09-18)). v0.5.10 documents the errors the
   framework itself writes: 21 → 106 of 140 operations on one service
   ([0.5.10](CHANGELOG.md#0510---2026-09-22)). When a node budget cuts the
   analysis short, the run says so, and `--strict` fails CI on it.
3. **The output is valid and repeatable.** Every fixture project (244 at the
   v0.5.13 tag) has its generated spec validated in CI against the official
   OpenAPI 3.1 document schema, as YAML and as JSON
   ([0.5.12](CHANGELOG.md#0512---2026-12-03),
   [#589](https://github.com/ehabterra/apispec/issues/589)). Unchanged code
   regenerates byte-identically, so `git diff --exit-code` is a drift check.

## Is APISpec right for your project?

A generated spec gets used for very different jobs, and APISpec is not equally
good at all of them. The honest breakdown, so you can decide in a minute rather
than after an afternoon:

| You want to… | Fit |
|---|---|
| Generate **types/clients for your own frontend, mobile app or services** | ✅ **This is the sweet spot.** Routes, methods and request/response types come from the compiler's own type information. |
| **Catch drift in CI** — fail the build when code and spec disagree | ✅ Output is deterministic; an unchanged project regenerates byte-identically, so any diff is real. |
| **Document an existing service** that has no spec at all | ✅ Nothing to annotate — point it at the module and read the result. Set [`naming`](docs/CONFIGURATION.md#naming) for readable operation ids. |
| Publish a **contract for partners or third-party SDKs** | ⚠️ **Review it first.** The error contract, field optionality and some media types are under-stated — see [LIMITATIONS.md](docs/LIMITATIONS.md#what-apispec-does-not-state). Treat the output as a draft to curate. |
| Work **spec-first** — the spec is the source of truth, the code follows | ❌ Wrong tool by design. APISpec derives the spec *from* the code. Use oapi-codegen or ogen ([how APISpec and oapi-codegen differ](https://apispec.ehabterra.com/vs/oapi-codegen/)); APISpec can still document the server they generate. |
| Document routes assembled at **runtime** (route tables, config files, plugins) | ❌ Statically unknowable. APISpec reports these rather than guessing — [`UnresolvedPaths()`](docs/LIMITATIONS.md#what-apispec-cannot-see) names each one, except a route table on a router with a prefix ([#1085](https://github.com/ehabterra/apispec/issues/1085)). |

> [!IMPORTANT]
> **By default APISpec exits `0` even when it could not resolve everything.**
> Unresolved paths, a walk that was cut short, and auth middleware it noticed
> but could not map fail the command only under
> [`--strict`](#fail-the-build-when-the-spec-comes-out-incomplete). If the spec
> matters, turn it on in CI, diff the committed spec, and read its `security`
> lines yourself: some gaps are not reported at all (see below). Without any
> `securityMappings`, unmapped auth middleware is reported only with `--strict`.
> [Guardrails worth having →](docs/LIMITATIONS.md#guardrails-worth-having)

### What static analysis can't see

A spec that claims more than the code shows is worse than one with gaps. Where
resolution is ambiguous, APISpec keeps the general type and says so rather
than guessing one option. Where it stops:

- **Some auth is missed without a warning**, and the route then looks public:
  middleware kept in a struct field, a package variable or a parameter
  ([#1044](https://github.com/ehabterra/apispec/issues/1044)), and an auth function
  wrapped around a handler ([which ones](docs/LIMITATIONS.md#what-apispec-does-not-state)). Name
  your auth middleware in
  [`securityMappings`](docs/CONFIGURATION.md#security-security-securityschemes-securitymappings),
  and check the routes you expect to be protected.
- **Some wiring loses a route or its prefix without a warning**, such as routes
  registered through a local variable that may hold one of two functions, or a chi
  sub-router kept in a variable and mounted inside a callback
  ([#1205](https://github.com/ehabterra/apispec/issues/1205)). Compare the number
  of operations with what you expect on the first run.
- **Responses written by middleware on a group or a router** (`Use`,
  `Group(p, mw)`, chi's `With`) — an auth middleware's `401`, a rate limiter's
  `429` — are not on the operations they protect. Add them with
  [`overrides`](docs/CONFIGURATION.md#overrides). A middleware passed in the
  route's own call (`r.GET("/x", auth, h)`) is read.
- **A route registered behind a runtime condition** (an env var, a feature
  flag) is documented as always present.
- **Routes built from a runtime table** (`for _, r := range routes`) are
  reported on stderr and left out. On a router with a prefix the whole table
  leaves one made-up path instead, and no report
  ([#1085](https://github.com/ehabterra/apispec/issues/1085)).
- **A payload erased inside a generic envelope** — a helper that re-wraps the
  value as `APIResponse[any]{Data: data}` gives `data` the unconstrained schema `{}`
  ([#163](https://github.com/ehabterra/apispec/issues/163)).
- **Response headers need a constant name.** `Location`, `X-Total-Count`,
  `ETag` and the like are documented on the responses they are sent with; a
  header whose name is computed at runtime is not.

All known limits: **[docs/LIMITATIONS.md](docs/LIMITATIONS.md)**. The reasons
behind them: [What static analysis can't see in your Go API](https://apispec.ehabterra.com/blog/what-static-analysis-cannot-see/).

## Quick start

### Install

```bash
# Homebrew (macOS/Linux) — nothing to compile
brew install ehabterra/tap/apispec      # the CLI
brew install ehabterra/tap/apispecui    # the web UI

# or with Go (make sure $HOME/go/bin is on PATH)
go install github.com/ehabterra/apispec/cmd/apispec@latest
```

However you install it, APISpec needs Go 1.26 or later on your PATH when it
runs: it loads your packages with the Go toolchain.

Pre-built binaries for six platforms, an install script and build-from-source
instructions are in [docs/INSTALLATION.md](docs/INSTALLATION.md).

### Generate

Run from anywhere inside your Go module:

```bash
apispec -o openapi.yaml           # YAML, framework auto-detected
apispec -o openapi.json           # JSON
apispec ./cmd/api -o openapi.yaml # or point at a subdirectory
```

### Fail the build when the spec comes out incomplete

By default a shortfall is a warning on stderr at most, and the run exits `0`.
In CI those lines scroll past, and their effect is invisible in the spec diff:
an operation whose `security` block was dropped reads exactly like an operation
that genuinely has none. `--strict` makes the run exit **3** instead — distinct
from `1`, so a script can tell "apispec could not run" from "apispec ran and
the result is below the bar".

```bash
apispec -o openapi.yaml --strict                      # gate on everything
apispec -o openapi.yaml --strict=security,paths       # only these (attach with =)
apispec ./cmd/api -o openapi.yaml --strict            # with a directory, options on either side
```

In CI, combine it with a diff against the committed spec, so the job fails both
when the spec is incomplete and when the code changed but the spec was not
regenerated:

```bash
apispec -o openapi.yaml --strict
git diff --exit-code openapi.yaml
```

Why that diff is worth reviewing:
[Your OpenAPI spec is a test, not a document](https://apispec.ehabterra.com/blog/your-openapi-spec-is-a-test/).

| Category | Fails when | What it costs the document |
|---|---|---|
| `security` | middleware that looks like authentication has no `securityMappings` entry, a middleware variable could not be read, or a chi router from `With` is used in a way that loses its middleware ([which ones](docs/LIMITATIONS.md#what-apispec-does-not-state)) | the endpoints behind it are documented as **public** |
| `paths` | no part of a registration's path could be read, its verb could not be read (`os.Getenv("M") + " /hello"`), a function literal registers it on a router whose group is not known, nothing matched, or a function called through a variable registers it on a router that could not be found | the endpoint is **missing entirely**, or in the last case documented at a path that **may lack its prefix** |
| `schemas` | a response came out with an empty schema, or a `$ref` had no component | the operation is there, its **shape is not** |
| `truncation` | an expansion budget (`--max-nodes`, `--max-nodes-per-route`, `--max-children`, `--max-args`) cut the walk short | a whole operation can be **missing or at a wrong path** (`--max-children`), or read as finished with **fewer params/responses** than the code has |
| `packages` | in-module packages failed to load or parse | whatever they registered is absent, by an **unknown amount** |

A green `--strict` run means APISpec found no gap it can recognise, not that
there is none. In particular, it does not notice every auth middleware
([details](docs/LIMITATIONS.md#what-apispec-does-not-state)).

The spec is written either way, and is byte-identical to a non-strict run —
`--strict` decides an exit code, never a document — so a failing job can still
publish the artifact and diff it.

One case has no warning to promote: `security` also fires when the config
declares no `securityMappings` at all. The stderr line stays quiet there
because auth detection is effectively off and it would be noise on every run,
but that is the *worst* case of this finding — every guarded endpoint is
public in the document — not an exempt one.

### What comes out

Given ordinary Gin code with no annotations:

```go
// Get a user by ID
func GetUser(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	// ...
	c.JSON(http.StatusOK, user)
}

r.GET("/users/:id", GetUser)
```

APISpec produces (run with the `naming` flags from the next section;
`openapi` and `info` omitted):

```yaml
paths:
  /users/{id}:
    get:
      summary: Get a user by ID
      operationId: getUsersById
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: integer
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/User'
        "400":
          description: Bad Request
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/H'
components:
  schemas:
    H:
      type: object
      additionalProperties: {}
    User:
      type: object
      properties:
        id:
          type: integer
          format: int64
        name:
          type: string
```

The summary comes from the doc comment, the `id` parameter from `c.Param("id")`,
and both status codes and their schemas from the two `c.JSON` calls — the
handler was reached by following `r.GET`'s handler argument, not by matching a
comment. `gin.H` is a map, so `H` is an open object. `c.Param` returns a
string, but this handler refuses an `id` that `strconv.Atoi` cannot read, so `id`
is documented as `integer`. If it fell back to a value of its own instead, `id`
would stay `string`.

### Make the names readable

By default an `operationId` is the fully-qualified Go symbol
(`github.com/acme/api/internal/httpapi.GetUser`) and a schema is that symbol with
separators swapped. Those never collide, which is why they are the default — but
they leak your module layout and make generated clients unwieldy. Choose shorter
styles on the command line:

```bash
apispec --operation-id method-path --schema-names short -o openapi.yaml
```

or keep them in a config file, which is layered over the detected framework's
patterns — a file holding only this block is enough:

```yaml
naming:
  operationId: method-path   # full (default) | receiver-method | method-path
  schemaNames: short         # full (default) | short
```

A flag overrides the file. Short schema names are qualified only where two types
share a name, and then every member of that group is qualified, so no name wins
for a reason you cannot see.

## Framework support

| Framework | Routes & methods | Path params | Groups / mounting | Request body | Responses | Auth |
|---|:-:|:-:|:-:|:-:|:-:|:-:|
| **[Gin](https://apispec.ehabterra.com/gin-openapi-generator/)** | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| **[Echo](https://apispec.ehabterra.com/echo-openapi-generator/)** (v4 and v5) | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| **[Chi](https://apispec.ehabterra.com/chi-openapi-generator/)** | ✅ | ✅ | ✅ (`Route`, `Group`, `Mount`) | ✅ (incl. `render`) | ✅ (incl. `render`) | ✅ (`Use`, and `With` in front of a route) |
| **[Fiber](https://apispec.ehabterra.com/fiber-openapi-generator/)** (v2 and v3) | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| **[Gorilla Mux](https://apispec.ehabterra.com/gorilla-mux-openapi-generator/)** | ✅ | ✅ | ✅ (`PathPrefix`, `Subrouter`) | ✅ | ✅ | ✅ |
| **[httprouter](https://apispec.ehabterra.com/httprouter-openapi-generator/)** (julienschmidt) | ✅ | ✅ (`:id`, `*path`, `ps.ByName`) | — (no groups) | ✅ | ✅ | ✅ (handler wrapper) |
| **[`net/http`](https://apispec.ehabterra.com/net-http-openapi-generator/)** | ✅ (Go 1.22 method patterns) | ✅ (`{id}`, `r.PathValue`) | basic (`http.StripPrefix`) | ✅ | ✅ | ✅ (handler wrapper) |

✅ means the usual ways of writing it are read, not every way:
[LIMITATIONS.md](docs/LIMITATIONS.md) lists the ones that are not.

Echo v5, where the context is `*echo.Context`, and fiber v3, where it is the
interface `fiber.Ctx`, are read like v4 and v2. What their newer parts leave out
is in [LIMITATIONS.md](docs/LIMITATIONS.md#what-apispec-cannot-see).

Beyond the matrix, and with no configuration: **your own router and context
types** (`func (r *Router) Get(...)`, `ctx.JSON/Bind/Query`), **mixed
multi-framework binaries**, **CLI-dispatched servers** (cobra, urfave/cli),
`switch r.Method` dispatch, framework error sentinels a handler returns
(`return echo.ErrForbidden` documents a 403), Server-Sent Events streams
(`text/event-stream`, gin's `c.SSEvent`), generics, embedded and inline
structs, enums from constants, and `go-playground/validator` constraints.

📖 The full list, with worked examples: **[docs/CAPABILITIES.md](docs/CAPABILITIES.md)**
· What it cannot see: **[docs/LIMITATIONS.md](docs/LIMITATIONS.md)**

## A route is missing — what now?

APISpec logs a per-stage summary on every run, so start there. The common cases:

| Symptom | Likely cause | Fix |
|---|---|---|
| **0 paths**, "no route registrations matched" | unsupported router, an unmatched wiring style, or an over-eager `--exclude-*` | [DEBUGGING.md step 1](docs/DEBUGGING.md) |
| A whole package's routes missing | package not loaded or filtered out | check `--include-*`/`--exclude-*`, `--skip-cgo`, module root |
| Some routes missing **+ a truncation warning** | the walk's node budget is spent | raise `--max-nodes` |
| Routes missing or at a wrong path **+ a `MaxChildrenPerNode` warning** | one function is read up to 500 registrations (routes written where the router is made count together), calls to helpers that register routes included | raise `--max-children`, or move the routes into helpers with fewer than 500 each |
| Routes at the **wrong path**, or missing, no warning | a wiring style whose prefix is not followed | look it up in [LIMITATIONS.md](docs/LIMITATIONS.md#what-apispec-does-not-state) |
| Route present, **body/params empty** | the handler was located but the binding style wasn't recognised | insight report ([step 4](docs/DEBUGGING.md)) |
| Path contains `{someVar}` / `{someFunc}` | part of the path is built at runtime | statically unknowable — the rest of the path is real |
| Routes from `for … range routeTable` missing | runtime values | named on stderr; register statically or accept the gap |
| Everything empty right after adding `--config` | your config explicitly empties a list (`routePatterns: []`) | drop that key to inherit the detected patterns |

📖 **[docs/DEBUGGING.md](docs/DEBUGGING.md)** walks through the effective config,
the metadata dump, the call-graph diagram and the per-route insight report — and
what to include if you file an issue.

## The three binaries

| Binary | What it's for |
|---|---|
| **`apispec`** | The generator. Auto-detects the framework, writes YAML or JSON. |
| **`apispecui`** | Local web UI: configure interactively, preview through Swagger UI / Redoc / Scalar, browse the call graph, and read the **Insight** report that explains *why* a response has no body. [Tour below ↓](#the-web-ui) |
| **`apidiag`** | The call-graph explorer on its own, for when you only want the diagram. |

```bash
apispecui --dir ./my-go-project     # http://localhost:8088
apidiag   --dir ./my-go-project     # http://localhost:8080
```

📖 Every flag, and the `apispecui` HTTP API: **[docs/TOOLS.md](docs/TOOLS.md)**

### The web UI

`apispecui` has one view per job, on the left rail:

| View | What it is for |
|---|---|
| **⚡ Start / Spec** | Pick the project, press **Generate**, and read the result in Swagger UI, Redoc or Scalar. The status line says how the run went: path count, skipped packages, a truncated walk, and the strict verdict. |
| **⚙ Configure** | Every config key and run option, in five groups. The **Jump to** list and the filter box get you to one setting fast. See below. |
| **◷ Insight** | Explains how the spec came out. **Overview** covers the whole API; **Endpoint** covers one route, with its call trace and a complexity grade. |
| **⌕ Call graph** | Opens the interactive call-graph and tracker-tree explorer (`/diagram`). |

**Configure** is ordered by the question each group answers:

1. **Document**: title, external docs, servers, tags, default media types.
2. **Types, naming & overrides**: operationId/schema naming, doc-comment
   descriptions, schema shape, type mappings, external types, per-handler
   overrides.
3. **Security**: schemes, plus which middleware applies them. It opens by
   itself when a run finds middleware it could not map.
4. **Analysis & scope**: package selection, include/exclude filters,
   virtual hosts, expansion limits, strict mode.
5. **Detection (advanced)**: the framework pattern lists. The detected
   framework's presets fill these, so most projects never open this group.

Changes feed the next **Generate** directly. **Save config as…** writes them
to an `apispec.yaml` the CLI reads.

**Insight ▸ Overview** has three layers, each answering one question:

- **Brief**: is the spec in good shape? One line, three counts (operations
  documented, how many have a gap, registrations not documented) and the basic
  facts: framework, routes, operations and schemas. There is no percentage: a
  route missing from the spec cannot lower a share of the routes that were
  found.
- **Needs attention**: what should I do? One ranked list covering broken
  references, unresolved types, defaulted statuses, unmapped auth middleware
  and failing gated strict checks. Each row expands to the routes it
  affects, and a route opens in the Endpoint view. A row that config can
  fix has a button to the right Configure group.
- **At a glance**: how does each facet look? Seven tiles, all read the same
  way (label, value, bar, caption), in two rows. *How complete is the spec*
  holds Resolution, Response bodies, Coverage and the Quality
  gate, which is the `--strict` check counted on every run. *What the API is*
  holds Security, API shape and How it was read. Select a tile to open its
  detail in a side drawer; ← and → step through the tiles without closing it.

**Export to AI** packages the issues, the trace and the handler source as
Markdown for an assistant. Identifiers can be redacted.

## Configuration

**Most projects need none.** APISpec detects the framework and loads its bundled
patterns. Reach for a config file when you want to:

| Goal | Key |
|---|---|
| Set the title/version/contact in the document | [`info`](docs/CONFIGURATION.md#info) (or `--title`, `--api-version`, …) |
| Get readable operation ids and schema names | [`naming`](docs/CONFIGURATION.md#naming) |
| Pin how a Go type renders (`uuid.UUID`, `time.Time`, a house enum) | [`typeMapping`](docs/CONFIGURATION.md#typemapping) / [`externalTypes`](docs/CONFIGURATION.md#externaltypes) |
| Keep internal packages or ops endpoints out of the spec | [`include` / `exclude`](docs/CONFIGURATION.md#include--exclude) |
| Map a house auth middleware to a security scheme | [`securityMappings`](docs/CONFIGURATION.md#security-security-securityschemes-securitymappings) |
| Fix a summary, description or response by hand | [`overrides`](docs/CONFIGURATION.md#overrides) |
| Teach it a bespoke router, wrapper or decoder | [`framework`](docs/CONFIGURATION.md#framework-advanced) |

A config is layered over the detected defaults, so write only what you want to
change. `apispec --output-config used-config.yaml` shows the complete
configuration that ran, which is where to copy a block from.

📖 Field-by-field reference: **[docs/CONFIGURATION.md](docs/CONFIGURATION.md)**

## Use it as a library

```go
import (
    "os"

    "github.com/ehabterra/apispec/generator"
    "github.com/ehabterra/apispec/spec"
    "gopkg.in/yaml.v3"
)

func main() {
    // Your framework's defaults. nil detects the framework instead. To add your own
    // file on top: spec.LoadAPISpecConfigOnto("apispec.yaml", spec.DefaultGinConfig())
    cfg := spec.DefaultGinConfig()
    gen := generator.NewGenerator(cfg)

    openapi, err := gen.GenerateFromDirectory("./your-project")
    if err != nil {
        panic(err)
    }
    if unresolved := gen.UnresolvedPaths(); len(unresolved) > 0 {
        // routes whose path is only knowable at runtime — fail your build here
    }
    data, _ := yaml.Marshal(openapi)
    _ = os.WriteFile("openapi.yaml", data, 0644)
}
```

📖 [pkg.go.dev reference](https://pkg.go.dev/github.com/ehabterra/apispec)

## Limits and performance

APISpec bounds its own analysis, so a deep or cyclic call graph produces a
truncation warning instead of a hang. The defaults suit most projects; very
large ones need the node budgets raised.

| Parameter | Default | Flag | When it runs out |
|---|---|---|---|
| Max nodes / tree | 50,000 | `--max-nodes` | routes go **missing** — raise it |
| Max nodes / route | 1,000,000 | `--max-nodes-per-route` | one named route is **less detailed** |
| Max children / node | 500 | `--max-children` | what one function registers beyond 500 (routes written where the router is made count together) is **missing or at a wrong path**; a call to a helper that registers routes counts too. The run logs the function and `--strict` fails |
| Max args / call | 100 | `--max-args` | arguments after the 100th are ignored, so a route can lose its handler and with it its **params/responses**. The run logs the call and `--strict` fails |
| Max instances / key | 75 | `--max-instances-per-key` | a shared helper's copies are capped, so some response bodies may be empty |

When max nodes or max nodes per route runs out, the run logs where it happened
and `--strict` fails; so does max children, for route registrations (below a
route, calls beyond it are left out without a report,
[#1214](https://github.com/ehabterra/apispec/issues/1214)), and max args, when an
ignored argument would have added to the document. Max instances is logged and
does not fail `--strict` by itself. The engine is
lazy — subtrees are expanded only along the paths a query actually touches.

📖 The reasoning behind each limit, measured trade-offs and profiling:
**[docs/PERFORMANCE.md](docs/PERFORMANCE.md)**

What the profiling actually turned up, written up as three posts:
[Four ways I misread a Go profile](https://apispec.ehabterra.com/blog/four-ways-to-misread-a-go-profile/),
[97.6% of the work was for nothing](https://apispec.ehabterra.com/blog/most-of-the-work-was-for-nothing/), and
[784 million string comparisons, and why fixing them made it slower](https://apispec.ehabterra.com/blog/the-optimization-that-made-it-slower/).

## How it works

Ten stages, each consuming the previous one's output: locate the module → load
and type-check with `go/packages` → detect the framework → merge configuration →
generate metadata (types, functions, call edges, assignments) → expand the
tracker tree from each route registration → match patterns to find methods,
paths, params, bodies and responses → map Go types to OpenAPI schemas → serialize
deterministically → emit diagrams, the effective config and diagnostics.

📖 Stage by stage, with the data each one produces:
**[docs/PIPELINE.md](docs/PIPELINE.md)**. One route followed from source to spec:
[How a Go route becomes an OpenAPI operation](https://apispec.ehabterra.com/blog/how-a-go-route-becomes-an-operation/).

## Documentation

| Doc | What's in it |
|---|---|
| [docs/CAPABILITIES.md](docs/CAPABILITIES.md) | Every routing, request, response and type shape APISpec resolves, with examples |
| [docs/LIMITATIONS.md](docs/LIMITATIONS.md) | What it can't see, what it doesn't state, and the guardrails to add |
| [docs/DEBUGGING.md](docs/DEBUGGING.md) | **My route is missing** — the debugging path |
| [docs/CONFIGURATION.md](docs/CONFIGURATION.md) | Field-by-field configuration reference |
| [docs/TOOLS.md](docs/TOOLS.md) | `apispec`, `apispecui`, `apidiag` — all flags and endpoints |
| [docs/INSTALLATION.md](docs/INSTALLATION.md) | Every installation method, per platform |
| [docs/PERFORMANCE.md](docs/PERFORMANCE.md) | Limits, profiling and measured trade-offs |
| [docs/PIPELINE.md](docs/PIPELINE.md) | The analysis pipeline, stage by stage |

Design notes and internals live in [docs/](docs/) — `TYPE_MODEL.md`,
`AUTH_DETECTION_DESIGN.md`, `INTERFACE_RESOLUTION.md`, `TRACKER_TREE_USAGE.md`.

## Contributing

Issues and PRs are welcome — a minimal `main.go` reproducing a wiring style that
APISpec misses is the single most useful thing you can send, because it becomes
a test fixture. See [CONTRIBUTING.md](CONTRIBUTING.md) for the development setup,
project layout, and how to add a framework, plus
[CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).

### Contributors

These people have had a pull request merged, in the order of their first one:

<!-- markdownlint-disable MD033 -->
<!-- contributors:start - generated by scripts/update-contributors.sh; do not edit by hand -->
<p>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Asattellite"><img src="https://github.com/sattellite.png?size=96" width="48" height="48" alt="@sattellite" title="@sattellite"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Alautarok"><img src="https://github.com/lautarok.png?size=96" width="48" height="48" alt="@lautarok" title="@lautarok"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3AJSap0914"><img src="https://github.com/JSap0914.png?size=96" width="48" height="48" alt="@JSap0914" title="@JSap0914"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Aredwing509"><img src="https://github.com/redwing509.png?size=96" width="48" height="48" alt="@redwing509" title="@redwing509"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3AZYZ666-RGB"><img src="https://github.com/ZYZ666-RGB.png?size=96" width="48" height="48" alt="@ZYZ666-RGB" title="@ZYZ666-RGB"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Aabhinavrastogi2627"><img src="https://github.com/abhinavrastogi2627.png?size=96" width="48" height="48" alt="@abhinavrastogi2627" title="@abhinavrastogi2627"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Arohan4naik"><img src="https://github.com/rohan4naik.png?size=96" width="48" height="48" alt="@rohan4naik" title="@rohan4naik"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Akiqicc"><img src="https://github.com/kiqicc.png?size=96" width="48" height="48" alt="@kiqicc" title="@kiqicc"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Aalphan3231"><img src="https://github.com/alphan3231.png?size=96" width="48" height="48" alt="@alphan3231" title="@alphan3231"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Atonycoder-hub"><img src="https://github.com/tonycoder-hub.png?size=96" width="48" height="48" alt="@tonycoder-hub" title="@tonycoder-hub"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Ajay23606"><img src="https://github.com/jay23606.png?size=96" width="48" height="48" alt="@jay23606" title="@jay23606"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3AGamttae"><img src="https://github.com/Gamttae.png?size=96" width="48" height="48" alt="@Gamttae" title="@Gamttae"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Anamanraii"><img src="https://github.com/namanraii.png?size=96" width="48" height="48" alt="@namanraii" title="@namanraii"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Ashihabulminhaz"><img src="https://github.com/shihabulminhaz.png?size=96" width="48" height="48" alt="@shihabulminhaz" title="@shihabulminhaz"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Anianshou555qiansui"><img src="https://github.com/nianshou555qiansui.png?size=96" width="48" height="48" alt="@nianshou555qiansui" title="@nianshou555qiansui"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Aezherulutas"><img src="https://github.com/ezherulutas.png?size=96" width="48" height="48" alt="@ezherulutas" title="@ezherulutas"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3AAbdAlrahmanAlQaroot"><img src="https://github.com/AbdAlrahmanAlQaroot.png?size=96" width="48" height="48" alt="@AbdAlrahmanAlQaroot" title="@AbdAlrahmanAlQaroot"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3AMhDTam"><img src="https://github.com/MhDTam.png?size=96" width="48" height="48" alt="@MhDTam" title="@MhDTam"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Aabdelrahmanwesamgad"><img src="https://github.com/abdelrahmanwesamgad.png?size=96" width="48" height="48" alt="@abdelrahmanwesamgad" title="@abdelrahmanwesamgad"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Amedlabib"><img src="https://github.com/medlabib.png?size=96" width="48" height="48" alt="@medlabib" title="@medlabib"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3AAws-Abdulsattar"><img src="https://github.com/Aws-Abdulsattar.png?size=96" width="48" height="48" alt="@Aws-Abdulsattar" title="@Aws-Abdulsattar"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3AAarpit688"><img src="https://github.com/Aarpit688.png?size=96" width="48" height="48" alt="@Aarpit688" title="@Aarpit688"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3ABeehtrix"><img src="https://github.com/Beehtrix.png?size=96" width="48" height="48" alt="@Beehtrix" title="@Beehtrix"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Afasyaziyan"><img src="https://github.com/fasyaziyan.png?size=96" width="48" height="48" alt="@fasyaziyan" title="@fasyaziyan"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3AJayChauhan2"><img src="https://github.com/JayChauhan2.png?size=96" width="48" height="48" alt="@JayChauhan2" title="@JayChauhan2"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Alunoxd"><img src="https://github.com/lunoxd.png?size=96" width="48" height="48" alt="@lunoxd" title="@lunoxd"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3ATheGuyDangerous"><img src="https://github.com/TheGuyDangerous.png?size=96" width="48" height="48" alt="@TheGuyDangerous" title="@TheGuyDangerous"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Acxh1145147"><img src="https://github.com/cxh1145147.png?size=96" width="48" height="48" alt="@cxh1145147" title="@cxh1145147"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3AYYRise"><img src="https://github.com/YYRise.png?size=96" width="48" height="48" alt="@YYRise" title="@YYRise"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3ASH20RAJ"><img src="https://github.com/SH20RAJ.png?size=96" width="48" height="48" alt="@SH20RAJ" title="@SH20RAJ"></a>
  <a href="https://github.com/ehabterra/apispec/pulls?q=is%3Apr+is%3Amerged+author%3Aloaff123"><img src="https://github.com/loaff123.png?size=96" width="48" height="48" alt="@loaff123" title="@loaff123"></a>
</p>
<!-- contributors:end -->
<!-- markdownlint-enable MD033 -->

Bug reports shape the tool as much as code does. Thanks to @avary, @safaci2000 and @sattellite
for the first ones from outside:
[#10](https://github.com/ehabterra/apispec/issues/10),
[#14](https://github.com/ehabterra/apispec/issues/14),
[#20](https://github.com/ehabterra/apispec/issues/20) and
[#34](https://github.com/ehabterra/apispec/issues/34).

Want to join them? [CONTRIBUTING.md](CONTRIBUTING.md) explains how to claim an issue with `/take`.

## Forks & derivatives

APISpec is Apache-2.0, so anyone is free to build on it — and someone has:

- **[antst/go-apispec](https://github.com/antst/go-apispec)** — a fork of this project by Anton
  Starikov, also Apache-2.0, with a substantially reworked analysis pipeline. Credit to him for
  taking the idea further and spending the time to make it his own; that is exactly what the
  licence is for.

Building on APISpec yourself? Open an issue or a discussion — downstream projects are welcome here.

## License

Apache License 2.0 — see [LICENSE](LICENSE).
