# The tools

APISpec ships three binaries that share the same analysis engine. The README
covers [which one to reach for](../README.md#the-three-binaries); this is the
full reference, including every CLI flag and the `apispecui` HTTP surface.

| Binary       | Purpose                                                                | Entry point                  |
|--------------|------------------------------------------------------------------------|------------------------------|
| `apispec`    | Generate an OpenAPI 3.1 spec from a Go module                          | `cmd/apispec`                |
| `apispecui`  | Browser UI: configure APISpec, preview the spec, *and* explore the call graph at `/diagram` | `cmd/apispecui` |
| `apidiag`    | Standalone interactive call-graph server (same engine, headless)       | `cmd/apidiag`                |

## `apispec` — CLI generator

The main generator. Auto-detects the framework, loads a default config (overridable with `--config`), and writes an OpenAPI spec.

```bash
# Basic
apispec --output openapi.yaml

# Generate metadata for debugging
apispec --output openapi.yaml --write-metadata

# Limit tuning for very large projects
apispec --output openapi.yaml --max-nodes 100000 --max-children 1000

# Performance profiling
apispec --output openapi.yaml --cpu-profile --mem-profile
```

CLI flags always override values from a config file, and a positional argument
overrides `--dir` (`apispec ./api -o spec.yaml`).

Options work before and after the directory, so `apispec . --strict` and
`apispec --strict .` are the same command. Only one directory can be given: a
second one, or a stray word, is an error that names it and exits `1`. Before
v0.5.18, everything after the directory was ignored without a message:
`apispec . -o out.yaml` wrote no file, and `apispec . --strict` checked nothing.
`apispecui` and `apidiag` take the directory as `--dir` only; they warn about a
stray argument, ignore it and everything after it, and still start.

A relative path given to `--output`, `--output-config` or `--diagram` is taken
from the root of the analyzed module (the directory of its `go.mod`), not from
the directory you run the command in: with `proj/go.mod`, and no `go.mod` in
`proj/sub`, both `apispec --dir proj -o spec.yaml` and
`apispec --dir proj/sub -o spec.yaml` write `proj/spec.yaml`. An absolute path is
used as given.

`--write-metadata` puts `metadata.yaml` in the module root too. With
`--split-metadata` it writes `metadata-string-pool.yaml`, `metadata-packages.yaml`
and `metadata-call-graph.yaml` there instead.

### Full flag reference

| Flag                        | Shorthand | Description                                            | Default                         |
|-----------------------------|-----------|--------------------------------------------------------|---------------------------------|
| `--output`                  | `-o`      | Output path for the OpenAPI spec; the extension decides the format (`.yaml`, `.yml` or `.json`) | standard output, as JSON |
| `--dir`                     | `-d`      | Directory to parse                                     | `.`                             |
| `--title`                   | `-t`      | API title                                              | `Generated API`                 |
| `--api-version`             | `-v`      | API version                                            | `1.0.0`                         |
| `--description`             | `-D`      | API description                                        | `""`                            |
| `--terms`                   | `-T`      | Terms of service URL                                   | `""`                            |
| `--contact-name`            | `-N`      | Contact name                                           | `""`                            |
| `--contact-url`             | `-U`      | Contact URL                                            | `""`                            |
| `--contact-email`           | `-E`      | Contact email                                          | `""`                            |
| `--license-name`            | `-L`      | License name                                           | `""`                            |
| `--license-url`             | `-lu`     | License URL                                            | `""`                            |
| `--openapi-version`         | `-O`      | OpenAPI version to write. With a `3.0` version, `null` is written as `nullable: true` ([details](CONFIGURATION.md#schema)); APISpec is built and tested for 3.1, so validate a 3.0 document before you rely on it | `3.1.1`                         |
| `--operation-id`            |           | operationId style: `full`, `receiver-method`, `method-path` | `full` (or the config's)   |
| `--schema-names`            |           | Component name style: `full`, `short`               | `full` (or the config's)        |
| `--config`                  | `-c`      | Path to custom config YAML                             | `""`                            |
| `--output-config`           | `-oc`     | Write the effective config to a YAML file              | `""`                            |
| `--write-metadata`          | `-w`      | Write `metadata.yaml` to disk                          | `false`                         |
| `--split-metadata`          | `-s`      | Write metadata as multiple files                       | `false`                         |
| `--diagram`                 | `-g`      | Write call-graph HTML to this path                     | `""`                            |
| `--paginated-diagram`       | `-pd`     | Use paginated rendering for the diagram                | `false`                         |
| `--diagram-page-size`       | `-dps`    | Nodes per page in paginated diagram (50–500)           | `100`                           |
| `--max-nodes`               | `-mn`     | Max nodes in the walk that finds route registrations   | `50000`                         |
| `--max-nodes-per-route`     |           | Max nodes expanded below one route registration (lazy engine) | `1000000`                |
| `--max-children`            | `-mc`     | Max children per node. What one function registers beyond this number (routes written where the router is made count together) is missing or at a wrong path; the run logs it and `--strict` fails. A call to a helper that registers routes counts too | `500`                           |
| `--max-args`                | `-ma`     | Max arguments per function; arguments beyond it are ignored. When one of them would have added to the document, the run logs the call and `--strict` fails | `100`                           |
| `--max-nested-args`         | `-md`     | Max depth for nested arguments; no effect on the current engine | `100`                           |
| `--max-recursion-depth`     | `-mrd`    | Max recursion depth; no effect on the current engine | `10`                            |
| `--max-instances-per-key`   |           | Max copies of one callee within an instance scope (lazy engine) | `75`                   |
| `--max-response-instances-per-key` |    | The same limit for calls that write a response, from which a route's body is read | `100` |
| `--timeout`                 |           | Stop a run that takes longer: no document, exit code 4. Negative: no limit | `15m` |
| `--max-memory`              |           | Stop a run that holds more memory, such as `8GB`: no document, exit code 4 | three quarters of the machine's memory |
| `--skip-cgo`                |           | Skip CGO packages                                      | `true`                          |
| `--include-file`            |           | Include files matching pattern (repeatable)            | `""`                            |
| `--include-package`         |           | Include packages matching pattern (repeatable)         | `""`                            |
| `--include-function`        |           | Include functions matching pattern (repeatable); no effect yet (#863) | `""`                            |
| `--include-type`            |           | Include types matching pattern (repeatable); no effect yet (#863) | `""`                            |
| `--exclude-file`            |           | Exclude files matching pattern (repeatable)            | `""`                            |
| `--exclude-package`         |           | Exclude packages matching pattern (repeatable)         | `""`                            |
| `--exclude-function`        |           | Exclude functions matching pattern (repeatable); no effect yet (#863) | `""`                            |
| `--exclude-type`            |           | Exclude types matching pattern (repeatable); no effect yet (#863) | `""`                            |
| `--analyze-framework-dependencies` | `-afd` | Walk into framework packages during analysis     | `true`                          |
| `--auto-include-framework-packages` | `-aifp` | Auto-include known framework packages          | `true`                          |
| `--auto-exclude-tests`      | `-aet`    | Skip `*_test.go` files                                 | `true`                          |
| `--auto-exclude-mocks`      | `-aem`    | Skip mock files                                        | `true`                          |
| `--cpu-profile`             |           | Enable CPU profiling                                   | `false`                         |
| `--mem-profile`             |           | Enable memory profiling                                | `false`                         |
| `--block-profile`           |           | Enable block profiling                                 | `false`                         |
| `--mutex-profile`           |           | Enable mutex profiling                                 | `false`                         |
| `--trace-profile`           |           | Enable trace profiling                                 | `false`                         |
| `--custom-metrics`          |           | Enable custom metrics collection                       | `false`                         |
| `--profile-dir`             |           | Directory for profiling output                         | `profiles`                      |
| `--cpu-profile-path`        |           | CPU profile filename (within `--profile-dir`)          | `cpu.prof`                      |
| `--mem-profile-path`        |           | Memory profile filename                                | `mem.prof`                      |
| `--block-profile-path`      |           | Block profile filename                                 | `block.prof`                    |
| `--mutex-profile-path`      |           | Mutex profile filename                                 | `mutex.prof`                    |
| `--trace-profile-path`      |           | Trace filename                                         | `trace.out`                     |
| `--metrics-path`            |           | Custom metrics filename                                | `metrics.json`                  |
| `--strict[=categories]`     |           | Exit `3` on a quality shortfall instead of exiting `0`  | off                             |
| `--verbose`                 | `-vb`     | Verbose output (derived patterns, entrypoints, skips)  | `false`                         |
| `--version`                 | `-V`      | Print version and exit                                 | `false`                         |

### Output

Without `--output` the spec goes to stdout and every message to stderr, so
`apispec . > openapi.json` writes a valid file.

### `--strict`

Fails a run whose spec came out incomplete, for CI — mostly by promoting
warnings the run already prints. Bare `--strict` gates on everything; a value
(attached with `=`, as with any Go bool flag) narrows it:
`--strict=security,paths`.

| Category | Fails when | What it costs the document |
|---|---|---|
| `security`   | middleware that reads a credential or answers 401 matched no `securityMappings` entry ([not all of it is noticed](LIMITATIONS.md#what-apispec-does-not-state)), a middleware variable holds a value that could not be read, or only an entry on its package covers it | the endpoints behind it are documented as **public** |
| `paths`      | no part of a registration's path could be read, its verb could not be read, the program serves it but registers it in a way that is not read, nothing matched at all, or a function called through a variable registers it on a router that could not be found | the endpoint is **missing entirely**, or in the last case documented at a path that **may lack its prefix** |
| `schemas`    | a response came out with an empty schema, a `$ref` had no component, or a route of one of your wrappers was read again, past the copy limit, and its own call did not tell which handler runs there (a handler picked while the program runs is not otherwise reported) | the operation is there, its **shape is not** |
| `truncation` | `--max-nodes`, `--max-nodes-per-route`, `--max-children` or `--max-args` cut the walk short, or the routers could not be followed through the whole program | a whole operation can be **missing or at a wrong path** (`--max-children`, routers), or read as finished with **fewer params/responses** than the code has |
| `packages`   | in-module packages failed to load or parse | whatever they registered is absent, by an **unknown amount** |

`security` is the one category that can fire with no warning above it: the
stderr line stays quiet when the config declares no `securityMappings` at all,
since auth detection is then effectively off and it would be noise on every
run. The gate does not exempt that case — it is the worst one.

From v0.5.18 it also fires when a local middleware variable may hold middleware
with different security at a route (`mw := noop(); if cfg.Auth { mw = jwtAuth() }`). The
operation then gets no `security` of its own, and the run names the variable. A
`securityMappings` entry for the variable's name settles it. Middleware that is
passed in as a parameter or kept in a struct field is not reported, and neither is
a local copy of one (`mw := cfg.Auth`); see
[Security / authentication detection](CAPABILITIES.md#security--authentication-detection).

Exit `3` rather than `1`, so a script can distinguish "apispec could not run"
from "apispec ran and the result is below the bar". `--strict=false` turns the
gate off again, for a wrapper that cannot edit the command it inherits.

The spec is written either way and is byte-identical to a non-strict run: the
flag decides an exit code, never a document.

See also: [`cmd/apispec/README.md`](../cmd/apispec/README.md).

## `apispecui` — Browser-based config & preview

`apispecui` is a small local web server that lets you configure APISpec interactively, generate a spec on demand, immediately preview it through embedded **Swagger UI**, **Redoc**, or **Scalar** viewers, *and* explore the project's call graph at `/diagram`.

```bash
# Install it the same way as apispec (see the README for install methods)
brew install ehabterra/tap/apispecui
# or: go install github.com/ehabterra/apispec/cmd/apispecui@latest

apispecui --dir ./my-go-project

# Open http://localhost:8088 — config UI
# Open http://localhost:8088/diagram — call-graph visualization
```

Flags: `--host` (default `localhost`), `--port` (default `8088`), `--dir`/`-d` (project root, default `.`), `--config`/`-c` (initial config), `--verbose`, `--timeout` (default `15m`, negative for no limit: how long one generation or diagram analysis may take).

Two things worth knowing before a first run on a large project:

- **Configure ▸ Analysis & scope ▸ Analysis limits** edits the expansion limits (see [PERFORMANCE.md](PERFORMANCE.md)), with the engine's defaults shown as placeholders. A project whose call tree is bigger than the default budget needs them raised.
- When expansion does stop early, the result says so — *"Expansion stopped at the 50000-node limit, so routes beyond that point are missing"* — so a truncated run doesn't read as a complete one with a short route list.

**Configure** (the ⚙ tab) groups every setting by the question it answers: *Document*, *Types, naming & overrides*, *Security*, *Analysis & scope*, and *Detection (advanced)*. A **Jump to** list in the left panel scrolls to each group, and the filter box searches every setting's title and help. The UI covers every config key and every run option the CLI has, including strict mode, package selection and naming. A parity test fails the build when a new config field has no editor.

**Insight** (the ◷ tab) reports how the spec was produced, not just what is in it. Its **Overview** is three layers:

- **Brief**: three counts (operations documented, how many have a gap, registrations not documented) and one line saying whether anything needs attention. It says so only when the strict findings are empty too, and a project with no operations says that no routes were found, or how many registrations were found and left out.
- **Needs attention**: one ranked list of what to do. Issues are grouped by cause and counted by distinct operation. The list also includes unmapped auth middleware and failing gated strict categories. Each row expands to the routes it affects, a route opens in the Endpoint view, and a cause that config can fix links to its Configure group, for example *Map a type →*.
- **At a glance**: seven tiles with one anatomy (label, value, bar, caption). *How complete is the spec*: Resolution, Response bodies, Coverage, Quality gate (the `--strict` check, counted whether or not a category is gated). *What the API is*: Security, API shape, How it was read. Every tile opens the same side drawer with its detail; ←/→ step between tiles and Esc closes it. On a wide screen Needs attention and the tiles sit side by side; the layout follows the space it has, down to one column.

The most useful drawer is **Response bodies**, which splits each status code by how its body resolved. An empty body at `200` means the write was never followed. An unresolved type means the write was found and the type needs a type mapping.

**Framework selection matches the CLI.** The UI composes the same multi-framework config the CLI does — the detected primary, every other detected framework merged in receiver-scoped, and the `net/http` surface underneath — so a mixed project documents the same routes either way. The selector chooses which framework *leads*; the rest still merge under it, and the form lists them ("Also detected: gin").

Key endpoints (`cmd/apispecui/main.go` registers more — config load/save, generation progress and cancel, project browsing, health):

| Path                        | Purpose                                                |
|-----------------------------|--------------------------------------------------------|
| `/`                         | Configuration UI                                       |
| `/swagger`                  | Swagger UI preview                                     |
| `/redoc`                    | Redoc preview                                          |
| `/scalar`                   | Scalar preview                                         |
| `/diagram`                  | Interactive call-graph / tracker-tree visualization    |
| `/api/spec.json`            | Last-generated spec (JSON)                             |
| `/api/spec.yaml`            | Last-generated spec (YAML)                             |
| `/api/config.yaml`          | Current effective config                               |
| `/api/generate` (POST)      | Trigger spec generation with the current config        |
| `/api/detect` (GET)         | Detected frameworks + a pre-filled config for the project |
| `/api/insight/overview`     | Whole-API insight report for the last-generated spec, with that run's `strictFindings` and the number of registrations `notDocumented` |
| `/api/insight/endpoint`     | Per-route insight report (`?method=&path=`, optional `?trace=tracker\|callgraph`) |
| `/api/insight/source`       | Source window around a trace position (`?pos=file:line`), restricted to the analyzed module, GOROOT and the module cache |
| `/api/insight/export`       | The report as Markdown, or `?format=json` (`?scope=endpoint` for one route, `?redact=1` to redact paths) |
| `/api/diagram/*`            | Paginated diagram API (same surface as `apidiag`)      |

## `apidiag` — Interactive call-graph server (standalone)

The same diagram server, packaged as its own binary. Use it when you want a dedicated graph explorer without the config UI, or to run it on its own host/port. Internally both binaries share `internal/diagserver`.

```bash
go install github.com/ehabterra/apispec/cmd/apidiag@latest
apidiag --dir ./my-go-project --port 8080
# Open http://localhost:8080
```

Features include package/function/file filtering, multiple export formats (SVG, PNG, PDF, JSON), and a JSON HTTP API for programmatic access. `--timeout` (default `15m`, negative for no limit) bounds one analysis of the project.

See [`cmd/apidiag/README.md`](../cmd/apidiag/README.md) for full documentation and a [demo video](https://youtu.be/UshBJ5-ayzA).

