# Configuration reference

APISpec is driven by a YAML configuration file. For most projects the bundled
per-framework defaults are enough and no config is needed — pass `--config`
only when you want to add OpenAPI metadata, map custom types, or teach the
resolver about a framework/wiring style the defaults don't cover.

This document is the field-by-field reference. Start from the [minimal
example](#minimal-example-gin) below, or from the effective config that
`--output-config` dumps for your project.

## How config is loaded and merged

- **No `--config`** — APISpec detects the framework and loads its built-in
  default config (`internal/spec/config_<framework>.go`).
- **`--config path.yaml`** — your file is layered **over** the detected
  framework defaults. Write only what you want to change; everything else is
  inherited from the defaults:
  - **Keys merge one by one, at every level.** A file that sets only `info:` still
    documents every route. Setting `framework.requestContext` does not affect the
    response patterns.
  - **Lists are added to, not replaced.** The entries a file writes under
    `framework:` (`responsePatterns`, `paramPatterns`,
    `responseContext.writerTypeRegexes`, …) and under `externalTypes` go
    **ahead of** the built-in ones. Your pattern is tried first wherever it and a
    built-in both match, and the built-ins still handle every call your pattern
    does not claim. An entry identical to a built-in changes nothing.
    `externalTypes` entries are matched by `name`, so restating `gin.H` replaces
    the preset's entry.
  - **To replace a list, say so.** Name it in `framework.replaceDefaults`, and
    the entries you write become the whole list:

    ```yaml
    framework:
      replaceDefaults: [responsePatterns]   # nested lists as responseContext.writerTypeRegexes
      responsePatterns:
        - callRegex: ^Respond$
          # …
    ```

    A misspelt name fails the run and lists the valid ones. An empty list
    (`routePatterns: []`) still means *none*, and so does a list that is named in
    `replaceDefaults` but not written at all.
- **Presets still apply on top of your config.** Import-gated security/auth
  mappings, CLI entrypoint fields and derived router-wrapper patterns are added
  to whatever you supply; your own entries take precedence.
- **CLI flags win.** Values such as `--title`, `--api-version`, and
  `--description` override the corresponding config-file values.

`apispec --output-config used-config.yaml` (or `-oc`) writes the complete
effective configuration that ran: detected framework patterns, auto-applied
presets and derived wrappers. Use it to **see** what ran and to copy the block
you want to change. Don't use the whole dump as your config: every built-in
pattern in it would be frozen at that release. An entry that exactly matches a
built-in is harmless. But when a later release improves a built-in pattern,
your frozen copy keeps winning over the new one. APISpec logs each entry that
overrides a built-in for the same call, so a stale copy shows up on stderr.

```bash
apispec --output-config used-config.yaml --output openapi.yaml   # 1. see what ran
$EDITOR apispec.yaml                                             # 2. write only what differs
apispec --config apispec.yaml --output openapi.yaml              # 3. use it
```

## Minimal example (Gin)

A config does not need a `framework` block. The detected defaults apply unless
you change them. This example writes one out anyway to show the shape of each
key. In practice, write only the keys you want to change.

```yaml
info:
  title: My API
  version: 1.0.0
  description: A comprehensive API for user management

framework:
  routePatterns:
    - callRegex: ^(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$
      recvTypeRegex: ^github\.com/gin-gonic/gin\.\*(Engine|RouterGroup)$
      handlerArgIndex: 1
      methodFromCall: true
      pathFromArg: true
      handlerFromArg: true
    # A registrar whose verb travels as an ARGUMENT, and may name several:
    # `Methods("GET,POST", "/search", h)` registers both.
    - callRegex: ^Methods$
      recvTypeRegex: ^example\.com/app\.\*?Router$
      methodFromArg: true
      methodArgIndex: 0
      pathFromArg: true
      pathArgIndex: 1
      handlerFromArg: true
      handlerArgIndex: 2
    # Verbs as the last, variadic argument: `Handle("/search", h, "GET", "POST")`.
    # Every argument from methodArgIndex on is a verb.
    - callRegex: ^Handle$
      recvTypeRegex: ^example\.com/app\.\*?Router$
      methodFromArg: true
      methodArgVariadic: true
      methodArgIndex: 2
      pathFromArg: true
      pathArgIndex: 0
      handlerFromArg: true
      handlerArgIndex: 1
  requestBodyPatterns:
    - callRegex: ^(?i)(BindJSON|ShouldBindJSON|BindXML|BindYAML|BindForm|ShouldBind)$
      typeFromArg: true
      deref: true
  responsePatterns:
    - callRegex: ^(?i)(JSON|String|XML|YAML|ProtoBuf|Data)$
      typeArgIndex: 1
      statusFromArg: true
      typeFromArg: true
    # A redirect sends a status and no body: its URL goes in a header.
    - callRegex: ^Redirect$
      statusArgIndex: 0
      statusFromArg: true
      typeArgIndex: -1
  paramPatterns:
    - callRegex: ^Param$
      paramIn: path
    - callRegex: ^Query$
      paramIn: query
    - callRegex: ^GetHeader$
      paramIn: header
```

---

## Top-level keys

| Key | Type | Purpose |
|-----|------|---------|
| `info` | object | OpenAPI document metadata (title, version, contact, license). |
| `servers` | list | OpenAPI `servers` entries. |
| `tags` | list | OpenAPI `tags` definitions. |
| `externalDocs` | object | OpenAPI `externalDocs` block. |
| `typeMapping` | list | Map a Go type to a fixed OpenAPI schema. |
| `externalTypes` | list | Give a package/external type a custom schema. |
| `overrides` | list | Per-handler summary, description, tags and response overrides. |
| `include` / `exclude` | object | Filter which files/packages/functions/types are analysed. |
| `defaults` | object | Fallback content types and response status. |
| `naming` | object | How operationIds and component names are spelled. |
| `security` | list | Document-level security requirements. |
| `securitySchemes` | map | OpenAPI `securitySchemes` definitions. |
| `securityMappings` | list | Map detected auth middleware to a scheme. |
| `excludeTypeComments` | bool | Keep Go doc comments out of schema `description`s. |
| `schema` | object | Opt-in `required` / `nullable` derived from `encoding/json` behaviour. |
| `framework` | object | Framework detection/extraction patterns (advanced). |

---

## `info`

OpenAPI document metadata. Also settable via CLI flags (`--title`,
`--api-version`, `--description`, `--terms`).

```yaml
info:
  title: My API
  version: 1.0.0
  description: User management service
  termsOfService: https://example.com/terms
  contact:
    name: API Team
    url: https://example.com/support
    email: api@example.com
  license:
    name: Apache 2.0
    url: https://www.apache.org/licenses/LICENSE-2.0
```

| Field | Type | Notes |
|-------|------|-------|
| `title` | string | API title. |
| `version` | string | API version (required by OpenAPI). |
| `description` | string | Longer description. |
| `termsOfService` | string | URL. |
| `contact` | object | `name`, `url`, `email`. |
| `license` | object | `name`, `url`. |

## `servers`

```yaml
servers:
  - url: https://api.example.com/v1
    description: Production
  - url: http://localhost:8080
    description: Local
```

| Field | Type | Notes |
|-------|------|-------|
| `url` | string | Server base URL (required). |
| `description` | string | Human-readable label. |
| `variables` | map | OpenAPI server-variable substitutions. |

## `typeMapping`

Replace a Go type — wherever it appears — with a fixed OpenAPI schema. Use this
for well-known value types and for domain enums.

```yaml
typeMapping:
  - goType: time.Time
    openapiType: { type: string, format: date-time }
  - goType: uuid.UUID
    openapiType: { type: string, format: uuid }
  - goType: domain.UserStatus
    openapiType:
      type: string
      enum: [active, inactive, pending]
```

| Field | Type | Notes |
|-------|------|-------|
| `goType` | string | Go type name to match (as rendered by the analyser, e.g. `time.Time`). |
| `openapiType` | schema | The OpenAPI schema to emit for it. |

## `externalTypes`

External package types are usually resolved automatically. Declare an
`externalTypes` entry only when a third-party type needs a custom schema (for
example one whose fields aren't exported, or that marshals to a scalar).

```yaml
externalTypes:
  - name: github.com/gin-gonic/gin.H
    description: Generic JSON object
    openapiType:
      type: object
      additionalProperties: true
  - name: go.mongodb.org/mongo-driver/bson/primitive.ObjectID
    openapiType: { type: string }
```

| Field | Type | Notes |
|-------|------|-------|
| `name` | string | Fully-qualified type name (`pkgpath.TypeName`). |
| `openapiType` | schema | Schema to emit for the type. |
| `description` | string | Optional; copied into the schema. |

> Layering note: type-to-schema decisions like these live in the spec layer, not
> at metadata time — collapsing a type too early loses format information. See
> [`TYPE_MODEL.md`](TYPE_MODEL.md).

## `overrides`

Manual, per-handler overrides applied by function name. Useful when static
analysis cannot recover a summary or description, when middleware adds a status
outside the handler, or when a response's body type needs to be set by hand;
they do not remove statuses already detected on the route.

```yaml
overrides:
  - functionName: GetUser
    summary: Fetch a user by ID
    description: Returns the user record for the given ID.
    responseStatus: 401
    tags: [users]
```

| Field | Type | Notes |
|-------|------|-------|
| `functionName` | string | Bare function or method name (`GetUser`), receiver and method (`Handler.GetUser`), package-qualified name (`api.GetUser`), or full import path (`github.com/your-org/service/internal/api.GetUser`). A bare name matches every handler of that name across packages; qualify with `pkg.Func` or `Type.Method` to target one. For a handler read from a struct field (`deps.Handler.List`), `Type.Method` names the method's receiver type (`UserHandler.List`), not the field; the field path matches only in full (`Deps.Handler.List`, or with its package). A handler held in a local variable or a parameter (`fv := api.GetUser`), or written as a function literal, matches no override. |
| `summary` | string | Operation summary (replaces any Go doc-comment summary). |
| `description` | string | Operation description (replaces any Go doc-comment description). |
| `tags` | list | Operation tags. |
| `responseStatus` | int | Adds that status response if absent, or selects the existing one; other statuses on the operation stay. |
| `responseType` | string | Go type for the body of the response `responseStatus` names. When `responseStatus` is omitted, sets the body of the 2xx response(s) (or existing responses when none is 2xx, or creates a response at `defaults.responseStatus` when the route has none). Write generic type arguments with their import path (`common.Page[github.com/your-org/service/internal/api.User]`): a bare argument, the `User` in `common.Page[User]`, can resolve to a `User` declared in the generic type's package rather than the handler's. |

## `include` / `exclude`

Gitignore-style filters that restrict what is analysed. `exclude` takes
precedence over `include`; empty lists mean "match everything". Filters in a
config file and the `--include-*` / `--exclude-*` flags are combined.

```yaml
include:
  packages:
    - github.com/your-org/service/internal/api/**
exclude:
  files:
    - "**/*_test.go"
```

Each of `include` and `exclude` accepts `files`, `packages`, `functions`, and
`types` lists. Only `files` and `packages` change what is analysed today: the
`functions` and `types` lists, and the matching flags, are read and then not
used, so a route registered inside an excluded function is still documented
([#863](https://github.com/ehabterra/apispec/issues/863)).

## `defaults`

Fallbacks used when a request/response content type or status can't be inferred.

```yaml
defaults:
  requestContentType: application/json
  responseContentType: application/json
  responseStatus: 200
```

| Field | Type | Notes |
|-------|------|-------|
| `requestContentType` | string | Default request body media type. |
| `responseContentType` | string | Default response media type. |
| `responseStatus` | int | Default success status when none is detected. |

## `naming`

By default every `operationId` is the fully-qualified Go symbol and every
component name is that symbol with separators replaced. Those names are
collision-free and reproducible, which is why they are the default — but they
also reproduce the module path, the internal package layout and unexported
handler names in a document that is usually served over HTTP, and they make
80-character identifiers in a generated client.

```yaml
naming:
  operationId: full          # full (default) | receiver-method | method-path
  schemaNames: full          # full (default) | short
```

| Field | Value | Result |
|-------|-------|--------|
| `schemaNames` | `full` (default) | `github_com_acme_api_internal_estimate_LineInput` |
| | `short` | `LineInput` |
| `operationId` | `full` (default) | `github.com/acme/api/internal/httpapi.estimateHandler.updateLine` |
| | `receiver-method` | `estimateHandler.updateLine` |
| | `method-path` | `putEstimatesByIdLine` |

An unknown value logs a warning and keeps `full`, so a typo cannot silently
change the names your consumers depend on.

### Collisions

Two packages with a `Components` type are ordinary, and short names collide.
When they do, **every member of the colliding group is qualified** — never just
one of them — with the shortest suffix of its package path that tells them
apart, extended a segment at a time:

```yaml
billing_Components      # from internal/billing
estimate_Components     # from internal/estimate
LineInput               # unique, so it stays bare
```

Letting one `Components` keep the bare name would make the winner depend on
nothing a reader can see. Groups are resolved in sorted order, so the result is
reproducible run to run.

`method-path` needs no *package* qualification, but it is not collision-free
either: a method and path pair is unique in OpenAPI, while the identifier
derived from it is not — every non-alphanumeric character is dropped, so
`/a-b`, `/a/b` and `/aB` all read as `getAB`. A collision there takes a numeric
suffix (`getAB2`), assigned in sorted path order. These ids are also longer
than a handler name — `deleteReposByOwnerByRepoIssuesByIndex` — which is the
trade for carrying no Go symbol at all. `receiver-method` keeps them short, and
falls back to the method-path form when a handler serves more than one route.

A component whose type is a pointer or slice is left fully qualified: such a
key is an artifact rather than a type anyone references, and shortening it
would collide with the component for the type itself.

### Trying it on your project

A `-c` config is layered over the framework preset (see
[How config is loaded and merged](#how-config-is-loaded-and-merged)), so a file
that holds only the `naming:` block is enough. Every route is still found:

```bash
printf 'naming:\n  schemaNames: short\n' > naming.yaml
apispec --dir . -c naming.yaml -o openapi.yaml
```

## `schema`

Two opt-in settings describe what `encoding/json` does with a struct field.
Both are off by default:

```yaml
schema:
  requiredFromJSONTags: true
  nullableWhenNil: true
```

- **`requiredFromJSONTags`** marks a field `required` when its `json` tag has
  neither `omitempty` nor `omitzero`, because the encoder writes that field on
  every encode. `validate:"required"` still marks a field required either way;
  the two are merged. A field promoted through an embedded **pointer** is not
  marked, since a nil embedded pointer contributes no fields at all.
- **`nullableWhenNil`** widens a field to `anyOf: [<schema>, {type: "null"}]`
  when its zero value is written as `null`: a pointer, slice, map or interface
  with neither `omitempty` nor `omitzero`, named types (`type Tags []string`)
  included. Strings, fixed-size arrays and named types with their own
  `MarshalJSON` or `MarshalText` are not widened; a pointer to one is. Use it
  together with `requiredFromJSONTags`. The same field is then always *present*
  and sometimes *null*, and `required` without `nullable` claims more than the
  server guarantees.

  With an OpenAPI 3.0 target (`--openapi-version 3.0.3`), which has no
  `type: "null"`, the schema gets `nullable: true` instead, and a `$ref` becomes
  `allOf: [<$ref>]` with `nullable: true` beside it. That is the usual
  way to write a nullable reference in 3.0, but a strict 3.0.3 validator may
  still refuse a `null` there, because `nullable` only applies beside a `type`.
  A 3.1 target has no such gap.

  A **response body** that is itself a nilable value is widened too, but only
  when the handler's own variable can still be nil where it is written: it was
  declared with no value (`var items []Item`), assigned `nil`, or only appended
  to since (a loop that runs no times leaves it nil). A body built with a
  literal (`[]Item{}`, `&Item{}`), `make` or `new`, one whose address is taken
  (`Decode(&items)`), and one whose origin is not visible — a call result, a
  parameter, a package variable — keeps its plain schema. A struct body is not
  widened; its fields follow the rule above. Neither is a body whose encoder does
  not write JSON: `encoding/xml` sends nothing for a nil slice, never `null`.

A type that declares `MarshalJSON` is skipped by both: its declared fields are
not what reaches the wire.

Both describe what the **server sends**. That is exactly right for a response.
For a request body it claims too much, because a client is not bound by your
struct tags. A type used as both gets the response's view.

## Security: `security`, `securitySchemes`, `securityMappings`

The common JWT and auth libraries are detected with **no config** (see
[Security & authentication detection](CAPABILITIES.md#security--authentication-detection)).
Your own auth middleware is documented [from its code](CAPABILITIES.md) when that
answers 401 to every request without a credential it names. Any other needs a
`securityMappings` entry, unless it calls one of those libraries. Once a project has at least one mapping, APISpec warns about unmapped auth
middleware that it notices; without any, only `--strict` reports it. It does
[not notice every form](LIMITATIONS.md#what-apispec-does-not-state), so don't wait
for the warning.

```yaml
# Document-level requirement (applies to all operations unless overridden)
security:
  - bearerAuth: []

# Scheme definitions (only needed for schemes not auto-registered)
securitySchemes:
  bearerAuth:
    type: http
    scheme: bearer
    bearerFormat: JWT

# Map a detected middleware identity to a scheme
securityMappings:
  - functionNameRegex: ^authMiddleware$
    schemes:
      - { bearerAuth: [] }

  # An apiKey middleware that says in its own configuration WHERE the key
  # travels. Without this the scheme can only be documented at the library
  # default, which is wrong for any project that configures one (#370).
  - functionNameRegex: ^KeyAuthWithConfig$
    pkgRegex: ^example\.com/auth$
    schemes:
      - { apiKeyAuth: [] }
    lookupField: KeyLookup     # field holding "<header|query|cookie>:<name>"
    lookupArgIndex: 0          # which argument holds the config (default 0)
```

`securityMappings` is framework-agnostic and works together with
`framework.securityPatterns` (which describes *scope* — router / subtree / route
/ wrapper). See [`AUTH_DETECTION_DESIGN.md`](AUTH_DETECTION_DESIGN.md) for the
full model.

A middleware held in a variable (`cp := src`, `var mw = src`, a range over a list
written in the function) is what the variable held where it was used, so a copy
documents what its source would. A value the function itself hides (a list stored
into after it was written, an index or map read of a list written there, a cycle)
is reported as "could not be read", and `--strict` fails on it (without
`--strict` the line on stderr appears only when there are `securityMappings`,
from a library apispec knows or your own). One that comes
from outside the function (a parameter, a field, a package variable, a call's
result) was never read and stays quiet.

Two kinds of mapping treat such a copy or range variable differently:

- An entry that names only a package or receiver says nothing about what the
  variable holds, so it does not decide it, `public` included. A variable it
  alone covers is reported.
- An entry for the variable's own name (`functionNameRegex`) decides it, `skip`
  and `public` included, unless the value it holds has a mapping of its own. It
  decides the copies of that variable too.

A field, a package variable or a parameter used directly, or a plain copy of
one, is not read (see [LIMITATIONS](LIMITATIONS.md)). It is known by its name and package alone, so a
package-only entry does decide it, and `public: true` there documents its routes
as public.

### `lookupField` / `lookupArgIndex`

`lookupField` names the configuration field that states where an API key is
read from, in the grammar echo and fiber share (`"query:api_key"`,
`"cookie:token"`, `"header:X-API-Key"`). It is read at the call site, so:

- a middleware left unconfigured keeps the library default;
- two scopes configured differently become **two** schemes, named after the
  location and key (`apiKeyAuthQueryApiKey`), so neither claims to be the
  project's single answer;
- a value built at runtime, or a source OpenAPI cannot express (a form field),
  keeps the default and is reported on stderr rather than presented as observed.

The presets for echo's `KeyAuth`/`KeyAuthWithConfig` and fiber's `keyauth.New`
already declare it; this is for a house middleware that carries the same kind of
configuration.

## `framework` (advanced)

The `framework` block holds the pattern system that drives route, request-body,
response, parameter, mount, and security detection. The bundled defaults cover
gin, echo, chi, fiber, gorilla/mux, httprouter, and net/http; you normally extend this only
to support a bespoke wrapper or an unsupported framework.

```yaml
framework:
  routePatterns:
    - callRegex: ^(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$
      recvTypeRegex: ^github\.com/gin-gonic/gin\.\*(Engine|RouterGroup)$
      handlerArgIndex: 1
      methodFromCall: true
      pathFromArg: true
      handlerFromArg: true
  requestBodyPatterns:
    - callRegex: ^(?i)(BindJSON|ShouldBindJSON|ShouldBind)$
      typeFromArg: true
      deref: true
  responsePatterns:
    - callRegex: ^(?i)(JSON|XML|String)$
      typeArgIndex: 1
      statusFromArg: true
      typeFromArg: true
  paramPatterns:
    - callRegex: ^Param$
      # path | query | header | cookie, plus two requestBody facts:
      # formFile (an uploaded file part) and multipart (the body IS multipart)
      paramIn: path
    - callRegex: ^Query$
      paramIn: query
    - callRegex: ^Get$
      paramIn: header
      recvType: net/http.Header
      # net/http.Header is the header map of the request AND the response, so a
      # read only documents a parameter by provenance: w.Header().Get(k) and
      # c.Response().Header().Get(k) read headers the server SENDS. An origin
      # that cannot be resolved keeps the parameter. The client's *http.Response
      # is listed too: a value of one of these types stops the provenance walk
      # below wherever it is met, even when the outbound request was built with
      # r.Context().
      excludeRecvOriginRegex: ^\*?(net/http\.\*?(ResponseWriter|Response)|github\.com/labstack/echo(/v\d+)?\.\*?Response|github\.com/gin-gonic/gin\.\*?ResponseWriter)$
      # It is also the header map of every outbound request and of every
      # response an http.Client returns: the read must trace to the request.
      requireRequestOrigin: true
  requestContext:          # disambiguate generic decoders (json.Decode, etc.)
    typeRegexes:
      - ^net/http\.\*Request$
    bodyAccessors:
      - ^Body$
  responseContext:         # which types ARE the response writer (see below)
    writerTypeRegexes:
      - ^net/http\.ResponseWriter$
```

Sub-keys of `framework`:

| Key | Purpose |
|-----|---------|
| `routePatterns` | How routes are registered (method/path/handler extraction). |
| `requestBodyPatterns` | Calls that bind a request body to a Go type. For calls such as Gin’s `ShouldBindWith(&v, binding.XML)`, `mediaTypeArgIndex` selects the binder argument (zero-based). Entries in `mediaTypeBindings` match its `pkgRegex` and `nameRegex`, then set `contentType` or mark a parameter-only binder with `nonBody: true`. For a call that reads its parameters on a `GET` and a body on the other methods, such as Gin’s `Bind` or Echo’s `Bind`, set `noBodyForGetMethods: true` on the pattern, or on the binding when only one binder does this (`binding.Form`). It applies to each `GET` operation a registration names; a `GET` that stands for every verb (Gin’s `Any`) keeps the body. `hideUnprovedNames: true` lists no field names in an XML or YAML body, nor in a form body with a field declared with a struct type’s own name or a tagged embed: the body is documented under its media type with a schema that only says its shape. A fixed-format shortcut can set `defaultContentType` directly. |
| `responsePatterns` | Calls that write a response (status + body type). **Anchor any pattern that extracts a body type** — see below. |
| `paramPatterns` | Calls that read a parameter, and its `in:` location. |
| `mountPatterns` | Sub-router mounting (path-prefix composition). |
| `securityPatterns` | Where/how auth middleware is applied (scope). `notChained: true` limits a pattern to calls that are not made on another call's result: `r.Use(mw)` matches, `r.GET("/x", h).Use(mw)` does not. The first pattern that matches a call wins. |
| `entrypointPatterns` | Struct fields holding a function a library calls back (a CLI `Action`/`RunE`), so routes registered there are reachable. Presets apply from your imports. |
| `upgradePatterns` | Calls that switch the connection to another protocol (gorilla/websocket `Upgrader.Upgrade`, coder/websocket and nhooyr.io/websocket `Accept`, gofiber's `websocket.New`). See [Connection upgrades](#connection-upgrades). |
| `handlerInterfaceMethods` | Method names that make a type a handler (`ServeHTTP`), so a route registered with a handler *value* is followed into it. |
| `credentialReads` | How a middleware without a mapping is recognised as authentication, so that it can be reported: the calls that read a credential (`accessors`, `namedReads` with `nameRegexes`) and the statuses that refuse one (`refusalStatuses`, `401` by default). A middleware that lets no request without its credential through is also [documented from its code](CAPABILITIES.md): `scheme: basic` on an accessor names the HTTP scheme it reads, and the `paramPatterns` say where a header, query value or cookie is read. |
| `errorSentinels` | Error values a framework turns into a response (`return echo.ErrForbidden`). See [Returned error sentinels](#returned-error-sentinels). |
| `validateTags` | Struct-tag keys the framework validates with, read with `go-playground/validator` rule syntax beside `validate`. Their rules set `required` and constraints on request bodies and struct-bound parameters. The gin preset sets `binding`; add a key if your project validates under another one. |
| `ignoredHeaders` | Request headers that are **not** documented as header parameters. Holds the headers a proxy sets by default; see [Ignored request headers](#ignored-request-headers). |
| `requestContext` | Which receivers/accessors mark a "request body" source. Its `typeRegexes` are also what a param pattern with `requireRequestOrigin` checks against: a query key is read off the request only when its `url.Values` traces to a value of one of these types, so `u.Query().Get(k)` on a URL parsed from configuration is not a parameter. |
| `responseContext` | Which types are the response *writer*, for response patterns gated on write destination (`requireResponseDestination`). An **empty `writerTypeRegexes` disables that gate**, and with it every streamed body — the `Content-Type` declaration is then unplaceable, so nothing is claimed. `sinkVarRegexes` names package variables, as `pkgpath.Name`, that hold a writer which is never the response: JSON encoded into one documents no body. Left unset, the standard library's (`io.Discard`, `os.Stderr`, …) apply. Parameter reads state their own exclusion per pattern (`excludeRecvOriginRegex`). |

### Ignored request headers

A handler that builds an absolute URL reads the headers a proxy sets
(`X-Forwarded-Proto`, `X-Real-IP`, ...), and every route that reaches it used to
list them as request parameters. An API client never sends them, so
`framework.ignoredHeaders` leaves them out. The built-in list is
`X-Forwarded-For`, `X-Forwarded-Host`, `X-Forwarded-Proto`,
`X-Forwarded-Protocol`, `X-Forwarded-Ssl`, `X-Forwarded-Port`, `X-Real-IP`,
`X-Url-Scheme`, `Front-End-Https`, `Forwarded` and `Via`.

```yaml
framework:
  ignoredHeaders: [X-Tenant-Trace]        # added to the built-in list
```

- Names are compared without case.
- Like the other lists under `framework`, what you write is **added to** the
  built-in list. `replaceDefaults: [ignoredHeaders]` makes yours the whole list,
  and `ignoredHeaders: []` documents every header.
- Only request header *parameters* are affected: not response headers, security
  schemes, a `lookupField`, or the header a `securityMappings` entry reads.
- `apispec --output-config` shows the list in effect, and the UI lists it under
  the framework settings.
- **To keep a header documented**, empty the list, or replace it with the names
  you want left out and leave that one out.

### Anchoring a response pattern

A `responsePattern` matches by **call name**. If it also sets `typeFromArg` and is
anchored to nothing else, it documents that call's argument as the endpoint's
response body *wherever the call appears in the handler's call graph* — including
where a client marshals a body for an **outbound** request. The endpoint then
carries a response it can never return, and nothing in the spec indicates why.

```yaml
# Wrong: matches every json.Marshal reached from the handler, including the one
# an HTTP client uses to build its own request body.
- callRegex: ^Marshal$
  typeFromArg: true
```

Any one of these anchors it — pick whichever describes the real constraint:

| anchor | use when |
|---|---|
| `recvType` / `recvTypeRegex` | the call is made **on** the response writer or a framework renderer |
| `requireResponseDestination` | it is a generic encoder whose destination must trace to the response writer (`json.NewEncoder(w).Encode(v)`, with `destFromReceiver`) |
| `callerPkgPatterns` / `calleePkgPatterns` | only calls made in, or landing in, particular packages count |
| `functionNameRegex` | the enclosing function identifies it |

APISpec reports unanchored patterns at config load:

```
[config] 1 response pattern(s) match a bare call name anywhere in the call graph
and may document an outbound request body as a response: responsePatterns[7]
(callRegex "^Marshal$") — scope with recvType/recvTypeRegex, or set
requireResponseDestination
```

It is advisory, not an error: a project whose serializer really is only reached
from a response path is entitled to keep the pattern. Every shipped preset is
anchored, so a default run never reports this.

> A serializer that *returns* bytes (`json.Marshal`) has no destination for
> `requireResponseDestination` to check. The supported way to document
> `b, _ := json.Marshal(v); w.Write(b)` is not a `Marshal` response pattern at
> all — it is `responseContext.bodyTransforms`, which traces the marshalled bytes
> to the write on the response writer.

### Raw bytes and their media type

A byte slice names no media type, so a call that writes one verbatim needs to be
told where the media type comes from. Two pattern fields say so:

| field | use when |
|---|---|
| `rawBody` | the call writes its argument's bytes as-is (`w.Write(b)`). On a status where the handler also declares a `Content-Type` header, the declaration describes the bytes — `200 application/pdf`, binary — instead of the JSON default rendering them as a base64 string. That holds for a media type a serializer could produce too (`application/yaml` for an embedded `openapi.yaml`): a declaration of one is kept only beside raw bytes, so a real serializer's typed body still documents itself. Bytes traced back through `bodyTransforms` (`json.Marshal`) are not raw: they document the marshalled type. |
| `sniffContentType` / `undeclaredContentType` | for a `rawBody` writer, what the server sends when the handler declares no `Content-Type`. `sniffContentType: true` is net/http's rule (and gin's and echo's, which write through it): a constant argument such as `w.Write([]byte("OK"))` or `c.Writer.WriteString("OK")` is sniffed exactly as the server will, here `text/plain; charset=utf-8`. `undeclaredContentType` is a server's fixed default whatever the bytes are, as fasthttp's `text/plain; charset=utf-8` for fiber. Bytes neither rule can place (a variable the server would sniff) stay under the default media type with an unknown schema, never the byte slice's base64 rendering. |
| `contentTypeFromArg` + `contentTypeArgIndex` | the call states its media type in an argument, as gin's `c.Data(code, contentType, data)` and echo's `c.Blob(code, contentType, b)` do. The argument's constant value is the response's media type, and the raw bytes are documented as binary under it, including `application/yaml`, `application/xml` and `text/plain`, since the call writes the bytes itself. Only under the default `application/json` do they stay typed. |

```yaml
# A house renderer: Send(status int, mediaType string, body []byte)
- callRegex: ^Send$
  recvTypeRegex: ^example\.com/app/web\.\*Context$
  statusFromArg: true
  statusArgIndex: 0
  contentTypeFromArg: true
  contentTypeArgIndex: 1
  typeFromArg: true
  typeArgIndex: 2
  rawBody: true
```

### Path from the mount

`pathFromMount: true` marks a registration that takes no path of its own. The
route's path is the enclosing mount prefix. fiber v3's
`RouteChain("/events").Get(handler)` stores `/events` on the chain, and `Get`
takes only the handler.

The setting works only below that mount. A `pathFromMount` call reached with
no mount has no path, and the route is not documented at `/`. A verb reached
outside its `RouteChain` is not documented at the prefix around the chain
either: `api.RouteChain("/events").Get(list)` under `app.Group("/api")` is
`GET /api/events`, not `GET /api`.

### Join an empty mount path

`joinEmptyPath: true` joins a mount even when its path is empty. fiber v3
`RouteChain("")` still serves at the enclosing prefix, and at `/` on the
app. Leave the field off when an empty mount path should keep the prefix
already in hand, which is what `Group("")` does.

### Catch-all path of a prefix

`pathCatchAll: wildcard` names the parameter that stands for the rest of the path
when a call names only a prefix. On a route pattern it is appended to the path
(gin's `Static("/assets", dir)` serves `/assets/{filepath}`). On a mount pattern
it makes the mount a route of its own when a handler is registered on it with no
path: gorilla/mux's `r.PathPrefix("/files/").Handler(h)` is
`/files/{wildcard}`.

### Type from a type argument

`typeParam: T` on a parameter pattern takes the parameter's type from the call's
type argument. `T` is the name in the helper's declaration, so for
`func Query[T any](r *http.Request, key string) T` the call `Query[int](r, "page")`
is documented as an integer. Integers, floats and booleans are read, and any other
type stays a string.

```yaml
# example.com/lib: func Query[T any](r *http.Request, key string) T
- callRegex: ^Query$
  recvTypeRegex: ^example\.com/lib$
  paramIn: query
  paramArgIndex: 1
  typeParam: T
```

It works for a helper from another module. When the helper is in the module
APISpec analyses, the read inside it (`r.URL.Query().Get(key)`) is documented
first, and the parameter stays a string.

### Scoping a pattern to where the call is made

Every pattern above also accepts four filters, shared by all six pattern types:

| Field | Matches against |
|-------|-----------------|
| `callerPkgPatterns` | the package of the function containing the call |
| `callerRecvTypePatterns` | the type whose method contains the call |
| `calleePkgPatterns` | the package being called into |
| `calleeRecvTypePatterns` | the owner type of the call (the list form of `recvTypeRegex`) |

Each is a list of regexes; **any** entry admits the call, all four are ANDed with
each other, and an empty list constrains nothing. A function with no receiver is
addressed by its package, the same convention `recvTypeRegex` uses.

The caller side answers a question nothing else can: two packages may register
routes with the *identical* call, and only where the call is made separates them.

```yaml
framework:
  routePatterns:
    - callRegex: ^(?i)(Get|Post|Put|Delete)$
      recvTypeRegex: ^github\.com/go-chi/chi(/v\d)?\.\*?(Router|Mux)$
      methodFromCall: true
      pathFromArg: true
      handlerFromArg: true
      handlerArgIndex: 1
      # Document the public surface; the operator endpoints registered the same
      # way from internal/debugroutes stay out of the spec.
      callerPkgPatterns:
        - /internal/api$
```

These are **include** filters — there is no "everything except", because Go's
regexp engine has no negative lookahead. A pattern that must avoid one caller is
written by naming the callers it wants.

Because these patterns are numerous and framework-specific, the authoritative
reference is the in-repo default configs (`internal/spec/config_*.go`) and the
struct definitions with doc comments in `internal/spec/config.go`. The quickest
way to author a custom pattern is to dump the effective config with
`--output-config`, copy the closest built-in pattern into your own file, and edit
it there. Your entry is added ahead of the built-ins (see [How config is loaded
and merged](#how-config-is-loaded-and-merged)).

### Returned error sentinels

A handler that returns a framework's error *value*, as in
`return echo.ErrForbidden`, gets its response from the framework's error handler.
A sentinel is a package variable, not a call, so no response pattern can match
it. `errorSentinels` describes these values instead:

```yaml
framework:
  errorSentinels:
    - pkgRegex: ^github\.com/labstack/echo(/v\d+)?$        # required: the declaring package
      typeRegex: ^\*github\.com/labstack/echo(/v\d+)?\.HTTPError$
      nameRegex: ^Err(\w+)$     # first group is a status name: ErrNotFound → 404
      bodyFromValue: true       # body is the sentinel's own type...
      deref: true               # ...without the pointer
    - pkgRegex: ^github\.com/gofiber/fiber(/v\d+)?$
      typeRegex: ^\*github\.com/gofiber/fiber(/v\d+)?\.Error$
      nameRegex: ^Err(\w+)$
      bodyType: string          # or a fixed body type
      contentType: text/plain; charset=utf-8
```

Rules:

- **Status from the name.** The captured name is looked up as a `net/http`
  status name. A capture that already starts with `Status` is used as it is, so
  `ErrStatusRequestEntityTooLarge` resolves to 413.
- **No guessing.** A name that names no status, such as `ErrValidatorNotRegistered`,
  is skipped.
- **Scoped matching.** The package regex is required, so your application's own
  `ErrForbidden` is never claimed. The type regex keeps a plain `errors.New`
  sentinel in the same package out.
- **Handler returns only.** apispec reads only the handler's own `return`
  statements.
- **Existing statuses win.** If the route already documents a status, the
  sentinel doesn't replace it.

echo and fiber ship with these entries. Other supported frameworks have no
returned-sentinel convention.

### Connection upgrades

A handler that upgrades its connection to a WebSocket answers with
`101 Switching Protocols` and then speaks WebSocket, so it has no HTTP response
body to find. `upgradePatterns` names the calls that do the upgrade. When the
handler, or a helper it calls, makes one, the operation documents a bodyless
`101` and carries `x-websocket: true`:

```yaml
framework:
  upgradePatterns:
    - callRegex: ^Upgrade$
      recvTypeRegex: ^github\.com/gorilla/websocket\.\*?Upgrader$
    - callRegex: ^Accept$
      pkgRegex: ^github\.com/coder/websocket$
```

Rules:

- **Other responses stay.** A status the handler writes on another path, such
  as a `400` before it upgrades, is documented beside the `101`.
- **Calls only.** Holding a `websocket.Upgrader`, or declaring an upgrading
  helper the handler never calls, marks nothing.
- **Scoped matching.** Each entry needs `pkgRegex` or `recvTypeRegex`. An
  unscoped entry would claim every `Upgrade` method in your module, so it
  claims nothing.
- **`kind`** is `websocket`, the default and the only kind documented today. An
  entry naming another kind is ignored.

Every framework ships with entries for gorilla/websocket, coder/websocket,
nhooyr.io/websocket and gofiber's websocket middleware. Add one for a house
upgrader. An empty list, `upgradePatterns: []`, turns detection off, and the
UI keeps it empty through Save and Load. The messages exchanged over the socket
are not documented.

Two limits:

- **gofiber's `websocket.New` is found in the registration only.**
  `app.Get("/ws", websocket.New(fn))` is a WebSocket. A handler built into a
  variable first (`h := websocket.New(fn)` then `app.Get("/ws", h)`) is not
  found, and the route keeps the placeholder response.
- **The method still comes from the registration.** A handshake is always
  `GET`, but an upgrading handler registered without a verb
  (`http.HandleFunc("/ws", serveWs)`) is documented under the `POST` default,
  with `x-websocket: true`.

---

## Schema descriptions from Go doc comments

Doc comments on the types and struct fields your handlers exchange become the
`description` of the matching schema and property. This is on by default; turn it
off when internal comments should not reach a published spec:

```yaml
excludeTypeComments: true
```

```go
// Item is a catalogue item.
type Item struct {
	// ID is the unique identifier of the item.
	ID    string  `json:"id"`
	Price float64 `json:"price"` // trailing comments are collected too
}
```

```yaml
components:
  schemas:
    myapp_Item:
      type: object
      description: Item is a catalogue item.
      properties:
        id:
          type: string
          description: ID is the unique identifier of the item.
        price:
          type: number
          format: double
          description: trailing comments are collected too
```

Text is kept **verbatim**, including the leading identifier Go convention puts
there. A `json:"-"` field stays absent — a comment never resurrects a field the
encoder skips. Applies to every type kind: structs, interfaces, aliases and
named container types.

### Deprecation

A doc-comment paragraph that starts with `Deprecated: ` — Go's convention, the
one gopls and staticcheck read — marks the declaration deprecated: on a handler,
the operation gets `deprecated: true`; on a type, its component schema; on a
struct field, that property (beside its `$ref`, when it has one). An embedded
field that is published as one property — a tagged embed
(``Address `json:"shipping"` ``) or an embedded non-struct type — counts as a field; an
untagged struct embed is promoted, so its comment marks nothing. swaggo's
`@Deprecated` annotation in a handler comment does the same.

```go
// Coupon is a discount code.
//
// Deprecated: discounts are applied at checkout.
Coupon string `json:"coupon"`
```

The match is exact: the word in prose ("replaces the deprecated v1"), a
lowercase `deprecated:` or a `Deprecated:` mid-sentence marks nothing. The flag
is set even with `excludeTypeComments: true`: that option keeps comment *text*
out of the spec, and deprecation is part of the API contract, not prose.

---

## Entrypoints (CLI-dispatched services)

A function parked in a struct field and called back by a library has no call edge
from your code, so nothing reaches the routes it registers. `entrypointPatterns`
names those fields. Presets for urfave/cli, cobra and ffcli apply automatically
from your imports — you only need this for a **house dispatcher**:

```yaml
framework:
  entrypointPatterns:
    # "a function stored in Cmd.Handle is invoked by something outside this
    #  module — root it if nothing else reaches it"
    - fieldRegex: ^Handle$
      recvTypeRegex: ^example\.com/internal/cli\.Cmd$
```

The owner type is matched as metadata renders it (`example.com/internal/cli.Cmd`),
and nothing is needed from the owning package — which is why this works for types
declared in a third-party library that APISpec never analyses. Leaving the owner
unconstrained is treated as a misconfiguration rather than a wildcard, since it
would claim every same-named field in the project.

Only entrypoints that are otherwise unreachable *and* whose subtree actually
registers routes are rooted, so a CLI with 50 subcommands pays for the one that
serves HTTP. Run with `--verbose` to see what it did:

```text
Entrypoints: 53 declared, 1 rooted (0 already reachable, 52 register no routes)
```

---

## Automatic wrapper detection

Plenty of projects do not call the framework directly. They put their own router in front of it, and answer through their own context:

```go
func (r *Router) Get(pattern string, h ...any) { r.Methods("GET", pattern, h...) }
func (r *Router) Methods(methods, pattern string, h ...any) {
	r.chiRouter.Method(methods, r.getPattern(pattern), unwrap(h))     // the framework call is in HERE
}

func (c *Ctx) JSON(status int, body any) { c.Resp.WriteHeader(status); json.NewEncoder(c.Resp).Encode(body) }
func (c *Ctx) Bind(dst any) error       { return json.NewDecoder(c.Req.Body).Decode(dst) }
```

The framework's own patterns cannot see any of it: by the time the chi call happens, the path and handler are the wrapper's *parameters*, not literals. APISpec derives the patterns instead, from one fact — **a method of a project type that forwards its own parameters into a call APISpec already recognises**:

| written as | derived as |
|---|---|
| `Get(pattern, h...)` → `Methods("GET", …)` → chi | a route pattern, verb from the registration it makes: the call's name, its verb argument, or the `"GET "` in front of the path. The method's own name counts only when the registration states none |
| `Methods(verb, pattern, h...)` | a route pattern, verb from the argument (`GET,POST` registers both) |
| `Group(prefix, func(){…})` | a mount pattern — the prefix applies to everything inside |
| `Ctx.JSON(status, body)` | a response pattern, status and body merged from the two calls it makes |
| `Ctx.Bind(dst)` | a request-body pattern |
| `Ctx.Query(name)` | a parameter pattern, location taken from what it reads |

Derivation is transitive (verb methods → one registrar → the framework, and a context that encodes through the project's own json package), and it follows a value through a call, an index or a chain of assignments — so a router that unwraps a variadic `...any` resolves like one that forwards directly.

What it deliberately does **not** do is guess:

- a method that names its route with literals (`func (s *Server) routes() { r.Get("/users", h) }`) is a registration, not a way of registering, and derives nothing;
- a plain function is skipped — there is no type to scope a pattern to;
- a dependency's method is skipped — describing it would not document your project;
- a method that registers more than one route (two paths, two verbs, a route beside a mount, a call to another function that registers) is not reduced to one of them: it is left unapplied, and each registration is documented where it is written;
- a verb chosen at run time is not derived, so the route gets what a plain function making the same call would get;
- a derivation that cannot resolve every role it needs is **reported but not applied**, because a pattern missing its path produces routes at the wrong path.

Everything derived is listed with `--verbose` and lands in `--output-config`, so it can be reviewed, pinned into a config file, or corrected:

```text
Router wrappers: example.com/app.*Router [Delete Get Post Put] route via example.com/app.Methods (applied);
                 example.com/app.*Router [Group] mount via prefix held by example.com/app.*Router (applied);
                 example.com/app.*Ctx [JSON] response via net/http.WriteHeader (applied);
                 example.com/app.*Combo [Get] route via example.com/app.Get (incomplete, not applied)
```

---

## Request body source disambiguation

Generic decoders like `json.Decode`, `json.Unmarshal`, and `render.DecodeJSON` are used both for request bodies *and* for unrelated decoding (config files, internal payloads). The `requestContext` block tells APISpec which receivers represent a request context and which method names yield the body. A decoder call is classified as a request-body decoder only when its source argument can be traced — through selectors, idents, assignments, and parameter boundaries — back to a body accessor on a request-context root.

```yaml
framework:
  requestContext:
    typeRegexes:
      - ^net/http\.\*Request$
      - ^github\.com/gin-gonic/gin\.\*Context$
    bodyAccessors:
      - ^Body$
      - ^GetRawData$
```

When omitted, APISpec falls back to its prior receiver-only matching, so existing configs keep working unchanged.

---

## See also

- [README](../README.md) — quick start and what APISpec does without any config
- [`CAPABILITIES.md`](CAPABILITIES.md) — which code shapes are resolved
- [`LIMITATIONS.md`](LIMITATIONS.md) — which are not, and what to do about it
- [`TYPE_MODEL.md`](TYPE_MODEL.md) — how Go types become OpenAPI schemas
- [`AUTH_DETECTION_DESIGN.md`](AUTH_DETECTION_DESIGN.md) — security detection model
- [`INTERFACE_RESOLUTION.md`](INTERFACE_RESOLUTION.md) — interface/return resolution
