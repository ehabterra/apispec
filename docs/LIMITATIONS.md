# Limits and fit

Where APISpec is the right tool, where it needs a second pair of eyes, and
where it is the wrong tool. The capability side of the same story is
[CAPABILITIES.md](CAPABILITIES.md).

APISpec reads your code; it never runs it. Everything below follows from that
one fact: a route your compiler can see, APISpec can usually see too — a route
that only exists once a value is computed at runtime, it cannot.

## Is APISpec the right tool for the job?

"Production-ready" isn't one question here, because a generated spec gets used
for several different jobs and APISpec is not equally good at all of them.

| Job | Fit | Why |
|-----|-----|-----|
| **An internal type source** — generate clients/types for your own frontend, mobile app or services | ✅ **Yes** | Route, method, request-type and response-type inference is driven by the compiler's own type information. Where it is imperfect it is usually *loose* (a wider type, a superset of statuses) rather than *wrong*. |
| **A drift check in CI** — fail the build when the spec and the code disagree | ✅ **Yes** | Output is deterministic: an unchanged project regenerates byte-identically, so a diff is signal rather than noise. |
| **Documentation for humans** — an always-current reference for an existing service | ✅ **Yes**, with `naming:` set | The default operationIds and schema names are fully-qualified Go symbols; set [`naming`](CONFIGURATION.md#naming) for readable ones. |
| **A published contract** — partner integrations, third-party SDKs, contract testing | ⚠️ **Not without review** | The error contract, field optionality and some media types are under-stated (see [What APISpec does not state](#what-apispec-does-not-state)). Treat the output as a draft to curate, not as the contract. |
| **A spec-first workflow** — the spec is the source of truth and the code follows | ❌ **Wrong tool** | APISpec derives the spec *from* the code. If you want the spec to lead, use a spec-first generator (oapi-codegen, ogen) — APISpec can still document the server it produces. |
| **A non-Go service, or Go without static routing** | ❌ **Wrong tool** | Routes assembled from runtime tables or config files are not documented. They are reported, except under a known prefix, where a loop over a table leaves one operation such as `/api/{Pattern}` and no report ([#1085](https://github.com/ehabterra/apispec/issues/1085)). |

**Run it unattended?** Only behind a check. By default APISpec logs what it
could not resolve and still exits `0`; run it with
[`--strict`](../README.md#fail-the-build-when-the-spec-comes-out-incomplete) so
a shortfall exits `3` instead, then count your routes and diff the spec in CI.
See [Guardrails worth having](#guardrails-worth-having).

## What APISpec does not state

These are gaps in the *contract*, not in the type inference — the schemas are
right as far as they go, they just say less than your code knows.

- **Field optionality is off by default.** A struct field is marked `required`
  when a `go-playground/validator` tag says so. `encoding/json` knows more than
  that — a field with no `omitempty` is always written, and a nil pointer, slice
  or map is written as `null` — and two opt-in settings say so:
  [`schema.requiredFromJSONTags`](CONFIGURATION.md#schema) and
  [`schema.nullableWhenNil`](CONFIGURATION.md#schema). Both are off unless you
  ask, because they describe what the SERVER SENDS: exactly right for a
  response, and an over-claim for a request body, since a client is not bound by
  your struct tags. Leave them off and a strict client generator will make
  almost everything optional.
- **The error-status list is a superset, and this is the ceiling.** Every status
  written anywhere in a handler's reachable call graph becomes a response, so an
  operation lists the statuses that EXIST behind it, not the ones a client must
  handle for that call. A shared error mapper is the usual cause:

  ```go
  func writeError(w http.ResponseWriter, err error) {
      switch {
      case errors.Is(err, ErrNotFound): respond(w, 404, …)
      case errors.Is(err, ErrInUse):    respond(w, 409, …)   // a list call can never reach this
      case errors.Is(err, ErrInvalid):  respond(w, 422, …)
      default:                          respond(w, 500, …)
      }
  }
  ```

  Every handler calling `writeError` reaches every arm, so every arm is
  documented. Measured on one service, **225 of 277 GET operations carried a
  `409 Conflict`** they cannot return, and the set `400 404 409 422 500`
  appeared on 318 operations.

  This is **sound but not precise**: each status documented really can be
  written by reachable code, and nothing tracks which sentinel errors a given
  service call can actually return. Narrowing it needs error-value flow analysis
  — which `error` values reach which `errors.Is` arm, interprocedurally, through
  wrapping — a different class of analysis from call-graph inference, so treat
  it as the expected ceiling rather than a defect awaiting a fix. The practical
  consequence: a generated client's response union is wider than reality, never
  narrower. [`overrides`](CONFIGURATION.md#overrides) cannot narrow it today:
  they add or retype responses, not remove statuses already on the route.
- **Responses written by middleware on a group or a router are not attributed to
  the route.** An auth middleware's `401`, a rate limiter's `429` or a recovery
  handler's `500` do not appear on the operations they protect when the
  middleware is added with `Use`, given to a group (`r.Group("/g", mw)`) or
  chained with chi's `With`. Add them per handler with
  [`overrides`](CONFIGURATION.md#overrides) or describe them as a document-level
  convention. A middleware passed in the route's own call (`r.GET("/x", mw, h)`
  in gin and fiber, `e.GET("/x", h, mw)` in echo, `mux.Handle("GET /x", mw(h))`
  in `net/http`) is read, and its statuses and parameters are on that route.
- **A runtime skip on auth middleware is not read.** A `Skipper` predicate,
  such as echo-jwt's `Config.Skipper`, is a function the middleware calls on
  each request, and APISpec does not evaluate it, so the routes it skips are
  documented with the same security as the rest of the group. To show a
  route as public, put it behind a middleware mapped with `public: true` in
  [`securityMappings`](CONFIGURATION.md#security-security-securityschemes-securitymappings).
- **A middleware held in a field, a package variable or a parameter is not
  read.** `r.Use(d.auth)`, `r.Use(pkgAuth)` and `r.Use(mw)` where `mw` is the
  function's own parameter name a value that is written somewhere else, and
  APISpec does not follow it there (a copy of one, `mw := p`, is the same).
  It adds no security of its own to the routes behind it, and no report says so:
  they are documented as open unless other middleware or a document-level
  `security` covers them. A `securityMappings` entry on the variable's name or
  its package still applies. Ranging over such a list, or reading an element of
  one (`for _, m := range mws`, `m := c.by["a"]`), is not read either, but there
  an entry on the package does not apply: `m` is reported as covered only by
  that entry, and an entry on its name (`^m$`) decides it. A
  local variable is read, copies included, except a list spread into `Use`
  (`g.Use(mws...)`): that one is not read, so its routes can be documented as
  open and `--strict` does not report them. Tracked in #1044, and #797 for
  spread lists. A middleware method called through an interface value
  (`r.With(g.Wrap)`) is not read either
  ([#1200](https://github.com/ehabterra/apispec/issues/1200)).
- **The security of your own middleware is only read when it is certain.** Without a
  `securityMappings` entry, a middleware is documented when its code answers 401 to
  every request without a credential it names. It is not when some requests get
  past (a skipped path, an `OPTIONS` answer, authentication that the configuration
  can turn off), when the name of the header is an argument of the constructor, when
  the check runs through a list of functions or a value another middleware put in
  the context, for a client certificate (`r.TLS`), and for an `Authorization` header
  whose scheme the code does not name. A key that is compared with a configured one
  (`key != cfg.Key`) is taken to be required: when the configured key is empty, the
  program lets every request past, and the document still shows the login. Large projects often write it in one of these
  ways: map those.
- **Your own auth middleware is not always noticed.** Middleware without a
  `securityMappings` entry, and not documented from its code, is reported, and fails `--strict`, when APISpec sees it
  read a credential (a header, a cookie or a query value with a credential name)
  or answer 401. In a project without any `securityMappings`, only `--strict`
  reports it. It is not noticed in some shapes, for example a function wrapped
  around a handler (`mux.Handle("GET /x", auth(h))`), a project's own context type
  with its own `GetHeader`, a method value (`get := r.Header.Get`), and a helper
  that takes an alias of `http.Request`. The routes are then documented as open,
  and the run passes. Add a mapping for each of your auth middlewares: with one,
  the routes get their security, except for a wrapped handler on chi, gin, echo
  and fiber (next entry). `--verbose` lists the middleware that was seen and not
  taken for authentication.
- **Middleware that is not authentication can be listed as such.** The report asks
  whether a middleware reads a credential or can answer 401, not why. So it also
  names a role check that answers 401 when nobody is logged in, a proxy that
  passes on a 401 from the service behind it, any middleware that reads a cookie
  (a language or a CSRF token), and one that calls a shared error helper with a 401
  branch it never reaches
  ([#1210](https://github.com/ehabterra/apispec/issues/1210)). `--strict` then
  fails on it. Add a `securityMappings` entry for its name with `skip: true`. The
  document is the same with and without the report.
- **An auth function wrapped around a handler is not read as auth in chi, gin, echo
  and fiber**, also with a mapping: `r.Get("/x", auth(h))` is documented as open,
  with `Authorization` as an ordinary header parameter and the `401` it answers.
  Give it to the router as middleware there (`Use`, chi's `r.With(auth).Get`, the
  extra argument of gin, echo and fiber). In `net/http`, gorilla/mux and httprouter
  the wrapper is read when it has a mapping
  ([#1203](https://github.com/ehabterra/apispec/issues/1203)).
- **A chi router made by `With` does not carry its middleware to a variable.**
  Only a `With` written directly in front of a registration
  (`r.With(auth).Get("/x", h)`) is read. Routes registered on the router any other
  way are documented without `auth`, as if they were open. Put `r.With(auth)`
  directly in front of each route, or use
  `r.Group(func(r chi.Router) { r.Use(auth); … })`.
  - *Reported*, by position, and `--strict` fails (category `security`): a variable
    (`a := r.With(auth)`, `var a = …`, `r = r.With(auth)`, also with a type
    assertion); the router passed to a function (`reg(r.With(auth))`, `reg(a)`), also
    through an interface or a literal called on the spot; and
    `.Route`, `.Group` or `.Mount` called on it. Only when the middleware maps to a
    scheme or looks like authentication, and a documented route on that router lacks
    it.
  - *Reported in an ordinary function or method, silent inside a `Route` or `Group`
    callback* (a literal, or a function passed by name): a copy of the variable
    (`b := a`); a second router made from it (`b := a.With(logger)`); a variable
    that holds what a function returned (`a := guarded(r)`); a variable used inside
    another router's callback; and a subrouter kept in a variable and mounted on it
    (`a.Mount("/m", sub)`).
  - *Silent everywhere*, so check these yourself: a router kept in a struct field or
    a slice, or in a package-level variable (`var api = root.With(auth)`), and
    `With(mws...)`. A `With` on a router that a helper receives as a parameter
    (`func guarded(r chi.Router, p string, sub chi.Router) { r.With(auth).Mount(p, sub) }`)
    is silent too. A method value (`get := r.With(auth).Get`) leaves its routes out
    of the document, also without the `With`.

  Tracked in #1169 to #1172, and #797 for spread lists.
- **A router kept in a struct field loses its group's prefix.**
  `s.g = r.Group("/api")` followed by `s.g.GET("/x", h)` documents `/x`
  ([#676](https://github.com/ehabterra/apispec/issues/676)).
- **chi: a route on a function's own router parameter, inside a nested callback,
  can still get the nested prefix.** In `func direct(r chi.Router)` with
  `r.Route("/d", func(s chi.Router) { r.Get("/x", h) })`, `/x` is documented
  as `/d/x` when `direct(r)` is called on the root router, as a statement. When
  the function is itself the callback of a `Route` or `Group`
  (`r.Route("/m", viaRoute)`), or a literal calls it, `r.Get` keeps the prefix
  of `r`
  ([#1133](https://github.com/ehabterra/apispec/issues/1133)).
  A helper that is called inside a callback with the outer router has the same
  problem, and gets the callback's middleware too
  ([#1185](https://github.com/ehabterra/apispec/issues/1185)).
- **chi: a sub-router kept in a variable and mounted inside a callback loses its
  mount prefix.** In `r.Route("/api", func(r chi.Router) { … })` or a `Group`
  callback, `sub := chi.NewRouter(); sub.Get("/x", h); r.Mount("/m", sub)`
  documents `/api/x`, not `/api/m/x`, and `--strict` doesn't report it
  ([#1205](https://github.com/ehabterra/apispec/issues/1205)). Mount the
  result of a function instead (`r.Mount("/m", newSub())`), or mount it outside
  the callback; both keep the prefix. Declare it with `sub := chi.NewRouter()`:
  as `var sub chi.Router = chi.NewRouter()` it loses the prefix everywhere
  ([#1188](https://github.com/ehabterra/apispec/issues/1188)).
- **A group a literal reads is the one it has where the literal is written.** For
  a literal called on the spot or handed to a call that is the group that runs it.
  For one that is stored or deferred, on a group written more than once, no group
  can be named: the registration is left out, and `--strict` reports it only where
  the literal is run in a place the analysis reaches (`defer`, `go`).
- **A helper that keeps a router returned by another function documents only its
  first call.** With `func ret(r chi.Router) chi.Router { return r.With(logged) }`
  and `func reg(r chi.Router, p string) { q := ret(r); q.Get(p, h) }`, the route
  of a second `reg` is missing, and `--strict` doesn't report it. Call `With` in
  the helper itself, or write `ret(r).Get(p, h)` in one line
  ([#1257](https://github.com/ehabterra/apispec/issues/1257)).
- **Two forms of a function variable that may hold one of two functions are
  missing.** A variable that an `if` replaces is read. Nothing is documented, and
  `--strict` doesn't report it, when the variable holds a function that returns the
  router (`mk := subA`, `if on { mk = subB }`, `r.Mount("/made", mk())`), or when a
  `switch` replaces it. Call each function by its name on its own branch.
- **gin: a router that a helper takes as `http.Handler`** and mounts behind
  `http.StripPrefix` loses that prefix, without a report. Give the parameter the
  type `*gin.Engine` ([#1249](https://github.com/ehabterra/apispec/issues/1249)).
- **A group variable that is reassigned from a helper has wrong routes.** With
  `g = sub(g, "/b")` in `main`, every route on `g` is missing. In another
  function, and with chi, the later ones are documented without `/b`. `--strict`
  doesn't report either. Use a new variable instead, everywhere the helper is
  called: `g2 := sub(g, "/b")`
  ([#1089](https://github.com/ehabterra/apispec/issues/1089)).
  Don't call the helper on its own result: with `a := sub(g, "/a")` and
  `b := sub(a, "/b")`, the routes on both groups lose their prefixes or are
  missing. Write `b := a.Group("/b")` there
  ([#1198](https://github.com/ehabterra/apispec/issues/1198)).
- **A local helper that registers on two routers is not resolved.** With
  `both := func(p string, h H) { a.GET(p, h); b.GET(p, h) }` called more than
  once, the routes show the parameter (`/a/{p}`), or are left out and reported
  when the helper makes a group from it. Write one helper for each router, or
  pass the router as an argument. Of a helper that is also handed on as a value
  (`each(reg)`), only the direct calls are documented.
- **A group a helper makes from one of two groups gets one prefix.** After
  `if enabled { g = r.Group("/b") }`, routes the helper in `s := sub(g)`
  registers on `g` are documented under both groups, but routes on `s` only
  under one, and `--strict` doesn't report it.
- **A router copied from another and replaced under an `if` is documented at both
  paths, in the cases that have one writer.** With `var api fiber.Router = app`
  and `if base != "" { api = app.Group(base) }`, the routes on `api` and those a
  helper registers on it are documented without the prefix and with it, as the
  server serves them. Three things stay as before: a copy of a function
  parameter (`func mount(app fiber.Router) { api := app; if on { api = app.Group("/x") } }`)
  has no group to compare with, so only the replacement is documented, and a
  literal condition (`if true`) is not folded, so both paths are documented. A
  helper called with the copy and with another router keeps one of the two.
  `--strict` doesn't report these
  ([#1199](https://github.com/ehabterra/apispec/issues/1199)).
- **A router that a function returns as `http.Handler` hides its routes when a
  `ServeMux` mounts it.** With `func api() http.Handler` and
  `root.Handle("/v1/", api())`, only one operation at `/v1/` is documented, and
  `--strict` doesn't report it. The same goes with `http.StripPrefix` around it,
  and for a chi router inside. Return the router's own type (`*http.ServeMux`,
  `chi.Router`), or register on a variable in the same function: both are read.
  Middleware around the router (`return logging(mux)`) belongs at the mount then:
  `root.Handle("/v1/", logging(api()))` is read
  ([#1091](https://github.com/ehabterra/apispec/issues/1091),
  and [#1187](https://github.com/ehabterra/apispec/issues/1187) with `http.StripPrefix`).
- **One function is read up to 500 route registrations.** What it
  registers beyond that is missing, or documented at a wrong path when a group call
  was left out. The run logs the function and `--strict` fails. A call to a helper
  that registers routes counts as one. Raise `--max-children`, or move the routes
  into helper functions with fewer than 500 each (routes written directly where
  the router is made count together, so splitting that function alone is not
  always enough). Below a route, calls of a handler beyond 500 are left out
  without a report: a response or parameter that only appears after them can be
  missing ([#1214](https://github.com/ehabterra/apispec/issues/1214)). A left-out route that is registered through a function value, a variable or a parameter that holds the function, is not always reported ([#1218](https://github.com/ehabterra/apispec/issues/1218)).
- **A conditionally registered route is documented as always present.** A
  route added behind a runtime condition —
  `if os.Getenv("ENABLE_ADMIN") == "1" { r.GET("/admin/articles", h) }`, a
  feature flag read from config — is found and documented like any other, and
  nothing in the document says it may be absent from a running server. A route
  table populated at start-up is a different case: its paths are runtime values
  (see below).
- **A media type must be a constant.** The renderer or encoder decides it
  where there is one — `c.XML(...)`, an `xml`/`yaml` `Encoder`, `http.Error`,
  the framework's `String`/`HTML`/`ProtoBuf` helpers — and a handler that
  STREAMS instead declares it:
  `w.Header().Set("Content-Type", "application/pdf")` is read, including when
  the value is a constant, and documents the download. A value assembled at
  runtime (`mime.TypeByExtension(ext)`) is not, and the response is
  documented without a media type rather than a guess; set it with a per-pattern
  `defaultContentType`. A file sender (`c.File(path)`, `http.ServeFile`,
  fiber's `SendFile`) serves whatever the file is, so its body is documented
  as bytes under the range `*/*` rather than a named type. Which calls count as a declaration is configurable per
  framework (`responseContext.contentTypeWrites`), so a house context can be
  added. A declaration is only read when it can be shown to be about the
  response rather than an outbound request, which takes
  `responseContext.writerTypeRegexes`; every supported framework declares
  those, but a **custom config that replaces the response context without them
  documents no streamed body at all**.
  Bytes streamed under no declared media type (`io.Copy(w, resp.Body)` alone)
  document no body: the operation keeps only the status written before them.
- **A Server-Sent Events stream is documented as text, not as its events.**
  `text/event-stream` is documented with `type: string`; the type of the data
  each event carries (`c.SSEvent("tick", ev)`'s `ev`) is not a schema anywhere.
  A stream is only an event stream when the media type is declared, or sent by
  gin's `c.SSEvent`: a flush loop with no `Content-Type` is not guessed to be
  one. gin's `c.Stream` with writes other than `c.SSEvent` is not recognised as
  writing a body and keeps the no-response placeholder.
- **A status decided at runtime is documented as `default`.** A proxy that
  relays `w.WriteHeader(resp.StatusCode)` gets a `default` response described as
  "Status code could not be determined", beside the statuses that can be read.
  It has no content unless the handler declares the media type or writes a body
  APISpec sees. A body the same as one documented under a readable status drops
  the `default`: it adds nothing to that status. So does a body of unknown
  schema when one call sends it with the status, as gin's
  `c.JSON(resp.StatusCode, v)` with an untyped `v` does beside a 502; written
  after the status (`c.Status(resp.StatusCode)`, then the bytes) it keeps the
  `default`. A status write in a helper deeper than the handler's own responses
  adds nothing either: a handler that writes its 502 itself and relays through
  `copyResponse(w, resp)` documents the 502 alone. Declare the Content-Type in
  the handler, or write both outcomes at the same depth.

- **Methods OpenAPI has no slot for.** A path item holds only the standard
  verbs, so a single-call registration whose verb argument is known to be
  anything else — WebDAV's `Handle("PROPFIND", …)` — documents no operation. It
  is left out, not turned into the POST default. A gorilla/mux chain that names
  the verb in its own call (`r.HandleFunc(p, h).Methods("PROPFIND")`) still
  documents the POST default. A registration that serves every verb (gin/echo `Any`,
  fiber `All`) is documented under the verbs its handler dispatches on, or one
  default verb, not all nine.

## What APISpec cannot see

**Fiber v3, in part.** Handlers taking the interface `fiber.Ctx` are read like
v2's, with the `c.Req()` and `c.Res()` halves, `c.Bind()` (`Body`, `JSON`, `All`
for the body; `Query`, `URI`, `Header`, `Cookie`, `Form` and `All` for
parameters), the package functions `fiber.Params[T]`, `fiber.Query[T]` and
`fiber.GetReqHeader[T]`, the methods that take a default (`c.Query("page",
"1")`), `c.NoContent()`, `c.Redirect().To(...)` and `c.Error(...)`. Not read:

- the type argument of a generic helper when it is not an integer, a float or a
  boolean, so such a parameter is a string;
- `c.Bind().XML`, `MsgPack`, `CBOR` and `Custom`, whose request media type
  would be documented wrongly as JSON;
- a media type passed as `c.JSON(v, "application/problem+json")`'s second
  argument, which is documented as `application/json`;
- `c.Redirect().Status(301).To(...)`, which documents 301 and also 302, because
  the two calls are not paired;
- `app.Trace`, `app.Connect` and `app.Query` routes, and the same verbs on
  the `Register` returned by `RouteChain`, `c.AutoFormat`, `c.Format`,
  `c.SendStream` and `c.SendStreamWriter`;
- a root `RouteChain` whose path is a runtime value, such as
  `app.RouteChain(path()).Get(list)`, because no part of the path can be read;
- `Get(list).All(guard)` on a `RouteChain`: the `Get` is written before the
  `All`, and the spec shows that `Get` as guarded;
- a custom context (`fiber.CustomCtx`) and the `middleware/openapi` typed
  routes;
- `gofiber/contrib/v3` JWT, which is untested.

**Echo v5, in part.** Handlers taking `*echo.Context` are read like v4's, with
v5's package functions (`echo.BindBody`, `echo.BindQueryParams`,
`echo.BindPathValues`, `echo.BindHeaders`), generic helpers (`echo.PathParam[T]`,
`QueryParam[T]`, `FormValue[T]` and their `Or` and plural forms) and sentinels
(`return echo.ErrForbidden`). Not read: the type argument of a generic helper
when it is not an integer, a float or a boolean, so such a parameter is
documented as a string; `echo.QueryParamsBinder`,
`PathValuesBinder` and `FormFieldBinder` chains (v4 has them too); an
`HTTPErrorHandler` you replace, whose output is not the default
`{"message": …}`; and `echo-jwt` against v5, which is untested.

- **A key copied from the incoming request onto a request held in a local.**
  After `out, _ := http.NewRequest("GET", target, nil)` and
  `out.URL.RawQuery = r.URL.RawQuery`, `out.URL.Query().Get("page")` documents no
  `page` parameter: the local is judged by where it was built, not by what was
  copied onto it. The same goes for a URL that reaches `http.NewRequest` through
  a struct field (`u.base`) or joined with `+`. Read the key from `r` to have it
  documented. A request held in a struct field or returned by a builder keeps
  its keys in all of these cases.
- **A write to an unexported field in a file left out by build constraints** is
  not seen, because that file is not part of the analyzed build. A file left out
  by the test and mock filters or `--exclude-file` keeps the keys of every field
  in its package.
- **Keys kept on a sent request that could be dropped.** A package that
  assigns a whole request or response through a pointer, such as
  `*r = *r.WithContext(ctx)`, or assigns through a `*T` in a generic function,
  keeps the keys of every field, response and builder result in it. So does, for
  one read, a builder handed a variable assigned more than once, or a URL
  variable that a `range` clause writes or whose address is taken. A request
  whose `URL` or `Header` is assigned to keeps them whatever is assigned. A
  builder's parameter is judged by all of its callers, and a struct field by all
  of its writes: one that brings in the incoming request keeps the keys for the
  others too. A URL whose sources go on for more than 16 steps
  keeps its keys, and so does a request handed to a function value, or together
  with a value that is not a constant to a function outside the module.
- **A request from a builder that cannot be followed** keeps the keys read off
  it as query parameters of the operation. A builder is followed when it is a
  function or method of the same package and every `return` gives `nil` or a
  request from `http.NewRequest`, directly, through a local, through an
  unexported field or from another such builder. A builder in another package,
  one reached through an interface or a function value, one that returns
  `req.WithContext(ctx)`, one whose results are named, and a chain of more than
  four builders are not followed.
- **Two bodies under one status, unless each branch writes that status
  itself.** Branches that each call `w.WriteHeader(200)` before their body
  compose into an `anyOf`. Branches that leave the status implicit, or send it
  through one shared helper (`writeJSON(w, 200, v)`), keep a single body and
  drop the rest, and the one kept does not follow source order. The same holds
  inside an `r.Method` split: two verbs that answer with the same status are
  documented with the same schema, either the `anyOf` or the one body that was
  kept, so a `PUT` can carry the `GET`'s response. Verbs that answer with
  different statuses are told apart, and so are separate handler functions
  registered one per verb (`mux.HandleFunc("PUT /x", putX)`). One handler
  registered under several verbs still shares its schema across them.
- **A request body read after an arm of an `r.Method` split.** Each verb has the
  body its own arm reads, and one read ahead of the first arm is every verb's, except
  those its block keeps out (`if r.Method != http.MethodGet { … }`). A
  body read below an arm (`if r.Method == http.MethodGet { …; return }`, then a
  decode) is given to none of the split's verbs, because whether they reach it
  depends on how the arm ends.
- **A verb that your own router method splits out of a string.** With
  `func (a *API) Methods(verbs, path string, h http.HandlerFunc) {
  a.mux.HandleFunc(path, h).Methods(strings.Split(verbs, ",")...) }`, or the same in
  a loop, every route is documented as `POST`, also for a single `"GET"`, and
  nothing reports it. A method that hands the string on unchanged is read
  ([#1242](https://github.com/ehabterra/apispec/issues/1242)).
- **A verb list in a package variable.** `Methods(verbs...)` is read when
  `verbs` is a package-level `[]string` initialised with a literal of
  constants, and the same expression names the path and the handler, with no
  `Subrouter` in it. If the module assigns it, writes an element, takes its
  address, or passes it first to `clear`, `copy` or an in-place function of
  `slices` or `sort`, the route is left out and reported as unresolved, unless
  the registering function assigns it one literal. A handler that switches on
  `r.Method` still documents the verbs of its arms. Passing it to any other
  function or copying it to another variable is not counted as a change, so a
  write made that way is missed and the initial verbs are documented. Every
  other shape (a subrouter, a held route or router, a parameter, a function
  result, a struct field, a map, an index or a reslice, a list with no literal
  initialiser) is not read and is documented as `POST` unless something else
  names the verb.
- **A gorilla/mux `PathPrefix` that follows another call.** In
  `r.Host(h).PathPrefix("/v1").Subrouter()` the subrouter's routes are documented
  without the `/v1`, and `r.Host(h).PathPrefix("/v2").HandlerFunc(f)` documents
  no operation; `--strict` reports neither
  ([#833](https://github.com/ehabterra/apispec/issues/833)). A chain that starts
  with its only `PathPrefix` is read, whether it leads to a `Subrouter()` or to a
  handler. Of two `PathPrefix` calls without a `Subrouter()` between them only the
  first is documented
  ([#1194](https://github.com/ehabterra/apispec/issues/1194)): write
  `r.PathPrefix("/p").Subrouter().PathPrefix("/q").Subrouter()`.
- **A gorilla/mux subrouter with `Methods(...)` that is passed to a helper** has its
  routes twice: with `g := r.PathPrefix("/p").Methods("GET").Subrouter()` and
  `routes(g)`, `GET /p/a` is documented and so is a `POST /a` that doesn't exist.
  Put the method on each route instead
  ([#1222](https://github.com/ehabterra/apispec/issues/1222)).
- **Static files outside gin, echo and httprouter.** fiber's `app.Static`
  documents no operation, and neither does an `http.FileServer` mounted with
  chi's `Mount`. One passed to chi's or `net/http`'s `Handle`, or to gorilla/mux's
  `PathPrefix(p).Handler`, is documented with a placeholder response instead of a
  file download, and as a `POST` when a `net/http` pattern or a gorilla/mux chain
  names no verb.
- Validator tags are read with `go-playground/validator` rule syntax, under
  `validate:` and the framework's own key (gin's `binding:`, or any key listed
  in `framework.validateTags`). Of the comparison validators, `gte`/`lte` are
  mapped on lists and maps only; `gt`/`lt`, and `gte`/`lte` on numbers and
  strings, are not yet mapped.
- **Parsed parameters outside the plain form.** A parameter takes the type of
  its `strconv` parse only when the `if` right after the parse answers a failure
  with a 4xx or 5xx constant, or returns the error from a function that returns
  nothing else. A string changed first (`strings.TrimSpace`), an error passed up
  by a helper that returns a value too, and an answer whose status is not visible
  in that block (`badRequest(w)`) leave it a `string`.
- **A `gorilla/schema` decoder with a renamed tag.** Struct decoding is read
  under gorilla/schema's default `schema` tag; a project that calls
  `SetAliasTag` needs its own pattern with that tag.
- **Struct-typed fields of a bound parameter struct.** A field of struct type
  inside a `ShouldBindQuery`/`Bind`/`QueryParser` target is not documented:
  each binder flattens it by its own naming rules, so it is left out rather
  than published under a name no request could send.
- **Field names of some gin request bodies.** No field names are listed for
  `ShouldBindXML`, `ShouldBindYAML`, their `ShouldBindBodyWith` forms, or
  `binding.XML` and `binding.YAML` passed to `ShouldBindWith` and the like: the
  body is a plain `object` (a list of them for a slice, an unconstrained schema
  when even that is not certain). An XML body whose struct embeds a type that
  reads its own text, such as `time.Time`, is shown as an `object` too, which is
  wrong. A form body is a plain `object` when it has a field declared with a
  struct type's own name (`Child Child`) or a tagged embed, and a TOML body when
  it has a struct field, a list of structs or a tagged embed. `BindXML` and `BindYAML` list the `json`
  names, which can differ from the `xml` and `yaml` ones.
- **A path that exists only as a runtime value.** Routes registered from a
  **table** (`for _, r := range routes { adapter.Add(r.Method, r.Path, r.Handler) }`)
  cannot be located, so they are **reported and
  left out** rather than documented at the placeholder standing in for the
  expression. A house router that carries the path on a returned object
  (`Combo("/x").Get(h).Post(h)`) *is* located — chained, assigned to a variable
  first, or both — except when one variable is **reused** for several builders:
  from the second registration on, every write to the name is a candidate for
  the value and they disagree, so those are reported rather than documented at
  one of them. Each one names the registration site on stderr, and
  `Generator.UnresolvedPaths()` returns the list, so the gap is countable
  instead of silent. A path that is only *partly* unresolved keeps its
  operation, with the placeholder flagged: an unresolved prefix
  (`/{mountPoint}/clear`), an unresolved segment before a literal tail
  (`/{dynamicBase}/dyn`), and an unreadable tail under a prefix that IS known
  (`/repo/{owner}/{name}/info/lfs/{path}` — a catch-all seen through a wrapper)
  are all real endpoints, documented approximately.
  A loop over a route table on a router with a prefix gets the same treatment
  and shouldn't: it leaves a single `/api/{Pattern}` for the whole table, and
  nothing is reported ([#1085](https://github.com/ehabterra/apispec/issues/1085)).
- **A generic helper that calls another generic function.** With
  `func body[T any](r *http.Request) T { return decode[T](r) }`, a route that
  calls `body[Item](r)` documents no request body and none of the parameters read
  below it, and nothing reports it. Call `decode[Item](r)` in the handler
  ([#1150](https://github.com/ehabterra/apispec/issues/1150)). Through a method of
  a generic type (`return b.Read(r)`) the body is a component named `T`.
- **A generic envelope behind a stored handler.** `Env[T]{Data: v}` in a handler
  factory is documented with the factory's type arguments when the call is where
  the route is registered, directly or inside middleware. Stored in a variable
  first (`h := list(load)`), passed to a registration helper, or written by a
  generic function that another one hands its parameter to, the arguments are not
  known and `data` is the unconstrained schema `{}`. A closure returned by a
  method of a generic type (`srv.Handle()`) still documents a component named
  after the parameter. A parameter named like a type of its own package
  (`[User any]` beside `type User`) is not filled either: `Env[User]` documents
  the declared `User`.
- **A payload erased inside a generic envelope** — a helper that re-wraps the
  value as `APIResponse[any]{Data: data}` gives `data` the unconstrained schema `{}`
  ([#163](https://github.com/ehabterra/apispec/issues/163)).
  A plain `any`/`interface{}` **parameter** is not affected: that resolves, and
  keeps resolving when one helper serves several routes with different types.
  A **type argument** from another package keeps its package while the fields are
  resolved, but the component name stays short (`app_Page_Product`, where the
  same type returned directly is `app_inner_Product`) unless two instantiations
  claim it or a struct field already names the same one in full. A config entry
  with the short argument (`Page[Product]`) applies to every instantiation that
  spells that way. A struct field whose argument is declared next to the
  struct (`Users crud.Page[User]`, with `User` from the struct's own package)
  still loses that package: its items point at `crud.User`.
- **An `http.Handler` value read from somewhere the code's assignments do not
  show**, when several types in the module implement the interface. A variable,
  a helper's parameter and a function's result are followed, a handler wrapped
  by middleware included, and the route documents every type they may hold. A
  struct field (`mux.Handle("/x", s.handler)`), a slice element, a
  package-level variable, or a variable whose address is taken is not: any of
  the implementers might serve, so the route stays and no implementer's
  parameters or responses are documented on it. A wrapper given one handler that
  can be followed and one that cannot (`fallback(health{}, s.handler)`)
  documents only the one that can. With a single implementing type, that type
  is documented without this lookup, unless the lookup meets a call to a
  function outside the module: then the value is looked up as above, and an
  operation summary may still be taken from the type's `ServeHTTP` comment. An
  outside result stored in a package variable or a struct field, or returned by
  a function held in a variable or itself returned by a call, is not met, so the
  type is still documented there. A func converted inside a literal passed to
  such a function (`lib.New(lib.Options{Handler: http.HandlerFunc(get)})`) is
  not followed, so that route documents `default`.
- **A call to `ServeHTTP` on an interface your module declares** (`type Server
  interface { ServeHTTP(…) }`), made by a handler or by a middleware around it.
  What the value holds is not looked up at that call, so the route also
  documents the parameters of every type in the module that implements the
  interface, and the statuses they write explicitly, with their bodies. The same
  code over `http.Handler` is not affected.
- Command libraries that dispatch through a **factory map** (`mitchellh/cli`,
  `hashicorp/cli`) or **reflection-invoked methods** (`alecthomas/kong`) — the
  command body is never reached from your code, so nothing it registers is
  documented.
- **A mount prefix that a `Group` callback hands on to another helper.** In
  `func outer(r chi.Router, p string, s chi.Router) { r.Group(func(q chi.Router)
  { mount(q, p, s) }) }` the prefix is not read, so the routes of `s` are
  documented under a placeholder (`/{p}/x`). Mount in the callback itself
  (`q.Mount(p, s)`), or call the helper with a constant prefix; both are read.
- **Values a function literal reads through a parameter of the function around
  it.** A status, a body, and the name of a query parameter or header are
  documented as unknown when the literal is the handler and the value is a
  parameter of the function that registers it. On gin, echo, fiber and
  gorilla/mux, the prefix of a group made inside a callback
  (`each(func() { g := r.Group(pre); g.GET(p, h) })`) is left out of the path,
  and nothing says so; chi's `Route` is read. A prefix kept in a field of the
  receiver (`s.r.GET(s.pre+path, h)`) becomes a placeholder on every router
  (#1238).
- On a very large project the **instance cap** can drop the mount that gives a
  route its prefix. The route is then documented without it, and nothing says
  so (#1227). `--max-instances-per-key` with a higher value restores it.

Unresolved paths are *reported*, not silently dropped: each names its
registration site on stderr and comes back from `Generator.UnresolvedPaths()`.
For the other gaps on this page, assume that nothing reports them and `--strict`
passes, unless the item says otherwise.

## Guardrails worth having

`--strict` catches what APISpec itself knows it missed; the rest of this list
catches what it cannot know. A useful set:

1. **Run with `--strict`.** It exits `3` when middleware that it takes for
   authentication matched no security mapping, no part of a path could be read,
   a registration's verb could not be read (`os.Getenv("M") + " /hello"`, so
   the route is dropped), a function literal registers a route on a router whose
   group is not known, a function called through a variable registers one on a router
   that could not be found, a schema came out empty, an expansion budget cut the walk
   short, or a package failed to load. A path that is only partly built at
   runtime (`/{dynamicBase}/dyn`) is documented with its placeholder and does
   not trip `--strict`. Gate on a subset with
   `--strict=security,paths`. The spec is written either way, so the job can
   still publish and diff it. From the library,
   `Generator.UnresolvedPaths()` returns the unresolved paths themselves, and
   `Generator.UnknownPrefixes()` the routes whose path may lack a prefix.
2. **Count the operations.** Assert the number of operations (method and path
   pairs, not paths: a dropped `POST` on a path that keeps its `GET` leaves the
   path count unchanged) against a floor you ratchet upward. A route `--strict`
   never saw (registered in code the walk does not reach) only shows up as a
   lower count. A count cannot see one route replaced by another; the diff
   below does.
3. **Diff the spec in CI.** Regenerate and `git diff --exit-code` the committed
   spec: output is deterministic, so any diff is a real change.
4. **Read the Insight report** (`apispecui`, the ◷ tab) after a version bump. It
   splits responses per status into *described*, *free-form object*, *unresolved
   type* and *no body*, which is the fastest way to see whether a release moved
   anything.
5. **Pin the version.** Defaults (naming, patterns, limits) change between
   releases; pin APISpec in CI and review the spec diff when you upgrade.

## Something missing that should not be?

Open an issue with a minimal reproduction — a `main.go` showing the wiring is
usually enough, and it becomes a test fixture:
<https://github.com/ehabterra/apispec/issues>.
