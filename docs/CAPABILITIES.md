# What APISpec understands

The detailed capability reference: which Go and routing shapes APISpec resolves,
with worked examples. For the short version see the
[README](../README.md#framework-support); for the shapes that do **not** resolve, see
[LIMITATIONS.md](LIMITATIONS.md).

APISpec aims for practical coverage of real-world Go services — no annotations,
no code changes, everything read from the AST, `go/types` and the call graph.

## Contents

- [Routing & handlers](#routing--handlers)
- [Requests](#requests)
- [Responses](#responses)
- [Types & schemas](#types--schemas)
- [Auth](#auth)
- [Mixed / multi-framework projects](#mixed--multi-framework-projects)
- [Examples](#examples)

## Routing & handlers

- Route groups, sub-routers, mounts and prefixes, including dependency-injected groups.
- A group variable used for more than one group — with `g := r.Group("/v1")` and later `g = r.Group("/v2")`, each route gets the prefix and middleware of the group `g` held where the route is written. A group declared with `var g = r.Group("/v1")` is read the same way. When an `if` may have changed it, the route is documented under each group it can be on. A copy of a router or group that an `if` replaces (`g := pub; if on { g = pub.Group("/priv") }`) is documented on both paths, unless `pub` was itself reassigned before the copy. That holds for a group that a function takes as a parameter, too.
- A router or group that is handed on: kept in a struct field, a slice or a package variable, copied, made or returned by a helper, or used in the callback of another one. The route gets the prefix and the middleware of the router it is on. chi's `With` is read in each of these places.
- A base path from the configuration (`r.Group(cfg.BasePath)`) — documented with the default the program gives it, or as a named parameter (`/{BasePath}/users`) when it has none.
- A route table written in the code — `for _, rt := range routes { r.Handle(rt.Method, rt.Path, rt.Handler) }` gives one operation for each entry.
- A route that the code registers in a way that is not read is reported with its position, and `--strict` fails.
- A router or group chained in one statement and kept in a variable — `v1 := r.Group("/api").Group("/v1")` in gin, echo and fiber, `r.PathPrefix("/api").Subrouter().PathPrefix("/v1").Subrouter()` in gorilla/mux — keeps every prefix.
- Routes registered through a function held in a local variable — `users := func(g *gin.RouterGroup) { … }`, then `users(r.Group("/v1"))`, or `handle := func(pattern string, h http.HandlerFunc) { mux.HandleFunc(pattern, h) }` called once per route — also when an `if` or a `switch` puts one of two functions in the variable: then the routes of both are documented.
- Several routes in one statement (`r.GET("/x", get).DELETE("/y", del)`) in gin and fiber, each with its own content, however long the chain is.
- A handler on a gorilla/mux path prefix — `r.PathPrefix("/files/").Handler(h)` is `/files/{wildcard}`, with the rest of the path as a required parameter.
- Function literals (anonymous handlers) and handler factories — a route registered as a *call* that returns the framework's handler type (`g.POST("/users", h.Create())`), including when dispatched through an interface implemented in another package. The factory may return a function literal, or an existing function or method by name (`return h.create`).
- **House routers and house contexts, detected automatically** — a project that puts its own type in front of the framework is documented with no configuration. See [Automatic wrapper detection](CONFIGURATION.md#automatic-wrapper-detection).
- Go 1.22 `net/http.ServeMux` method-aware routing — `mux.HandleFunc("GET /users/{id}", …)` splits into method + path, `{id}` wildcards become path parameters, and ServeMux-only syntax (`{path...}`, `{$}`) is normalised to OpenAPI templating.
- Verb-as-argument and every-verb registrations — gin `Handle(method, path, h…)`, echo `Add(method, path, h)`, fiber `Add(method, path, h…)` and httprouter `Handle`/`Handler`/`HandlerFunc(method, path, h)` read the verb from the argument (a literal, a constant, or a helper's parameter, per call site); gin/echo `Any` and fiber `All` document the handler-name verb or the default, and split per verb when the handler branches on the request method — gin's `c.Request.Method` or echo's `c.Request().Method` (fiber's `c.Method()` is not recognised yet, so a fiber `All` handler keeps one verb). Per-route middleware on these registrations carries its auth requirement like on the verb helpers. A verb no OpenAPI path item can hold (WebDAV's `PROPFIND`) named in the call itself documents no operation rather than a guessed one.
- Echo v5 — handlers take `*echo.Context` (a struct; v4's is an interface), `c.Response()` is a plain `http.ResponseWriter`, and the errors `echo.ErrForbidden` and friends are private values that carry only a status. All of that is read: routes, groups and group middleware, `c.Bind`, `c.JSON` and the other renderers, `c.QueryParamOr("page", "1")` and the other methods with a default, writes through `c.Response()`, `echo.BindBody(c, &v)`, `echo.BindQueryParams(c, &q)`, `echo.BindPathValues`, `echo.BindHeaders`, and the generic `echo.PathParam[T]`, `QueryParam[T]` and `FormValue[T]` helpers with their `Or` and plural forms (typed by an integer, float or boolean type argument, and as strings for any other; the default literal of `PathParamOr`, `QueryParamOr` and `FormValueOr` becomes the schema's `default`, the list given to a plural form doesn't). A returned `echo.ErrNotFound` documents a 404 with `{"message": string}`. `middleware.KeyAuth` and `BasicAuth` from v5's own middleware package are detected like v4's. Not covered: see [LIMITATIONS.md](LIMITATIONS.md#what-apispec-cannot-see).
- Fiber v3 — handlers take the interface `fiber.Ctx` (v2's is `*fiber.Ctx`), and the context has `c.Req()` and `c.Res()` halves. All of that is read: routes, groups, `Route`, sub-apps mounted with `Use(prefix, subApp)`, `Add` with a verb list and `All`, `c.Bind().Body/JSON/All` for the body, `c.Bind().Query/URI/Header/Cookie/Form/All` for parameters (an untagged field is read under its Go name, except through `All`), the package functions `fiber.Params[T]`, `fiber.Query[T]` and `fiber.GetReqHeader[T]`, the methods that take a default (`c.Query("page", "1")` documents the schema's `default`), `c.NoContent()`, `c.Redirect().To(...)`, `c.Error(...)`, `c.MsgPack` and `c.CBOR`, the keyauth and basicauth middleware on a group, and the websocket contrib's upgrade. Generic helpers are typed by an integer, float or boolean type argument (`fiber.Query[int]`), and as strings for any other. `RouteChain("/events").Get(list).Post(create)` is read. Not covered: see [LIMITATIONS.md](LIMITATIONS.md#what-apispec-cannot-see).
- Static-file routes — gin `Static`/`StaticFS`/`StaticFile`/`StaticFileFS`, echo `Static`/`StaticFS`/`File`/`FileFS` and httprouter `ServeFiles` are `GET` operations with a binary body and a 404. A directory form ends in a required `{filepath}` path parameter, a single-file form takes none, and group prefixes and group auth apply. Other routers' file servers are not recognised yet; see [LIMITATIONS.md](LIMITATIONS.md#what-apispec-cannot-see).
- Method dispatch in the handler — one handler registered without a verb that branches on `r.Method` is split into one operation per HTTP method, each with its own request body, responses and operationId (two verbs that answer with the same status share its schema; see [LIMITATIONS.md](LIMITATIONS.md#what-apispec-cannot-see)). Every handler shape splits: a plain function, a closure written at the registration site, and a method (pointer or value receiver, in any package). A body written a call deeper (`case http.MethodGet: h.Get(w, r)`) is attributed to the arm that reached it, and a registration that named its verb stays one operation, scoped to the matching arm.
- **CLI-dispatched services** — routing code hanging off a command library's callback (`&cli.Command{Action: runWeb}`, `&cobra.Command{RunE: runServe}`) has no call edge from your code. APISpec treats those fields as entrypoints and documents everything below them. Presets ship for urfave/cli v1/v2/v3, spf13/cobra and peterbourgon/ff; a house dispatcher declares its own via [`entrypointPatterns`](CONFIGURATION.md#entrypoints-cli-dispatched-services).
- Route registration behind a func-typed struct field invoked in-module — package-level command vars, cross-package function values, method values and inline closures.

## Requests

- Request bodies from `json.Decode`/`Unmarshal`, framework binders, and custom wrapper helpers (`util.ReadRequest(c, &dto)` → `ctx.Bind(dto)`), traced through the wrapper's parameters.
- Form and file-upload bodies — a file part or an explicit `ParseMultipartForm` makes it `multipart/form-data` with the file as `string`/`binary`; plain form values alone stay `application/x-www-form-urlencoded`. Form reads on `GET` are documented as query parameters instead.
- Parameters in path, query, header, cookie and form position, typed by the `strconv` parse the handler insists on: `strconv.Atoi(c.Param("id"))` with a 400 on failure makes `id` an `integer`.
- Headers a proxy sets — `X-Forwarded-For`, `-Host`, `-Proto`, `-Protocol`, `-Ssl`, `-Port`, `X-Real-IP`, `X-Url-Scheme`, `Front-End-Https`, `Forwarded` and `Via` — are read but not documented as request parameters, since an API client never sends them. The list is `framework.ignoredHeaders`: names are compared without case, you can add your own or empty it to document every header (see [Ignored request headers](CONFIGURATION.md#ignored-request-headers)). Only request header parameters are affected, not response headers or security schemes.
- Which decoder calls count as request bodies is configurable — see [Request body source disambiguation](CONFIGURATION.md#request-body-source-disambiguation).

## Responses

- Conditional status codes — when a status variable is reassigned across branches with distinct HTTP codes, one response per status is emitted, sharing the body schema.
- Your own `http.ResponseWriter` type — a struct that embeds the writer (`rw := &recorder{ResponseWriter: w}`) is followed, so a body written through it lands on the status sent through it.
- `HEAD` operations document their statuses and headers without a body.
- Wrapper/envelope specialisation — when a payload flows through a shared helper whose field is `interface{}`/`any`, the concrete per-route type is recovered from the call site and emitted as an `allOf` of the base envelope plus a `data` override.
- Map-literal envelopes — a response written as a map composite literal with constant string keys is documented as an object with those `properties`, each value resolved to its own type instead of collapsing to `additionalProperties`.
- Interface-typed bodies resolved to the concrete type statically assigned, returned, or bound at the call site — including embedded-interface handler dispatch. When several concrete types are possible on different branches the interface is kept rather than guessed.
- Declared media types — a `Content-Type` the handler sets before the reply is the body's media type, also for the helpers that set their own only when none is set: gin's `c.String`, `c.XML`, `c.YAML`, `c.HTML` and `c.ProtoBuf`, echo's `c.String`, `c.XML` and `c.HTML`, and fiber's `c.SendString`. `c.Header("Content-Type", "text/csv")` followed by `c.String(200, rows)` is documented as `text/csv`, not `text/plain`. fiber's `c.Type("csv")` and fasthttp's `SetContentType` count as declarations too. When the only declaration takes its value at run time (`c.Header("Content-Type", c.Query("type"))`), the response is documented without a media type rather than with a guessed `text/plain`. From v0.5.18.
- Streamed fiber bodies — `SetBodyStream` and `SetBodyStreamWriter` document the status the handler sets before the stream, or `200` when it sets none, with the `Content-Type` it declares, before or after the call, or `text/plain` when it declares none. From v0.5.18.
- Server-Sent Events — gin's `c.SSEvent` (directly, inside a `c.Stream` closure, or in a helper the handler calls) and any handler that declares `Content-Type: text/event-stream` and writes the frames (net/http, chi, mux, echo's `c.Response()`, fiber's `c.Set` with `SetBodyStreamWriter`) are documented as a `text/event-stream` response of `type: string`. The status is the one written ahead of the stream, else 200. The event data's type is not documented as a schema.
- Response headers — `w.Header().Set("Location", …)`, gin's `c.Header`, echo's `c.Response().Header().Set`, fiber's `c.Set` — documented under `responses.<status>.headers` on every response the write always precedes: a header set ahead of a branch is on each status the branch can send, one set on an error arm only on that status. A constant value becomes the `example`. The calls are the same `responseContext.contentTypeWrites` a Content-Type declaration is read from, so a house setter added there documents its headers too. Not documented: a header name decided at runtime, `Content-Type` (it is the media type), a header set on an outbound request, one set after the status was written, and one a helper sets on only some of its paths.

## Types & schemas

- Import and type aliases, resolved to underlying primitives.
- Enum resolution from constants, `enum` tags, or `oneof` validator tags — attributed per declared type, never borrowed between two types sharing an underlying type.
- Assignment & alias tracking: `:=`, `=`, multi-assign, tuple returns, alias chains, latest-wins shadowing. Registration **paths** are read through the same tracking (`p := "/users"`, an alias chain, a variable prefix with a literal tail), through a type conversion (`r.Mount(string(prefix), sub)`), and — for a prefix a helper takes as a parameter — from the helper's call sites. Always subject to agreement: two branches assigning different paths, or two callers passing different prefixes, is reported as unresolvable rather than documented at one of them. A write that the registration cannot reach — below it in straight-line code — does not count against that agreement, while one below it *inside a loop* does, since a later iteration carries it back.
- Composite literals, maps, slices, fixed-size and variable-length arrays (`[16]byte`, `[5]int`, `[...]int`), pointers and automatic dereferencing, selectors and nested field access.
- Maps are objects whose `additionalProperties` is the value's schema, whatever the key, as long as `encoding/json` can write it: a string, an integer, a type named after one of them, or a type with `MarshalText`. `map[int]Item` and `map[string]Item` get the same schema (non-string keys from v0.5.18). A map with a key it cannot write (`map[float64]string`) stays a bare object.
- A struct that gets `MarshalJSON` or `MarshalText` from an embedded type is documented as what it writes: `struct{ time.Time }` is a `date-time` string, not an object.
- Struct fields, embedded fields, and tag-based metadata (`json`, `xml`, `form`, `validate`, …).
- Inline (anonymous) struct types as request/response bodies and as nested fields — captured structurally from `go/types`, so the inline schema shows real properties and resolves named field types to `$ref`s.
- Generics on functions and parametric types — `Page[User]` and `Page[Product]` get distinct schemas, and written, multi-parameter, nested and compiler-*inferred* instantiations of a type all resolve. A generic handler factory is read with its type arguments written (`handle[Item, User](create)`) or inferred, and an envelope it writes (`Env[T]{Data: v}`) is documented for each type when the factory is called where the route is registered. A generic helper that hands its parameter to another generic function (`env[T]` calling `respond(w, Env[T]{Data: v})`) is read for requests, parameters and responses.
- Function-local named types used as bodies, emitted as real component schemas rather than dangling `$ref`s.
- External package types resolved to underlying primitives, with `externalTypes` for custom overrides. Well-known types (`uuid.UUID`, `decimal.Decimal`, `json.RawMessage` and others) are recognised by their full import path, so another package's `uuid.UUID` is documented as the type it is (from v0.5.18). For a fork that is written the same way on the wire, add a `typeMapping` entry.
- `go-playground/validator` tags mapped to OpenAPI constraints, routed by field type (`min` on a string → `minLength`, on a number → `minimum`, on a slice → `minItems`), with `dive` applying post-`dive` rules to elements and map values. A limit of zero is written like any other (`min=0` gives `minimum: 0`).
- Go doc comments on handlers → operation `summary`/`description`; on types and fields → schema and property `description`.
- `Deprecated:` doc paragraphs (and swaggo `@Deprecated`) → `deprecated: true` on the operation, component schema or property.
- CGO packages can be skipped to avoid build errors.

## Auth

Authentication and security detection is framework-agnostic and config-driven —
see [Security & authentication detection](#security--authentication-detection).
Protected routes get a per-operation `security` requirement and the scheme is
registered under `components.securitySchemes`; explicitly-public routes render
`security: []`. The credential itself is documented **once**: a header parameter
is dropped when a scheme on that operation consumes that header, so the
middleware's `Authorization` read does not also become an argument the client is
told to supply. A header the handler reads for its own purposes — or one on an
operation whose apiKey travels in a query parameter — is kept. An **apiKey** scheme is shaped from the middleware's own
configuration — echo's `KeyAuthConfig.KeyLookup` and fiber's
`keyauth.Config.KeyLookup` — so `"query:api_key"` is documented as
`in: query, name: api_key` rather than the library's default header. Two groups
configured differently become two schemes, and two key middlewares on one scope
become two required credentials in the same requirement. A lookup built at
runtime keeps the default and says so on stderr, as does a scheme you defined
yourself that the code contradicts — your definition is kept.

## Mixed / multi-framework projects

One binary often serves more than one routing surface — a framework API next to
plain `net/http` ops endpoints, a gin API beside a gorilla/mux admin router, or
a half-migrated codebase. APISpec handles this automatically:

- **All recognised frameworks are detected** (import scan), not just the first
  one. The first-seen framework is the *primary* — its defaults and info apply.
- **Every additional framework's patterns are merged in**, restricted to its
  receiver-scoped patterns, so each framework's registrations are documented.
- **The stdlib `net/http` surface is always layered underneath** — it never
  appears in `go.mod`, so it can't be "detected" as a second framework; instead
  a receiver-scoped subset of its config is always merged.

Receiver scoping is what makes the merge safe: a pattern like *`Handle` on
`*mux.Router`* can never claim another framework's calls, so it is inert unless
that framework is actually routing. Unscoped patterns are *not* merged from
secondaries, because gin's `Handle(method, path, h)` and mux's `Handle(path, h)`
would each misparse the other's calls.

| Scenario | Supported? |
|---|---|
| Framework API + plain `net/http` ServeMux endpoints in one binary | ✅ both documented |
| Two frameworks side by side (e.g. gin API + mux admin router) | ✅ both documented, correct verbs |
| Raw `*http.Request` reads (headers, query, `PathValue`) inside framework handlers | ✅ documented as parameters |
| A framework router **mounted under** a `net/http` mux (`root.Handle("/api/", http.StripPrefix("/api", chiRouter))`) | ✅ the mount prefix composes across the boundary (`/api/users`), also when a function returns `chiRouter` as an `http.Handler`, with middleware around it |
| Mounts wired through a *secondary* framework's own `Mount`-style calls | ✅ those patterns are receiver-scoped in their home configs, so they survive the merge |
| Which framework is *primary* changing the output (it is decided by file-walk order) | ✅ it doesn't — every framework keeps its own patterns and type mappings whichever one leads, pinned by a rename-invariance test that compares the two specs in full |
| A user-supplied `--config` | framework **patterns** are never auto-augmented — what you write is what matches. Library *presets* still apply on top (auth-scheme mappings by import, and CLI entrypoint fields) |

## Examples

Each block below is a code shape APISpec resolves, with the Go it reads and the
OpenAPI it emits.

<details>
<summary><strong>Type alias and enum resolution</strong></summary>

```go
type AllowedUserType string

const (
    UserTypeAdmin    AllowedUserType = "admin"
    UserTypeCustomer AllowedUserType = "user"
)

type Permission struct {
    AllowedUserTypes []domain.AllowedUserType // → []string in the schema
}

type UserID *int64
type User struct {
    ID UserID // → integer / int64
}
```

A field's enum is built from the constants declared with **that** type. Two types sharing an underlying type (`type Status string` and `type Band string`) are different types, so one never lends its values to the other — and where the values genuinely cannot be attributed to one type, no enum is emitted rather than a guess.

</details>

<details>
<summary><strong>Numeric formats</strong></summary>

Every number names its width, so a client generator does not default an
`int64` ID to a 32-bit int:

| Go kind | Schema |
|---|---|
| `int`, `int64`, `uint32` | `integer`, `format: int64` |
| `uint`, `uint64` | `integer`, `format: uint64` |
| `int8`, `int16`, `int32`, `rune`, `uint8`, `uint16`, `byte` | `integer`, `format: int32` |
| `float64` | `number`, `format: double` |
| `float32` | `number`, `format: float` |

`int` and `uint` are 64-bit on every realistic server target. `uint` and
`uint64` reach 2^64-1, past `int64`, so they carry the registered `uint64`
format instead of a signed one; `uint32` does not fit in `int32` but does fit
in `int64`. Every unsigned number also carries `minimum: 0` (from v0.5.18). The same schema appears for a field, a pointer, a slice
element, a map value, a top-level body and a named type (`type UserID int64`).
`[]byte` stays `string`, `format: byte`, as `encoding/json` encodes it. A
`typeMapping` entry for the kind wins over this table, and a route constraint
such as fiber's `:id<int>` never adds a numeric format and drops one only when
it changes the parameter's type (a Go-typed `int64` param keeps
`format: int64`). `:id<uuid>` still states `format: uuid`.

A field tagged `json:",string"` is a `string`, not a number: `encoding/json`
sends it quoted. The option reaches an integer, float, boolean or string field,
or a pointer to one, as it does in the encoder.

</details>

<details>
<summary><strong>Array support</strong></summary>

```go
type User struct {
    ID     [16]byte   // string, format: byte, maxLength: 16
    Scores [5]int     // array, minItems/maxItems: 5
    Tags   [10]string // array, minItems/maxItems: 10
}

type Config struct {
    Values [...]int   // array, no size constraint
}
```

</details>

<details>
<summary><strong>Validator tag support</strong></summary>

| Validator tag        | OpenAPI mapping                       |
|----------------------|---------------------------------------|
| `required`           | `required: true`                      |
| `omitempty`          | `required: false`                     |
| `min=N`              | `minimum: N`                          |
| `max=N`              | `maximum: N`                          |
| `len=N`              | `minLength: N, maxLength: N`          |
| `min`, `max`, `len`, `gte`, `lte` on a list | `minItems`, `maxItems`  |
| `min`, `max`, `len`, `gte`, `lte` on a map  | `minProperties`, `maxProperties` |
| `email`              | `format: email`                       |
| `url`                | `format: uri`                         |
| `uuid`               | `format: uuid`                        |
| `oneof=a b`          | `enum: [a, b]`                        |
| `alphanum`           | `pattern: "^[a-zA-Z0-9]+$"`           |
| `alpha`              | `pattern: "^[a-zA-Z]+$"`              |
| `numeric`            | `pattern: "^[0-9]+$"`                 |
| `containsany=chars`  | `pattern: ".*[chars].*"`              |
| `e164`               | `pattern: "^\\+[1-9]\\d{1,14}$"`      |
| `dive`               | rules after it apply to the **elements** (`items.*`, or `additionalProperties.*` on a map) |
| `keys … endkeys`     | not mapped: these rules are about the map's keys |

```go
type Order struct {
    Items  []string          `json:"items" validate:"gte=1,lte=20"`
    Labels map[string]string `json:"labels" validate:"max=5,dive,max=40"`
}
```

```yaml
items:
  type: array
  items:
    type: string
  minItems: 1
  maxItems: 20
labels:
  type: object
  additionalProperties:
    type: string
    maxLength: 40
  maxProperties: 5
```

A limit on a field of a named list or map (`type Names []string`, then
`Names Names` with `validate:"max=5"`) belongs to that field: it is written beside
`allOf: [$ref]`, and the shared `Names` component keeps no limit. Rules after `dive` do the
same for elements of a named type (`[]Names`). Limits on maps,
`gte`/`lte` on lists, and limits on named types are documented from v0.5.18.

Struct-level (cross-field) rules on a blank marker field (`` _ struct{} `validate:"gtefield=Min"` ``) surface as a schema `description` note.

</details>

<details>
<summary><strong>Go 1.22 <code>net/http.ServeMux</code> method-aware routing</strong></summary>

```go
mux := http.NewServeMux()
mux.HandleFunc("GET /users/{id}", getUser) // method + wildcard
mux.HandleFunc("POST /users", createUser)

func getUser(w http.ResponseWriter, r *http.Request) {
    id := r.PathValue("id") // → path parameter "id"
    // ...
}
```

`GET /users/{id}` becomes a `GET` operation on `/users/{id}` with an `id` path
parameter, and `POST /users` becomes a `POST` with its request body inferred as
usual. ServeMux-only syntax is normalised: trailing wildcards `{path...}`
collapse to `{path}` and the `{$}` end-of-path anchor is dropped.

</details>

<details>
<summary><strong>Inline anonymous struct request / response bodies</strong></summary>

```go
func createOrder(w http.ResponseWriter, r *http.Request) {
    var req struct {
        Items []itemReq `json:"items"`
    }
    if err := render.DecodeJSON(r.Body, &req); err != nil {
        http.Error(w, "invalid JSON", http.StatusBadRequest)
        return
    }
    // ...
}
```

APISpec captures the local `struct{...}` type structurally from `go/types`,
emits an inline `object` schema on the `requestBody`, and promotes named field
types (`itemReq` here) to their own components with `$ref`. Nested anonymous
structs stay inlined.

</details>

<details>
<summary><strong>Wrapper / envelope response specialisation</strong></summary>

Many services wrap every response in a shared envelope whose payload field is
`interface{}` — so the concrete type is only knowable at the call site:

```go
type Envelope struct {
    Message string      `json:"message"`
    Data    interface{} `json:"data"`
    Code    int         `json:"code"`
}

func RespondWithSuccess(w http.ResponseWriter, message string, data interface{}, code int) {
    _ = json.NewEncoder(w).Encode(NewEnvelope(message, data, code))
}

func listOrders(w http.ResponseWriter, r *http.Request) {
    common.RespondWithSuccess(w, "ok", orders.Order{...}, http.StatusOK)
}
```

APISpec follows the assignment + constructor + parameter chain to recover the
caller-site payload type, then composes a per-route schema:

```yaml
allOf:
  - $ref: '#/components/schemas/Envelope'   # base wrapper (message, code, …)
  - type: object
    properties:
      data:
        $ref: '#/components/schemas/Order'   # recovered per-route payload
```

Only genuinely generic fields (`interface{}`/`any`) are overridden; concrete
fields like `message`/`code` keep rendering from the base schema. The recovered
payload type is always registered as a component, so the `data` `$ref` never
dangles.

</details>

<!-- markdownlint-disable MD033 -->
<a id="security--authentication-detection"></a>
<!-- markdownlint-enable MD033 -->

<details>
<summary><strong>Security / authentication detection</strong></summary>

APISpec detects auth middleware and marks the routes it protects, framework-agnostically. Detection has two halves, both config-driven:

- **Scope** (`framework.securityPatterns`) — recognises *how* middleware is applied and how far it reaches: `router` (chi/echo/gin/mux `Use`), `subtree` (group/route closures), `route` (chi `r.With(mw).Get(...)`, per-route middleware args), and `wrapper` (a handler wrapped by an auth function, in `net/http`, gorilla/mux and httprouter).
- **Identity → scheme** (`securityMappings`) — resolves *which middleware* to one or more OpenAPI security requirements, by function name, package, and/or receiver type.

```go
r := chi.NewRouter()
r.Get("/health", health)              // open

r.Group(func(r chi.Router) {
    r.Use(jwtauth.Verifier(tokenAuth)) // subtree-wide auth
    r.Get("/me", me)                   // → security: [{ bearerAuth: [] }]
})

r.With(authMiddleware).Get("/admin", admin) // per-route chain → protected
```

Common JWT/auth libraries are recognised with **zero config** via an import detector (echo-jwt, appleboy/gin-jwt, gofiber/contrib/jwt, golang-jwt validation calls, and more). A route is documented as public (`security: []`) when it sits behind a middleware you map with `public: true` in `securityMappings` (see below). No middleware is marked public by default, but an operation where no auth was found (no mapped middleware, no document-level `security`) carries no `security`, which the document reads as public. A runtime `Skipper` predicate on an auth middleware (echo-jwt's `Config.Skipper`, for one) is not evaluated: the routes it skips keep the security of the routes around them.

**Middleware kept in a local variable** is read as what the variable holds where the route is registered, also inside a nested function such as chi's `Route` and `Group` callbacks or fiber's `Route` (from v0.5.18):

```go
login := jwtAuth
r.Get("/status", status)               // open
r.Route("/orders", func(r chi.Router) {
    r.Use(login)
    r.Post("/", createOrder)           // → security: [{ bearerAuth: [] }]
})
```

When the variable may hold middleware with different security at the route, for example after an `if`, the operation gets no `security` and the variable is listed with the unresolved middleware. If every value it may hold documents the same security, that security is kept. Middleware kept in a struct field, a package variable, a list or a map, or received as a function parameter, is read the same way. [Two forms are not read](LIMITATIONS.md#what-apispec-does-not-state), without a report, so check the routes you expect to be protected.

Your own middleware is recognised when it calls one of those libraries, or when **its own code says what it needs**: it reads a credential, and answers 401 to every request without it.

```go
func requireKey(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if r.Header.Get("X-API-Key") != key {
            http.Error(w, "unauthorized", http.StatusUnauthorized)
            return
        }
        next.ServeHTTP(w, r)
    })
}
// → securitySchemes: apiKeyAuth: { type: apiKey, in: header, name: X-API-Key }
```

- **What is read**: `r.BasicAuth()` (`http`, `basic`), an `Authorization` header that the code checks for `Bearer ` or `Basic `, and a header, query value or cookie with a constant name (`apiKey`). The same on every framework, through its own calls (`c.GetHeader`, `c.Cookies`, …).
- **Two places** (`token` from a header, or else from the query) become alternatives: `security: [{ a: [] }, { b: [] }]`. Two checks one after the other are both required.
- **A helper that reads it** is followed, in another package too: `user, err := authenticate(r)`.
- **A scheme you defined** in `securitySchemes` for the same credential is used under your name. An entry in `securityMappings` always wins, `skip: true` included.
- **Nothing is documented** when a request can get past without the credential: a skipped path, a switch in the configuration, an optional token, a fallback value.

Any other middleware needs an entry in `securityMappings`. When APISpec sees that an unmapped one reads a credential or answers 401, it **warns and lists** it (without any `securityMappings` in the project, only `--strict` reports it), and `apispecui` shows the same list with a picker to assign a scheme. It does not notice every one: a function wrapped around a handler passes without a warning ([which ones](LIMITATIONS.md#what-apispec-does-not-state)). So map the auth middleware you know you have:

```yaml
securityMappings:
  - functionNameRegex: ^authMiddleware$
    recvTypeRegex: Handler           # optional: method-value middleware
    schemes:
      - { bearerAuth: [] }           # entries here are ANDed
  # An apiKey middleware that carries WHERE the key travels in its own config:
  # the scheme's in/name are read from that field rather than assumed.
  - functionNameRegex: ^KeyAuthWithConfig$
    pkgRegex: ^example\.com/auth$
    schemes:
      - { apiKeyAuth: [] }
    lookupField: KeyLookup           # "<header|query|cookie>:<name>"
    lookupArgIndex: 0                # default: the first argument
  # OR alternatives (any one satisfies):
  - functionNameRegex: ^New$
    pkgRegex: github\.com/golang-jwt/.*
    schemesAnyOf:
      - [ { bearerAuth: [] } ]
      - [ { apiKeyAuth: [] } ]
  # Mark a middleware as making routes explicitly public:
  - functionNameRegex: ^AllowPublic$
    public: true
  # Mark a middleware as known non-auth so it's not reported as unresolved
  # (logging, CORS, recovery, request-id, …). Mutually exclusive with
  # schemes, schemesAnyOf, and public:
  - functionNameRegex: ^(Logger|Recoverer|RequestID)$
    pkgRegex: github\.com/go-chi/chi/v5/middleware
    skip: true
```

Well-known non-auth middleware from the major frameworks' own middleware packages (chi, echo, gin/gin-contrib, fiber, gorilla/handlers) is **skipped automatically** by import-gated presets, so the unresolved list stays focused on middleware that's genuinely yours to map. In `apispecui`, each item in the unresolved list also has a one-click **Skip** button.

</details>

