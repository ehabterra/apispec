# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- **A limit on the time and the memory of a whole run, and cancelling that works
  at once.** `--timeout` (an hour unless set) and `--max-memory` (three quarters
  of the machine's memory) stop a run that would not end. It writes no document,
  says which stage it was in and what it was reading, and exits with code 4.
  Ctrl+C, and cancelling in the UI or through the library
  (`GenerateFromDirectoryContext`), take effect in every stage, and the `go list`
  that loads the packages is ended with the run. No normal project meets the
  defaults (#1298).
- **Your own auth middleware is documented from its code, without a mapping.** A
  middleware that reads `r.BasicAuth()`, a `Bearer` token, or a header, query value
  or cookie with a constant name, and answers 401 to every request without it, gives
  its routes that security. Before, they were documented as public until you wrote a
  `securityMappings` entry. A key that may come from two places becomes two
  alternatives, and a helper that reads it (`user, err := authenticate(r)`) is
  followed. Nothing is documented when some requests get past without the
  credential, and such a middleware is still reported. Entries in
  `securityMappings` win as before, so `skip: true` keeps one out. Works on every
  supported router (#373).

### Changed

- **Paths and middleware come from one place now.** APISpec follows every router
  through the program, in the form the compiler works with, and takes the path of a
  route and the middleware in front of it from there. Before, several rules each
  answered a part of that. Many ways of handing a router on are read that were not:
  - a router or group in a struct field, a slice or a package variable, or copied
    (#676, #1169, #1170, #1171, #1172);
  - one that a helper makes, returns or gets again (#1089, #1198, #1257);
  - one used or mounted in the callback of another (#1133, #1185, #1188, #1205,
    #1238);
  - one that an `if` or a `switch` replaces, also as a parameter (#1190, #1199);
  - one that is returned as an `http.Handler`, or taken as one behind
    `http.StripPrefix` (#1091, #1187, #1249);
  - a route table under a prefix (#1085), and a prefix that was lost when the
    instance cap was reached (#1227);
  - middleware from a field, a package variable, a parameter or a list (#1044,
    #797).

  A route that is served and that APISpec cannot read is reported, and `--strict`
  fails for it. A host in a `ServeMux` pattern (`GET api.example.com/items`) is not
  part of the path any more, without configuration. A base path that comes from
  the configuration is documented with its default, or as `/{BasePath}` when it has
  none. **Compare the first new document with your last one:** paths that were
  wrong change, and routes can be added. On one of the real projects we test with,
  175 operations are documented instead of 24. The run needs more CPU, but takes
  about as long, because this work runs beside the rest.

### Fixed

- **A `Content-Type` set in the arms of a `switch` or an `if` is documented for
  each arm.** With one `w.Write` after the arms, only one type was listed, or
  none: a JSON or XML arm was dropped, and `if`/`else` between the two gave
  `text/plain`, which is never sent. Each type now goes with the status of that
  write, and a type set before them stays wherever the handler can still send
  it. A `switch` or `if` with an arm that ends in a `fallthrough`, or that a
  `break` or `continue` leaves for somewhere further than its own end, is read
  as before. So is one with an earlier type and an arm left by a `break`, and
  one in a function with a `goto` or after something was already written.
  Where each arm prepares its own bytes, a type may have no schema (#1323).
- **A status kept by a response builder is read.** With
  `response.NewBuilder(w, r).WithStatus(401).Write()`, where `Write` sends a struct
  field, the response was documented under `default`. The status is now followed
  through the constructor and the methods of each chain, to `WriteHeader` or to a
  framework call such as gin's `c.JSON`. Where a branch, a loop, a closure or
  other code that gets the builder can change it, the response stays `default`,
  and the status the constructor stored is no longer taken for the one sent
  (#1297).
- **A long call chain no longer pushes responses out of a route.** A chain was read
  once for each of its links, so a handler with several error responses could reach
  the limit before its success response, which then went missing. On a project
  built this way, generation also takes less work (#1297).
- A router of the program's own that wraps each handler in its middleware
  (`for _, m := range mws { h = m(h) }`) could keep a run from ever finishing.
  The model of the routers now counts all its work against a limit that follows
  the size of the program. Over it, the model is set aside as a whole: routes
  are documented from the call graph alone, as v0.5.22 did, the run says so,
  and `--strict` fails on it. Several walks that visited a value once for every
  path to it now visit it once (#1342).
- **A route from your own route pattern keeps its handler's data.** Where the
  call your pattern names is not the one that registers the route on the
  framework, the operation could be documented from the registration, which does
  not know the handler, with no response at all (#1343).
- **A route is documented from its own handler.** A wrapper registers every
  route at one call, and a route could be given the summary, parameters, body
  and responses of another route of that wrapper. Such a route is now read from
  its own registration; one whose handler cannot be told is documented without
  it, and reported, also by `--strict` (#1319).
- **A body written to a discarded destination is not the response.** With
  `var out io.Writer = w; out = io.Discard`, an encode to `out` was documented.
  A body that can still reach the response writer stays
  (#1042, thanks @ryzetv7505 in #1048).
- **A stopped run no longer leaves a part of a document behind.** The output file
  is written next to its name and renamed into place, so Ctrl+C or a kill while
  it is written leaves the old file or the complete new one. An existing document
  is only replaced as a whole on Linux and macOS; elsewhere, on Windows too, it
  is written in place as before, which keeps its permissions. A symbolic link,
  the file's mode and a pipe or device as `--output` work as before (#1298).
- **A body is documented for every status it is sent with.** With `case 401, 403:`
  around `w.WriteHeader(code)` and a body, or a status assigned on two paths
  (`code := 401; if ... { code = 403 }`), only the last status had the body
  (#1041, #1010, thanks @ryzetv7505 in #1047).
- **A status that a helper converts is read.** With `type Code int` and
  `w.WriteHeader(int(code))`, the response was documented under `default`, without
  a status. A conversion to an integer type that holds every value of the first
  keeps the status; `int8(code)`, which may cut it off, stays unknown (#1295).
- **A composite literal that leaves its type out has a schema.** In
  `map[string]User{"a": {Name: "x"}}`, and the same with pointers, slices and
  arrays, the value under `a` was documented as `{}`. It is `User`, as when the
  type is written (#1288, thanks @ANIRUDH-SJ in #1296).
- **A route that only the router follower finds has its handler read.** With
  `modules := []module{{"/users", users}}` and `r.Route(m.prefix, m.routes)`,
  the routes of `users` were documented at the right address, but without
  parameters, request body or responses: only `default`. They are documented as
  with `r.Route("/users", users)` written out. The same for other routes that are
  registered through a variable that holds one of several functions (#1300).
- **Following the routers ends for loops inside a function that calls itself.**
  Each of their rounds was read on its own, and the rounds multiply, so a
  20-line program did not end. At most 200,000 rounds are read one by one now; a
  run that reaches that says routes can be missing (#1308).
- **It also ends for large programs of that shape.** A program over those limits
  is read a second time, without unrolling the loops that multiply: those in a
  function that calls itself, and those whose rounds cannot differ. Loops that
  only count are read in one pass there (#1308).
- **A generic helper that calls another generic function is read.** With
  `func body[T any](r *http.Request) T { return decode[T](r) }`, a route that calls
  `body[Item](r)` documented no request body, no parameter that is read below it
  and, for a helper that writes, no response. Nothing reported it. Each type
  argument is read in the function that wrote it, so helpers that all call their
  parameter `T` don't mix (#1150).
- **A helper of your own called `JSON`, `Data` or `XML` has no invented response.**
  In net/http and httprouter projects, `JSON(w, 201, user)` documented a `200` with
  an integer beside the real `201`, `JSON(w, user, 201)` the user with both, and
  `JSON(w, r, user)` the request as the body. With two such calls in a handler, the
  error body could replace the one of the `200`. What the helper's own code sends is
  documented now, and `slog.String("path", p)` in it is no response (#1290).
- **Two middlewares that ask for two scopes of one scheme are both documented.**
  With a mapping to `oauth: [read]` and one to `oauth: [write]`, a route behind
  both asked for `write` only.
- **The Homebrew and release binaries read projects that ask for Go 1.27.** They
  were built with Go 1.26, and a binary cannot read a module that needs a newer Go
  than its own: the run stopped with "no valid packages found - all 97 packages
  contain errors". They are built with the newest stable Go now. When no package
  can be loaded, the message gives the reason, and for this one how to install a
  build that works (#1253).
- **chi: every call of a helper that keeps `With(...)` in a variable is
  documented.** With `q := r.With(logged); q.Get(p, h)` in a helper, only the
  route of its first call was, and `--strict` passed. The same for `Group` and
  `Route` on the router it keeps, and for a value a constructor returns
  (#1247, thanks @JayChauhan2 in #1251).
- **A router mounted through one helper at two levels has both prefixes.** With
  `func mount(r chi.Router, p string, s http.Handler) { r.Mount(p, s) }` called
  for the inner and the outer router, the inner prefix was lost, and the routes
  were documented at paths that nothing serves. The same for gin
  (#1248, thanks @JayChauhan2 in #1255).
- **Routes registered through a variable that an `if` may replace are documented
  for both functions.** With `reg := public` and `if admin { reg = private }`,
  nothing that `reg(r.Group("/v1"))` registers was, and `--strict` passed. A
  function that cannot be in the variable at the call is left out. A handler
  wrapped by such a variable keeps its parameters and statuses
  (#1250, thanks @JayChauhan2 in #1256).
- **A call with more than 100 arguments is reported when an ignored one matters,
  and `--strict` fails.** Arguments after the 100th are not read, so a gin route
  with 99 middleware in one call lost its handler and was documented with only the
  `default` response, with no message. The run now names the call and the flag
  (`--max-args`), and `--strict` fails in the `truncation` category, so a CI job
  can fail now where it passed. Arguments that change nothing in the document are
  not reported, and the document is unchanged. The report includes a call inside
  another ignored argument, such as `wrap(mw, h)`
  (#1212, #1262, thanks @Aarpit688 in #1243 and @JayChauhan2 in #1271).
- **A fixed-size array in a struct is an array, and enum values are on its items.**
  `*[2]Status`, `map[string][2]Status` and `[2]Status` were documented as one
  string when `Status` is a named string, and a struct that uses `[2]User` twice had
  an unknown type for the second one. For `map[string][]Status` and `[][]Status`,
  the enum was on the array, where no value can match it.
- **Fields of generic structs have the real type at any depth.** For
  `Result[User]`, a field `Page[T]` was documented as `Page_T` and
  `map[string]*T` as a map of `T`, an empty object that all instances shared. The
  fields of an embedded `Page[T]` were missing. Component names such as
  `Page_T` are replaced by `Page_User` on regeneration
  (#1219, thanks @ANIRUDH-SJ in #1265).
- **A `[N]byte` is documented as an array of numbers.** That is what
  `encoding/json` writes for it; only a `[]byte` is a base64 string. A type such
  as `type Hash [32]byte` with its own `MarshalText` or `MarshalJSON` stays a
  string, with a note that this is a guess for `MarshalJSON` (#1267).
- **A type argument is read in the package that writes it.** For a field
  `response.Page[Item]`, the `Item` was looked up in package `response`: it was
  documented as an unknown type, or as the `Item` of `response` when there is one.
  The component is named like the one of a response body now, for example
  `response_Page_main_Item` instead of `response_Page_Item` (#1269).
- **Query, path and form parameters of a generic struct have their type.**
  `c.ShouldBindQuery(&f)` with a `Filter[int]` documented a field `T` as an unknown
  type. The same for the elements of a generic named slice
  (`type List[T any] []Pair[string, T]`), and for a `map[string]T` of
  `time.Time` (#1269).

### Security

- `golang.org/x/text` is updated to v0.39.0, which fixes CVE-2026-56852. Only the
  tests use it: apispec's commands and packages do not import it (#1261).

## [0.5.22] - 2026-12-31

A mistake of v0.5.21 is fixed: a router or group chained in one statement and kept
in a variable lost its second prefix. Routes that were missing are documented:
those behind a router mounted inside a chi `Group` callback, behind a server that a
closure starts, registered by a helper in a local variable
(`handle := func(pattern string, h http.HandlerFunc) { … }`), or on a router that
an `if` replaces. gin's binder calls document their request body, and generic
handlers show their real types. `--strict` can now fail
where it passed before: unmapped auth middleware is reported on gin, fiber and echo
too, and so is a function with more than 500 routes. Paths, operation ids and
component names can change on regeneration; see Fixed. To stay on the earlier
output for now, install `@v0.5.21`.

### Fixed

- **A subrouter or group chained in one statement and kept in a variable keeps
  every prefix.** A mistake of v0.5.21: in any function other than `main`,
  `s := r.PathPrefix("/p").Subrouter().PathPrefix("/q").Subrouter()` documented
  `s`'s routes at `/p/a` instead of `/p/q/a`, and `g := r.Group("/p").Group("/q")`
  did the same on gin, echo and fiber, with nothing reported. The same forms
  with a method, a builder that returns the router, `StrictSlash` between the
  links, or the variable passed to a helper were wrong too. The variable now
  holds the last call of the chain. Several routes on one
  `r.PathPrefix("/p").Methods("POST").Subrouter()` are all documented.
  Chains that start with a function of
  your own, such as `v1(r).Group("/q")`, are not changed by this: they are
  documented as in v0.5.21, without the second prefix (#1215)
  (#1184, #1070).
- **A router mounted inside a `Group` callback, and a server started by a
  closure, are documented.** A helper such as `func (s *Server) MountRouter(p
  string, h http.Handler) { s.router.Group(func(r chi.Router) { r.Mount(p, h) }) }`
  documented the mounted routes at the root, or dropped them: the call in the
  callback could not read the router and prefix it captured from the helper. And
  a cobra command whose `Run` starts the server through a function that returns
  a closure was judged to register no routes, so everything under it was
  missing, with nothing reported. On navidrome 137 operations became 374: 103 of
  the old ones moved under their `/rest` prefix and 237 are new (the Native API,
  Jellyfin, the public share pages). The 34 Subsonic operations that stay at the
  root there are the instance cap (#1227); paths built from `path.Join` with a
  configuration value are still wrong (#1228). Values a literal reads through a
  captured parameter are left as before (#1238) (#1086).
- **Routes registered through a local function variable are documented.** A
  function held in a local variable (`reg := func(g *gin.RouterGroup) { … }`,
  then `reg(r.Group("/g"))`) registered nothing; its routes are now documented
  under the prefix of the group it is called with, as for a declared function.
  A method value keeps its router (`get := g.GET` documents `/mv/get`).
  A helper that captures its router and is called once per route
  (`handleFunc := func(pattern string, h …) { mux.HandleFunc(pattern, h) }`)
  documents every call with its own path, method and types; it documented
  nothing, or one `/api/{path}`.
  When more than one function can reach the call, as after a reassignment on a
  branch or through a pointer method, or when the method value's receiver name
  means another variable at the call or the receiver is a field, the call is
  left as before. When the call doesn't tell which router the function is given,
  the route is documented at the path that is known and reported as one that may
  lack its prefix: `--strict` fails on it, and `Generator.UnknownPrefixes()`
  lists it. When the call doesn't tell the path itself, the route is left out
  and reported (#999, thanks @abdelrahmanwesamgad in #1027).
- **A path a helper joins and passes to another helper is read.** With
  `get := func(p string, h …) { handle("GET "+p, h) }`, or the same as declared
  functions, the routes were left out and reported. They are documented now.
- **A route that lost the prefix of a router kept in a struct field is
  reported.** After `lost(s.router)` and `r.Mount("/api", s.router)`, the routes
  of `lost` are documented without `/api`, as before, but silently. `--strict`
  now fails on them and `Generator.UnknownPrefixes()` lists them.
- **gin and echo: a router mounted through `http.StripPrefix` is documented
  under its prefix.** With `r.Any("/v1/*path", gin.WrapH(http.StripPrefix("/v1",
  api)))`, or echo's `WrapHandler`, the routes of `api` were documented without
  `/v1` or not at all, and the mount as one `/v1/{path}` operation. They are
  documented at `/v1/…` now. A mount whose router is not found keeps that
  operation.
- **A route whose router is mounted out of sight is reported.** When a program
  makes a router, fills it in another function and mounts it from a struct field
  (`s := &server{api: m}`, `root.Mount("/v1", s.api)`), the prefix can be missing
  from the path. `--strict` now names such a route instead of passing.
- **gin's binder calls document the request body** (`ShouldBindWith`,
  `ShouldBindXML` and the like, also through a helper) under the media type of
  the binder (#1080, thanks @loaff123 in #1087). On a `GET`, where gin reads no
  body, `Bind`, `ShouldBind` and `binding.Form` document the struct's fields as
  query parameters; before, a `GET` with `ShouldBind` had a JSON body. The field
  names of a TOML body come from its `toml` tags, and a plain text body is a
  string. On gotify, 16 operations have a request body; it was 4.
- **A router that is first a copy of another and replaced under an `if` is
  documented at both paths.** With `var api fiber.Router = app` and
  `if base != "" { api = app.Group(base) }` (or `g := pub; if on { g = pub.Group("/priv") }`),
  only the replacement was documented, so the routes served without the prefix
  were missing, including every route a helper registers on the variable and
  every group made from it. Both are documented now, and a prefix held in a
  variable is a declared path parameter on the paths under it. Several
  independent `if`s give every combination. A handler that is now documented at
  two paths gets a new operationId at both, made from the verb and the path,
  because an operationId must be unique: `…/ui/rest.AppInfo` became `getAppInfo` and
  `getByAppBasePathAppInfo`. Client code generated from the spec changes its method
  names (#1199).
- **Auth middleware without a mapping is now reported on gin, fiber and echo.**
  Middleware that reads `c.GetHeader("Authorization")`, a cookie or a query
  value such as `c.QueryParam("api_key")`, or answers 401, was reported only on
  chi and gorilla/mux, so on gin, fiber and echo the routes behind it looked
  open and `--strict` passed. `--strict` can now fail on projects where it
  passed before. For each name it lists, add a `securityMappings` entry: with its
  scheme if it is authentication, or with `skip: true` if it is not. Some will
  not be: a role check, a proxy that passes on a 401, or middleware that calls a
  shared error helper
  ([#1210](https://github.com/ehabterra/apispec/issues/1210)). Choosing
  the categories `--strict` gates on also works, but hides real findings. The
  spec itself does not change (#1202).
- **A middleware that answers 401 through a library function is named in the
  report of guards without a security scheme.** `rest.RespondWithError(w,
  http.StatusUnauthorized, ...)` and its like hand the response writer and the
  status to code that is not analysed, so the middleware showed no sign of
  authentication and the operations behind it were documented as public with
  nothing said. It is named now when the call gives a response writer (or the
  framework's context) and a 401 constant to a function outside the analysed
  packages, on gin, echo, chi, fiber, mux and net/http alike. It is a report
  only: no scheme is invented, and a handler that answers 401 the same way is
  not named (#1234, #373).
- **A function that registers more than 500 routes is reported, and `--strict`
  fails.** Past the 500th registration (or helper call) in one function, or
  written together where one router is made, routes went missing or were
  documented at a wrong path, with no message. The run now names the function
  and the flag (`--max-children`), and `--strict` fails in the `truncation`
  category, so a CI job can fail now where it passed. The generated document is
  unchanged (#1204).
- **A generic handler factory called with written type arguments is documented.**
  `handle[Item, User](fn)` documented no request body and no response, while
  `handle(fn)` was complete. Both are now documented the same, and so is a call
  that writes only some of its type arguments. The operationId of such a route
  changes: it no longer starts with `*` or consists of the type arguments alone.
  A route whose call leaves the type arguments out can get a new operationId too,
  when it shares its factory with such a call (#1176, thanks
  @YYRise in #1177).
- **A generic envelope written by a generic function is documented with its type
  arguments.** `Env[T]{Data: v}` in a handler factory or a generic helper, as a
  request body or a response, documented a component named after the parameter
  (`Env_T`), shared by every route. It is now `Env_User`, one for each type
  argument. Where the argument cannot be known, `data` is the unconstrained
  schema
  ([#1192](https://github.com/ehabterra/apispec/issues/1192)).
- **A generic value with a pointer type argument, written straight into a call, is
  documented with its type.** `Encode(Env[*User]{…})` documented a component `Env`
  whose `data` was a component named `T`, and `Encode(Env[[]*User]{})` an array of
  anything. Both now show `User`, as they already did when the value was held in a
  variable first. A second type argument is no longer read in the place of one that
  has no name, such as an anonymous struct (#1223, thanks
  @JayChauhan2 in #1229).
- **A handler factory inside a generic wrapper keeps its own type.** When both name
  their type parameter `T`, `wrap(User{}, echo(Item{}))` documented the wrapper's
  `User` as the request body and response of the route. It is now `Item` (#1224,
  thanks @JayChauhan2 in #1233).
- **Component names no longer hold characters OpenAPI refuses.** A type argument
  such as `*User` gave `Env_*User`, which made the document invalid. A pointer
  is now written `ptr--` (`Env_ptr--User`, beside `Env_User`), and any other such
  character as `-0` and its code point. Names that were valid are unchanged.
- **A verb list with a WebDAV verb in it keeps the others.** When a project's own
  router method hands the list on as one string (`r.Methods("GET,PROPFIND",
  "/files", h)`), the route was documented as `POST /files`, because one verb that
  OpenAPI has no place for made the whole list unreadable. It is now `GET /files`.
  The same goes for `SEARCH`, `ACL` and the other known extension methods. A list
  with a word that is not a verb is still not read, and neither is a list that the
  method splits itself (`strings.Split(verbs, ",")`): that stays `POST` (#1242) (#775, thanks
  @SH20RAJ in #1241).
- **The position of a call in a long chain is counted right.** From the third call
  on, `chain_depth` in the `--write-metadata` output started again at 1, and the
  insight report showed the same small numbers. No OpenAPI document changed in
  the projects we compared (#1213, thanks @JayChauhan2 in #1240).

## [0.5.21] - 2026-12-29

A run that could go on for ever now ends. Router groups declared with `var`,
routes registered in one chained statement and handlers that a constructor
returns by name are documented, and a middleware copied from a parameter no
longer moves the routes of other functions. On chi projects `--strict` can now
fail where it passed before: a router from `With` that is kept in a variable is
still documented without its middleware, and that is now reported. Paths,
security, operation ids and request headers can change on regeneration; see
Fixed. To stay on the earlier output for now, install `@v0.5.20`.

### Added

- **Generic parameter helpers are documented with their type.**
  `echo.PathParam[int](c, "id")` (echo v5) and `fiber.Query[int](c, "page")`
  (fiber v3) were documented as strings. They now have the integer, number or
  boolean type they are asked for, and so does a default:
  `echo.QueryParamOr(c, "page", 1)` has the default `1`, not `"1"`. Any other
  type stays a string. This works for a helper of another module: name its type
  parameter with the new `typeParam` setting of a parameter pattern. A helper in
  the module apispec reads keeps a string, because the read inside it is
  documented first (#1119).

### Fixed

- **A chi router from `With` that is kept in a variable is reported.** Routes on
  it are still shown as open: the document does not change in this release. Before,
  the run said nothing about `a := r.With(auth); a.Get("/x", h)`, where `/x` is
  documented without `auth`. Now it names each such `With` call and its position,
  so `--strict` can fail on a chi project that passed before. The same goes for
  `reg(r.With(auth))`, for `r.With(auth).Route`, `.Group` or `.Mount`, and for a
  guarded router handed to a method called through an interface or to a literal
  called on the spot, or taken through a type assertion.
  Write `r.With(auth)` directly in front of each route, or use
  `r.Group(func(r chi.Router) { r.Use(auth); … })`. A few forms stay silent, such
  as a copy of the variable; `docs/LIMITATIONS.md` lists them. Documenting these routes with
  their security is tracked in #1169 to #1172 (#1169, thanks
  @AbdAlrahmanAlQaroot in #1175).
- **A struct that gets `MarshalJSON` or `MarshalText` by embedding is no longer
  documented as an object.** A promoted `MarshalText` is a string, and a promoted
  `MarshalJSON` is what the embedded type is documented as, or an open schema for
  an embedded interface (#1009, thanks
  @AbdAlrahmanAlQaroot in #1163).
- **`validate` rules after `dive` reach elements of a named list or map.** With
  `type Row []string`, `Rows []Row` tagged `validate:"dive,max=3"` documented its
  items as a bare `$ref`. The items are now `allOf: [$ref]` with `maxItems: 3`, as
  a field of type `Row` is, and the shared `Row` component keeps no limit. The
  same goes for the values of a map (#992, thanks
  @shihabulminhaz in #1164).
- **A copied parameter no longer brings in what belongs to other routes.** With
  `mw := p` in a function that gets the router and the middleware,
  `r.GET("/x", mw, h)` documented the header and the `401` of the middleware on
  the router's other routes, and those routes could go missing or get a wrong
  prefix. The same went for a parameter stored in a struct field, and `c :=
  child; parent.Mount("/sub", c)` mounted the parent's own routes under `/sub`.
  Only the value passed for that parameter is read now. A variable of the same
  name that is declared in a block above the copy is not read for it either. A
  function called with different middleware documents neither on its copy, and a
  parameter used without a copy is still not followed (#1044) (#1060, thanks
  @shihabulminhaz in #1097).
  Wrong request headers go away with it: a project could list one that it only
  reads from another server's answer, or sets on a request of its own.
- **A router group declared with `var` keeps its prefix in a function.**
  `var g = r.Group("/a")` (also typed, and `var a, b = …`) was read as nothing
  inside a function or method, so its routes were documented at the root and
  without the group's middleware. It is now read as `g := r.Group("/a")` is. A
  name that another variable of the function shares (a block that declares it
  again, the parameter's own name), or that the function returns or builds its
  returned value from, is left as it was, and so are its routes (#767).
- **A run no longer hangs on a method that forwards its type parameter.** With
  `func (b Box[T]) Via(r *http.Request) T { return b.Get(r) }`, where `Get`
  calls a generic function with `T`, apispec never finished. The type that such a
  method reads is not resolved yet: the body is a component named `T` (#1165).
- **A call to a local variable is no longer read as the package function of the
  same name.** With `func passed(create func()) http.HandlerFunc`, a handler that
  calls its parameter `create` documented the responses of the package's own
  `create`. The same goes for a local variable. When the function passed is
  known, that one is read (#1038, thanks
  @namanraii in #1158).
- **A write inside a range clause's header is no longer taken for the loop's own
  variable.** A function called in the ranged expression that changes a
  middleware variable now leaves a later route undecided instead of keeping the
  old value's security (#1007, thanks
  @AbdAlrahmanAlQaroot in #1162).
- **gorilla/mux: a handler registered on a path prefix is documented.**
  `r.PathPrefix("/files/").Handler(h)` and `.HandlerFunc(h)` were missing, with
  no warning. They are now `/files/{wildcard}`, as a chi `/files/*` route is. A
  router registered there without `http.StripPrefix` keeps its own paths. A mount
  pattern has the new `pathCatchAll` setting for this (#832).
- **A handler or middleware that a constructor returns by name is documented.**
  With `func newShow() http.HandlerFunc { return show }`, the route in
  `mux.HandleFunc("GET /x", newShow())` had no parameters and only a `default`
  response, while a constructor that returns a function literal was read. A
  returned method (`return a.show`), a conversion (`return
  http.HandlerFunc(show)`) and a constructor that returns another one's result
  are read too, for every framework. One that returns different functions on
  different paths documents all of them (#1148).
- **`apispecui`: the exported insight report says what the run left out.** The
  Markdown said "the spec resolved cleanly. Nothing to fix." while the page
  reported registrations not documented, even for a project where every one was
  left out. It now lists the strict findings of its run and the number of
  registrations not documented, and the JSON export carries both as
  `strictFindings` and `notDocumented`, as `/api/insight/overview` does. The
  Quality gate card and the Strict mode checkboxes also read a gate of `all` as
  every category, so the card no longer says "passing" beside a failed strict
  check, and add up the findings of one category instead of showing the last.
  With "redact identifiers" on, the Markdown writes source paths inside the
  project relative to it. The JSON export is not redacted (#1065, thanks
  @shihabulminhaz in #1095).
- **Fiber v3 routes registered with `RouteChain` are documented.**
  `app.RouteChain("/events").Get(list).Post(create)` stored the path on the
  chain and registered each verb on the `Register` it returns, whose `Get` and
  `Post` take only the handler. Those calls matched no route pattern.
  `GET /events` and `POST /events` are found now, including a chain held in a
  variable, one started on a group, and a `RouteChain` written after a verb.
  The `pathFromMount` route-pattern field takes the path from the enclosing
  mount, documents the route only below that mount, and is editable in the
  config UI. A chain copied to another variable, and `RouteChain("")`, are
  found too. A `RouteChain` whose path cannot be read is omitted rather than
  published as a placeholder-only path. Middleware on a `RouteChain` verb is
  documented, and `All` on the chain guards the verbs after it. The mount
  field `joinEmptyPath` keeps `RouteChain("")` at the enclosing prefix (#1123, thanks
  @JayChauhan2 in #1126).
- **`apispecui`: the Overview names the unmapped auth middleware of the run it
  shows.** The "Needs attention" row and the Security card took the list from the
  tab's own last run, so after another tab generated the project again they could
  name middleware that is mapped now, or miss new ones. `/api/insight/overview`
  carries the list as `unresolvedSecurity`, and the page reads it from there
  (#1058, thanks
  @shihabulminhaz in #1096).
- **Routes registered in one chained statement are documented each on its own.**
  fiber's and gin's methods return the router, so
  `app.Get("/x", get).Delete("/y", del)` registers two routes. In fiber only the
  last was documented, with the first handler's response added; in gin only the
  first, with the last one's. gin registrations on a `gin.IRouter` or
  `gin.IRoutes` value are recognised too (#871, thanks
  @shihabulminhaz in #1033).
- **A chain that calls the same method again is read in full.** In
  `app.Get("/a", h).Get("/b", h).Get("/c", h)` only two routes were documented,
  and `r.Group("/a").Group("/b")` gave its routes one of the two prefixes. The
  same went for `log.Str("a", c.Query("a")).Str("b", c.Query("b"))`, whose second
  parameter was missed (#1037, thanks
  @namanraii in #1159).
- **A response writer passed through an inline interface is recognised.**
  With `interface{ Reset(http.ResponseWriter) }` and a dynamic status code,
  the documented `default` response no longer includes a guessed JSON body
  (#847, thanks
  @cxh1145147 in #1155).
- **A handler function in a versioned package is named by its import path.** For
  a package whose path ends in a version (`package opid` in `v2/`, `package v1`
  in `api/v1`, the root of a `/v2` module), the operationId was
  `example.com/m/v2.example.com/m.Show`; it is now `example.com/m/v2.Show`. The
  handler's declaration is found by that name too, so its doc comment, the verbs
  of its `switch r.Method` and the errors it returns are documented. An
  `overrides` entry written against the old name must be updated. A generic type
  of such a package written in place (`opid.Page[T]{}`) gets the same component
  as through a variable, not an empty one named without the version (#940, thanks
  @TheGuyDangerous in #1147).
- **A constant from a package whose name differs from its directory is read.**
  For `const Created = 201` in `package opid` under `v2/`,
  `w.WriteHeader(opid.Created)` was documented under `default` as "Status code
  could not be determined"; it is now `201`. A route path, a content type or a
  parameter name held in a package variable of such a package is read too, and
  so is a parameter name in a field of a package struct (#1153, thanks
  @TheGuyDangerous in #1154).
- **`null` is written the way the target OpenAPI version writes it.** With
  `--openapi-version 3.0.3`, `schema.nullableWhenNil` and a literal `nil` body
  gave `type: "null"`, which OpenAPI 3.0 does not have. They now give
  `nullable: true`, with a `$ref` wrapped in `allOf`. A 3.1 document is
  unchanged. With either version, `nullableWhenNil` no longer says that an XML
  body, or any other body that is not JSON, can be `null` (#947, thanks
  @fasyaziyan in #1161).
- **chi: registrations on an outer router keep their own prefix and middleware.**
  Inside a nested callback, calling a router captured from an outer callback's
  parameter (including in a named helper or method), or calling a local router
  copied within a function-literal callback, no longer places its routes under
  the inner prefix or gives them the inner group's middleware. A router function
  that is only passed on as a value (`apply(r, setup)`, `f := setup; f(r)`),
  called through an interface, or handed a router read from a struct field keeps
  the result of v0.5.20: which router it runs on is not known there (#1133, thanks
  @namanraii in #1160; #1179, #1180).

## [0.5.20] - 2026-12-26

echo v5 and fiber v3 are supported. Routes on a group that changes under an
`if`, in `main` or before it is passed to a helper, and routes registered inside
a function literal, are documented at the paths they are served at, with the
security of their own group, and middleware written as a function literal is
read. Projects with generic calls are analysed faster. Paths, security,
parameters and request bodies can change on regeneration; see Fixed. To stay on
the earlier output for now, install `@v0.5.19`.

### Added

- **Fiber v3 is supported.** Handlers taking the interface `fiber.Ctx`, which is
  `*fiber.Ctx` in v2, were found as routes with every operation empty: no body,
  no parameters, only `default`. They are now read like v2's, including the
  `c.Req()` and `c.Res()` halves, `c.Bind()` (`Body`, `JSON`, `Query`, `URI`,
  `Header`, `Cookie`, `Form`, `All`), the package functions `fiber.Params[T]`,
  `fiber.Query[T]` and `fiber.GetReqHeader[T]`, the methods' default values
  (`c.Query("page", "1")`), `c.NoContent()`, `c.Redirect().To(...)`,
  `c.Error(...)`, sub-apps mounted with `app.Use("/users", sub)` and the
  websocket contrib's upgrade. Generic helpers are typed as strings. v2 output is
  unchanged (#1078).
- **Echo v5 is supported.** Handlers taking `*echo.Context`, which is a struct in
  v5 where v4's `echo.Context` is an interface, were found as routes with every
  operation empty: no body, no parameters, only `default`. They are now read like
  v4's, including v5's package functions (`echo.BindBody`, `echo.BindQueryParams`,
  `echo.BindPathValues`, `echo.BindHeaders`), the generic `echo.PathParam[T]`,
  `QueryParam[T]` and `FormValue[T]` helpers, the methods with a default
  (`c.QueryParamOr("page", "1")`), writes through `c.Response()` (an
  `http.ResponseWriter` in v5) and the returned `echo.ErrNotFound` family, which
  answer `{"message": string}`. Generic helpers are typed as strings. v4 output
  is unchanged (#1077).

### Performance

- **Projects with generic calls are analysed faster.** Tracing where a variable
  comes from uses an index of the call graph, but the copies made of generic calls
  were added after it was built, and from then on every trace read the whole
  graph. On gitea a run takes 16% fewer instructions, with the same output
  (#1134).

### Fixed

- **A group chosen under an `if` is documented under each prefix when it nests or
  is passed to a helper.** With `g := r.Group("/base")` and
  `if enabled { g = g.Group("/admin") }`, `g.GET("/x", h)` gave only
  `/base/admin/x`; `/base/x` is now documented too. A helper handed a variable
  that may hold one of two groups documents its routes under both, also through
  another helper. A new group with no prefix of its own (`g.Group("", auth)`)
  still gives one path. Not changed: when the helper returns a group made from
  that variable, routes on the returned group get one of the prefixes (#1071, thanks
  @fasyaziyan in #1112).
- **A branch that ends in `log.Fatal` or `os.Exit` is known to end there**, as one
  that ends in `return` or `panic` was. What is written after it no longer counts
  as running after that branch too (#1137).
- **Every verb of an `r.Method` dispatch keeps its own request body.** When two or
  more arms decoded a body, the last arm in the source kept its `requestBody` and
  the others were documented as taking none. Each verb now has the body its arm
  reads, for `switch` and `if` chains, in functions, methods and closures, and for
  a route registered with an explicit verb. A body read before the dispatch, which
  was dropped, is documented for every verb that reaches it: one inside
  `if r.Method != http.MethodGet { … }` is not a `GET`'s (#834, thanks
  @lunoxd in #1130).
- **A route registered on an outer router inside a chi `Route` or `Group`
  callback keeps that router's prefix.** Inside
  `r.Route("/api", func(api chi.Router) { api.Route("/sub", func(s chi.Router) {
  api.Get("/five", h); r.Get("/six", h) }) })`, `/five` was documented as
  `/api/sub/five` and `/six` as `/api/sub/six`, and `--strict` said nothing.
  The callback is handed a router of its own, so only a registration on that
  router takes the callback's prefix. A house router whose callback takes no
  router (`m.Group("/p", func() { m.Get("/x", h) })`) still keeps the prefix
  the nesting gives it (#1124, thanks
  @JayChauhan2 in #1132).
- **A list emptied inside `requestContext` or `responseContext` in the UI stays
  empty after Save config and Load config.** The saved file named the list in
  `replaceDefaults` but left the empty list out, so loading it, in the UI or with
  `--config`, brought the framework's entries back. A list named in
  `replaceDefaults` and not given now means none; before, the name was ignored
  (#1107, thanks
  @lunoxd in #1131).
- **A route registered in a function literal on a group it captures keeps the
  group's prefix.** With `g := r.Group("/v1")` and `func() { g.GET("/x", h) }()`,
  the route was documented as `/x`, and `--strict` said nothing; it is `/v1/x`,
  with the group's middleware (a `Use` the literal makes guards the group's routes
  wherever they are written), for a group that is a local, a parameter or a
  package variable, in `main` and in other functions, in literals nested in
  literals, and in a literal handed to a function that runs it. The write that
  reaches the literal where it is written decides, so a group given another value
  under an `if` documents both. A literal that is stored, deferred or started as a
  goroutine, on a group written more than once, may run after the variable
  changed: its route is not documented, and it is reported (`--strict`) where the
  analysis reaches the call, as it does for `defer` and `go` (#1061).
- **A group reassigned in the branches of `main` no longer gives paths that
  nothing serves.** With `g = g.Group("/v2")` in one arm of an `if` and
  `g = g.Group("/v1")` in the other, `main` documented `/api/v1/v2/users` and
  `/api/v2/v1/users`, and `--strict` said nothing; the same code in a function
  `main` calls was right. The writes a variable has in `main` or `init` were read
  as one write each, so none could be placed. They are `/api/v1/users` and
  `/api/v2/users` now, as are the arms of an else-if chain or a switch, and two
  blocks that each declare a group of the same name no longer mix their
  prefixes (#1116, #1117).
- **A helper that indexes the form is followed when its call is an argument.**
  With `func index(r *http.Request, k string) []string { return r.Form[k] }`,
  `ints(index(r, "labels"))` gave no parameter, while assigning the result first
  did. `r.PostForm[k]` and `r.URL.Query()[k]` helpers are followed there too
  (#1104, thanks
  @AbdAlrahmanAlQaroot in #1105).
- **A parameter read by indexing the request's form or query is documented.**
  `r.Form[k]`, `r.PostForm[k]` and `r.URL.Query()[k]` gave no parameter. They
  are now arrays of strings, when the key is a constant or a helper's parameter
  given a constant at the call. A `PostForm` read is documented in the form body
  only, and nowhere when the operation has none. A write to the same key, a
  delete, a `len` check or a read of a request built with `http.NewRequest`
  documents nothing, nor does a direct read in a handler that another function
  returns. The request can also be one held in a struct field
  (`b.Req.Form[k]`) or reached through the framework's context, as with Gin's
  `c.Request.Form[k]` and Echo's `c.Request().Form[k]`. As `FormValue` does,
  such a read counts as the incoming request whatever the field holds or the method
  returns (#1051, thanks
  @AbdAlrahmanAlQaroot in #1073 and #1102).
- **A gorilla/mux verb list in a package variable is read.**
  `Methods(verbs...)` in the expression that names the path and the handler,
  with no `Subrouter` in it, documents the constants `verbs` was initialised
  with instead of `POST`. When the module changes the variable directly, the
  route is left out and reported as unresolved. A write made through a copy or
  inside a function it is passed to is missed, see `docs/LIMITATIONS.md`
  (#1035, thanks
  @AbdAlrahmanAlQaroot in #1064).
- **A response header read through a helper is no longer a request parameter.**
  With `func (b *Base) RespHeader() http.Header { return b.Resp.Header() }`,
  `b.RespHeader().Get(k)` documented `k` as a request header. A function or
  method of your module whose every return is an `http.ResponseWriter`'s
  `Header()`, directly or through another such helper (four at most), now adds
  no parameter, and neither does one that returns either that or a request's
  `Header`. A helper that returns a request's headers, or anything else, is read
  as before (#1050, thanks
  @AbdAlrahmanAlQaroot in #1072).
- **A handler built by a library call and held in a variable is linked to its
  route.** `h := websocket.New(echo)` followed by `app.Get("/ws", h)` documented
  the route with the placeholder response, while `app.Get("/ws", websocket.New(echo))`
  documented the WebSocket upgrade: the variable's producer has no body in the
  module, so the call never sat beneath the route. A route argument naming a
  variable now carries an external producer call itself, so
  `h := http.TimeoutHandler(http.HandlerFunc(list), …)` and `w := gin.WrapF(list)`
  document what their inline forms do. A variable overwritten before the
  registration, or built by a function that returns something other than the
  call it was given, documents only the handler it holds. Not changed: a
  handler passed on through a helper's parameter, or initialized in a `var`
  declaration (#581) (#895, thanks
  @JayChauhan2 in #1093).
- **The UI's validator tag keys, returned error sentinels and credential reads
  now reach the run.** The editor offered all three, but `apispecui` never copied
  them into the configuration it generates with, so Generate, the YAML view and
  Save config always used the framework's own. A list from the editor is now the
  whole list, an emptied validator tag or error sentinel list switches the
  extras off, and an omitted one keeps the framework's (#1063, thanks
  @Beehtrix in #1074). Saved configs
  mark the validator and sentinel lists as replacements and keep explicit empty
  lists. Loading a config file layers its framework block over the project's
  preset on the server, as the CLI does, and choosing a framework in the UI
  keeps the patterns of every detected framework. A pattern the file adds keeps
  its precedence over a built-in one while it travels through the page, a saved
  config names a list that dropped preset entries in `replaceDefaults` so the
  removed entries stay out after Load, and a rejected `--config` file no longer
  leaves part of itself in the loaded preset.
- **A handler registered as a method value of a generic type names the type
  argument.** `m.HandleFunc("POST /users", (&Crud[User]{}).create)` documented
  the bodies in `create` as a component `T`. Where the registration holds `x.m`
  and `x` is a generic type with type arguments, the method's bodies and the
  calls it makes on its own receiver now use them. A handler reached any other
  way, such as through a variable holding the method value, a helper, a wrapper,
  an embedded type or a generic function, is documented as before, and so is one
  whose type argument is an anonymous struct. A type argument that is a
  declared alias keeps its name, so a `typeMapping` for it applies, except where
  the alias is the item of a slice, as in a body written `[]Mapped` directly
  (#1032, thanks
  @AbdAlrahmanAlQaroot in #1068).
- **An unresolved path segment built by a method or another package's function is
  named after it.** `r.Group(conf.BaseUri("/c"))` whose result can't be read gave
  `/{path}/leaf`; it is now `/{BaseUri}/leaf`, as a plain function call already
  was. A placeholder with a capitalized name was also declared twice as a path
  parameter; it is declared once, and its component key is now `BaseUri-Param`,
  so `{Path}` and `{path}` no longer share one. A name with a non-ASCII letter
  gets a valid component key too: `Étage` is `-u00C9-tage-Param`. These
  placeholder names, and the tags and generated operation IDs built from them,
  change on regeneration (#692, thanks
  @fasyaziyan in #1106).
- **Config `overrides` match short handler names and apply `description`,
  `responseStatus` and `responseType`.** `functionName` matched only the full
  import path, `description` was ignored, `responseStatus` never added a
  response, and `responseType` set `BodyType` without building the response
  schema. `functionName` now matches a bare handler or method name (`GetUser`),
  `Type.Method` (the method's receiver type, also for a handler read from a
  struct field), `pkg.GetUser` (by path suffix or declared package name) and the
  full import path; `description` sets the operation description;
  `responseStatus` adds or updates that response; and `responseType` sets the
  schema of the response `responseStatus` names, or of the 2xx response(s) when
  no status is given. A handler held in a local variable or a parameter
  (`fv := api.GetUser; r.Get("/x", fv)`) now matches no override, not even by
  the variable's full name (`example.com/app.fv`), which used to match: that
  name is also the name of any package function the variable shadows, so the
  function's override would land on a route it is not registered on (#874).
  Name the function in the registration to override it (#892, thanks
  @JayChauhan2 in #1094).
- **Generic instantiations over same-named types of different packages are
  separate components.** `Page[alpha.User]` and `Page[beta.User]` were both
  `crud_Page_User`, with `Items` pointing at `crud.User`. A type argument from
  another package now keeps its package while the fields are resolved, so they
  point at the right type. The component keeps its short `Page_User` name unless
  two instantiations claim it, or a struct field already names the same one in
  full; then the arguments are qualified (#1098, thanks
  @AbdAlrahmanAlQaroot in #1113). `typeMapping`, `externalTypes`
  and `overrides` entries written with the short arguments (`Box[Time]`) still
  match, and apply to every instantiation that spells that way. A field
  whose argument is declared next to the struct (`Users crud.Page[User]`, with
  `User` from the struct's own package) still loses that package.
- **A handler returned by a library no longer borrows another type's
  responses.** With one `ServeHTTP` type in the module,
  `http.TimeoutHandler`, `http.StripPrefix` and other functions outside the
  module were taken to return it, so a route documented that type's responses
  even when nothing registered it. This covers a call written in the
  registration or held in a local variable. A handler passed into such a call is
  still documented, also when a call returns it beside an error
  (`lo.Must(newItems())`) or a literal holds it
  (`lib.New(lib.Options{Handler: newItems()})`), and a value that may also
  come from outside documents none of the type's responses (#1100, thanks
  @AbdAlrahmanAlQaroot in #1114).
- **A query or header key read off a request the service sends is no longer a
  parameter when the request is held in a field or taken from a response.**
  This covers an unexported field whose every write is a request from
  `http.NewRequest`, and `resp.Request` when the response comes from `http.Get`,
  `Head`, `Post` or `PostForm`. A request built directly from the incoming one
  (its URL, or `r.Context()`), or one that cannot be placed, keeps its
  parameters, as does every field of a package with a file left out of the
  analysis. `FormValue` and `Cookie` reads are still documented, as they are on
  a local variable. The keys also stay when the URL handed to `http.NewRequest`
  comes from the incoming one through a struct field such as `u.base` or joined
  with `+`, and when something is assigned to the request's `URL` or `Header`
  afterwards (#1103, thanks
  @AbdAlrahmanAlQaroot in #1135).
- **A middleware written as a function literal is read.** An inline literal
  gave the route no middleware at all, and one in a local variable was known
  only by its name, so a guard written this way was documented as public. The
  calls inside the literal are now followed like those of a named middleware,
  and a literal that maps to no scheme is reported by its position, or by its
  variable's name. A mapping with only `pkgRegex` still applies to a literal in
  a variable, and not to an inline one, or to the calls a literal makes into its
  own package, directly or through other functions there (#997, thanks
  @AbdAlrahmanAlQaroot in #1139).
- **A handler method no longer takes its variables from a same-named function in
  another package.** `req := r.WithContext(ctx)` in `users.Handler.List` was
  looked up in `billing.List` when that function also assigned a `req`, so the
  parameters read off it were lost. The same went for a closure returned by a
  method. A variable is now looked up only in the function or method that
  contains the call (#1140, thanks
  @AbdAlrahmanAlQaroot in #1141).
- **A query or header key read off a request that a builder returns is no longer
  a parameter.** This covers a function or method of the same package whose
  every `return` is `nil` or a request from `http.NewRequest`. A builder handed
  the incoming request or its URL, or one that cannot be followed, keeps its
  parameters, and so does a result whose `URL` or `Header` is assigned to
  afterwards. Keys are also kept now after an overwrite through a generic
  `*T`, and when the URL variable is written by a `range` clause or has its
  address taken (#1103, thanks
  @AbdAlrahmanAlQaroot in #1138).

## [0.5.19] - 2026-12-25

Routes on a group variable that is written more than once keep the prefix and
security of the group they were added to, and apispec finishes on large projects
where it never did, such as navidrome, ollama and miniflux. Headers a proxy sets
are no longer request parameters, and a parameter the handler parses has the
parsed type. Paths, security, parameters and statuses can change on
regeneration; see Changed and Fixed. To stay on the earlier output for now,
install `@v0.5.18`.

### Changed

- **Headers a proxy sets are no longer documented as request parameters.**
  `X-Forwarded-For`, `-Host`, `-Proto`, `-Protocol`, `-Ssl`, `-Port`,
  `X-Real-IP`, `X-Url-Scheme`, `Front-End-Https`, `Forwarded` and `Via` are read
  by helpers such as a `getRequestScheme`, which put them on every operation that
  reached it (five headers on 203 operations of gitea's API), yet an API client
  never sends them. The list is `framework.ignoredHeaders`, compared without
  case: add your own names, replace the list with
  `framework.replaceDefaults: [ignoredHeaders]`, or write
  `ignoredHeaders: []` to document every header again. `--output-config` shows it
  and the UI has a field for it. Expect these parameters to disappear when you
  regenerate; to keep one, empty the list or replace it without that name (#1056).

- **A parameter the handler parses is documented as the parsed type.** When the
  string of `c.Param("id")`, `r.URL.Query().Get("limit")` or `mux.Vars(r)["id"]`
  goes only into `strconv.Atoi`, `ParseInt` or `ParseUint` in base 10,
  `ParseFloat` or `ParseBool`, and a failed parse is answered with an error, the
  parameter is `integer`, `number` or `boolean` instead of `string`. A default
  given to the accessor is converted too. A handler that ignores the error or
  falls back to a value of its own accepts any string, so nothing changes there,
  and a constraint in the route (`{id:[0-9]+}`) still documents its pattern.
  Expect these types when you regenerate (#911, thanks
  @shihabulminhaz in #1001).

### Fixed

- **apispec finishes on a route that serves many handlers.** Every response
  header a handler sets was compared with every response of the route, once per
  copy of a shared helper. On miniflux that was 686 million comparisons for one
  route, and the run never ended. The question is now asked once per call, so
  miniflux takes about half a minute, and the specs of the projects that did
  finish are unchanged (#1079).
- **apispec finishes on projects with a dense call graph.** A step before the
  routes are read walked every path through the call graph, so the time and
  memory it needed grew without limit: navidrome and ollama never finished. Each
  call is now visited once. navidrome takes 16 seconds and ollama about a minute,
  and the specs of the projects that did finish are unchanged (#1083).
- **A group variable that is written more than once keeps each write's routes.**
  `g := r.Group("/v1"); g.GET("/x", h); g = r.Group("/v2"); g.GET("/y", h)`
  documented both routes under one prefix, and the same went for the
  middleware applied to the group: a route on an open group could be documented
  as guarded and a guarded one as open. A call on the variable now belongs to the
  group the variable holds where the call is written, for gin, echo, fiber,
  gorilla/mux and a chi router mounted from a reused variable, whether the
  variable is reassigned in `main` or in another function, and so does a helper
  the variable is handed to. A call that may belong to one of several groups
  (after an `if`, or in a loop that reassigns the variable) is documented under
  each of them, except where one group is made from the other or a helper gets
  the variable (#1071). Not changed: a variable that takes its next value from a helper
  it was handed to (`g = sub(g, "/a")`), whose routes are missing or lack the
  helper's prefix (#1089), and a router held in a struct field, which is still
  documented without its group's prefix (#676) (#1053).
- **A router built by a chained call is mounted under its prefix outside `main`
  too.** `users := NewUsers().Routes()` followed by `m.Mount("/users", users)` in
  another function left the mounted routes out of the spec (#1075, thanks
  @AbdAlrahmanAlQaroot in #1076).
- **Responses sent through the project's own `ResponseWriter` type keep their
  status.** Many projects wrap the writer to record the status for logs or
  metrics. A `201` with a body was then documented as an empty `201` and a `200`
  holding the body, and an error helper's `404` as an empty `404` with the error
  type under `200`. On gitea's API that was 445 of 462 operations. The body is
  now documented under the status it is sent with, for net/http, chi,
  gorilla/mux, gin and echo, whether the wrapper is a struct, an interface or
  embedded. A wrapper that may send another status claims none, and one that
  writes into a buffer is still no response. Expect `201` and error responses to
  gain their bodies when you regenerate, and `200` to lose bodies that were never
  sent with it. A handler that writes nothing on success may now show only its
  error responses: its earlier `200` came from an error body in the wrong place
  (#1067) (#657).

- **A copied auth middleware no longer opens its routes without a warning.**
  With `mw := other`, or `for _, mw := range list` over a list written in the
  function, the route was documented as open and `--strict` passed. The route now
  documents what the original held at the moment of the copy, also through a
  conversion, a swap, a nested function or a wrapper (`mux.Handle(p, mw(h))`).
  Where the function changes a list or a map after writing it, reads one element
  of it, or copies in a cycle, apispec reports that the value could not be read
  and `--strict` fails. It also reports a variable that only a mapping on its
  package or receiver covers, because such a mapping doesn't say what the
  variable holds. `--strict` may therefore name variables that v0.5.18 passed
  over; a `securityMappings` entry for the variable's name settles each one.
  Still not read: a list spread into `Use` or `With` (#797), and middleware from
  a parameter, a struct field or a package variable (#1044) (#996).
- **`apispecui` no longer shows "100% clean" when a route is missing from the
  spec.** The Overview's score counted only the operations that were found, so
  a registration left out of the document could not lower it, and a project
  with no operations scored 100. The brief and the Resolution tile now show
  counts: operations documented, how many have a gap, and how many
  registrations were not documented. "Nothing needs attention" appears only
  when the run's strict findings are empty too, and a project with no
  operations says that no routes were found, or how many registrations were
  found and left out. The `health.score` field is gone
  from `/api/insight/overview` and `/api/insight/export?format=json`
  (`health.withGap` is new); read `totalRoutes` and `cleanRoutes` as before. The
  overview also carries `strictFindings` and `notDocumented` of the same run
  (#1046).
- **`apispec . > openapi.json` writes valid JSON.** Without `-o` the spec goes to
  stdout, but the copyright line and the elapsed time were printed there too,
  and so were the messages of `--verbose` and the profiling flags. They now go
  to stderr, with or without `-o` (#1013, thanks
  @MhDTam in #1024).
- **A Content-Type declared on a branch that returns no longer hides a runtime
  one.** A JSON error helper followed by `return` left a later
  `w.Header().Set("Content-Type", o.ContentType)` documented as
  `application/json`. The success response now has no media type (#1008, thanks
  @AbdAlrahmanAlQaroot in #1021).
- **A `HEAD` operation is documented without a response body.** A handler
  registered for both `GET` and `HEAD` gave the `HEAD` responses its body,
  which a server never sends. Statuses and headers stay, and a schema that only
  a `HEAD` body used is no longer listed (#1017, thanks @medlabib in #1022).
- **Every verb of a gorilla/mux `Methods` call is documented.**
  `HandleFunc("/x", h).Methods("GET", "POST")` gave `GET /x` alone; each verb is
  now an operation, also when they are spread from a list (`Methods(verbs...)`)
  or passed through a helper. Expect the missing operations when you regenerate,
  including `OPTIONS` and `HEAD` where a route names them. A project's own router
  can say the same with `methodArgVariadic` (#870, thanks
  @shihabulminhaz in #1028).
- **A registration that states no verb documents the same one through a helper.**
  chi's `HandleFunc(p, h)` and `Handle`, and gin's, echo's and fiber's
  catch-alls, guess the verb from the handler's name. Through a method of the
  project's own router the route got `POST` instead, and through a plain function
  the name read was that of the helper's parameter, so `createItem` became `GET`.
  Expect verbs to move on projects with such a helper (#873, thanks
  @shihabulminhaz in #1029).
- **Routes registered by a method of a generic type are documented.** With
  `type G[T any] struct{ e *gin.Engine }`, nothing `func (g *G[T]) routes()`
  registered reached the spec, while the same method on a plain type worked
  (#869, thanks
  @shihabulminhaz in #1030).
- **Routes inside fiber's `Route` callback keep their prefix.**
  `app.Route("/api", func(r fiber.Router) { r.Get("/x", h) })` was documented
  as `/x`; it is now `/api/x`. A route added to the outer app from inside the
  callback still gets the prefix by mistake, as with chi; see #1031 (#998,
  thanks @abdelrahmanwesamgad in #1026).
- **A response that sends the value a `switch` tests is documented under the
  case's status.** `switch m.Status { case 429: c.JSON(m.Status, v) }` put the
  body under `default`. The status is now the constant of the case, or each of
  them for `case 401, 403:`, also through a helper the value is passed to. It
  stays unresolved in the `default` arm and once the arm may have changed the
  value (#933, thanks
  @shihabulminhaz in #1003).
- **An encode into a variable that holds `io.Discard` is no response.** With
  `var sink io.Writer = io.Discard`, `json.NewEncoder(sink).Encode(v)` was
  documented as the response body, because only `io.Discard` itself was known.
  A package-level variable is now followed to what it is initialised with, also
  in another package, unless something may store another writer in it.
  `ioutil.Discard`, `os.Stdout` and `os.Stderr` count too, and the list can be
  changed with `responseContext.sinkVarRegexes` in the config (#943, thanks
  @shihabulminhaz in #1005).
- **JSON written with a trailing newline keeps its type.** `out, _ :=
  json.Marshal(v)` followed by `w.Write(append(out, '\n'))` documented the body
  as `{}`. Whitespace that JSON allows around a document no longer hides the
  type, also when a helper returns the bytes (#1018, thanks
  @abdelrahmanwesamgad in #1023).
- **A handler variable named like a function is no longer read as it.** In
  `create := handlers[key]; r.Post("/x", create)`, `/x` got the request body,
  responses, summary and verbs of the package's `create` function, which is not
  what the variable holds. A local or a parameter is now documented the same
  whatever its name is (#874, thanks @shihabulminhaz in #1034).

## [0.5.18] - 2026-12-24

Options written after the directory work, so `apispec . --strict` now checks the
spec, and a CI job that passed that way may fail. Auth middleware kept in a
variable is read where each route is registered, which corrects routes that were
documented as open. Limits of zero, and more `validate` limits on lists and maps,
are documented. Security, limits and some component names can change on
regeneration; see Changed and Fixed. To stay on the earlier output for now,
install `@v0.5.17`.

### Changed

- **Components for inline values of a versioned package are named by the full
  package path.** `Encode(lib.T{})` or `lib.Num(1)` with `lib` in a `/v2`
  module named the component `..._lib_T`, apart from the same type reached
  through a variable, `..._lib_v2_T`, so one type could appear twice. Both now
  give `..._lib_v2_T`. Expect renamed components wherever such a value is
  written in place, including your own packages (`app/api/v2.Own` goes from
  `app_api_Own` to `app_api_v2_Own`) and `fiber.Map` in a v2 module
  (`github_com_gofiber_fiber_Map` is now `github_com_gofiber_fiber_v2_Map`).
  `typeMapping` and `externalTypes` entries written without the version keep
  working, and `gofrs/uuid/v5` keeps its `uuid` format (#982).
- **A limit of zero is written to the spec.** `validate:"min=0"` and the implied
  lower bound of an unsigned type were dropped, because zero read as "not set".
  Every unsigned number now carries `minimum: 0`, so expect those lines when you
  regenerate, and a string with `min=0` gains `minLength: 0`. For code using the
  Go package: `Minimum` and `Maximum` on `spec.Schema` are now `*float64`, and
  `MinLength` and `MaxLength` are `*int`, with nil meaning no limit (#929,
  thanks @Gamttae in #959). The same goes for lists: `max=0` gives `maxItems: 0`,
  `min=0` gives `minItems: 0`, and `MinItems` and `MaxItems` are `*int` (#969,
  thanks @shihabulminhaz in #971). `MinProperties` and `MaxProperties` are `*int`
  too (#973).

### Fixed

- **Options written after the directory are no longer ignored.** `apispec . -o
  out.yaml` wrote no file and still exited 0. A CI check written as
  `apispec . --strict` ran without `--strict`, so it never failed; it may now
  fail with exit 3. Options work before and after the directory, and a second
  directory is an error. `apispecui` and `apidiag`, which take the directory as
  `--dir`, now warn about a stray argument instead of ignoring it silently
  (#1012).
- **A Content-Type set from a runtime value no longer documents `text/plain`.**
  `c.Header("Content-Type", c.Query("type"))` followed by `c.String` or a raw
  write now gives the status with no media type. This applies only when the
  route has no other Content-Type declaration and the value is not a parameter
  of the declared function or method setting it; overriding an earlier
  declaration is documented as before (#967, thanks
  @AbdAlrahmanAlQaroot in #1004).
- **A middleware variable used inside a nested function is read.** Routes in
  chi's `Route` and `Group` callbacks, fiber's `Route` and other function
  literals were documented as open when their middleware came from a variable of
  the enclosing function. If the variable is changed after the nested function,
  which middleware it holds is not known, and it is reported (#984).
- **gin and echo renderers honour a declared Content-Type.** `c.XML`, `c.YAML`,
  `c.HTML` and `c.ProtoBuf` in gin, and `c.XML` and `c.HTML` in echo, set their
  media type only when the handler has declared none, but were documented under
  their own type, alone or beside the declared one. A declaration ahead of the
  call is now the body's media type, and a structured body keeps its schema
  (#968, thanks @AbdAlrahmanAlQaroot in #1000).
- **Two dependencies sharing a package and type name are no longer mixed up.**
  With `example.org/a/v1.Items` and `example.net/b/v1.Items` in one project,
  what was learned about one could describe the other, so a response of `a`'s
  type was documented with `b`'s schema. Such facts are now looked up by import
  path only (#976, thanks @ezherulutas in #981).
- **A reassigned middleware variable documents the security it holds at each
  route.** `mw := jwtAuth(); r.GET("/a", mw, h); mw = rateLimit(); r.GET("/b", mw, h)`
  documented `/a` as open and, in the other order, an open route as guarded,
  because every use read the variable's last write. A route now reads it where
  it is registered, in per-route, `Use`, `Group` and chi `With` registrations.
  Where a branch, a loop, a parameter or an address handed out leaves it
  unknown, the operation gets no security of its own and the variable is
  reported with the unmapped auth middleware (a `securityMappings` entry for its
  name decides it). Expect `mw := noop(); if cfg.Auth { mw = jwtAuth() }` to
  lose its `bearerAuth` and appear in that report. A variable holding a copy of
  another (`mw := other`) or an element of a list (`for _, mw := range list`)
  is not followed: the route gets no security, and a mapping that names only the
  package where the routes are registered no longer covers it. Often only
  `--verbose` lists the variable, so do not rely on `--strict` to catch it. Map
  the variable's name to settle it (#996). A variable a range clause, type
  switch or select case declares ends with that statement,
  so a route after it reads the outer variable again, and one inside a range
  loop over a list written there is reported only when an element may be a
  guard. `--strict` counts these reports too, so a check that passed on v0.5.17
  may now exit 3 (#977).
- **Parentheses no longer hide a route.** `r.GET(("/a"), (h))`,
  `(g).GET(...)` and `register((e.Group("/v1")))` lost the route, its handler or
  its group prefix. An expression in parentheses is now read as the expression
  itself. Handlers written as `(&T{}).list` get the same operationId as through a
  variable, `pkg.T.list`, so expect those ids to change (#884, thanks
  @nianshou555qiansui in #961).
- **Only the listed packages count as well-known types.** Any type called
  `uuid.UUID`, `decimal.Decimal` or `json.RawMessage` was documented as the
  well-known one, whichever module it came from. The built-in list now matches
  the full import path, and names more of the libraries it covers:
  `pborman/uuid`, `twinj/uuid`, `myesui/uuid`, `gofrs/uuid/v3`,
  `govalues/decimal`, `greatcloak/decimal` and `segmentio/encoding/json`. For a
  fork or another library, add a `typeMapping` entry; those still match by short
  name (#983, thanks @ezherulutas in #1002).
- **More `validate` limits on lists and maps are documented.** `gte=1,lte=5` on
  a list gives `minItems: 1` and `maxItems: 5`, as `min` and `max` already did.
  `min`, `max`, `len`, `gte` and `lte` on a map give `minProperties` and
  `maxProperties` (#973, thanks @shihabulminhaz in #975).
- **A `validate` limit on a field of a named slice or map type is documented.**
  With `type Names []string`, `validate:"max=5"` on a `Names` field was dropped.
  It now gives `allOf: [$ref]` with `maxItems: 5` beside it, so the shared
  `Names` component keeps no limit of its own (#974, thanks
  @shihabulminhaz in #985).
- **`validate` rules after `dive` are documented on map values.** `dive,max=5` on
  a `map[string]string` gives its `additionalProperties` a `maxLength: 5`, as it
  does a list's `items`. Rules between `keys` and `endkeys` belong to the keys
  and are left out (#979, thanks @shihabulminhaz in #986).
- **A map with a non-string key keeps the type of its values.** `map[int]string`
  was a bare object. It now has `additionalProperties`, as `map[string]string`
  does, and so do maps keyed by a named string or integer or by a type with
  `MarshalText`. A key `encoding/json` cannot write still gives a bare object
  (#978, thanks @shihabulminhaz in #988).
- **fiber responses streamed with `SetBodyStream` or `SetBodyStreamWriter` are
  documented.** They had only the no-response placeholder. They are now a `200`
  with the Content-Type the handler declares, before or after the stream, or
  fasthttp's `text/plain` default. Other headers set after the stream are kept
  (#902, thanks @jay23606 in #945).
- **`schema.nullableWhenNil` covers named types.** A field or response body of a
  named slice, map, pointer or interface type now admits `null`, as an unnamed
  one did. Types with their own `MarshalJSON` or `MarshalText` don't (#948,
  thanks @Gamttae in #960).
- **Text helpers that fall back to `text/plain` honour a declared Content-Type.**
  fiber's `c.SendString`, gin's `c.String` and echo's `c.String` set `text/plain`
  only when the handler has declared no Content-Type yet, but were documented as
  `text/plain` after `application/json` and as both `text/csv` and `text/plain`
  after `text/csv`. A declaration ahead of the helper is now the body's media
  type, and `text/plain` is documented only when nothing was declared. fasthttp's
  `SetContentType` (on the request context and the response header) and fiber's
  `c.Type(ext)` are now read as Content-Type declarations too; `c.Type` reads
  its extension through a fixed table, and an extension the table lacks or one
  decided at runtime documents the response without a media type rather than a
  guessed one (#956).

## [0.5.17] - 2026-12-23

Numbers carry their width: Go integers and floats are documented with their
sized format (`int64`, `int32`, `double`, `float`), so generated clients no
longer overflow on large IDs. Types read through a constructor, a struct field
or a package-level variable are one component named by their package, and
default operationIds no longer repeat the import path. Component names and
operationIds can change on regeneration; see Changed and Fixed.

### Added

- **Numeric formats.** Every Go integer and float was documented as a bare
  `type: integer` or `type: number`, so client generators such as
  openapi-generator's Java and Kotlin targets picked a 32-bit int and an `int64`
  ID above 2^31 overflowed. Numbers now carry their width: `int`, `int64` and
  `uint32` are `format: int64`; `uint` and `uint64`, which reach past `int64`,
  are `format: uint64`; the smaller integers, `rune` and `byte` are `format:
  int32`; `float64` is `double` and `float32` is `float`. The format is the same
  for a field, a slice element, a map value, a named type and a top-level body.
  `[]byte` stays a base64 string, a `typeMapping` entry still wins, and a route
  constraint such as `:id<int>` never adds a numeric format and drops one only
  when it changes the parameter's type (a Go-typed `int64` param keeps `format:
  int64`; `:id<uuid>` still states `format: uuid`). A constraint now refines the
  parameter's own copy of its schema, so retyping a param mapped through
  `typeMapping` no longer rewrites that mapping for every other use (#915).

### Changed

- **An unresolved `any` or `interface{}` is an empty schema (`{}`), not
  `type: object`.** The object constraint rejected valid scalar and array values
  that such a field can hold. Maps stay objects, and `error`, `struct{}` and a
  literal `nil` are unchanged. A spec that documented these as objects now
  accepts any value there (#913, thanks @kiqicc in #918).

### Fixed

- **The default operationId no longer repeats the import path.** A handler
  selected through a package whose declared name differs from its directory
  (`package uipkg` in `ui/`, a `go-foo` directory) got
  `example.com/m/ui.example.com/m/ui/uipkg.Fn`; it is now
  `example.com/m/ui.Fn`. The qualifier is recognised by the package's recorded
  name rather than by guessing it from the last path segment. (#909) An
  `overrides` entry is matched on that same name, so an entry written against
  the old doubled form must be updated to the new one. A package under a
  major-version directory (`.../v2`) whose name differs is not covered yet.
- **A type a constructor returns is one component, named by its package.** A
  call's result was typed as written in the callee's signature (`*listResponse`),
  so the same Go type became a bare-named component beside the
  package-qualified one a composite literal produced, and another package's own
  `listResponse` collided on the bare name. The result now takes the call's
  static type, qualified by its package (#908). Component names in a generated
  spec change where they were bare, so a client generated from the spec sees the
  new names. `typeMapping` and `externalTypes` still match Go type names, but a
  hand-written `$ref` inside a mapping's `openapiType` that points at a
  generated component by its old bare name must be updated to the qualified
  name, and a `goType` key that only matched a call's result through its bare
  name now needs the package-qualified type, as it already did for composite
  literals.
- **A type read through a struct field is one component, named by its
  package.** A body such as `Encode(res.Body)` was typed with the field's own
  package trimmed (`Article`), so it became a bare-named component beside the
  package-qualified one `Encode(Article{})` produced. Another package's
  `Article`, read through that package's own struct, landed on the same bare
  name and was documented with the wrong fields. A field selector now takes its
  static type, qualified by its package and, on a generic struct, instantiated
  (#906). As with #908, component names change where they were bare. A
  `default` response that repeated a known status's body is no longer emitted
  where the duplicate component used to keep it alive.
- **A body read through a package-level variable keeps its package.** A
  selector such as `models.Default` was typed by the variable's bare type name,
  so the same Go type became a bare-named component beside the qualified one,
  and two packages' `Article` types collided. Every package-level variable is
  now typed by its qualified static type (#935, thanks @Gamttae in #937).
- **`typeMapping` applies to a field whose named type has a basic underlying
  kind.** A mapping for `money.Amount` (a named `int64`) was skipped because the
  field was flattened to its underlying kind first. The mapping is now checked
  on the declared type, configured schemas are copied per use, and a mapped type
  used on a second field no longer leaves a `$ref` to a component that was never
  generated (#930, thanks @Gamttae in #938).
- **A field tagged `json:",string"` is documented as a string.**
  `encoding/json` sends an integer, float, boolean or string field with the
  `string` option as a quoted string, looking through one pointer, but the field
  kept its numeric or boolean schema. It is now `type: string` (#912, thanks
  @tonycoder-hub in #916).
- **A raw body written with `WriteString` is documented.** Gin's
  `c.Writer.WriteString(...)` and Fiber's `c.WriteString(...)` send raw bytes,
  but the operation showed the default JSON placeholder. Both are now read like
  the other raw writes, with the media type taken from a constant string where
  there is one (#904, thanks @kiqicc in #917).
- **`apispec --version` prints the copyright line once** (#910, thanks
  @jay23606 in #927).
- **`nullableWhenNil` reaches a top-level response body.** With the option on,
  `var items []Item` written straight to the response was documented as
  `type: array` while the server sends `null`. A body whose variable can still
  be nil where it is written (declared with no value, assigned `nil`, or only
  appended to since) is now `anyOf: [<schema>, {type: "null"}]`, on every
  framework. A literal, `make`, `new`, a body filled through its address and one
  of unknown origin stay plain. Off by default, so nothing moves unless it is
  set (#914).
- **The verbose wrapper log line names the roles a wrapper really fills.** It
  showed only the first role found, which could be one that was never applied;
  it now lists every applied role, and an incomplete wrapper still names what
  it has (#663, thanks @namanraii in #919).

## [0.5.16] - 2026-12-21

WebSocket and Server-Sent Events endpoints are documented as what they are, a
`101` upgrade and a `text/event-stream` stream, instead of a placeholder JSON
operation. A proxied response is documented, not only its error branch, and
methods and helpers that register routes keep their verbs and handlers.

### Added

- **WebSocket endpoints.** A handler that upgrades its connection, with
  gorilla/websocket, coder/websocket, nhooyr.io/websocket or gofiber's
  websocket middleware, was documented as an ordinary `GET` with a placeholder
  JSON body. It now documents `101 Switching Protocols` and
  `x-websocket: true`, beside any status it writes before upgrading. An upgrade
  in a helper the handler calls counts; an `Upgrader` that is only declared does
  not. A gofiber handler built into a variable before it is registered is not
  found yet. `framework.upgradePatterns` adds a house upgrader (#371).
  A handler registered with no verb, like the stock gorilla example
  `m.HandleFunc("/ws", h)` or `http.HandleFunc("/ws", h)`, is documented as
  `GET`, the handshake's verb, rather than the `POST` default or a verb read
  off its name. An explicit verb and a `switch r.Method` arm keep theirs, and a
  handler registered both with and without a verb keeps both operations (#896).
- **Server-Sent Events endpoints.** gin's `c.SSEvent`, directly, inside a
  `c.Stream` closure or in a helper the handler calls, was documented with a
  placeholder JSON body. It now documents `200 text/event-stream` (or the
  status a `c.Status` sets ahead of it). On every framework, an event stream is
  documented as text (`type: string`) rather than binary, including a handler
  that declares `Content-Type: text/event-stream` and writes the frames itself.
  A flush loop with no `Content-Type` is not read as an event stream (#374).

### Fixed

- **A header named through another module's constant is read.** A constant
  declared in a dependency, such as `echo.HeaderContentType` or
  `echo.HeaderXRequestID`, now resolves to its value. Before, an echo handler
  that declared its media type with `Header().Set(echo.HeaderContentType, ...)`
  declared nothing, and a header parameter read through such a constant was
  left out (#374).
- **Proxied responses.** A handler that copies an upstream response
  (`w.WriteHeader(resp.StatusCode)` then `io.Copy(w, resp.Body)`) documented
  only its error branch. A status written from a value that cannot be read
  (`WriteHeader(resp.StatusCode)`, `c.Status(...)`) is now a `default`
  response, with the `Content-Type` declared ahead of it, on net/http, gin,
  echo and fiber. A write to a recorder or buffer is not the
  handler's own response, but one that sets a status the handler never wrote
  can still surface as that response (#828).
- **Handlers held in an `http.Handler` value document only what it can hold.**
  A route registered with an interface value whose assignment could not be
  pinned documented every implementer in the module, including ones never
  assigned to it. The values assigned to the variable now decide: one value,
  the set of them, or a `default` response when the set cannot be read (an
  address taken, a struct field) (#814).
- **A method that registers routes keeps their verbs.** A method that
  registered its path parameter with a fixed verb (`r.Get(p, h)`,
  `Method("GET", p, h)`, `"GET "+p`) was documented as `POST`, and a method
  registering several routes kept only one of them. Each registration now
  keeps its own verb, path and handler (#850).
- **gin and fiber helpers that register `append(ms, h)...`** documented the
  last middleware as the handler, losing the handler's body, its `200` and
  its summary. The handler is now read from the end of the chain. A chain
  written differently on two paths, or built from a map or a call, names no
  handler rather than a guessed one (#868).
- **A body that goes out as the implicit `200` and a `200` stated on another
  branch are both documented.** A handler that wrote `WriteHeader(http.StatusOK)`
  on one branch and encoded a body without `WriteHeader` on another kept only
  one of the two bodies; the `200` now carries both as an `anyOf`, in either
  branch order. A generic `map[string]any` body filled at run time has no
  known keys and does not join the `anyOf`: the typed body beside it is
  documented instead. A status written from a value that cannot be read, such as
  `WriteHeader(res.Status)` on a branch that returns, no longer takes the
  implicit `200` away from the handler's other bodies: it stays the `default`
  response of its own branch. Two bodies that only defaulted to `200` still do
  not compose; that is #369 (#829).
- **`include` / `exclude` in a config file.** File and package filters
  written in a file passed with `-c` selected nothing; only the flags
  filtered. They now apply, together with the flags, and a config file that
  cannot be read fails before the packages load (#862, thanks @rohan4naik in
  #865). The `functions` and
  `types` filters still have no effect, as flags or in a file (#863).
- **Package variables written by `range` or `++`/`--`** inside a function
  were still read from their initializer, so a header named by one could be
  documented under a name the program replaces. They now count as
  reassigned (#821, thanks @abhinavrastogi2627 in #822).

## [0.5.15] - 2026-12-17

gin and echo static-file routes are documented, and the response headers and
handler values added in 0.5.14 now hold in more projects: ones that use two
frameworks, handlers held in an `http.Handler` variable or an alias type, and
headers set around a `break` or `continue`. String enum values keep their full
text.

### Added

- **gin and echo static-file routes.** gin `Static`/`StaticFS`/`StaticFile`/
  `StaticFileFS` and echo `Static`/`StaticFS`/`File`/`FileFS` registered
  nothing. They are now `GET` operations with an opaque binary body and a 404,
  under any group prefix. A directory form ends in a required `{filepath}`
  path parameter for the file it serves (`Static("/assets", dir)` documents
  `/assets/{filepath}`); a single-file form takes none, and echo's
  route-local middleware on `File`/`FileFS` sets its security. A prefix read
  only at runtime is reported rather than documented at the root. A route
  pattern can now name the catch-all its registrar appends with
  `pathCatchAll:` (#799).

### Fixed

- **Response headers and media types in mixed-framework projects.** A module
  that uses two frameworks (gin beside gorilla/mux, say) documented the
  second one's routes without the headers their handlers set, and with a
  default media type in place of the `Content-Type` they declared. Both
  frameworks' declarations are now read (#803).
- **Handlers held in an `http.Handler` variable.** A route registered with an
  interface value documented the first implementer found in the module. One
  provable assignment now narrows the route to that implementer; otherwise
  the candidates' responses are documented together, as an `anyOf` where they
  differ. The `operationId` comes from the method and path instead of the
  interface type (#793).
- **Handler values of an alias type** (`type A = B`) documented no parameters
  or responses. The alias is now followed to the type whose `ServeHTTP` runs,
  through alias chains and across packages (#794).
- **Summaries for handlers passed as struct literals.** `mux.Handle("/x",
  health{})` now takes its summary from the doc comment on `ServeHTTP`, as a
  handler variable already did (#792).
- **Headers set after a `break` or `continue`.** A header written after a loop
  or switch was also documented on the response of a branch that had already
  left it, and left off responses it does follow. Both are fixed (#806).
- **A header named by a reassigned package variable.** When a function
  literal at package level overwrote the variable, the header was documented
  under the variable's initial value. A name known only at run time is now
  left out (#801).
- **String enum values keep their exact text.** A constant longer than about
  70 characters was cut short with `...`, and one holding a quote, a backslash
  or a line break was documented with Go's escapes still in it (#818, thanks
  @ZYZ666-RGB in #819).
- **Constants survive a saved metadata file.** String, float and large integer
  constants written to metadata YAML loaded back empty. They now load with
  their value; generated specs were not affected (#802).

## [0.5.14] - 2026-12-14

Responses now carry their headers, and more registration styles become
routes. A header a handler sets (`Location`, `X-Total-Count`, `Retry-After`,
`WWW-Authenticate`) is documented on the response it precedes. httprouter is a supported framework;
gin `Handle`/`Any`, echo `Add`/`Any`/`Match`, gin `Match` and fiber `Add`/`All`
registrations are documented; handler values passed as struct literals are
followed into `ServeHTTP`; and Go `Deprecated:` doc comments mark operations,
schemas and fields `deprecated: true`.

### Added

- **Response headers are documented.** A header the handler sets —
  `Location` on a 201, `X-Total-Count` and `Link` on a list, `Retry-After` on
  a 429 — is emitted under `responses.<status>.headers`, on every framework,
  through the calls Content-Type declarations are already read from
  (`responseContext.contentTypeWrites`). It goes with each response the write
  always precedes, including a helper the handler calls first, and never adds
  a response of its own; a constant value is the example. A runtime header
  name, `Content-Type`, a header on an outbound request and one set after the
  status went out are left out (#363). A raw-string or escaped string literal
  is now read as Go reads it, which also applies to media types and other
  constants read off a call.
- **julienschmidt/httprouter support.** A project routing with httprouter
  documented no paths at all. Its verb methods (`router.GET(path, h)`),
  `Handle(method, path, h)` and the `Handler`/`HandlerFunc` adapters are now
  routes; `:id` and `*filepath` segments become path parameters, read through
  `ps.ByName` or `httprouter.ParamsFromContext(ctx).ByName`; request bodies,
  responses and handler-wrapping auth are read as for net/http handlers (#378).
  `router.ServeFiles("/static/*filepath", fs)` is documented as `GET` with an
  opaque binary body; a route pattern can now fix its verb with `method:` for
  a registrar that names it nowhere (#784).
- **`deprecated: true` from Go doc comments.** A deprecated endpoint, type or
  field was indistinguishable from a current one. A doc-comment paragraph
  starting `Deprecated: ` (Go's convention) now marks the handler's operation,
  the type's component schema, or the field's property deprecated; swaggo's
  `@Deprecated` marks the operation. The match is exact, so the word in prose
  marks nothing, and it holds under `excludeTypeComments` (#358).
- **Verb-argument registrations.** gin `Handle(method, path, h)` and
  `Any(path, h)`, echo `Add`/`Any` and fiber `Add`/`All` registered nothing.
  They are now routes. `Any`/`All` never fix the verb: a handler that
  dispatches on `r.Method` still splits per verb, a handler name carrying a
  verb (`deleteWidget`) is inferred as before, and only then does the default
  verb apply. A verb OpenAPI cannot
  hold (e.g. `PROPFIND`) is left out instead of becoming POST (#766).
- **echo and gin `Match`.** `e.Match([]string{"GET", "POST"}, path, h)` is
  documented as one operation per listed verb. A list held in a local
  variable resolves; one that cannot be read (a package var, a reassigned
  slice, a call result) is left undocumented rather than guessed (#772).

### Fixed

- **Handler values are followed into `ServeHTTP`.** A handler passed as a
  composite literal (`mux.Handle("/x", health{})`, `&health{}`,
  `pkg.Handler{}`) or as a value variable documented the route with no
  parameters, bodies or responses. Its `ServeHTTP` is now traced, honouring
  Go method sets: a value resolves only value-receiver methods (#783).
- **A string body built with `+`** (`http.Error(w, "bad "+r.URL.Path, 400)`)
  documented the response with no content. It is now `text/plain` with a
  string schema (#661).
- **A helper that overwrites its parameter** (`v = map{"data": v}; Encode(v)`)
  no longer documents the caller's argument type as the body (#662).
- **`path.Join` in a registration path.** A wrapper registering
  `path.Join("/fixed", p)` dropped the route or documented `/{path}`. The
  join now resolves argument by argument and is cleaned the Go way. An
  argument that cannot be resolved turns the whole join into one `{path}`
  placeholder rather than a partial path; such a route is dropped unless a
  known prefix locates it, as in `/v1/{path}` (#708, #720).

## [0.5.13] - 2026-12-11

Router prefixes stay right when the same helper is reached from several
places. A group or sub-router passed through forwarding functions, returned
by a mount helper, or mounted at a prefix parameter now gets its own prefix at
each call site, instead of every prefix at once, none, or an extra
`/{param}/...` copy. A group prefix built by a method call
(`r.Group(conf.BaseUri("/api/v1"))`) resolves to its value, which fixes the
v0.5.12 regression that put 137 of photoprism's 140 operations under an
undeclared `/{path}/...`. Peak memory on large projects is lower than in
0.5.12, though still above 0.5.11.

### Fixed

- **A group prefix built by a method call resolves.** `r.Group(conf.BaseUri("/api/v1"))`
  documented every route under an opaque `/{path}/...` with no matching
  parameter, an invalid spec. It now documents `/api/v1/...`. On photoprism, all
  142 operations sit under `/api/v1`; v0.5.12 put 137 of 140 under `/{path}`
  (#686).
- **A router forwarded from several sites gets one prefix per site.** A group
  derived from a forwarded parameter (`g := api(p)` called as
  `mountTwo(r.Group("/ta"))` and `mountTwo(r.Group("/tb"))`), a chi sub-router
  passed the same router by two forwarding functions, and a forwarded mount
  helper's prefix are now bound per invocation instead of merged or lost
  (#702, #703, #753).
- **A mount helper's returned group lands in the caller's frame.** A group
  returned by a helper called from two sites keeps each site's prefix when the
  caller registers on it directly. When the caller passes it on to a register
  helper, its routes no longer appear under every invocation (#756, #760).
- **No phantom `/{param}/...` copy for a helper mounted at its prefix
  parameter** from two call sites (#697).
- **Mount prefixes survive more wiring shapes:** a router returned from a
  multi-value call (#717), a mounted field of a router held in a local (#716),
  and a multi-value assignment of two constructor calls
  (`c1, c2 := New(), New()`), which used to mount every route under both
  prefixes (#711).
- **Security from a `Use` on a struct-field router no longer leaks** onto a
  sibling field router's routes (#740).

### Performance

- **Peak memory on large projects is lower.** The change behind it leaves the
  generated spec byte-identical; it cut gitea's peak RSS from 4.03 GB to 3.75 GB
  (-7%) and photoprism's from 1066 MB to 974 MB, measured against main just
  before it. Against the figures recorded for 0.5.12 (3.35 GB in 0.5.11, 3.95 GB
  in 0.5.12), that recovers about a third of the increase tracked in #742.

## [0.5.12] - 2026-12-03

Routers keep their prefixes through the helpers real services wrap them in.
A group or router returned by a helper, forwarded through helpers, held in a
package-level variable, embedded in a struct, stored in a field, or mounted
through a wrapper's own `Mount`, through `http.StripPrefix` or through
middleware around it now documents its routes under the right path, and a
helper called from several places prefixes each call's routes with that
call's group. Handlers in a local variable, a closure, or forwarded with
`append(c.h, h...)` are documented, and a status or `Content-Type` set before
a helper call applies to the body the helper writes. On a large project this
costs about the same CPU as 0.5.11 and runs faster, with more routes found.

### Added

- **Parameters bound from a whole struct are documented.** Binding a struct
  and letting its tags name the parameters is the idiomatic way to read a
  query string in gin, echo and fiber, and it produced no parameters at all
  (and a "not found in the code" warning on the path variable). gin's
  `ShouldBindQuery`/`ShouldBindUri`/`ShouldBindHeader` (and their `Bind*`
  forms), echo's `Bind` and `DefaultBinder.Bind{PathParams,QueryParams,Headers}`,
  and fiber's `QueryParser`/`ParamsParser`/`ReqHeaderParser` now document one
  parameter per field, with each binder's own rules: untagged embeds promote,
  gin and fiber bind an untagged field under its Go name while echo skips it,
  echo's `Bind` reads the query string only for GET, DELETE and HEAD, and
  `validate:` (and gin's `binding:`) rules set `required` and constraints. A
  config pattern opts in with `structBindings` (#355).
- **gorilla/schema struct decoding is documented** for net/http, chi and
  gorilla/mux. `decoder.Decode(&q, src)` reads whatever map it is handed, so
  the location follows the source: `r.URL.Query()` documents query parameters,
  `r.Form`/`r.PostForm` a form body (or query parameters on a GET), and the
  query of a URL built elsewhere (`url.Parse(cfg).Query()`) documents nothing.
  The source is followed through local variables and wrapper parameters.
  gorilla/schema's `,required` and `,default:<v>` options are read, with the
  default converted to the field's type. A struct binding opts in to a source
  check with `sourceRegex`/`sourceArgIndex`, and to tag options with
  `optionRequired`/`optionDefault` (#602).

### Changed

- **The generated `info` block no longer carries apispec's own details.**
  Every spec used to name the tool's author as its `contact` (name, URL and
  email) and append an apispec copyright notice to `info.description`, so a
  published document advertised someone else as the API's contact. `contact`
  is now emitted only from `--contact-name`/`--contact-url`/`--contact-email`
  or the config's `info.contact`, and `description` is exactly what you set.

### Fixed

- **A route registered on a router returned as a literal-assigned local keeps
  its mount prefix.** `func Named() *Router { r := &Router{}; return r }`
  traced the origin to the callee's `r`, which no call produced, so the route
  lost the prefix its caller mounted it under. A returned local that only ever
  holds a composite literal now behaves like `return &Router{}`: the caller's
  own variable is the origin (#712, thanks @redwing509 in #715).
- **gin request bodies document their `binding:` rules.** gin validates with
  the `binding` struct-tag key, but body schemas read only `validate:`, so a
  body declared the gin way (`binding:"required,min=3"`) listed no required
  fields and no constraints. The key is now a framework setting,
  `framework.validateTags`, read by body schemas and struct-bound parameters
  alike; the gin preset sets `binding`, and a mixed project keeps it when gin
  is not the primary framework. A struct-level validation note on a `_` marker
  field reads it too (#600).
- **A required form field is listed once in the form body's `required`.** A
  form body built from parameters the walk met several times took one
  `required` entry per occurrence (#602).
- **A `validate:` tag's rules end at its own closing quote.** Everything after
  `validate:` to the end of the struct tag was read as rules, so a later key's
  text became a constraint: `validate:"required" json:"date"` gave the field a
  date `pattern`, and a field named `uuid` or `url` gained that format. The
  `min:`, `max:`, `regexp:` and `enum:` keys had the same flaw: they were found
  anywhere in the tag (`example:"min:5"` set a minimum) and cut at the first
  space (`regexp:"^a b$"` became `^a`). Each key is now read as its own key,
  whole. This affected request and response body schemas as well as bound
  parameters.
- **The JSON output is a valid OpenAPI document again.** Go's JSON encoder
  ignores the inline setting the YAML encoder honours, so every synthesized
  path parameter wrote its `x-warning` under an `"Extensions"` key the
  Parameter Object forbids. JSON is the CLI's default output, and it was
  invalid in 75 of 163 fixtures while their YAML was fine. Extensions are now
  sibling keys in both formats (#589).
- **`info.license` is no longer emitted with an empty name.** A run without
  `--license-name` wrote `license: {name: ""}`, which stricter validators
  reject. The license is now omitted unless a name is known, and a
  `--license-url` given without one is dropped with a warning (#589).
- Every fixture's generated spec is now validated against the official
  OpenAPI 3.1 document schema, as both JSON and YAML, so a whole-document
  validity regression fails CI (#589).
- **Raw bytes with no declared `Content-Type` are documented as what the
  server sends.** They were `application/json` with `format: byte`, a base64
  string that no server ever sends. net/http, gin and echo sniff the bytes, so
  a constant such as `w.Write([]byte("OK"))` is now documented under exactly
  the type the server picks (`text/plain; charset=utf-8`). fiber sends
  `text/plain` whatever the bytes are. Bytes that can't be seen statically keep
  `application/json` with an unknown schema, and a declared
  `application/json` now counts instead of being ignored (#596).
- **A `Content-Type` declaration describes only the bytes on its own call
  chain.** It used to wait in its default 200 slot, so a shared error
  responder's declaration could take over another branch's 200, and its
  `WriteHeader(err.Code)` body landed under 200 whenever the code did not
  resolve. A declaration a body displaced also passed that body its entry
  site, so a method-split route showed another method's body (#596).
- **gin, echo and fiber's own response writers are read.** Only net/http's
  `w.WriteHeader`/`w.Write` were patterns, so the bytes written through
  gin's `c.Writer.Write`, echo's `c.Response().Write` and fiber's
  `c.Send`/`c.Write` documented nothing. A `Content-Type` declared beside them
  had nothing to pair with, and the status set by `c.Writer.WriteHeader` or
  `c.Response().WriteHeader` was lost: an echo handler that commits a 201 and
  then sends a file was documented as 200. These writers now behave like
  net/http's (#576).

- **A handler closure held in a local variable is documented.**
  `h := func(c *gin.Context) {...}; r.GET("/geo", h)` found the route but
  documented no parameters or responses, where the same literal written
  inline was fully documented. The variable now resolves to its closure, also
  through a helper's parameter and as `var h http.HandlerFunc = func…`. A
  variable reassigned between two closures stays unresolved rather than
  naming one of them (#610).
- **A closure declared in an `if`, `switch` or `for` initializer no longer
  names a later handler.** In `if h := func…; h != nil {}` the name `h` ends
  with the statement, but a later `register(h)` of a different `h` was
  documented with the initializer's closure (#618).
- **An empty sub-path is documented at the prefix, without a trailing
  slash.** `users := api.Group("/users"); users.GET("", h)` is served at
  `/users` by gin, echo and fiber but was documented as `/users/`, so a
  generated client called the wrong URL. An explicit `"/"` still documents
  the trailing slash its router registers (#609).
- **A handler registered at two prefixes, one extending the other, is
  documented at both.** The shorter registration was dropped as an echo of a
  nested mount, losing routes such as
  `/{username}/{reponame}/attachments/{uuid}` on gitea. Only one
  registration reached through nested mounts is collapsed now (#614).
- **Routes mounted through a wrapper router's own `Mount` method keep the
  mount prefix.** A `func (r *Router) Mount(p string, sub *Router)` that
  forwards into chi's `Mount` was not recognised as a mount, so every
  mounted route was documented at the root. A sub-router held in a variable
  (`api := APIRoutes()`) resolves too (#611).
- **A group or router returned by a helper keeps its prefix.**
  `v1 := V1(r); v1.GET("/same", h)` documented `/same` instead of
  `/v1/same`, and a helper that creates, mounts and returns a router
  (`s := Sub(r); s.Get("/x", h)`, or inline `Sub(r).Get(...)`) lost the
  mount prefix. Each call of the helper gets its own prefix, also when it is
  called from a function that was itself handed the router (#633, #639,
  #680).
- **A router forwarded through helpers documents each caller's routes under
  that caller's group.** A router parameter passed on through helpers
  (`WrapReg(parent)` calling `IdReg(parent)`) resolved to the first caller's
  group for every caller, and a second call of the same forwarding helper
  (`PartFwd(pa, "/p1"); PartFwd(d.g, "/p2")`) was skipped entirely (#636,
  #675).
- **A helper taking both a group and a handler documents each route once,
  under the group.** `reg(api, "/x", h)` documented the route twice, under
  the prefix with no handler and unprefixed with the real one, plus an
  `/api/{path}` copy. It is now one route with the handler's parameters and
  responses (#615).
- **A group created inline on a gin engine and passed to a function keeps
  its prefix.** `register(r.Group("/x"))` with `r := gin.New()` documented
  its routes without `/x` (#635).
- **Routes registered through a router embedded in a user struct keep their
  group prefix.** `type Server struct{ *gin.Engine }`, and the same with
  echo's `*echo.Echo` or chi's `chi.Router`, lost the prefix. A responder
  method promoted through an embedded type (`Base.JSON`) now documents what
  it writes, so many operations replace `default` with specific statuses
  (#643).
- **A router built by a factory keeps its mount prefix when the factory's
  local shares the caller's variable name.** `r := NewRouter()` in the caller
  and `r := chi.NewRouter()` inside `NewRouter` sent the mounted routes to
  the root (#628).
- **A router a constructor returns as a literal or a call keeps its
  bindings.** With `func New() *Router { return &Router{...} }`,
  `r := New(); V1(r)` never bound `V1`'s parameter to `r`, so any prefix or
  middleware carried on `r` was lost. When a function's returns disagree,
  the origin stays unresolved rather than guessed (#640).
- **A router field of a parameter keeps its mount prefix.** Inside a helper,
  `r.Mount("/p", sub.ChiRouter)` (or fiber's `app.Mount("/p", s.App)`)
  documented the sub-router's routes unprefixed. With several router fields,
  each mount prefixes only its own field's routes, and a parallel assignment
  `a, b := f(), g()` no longer links both names to the first call (#631).
- **A group stored in a package-level variable keeps its prefix wherever it
  is registered on.** `API = r.Group("/api")` in one function and
  `API.GET(...)` in another function or package documented the route
  without `/api`, sometimes twice, including when the registration reads
  the registering function's parameters. A variable assigned more than once,
  or with an initializer, stays unprefixed rather than guessed (#582, #685).
- **A route wrapper that adds literal text to the path no longer documents
  the bare caller path.** A wrapper registering `"/v2"+p` or `p+"/"` was
  treated as a plain forwarder, so `/orders` was documented instead of
  `/v2/orders`. `path.Join("/fixed", p)` is now reported as built at runtime
  instead of documented wrongly (#630).
- **Nested groups with unresolved or repeated prefixes each keep their own
  segment.** `g.Group(f()).Group(f())` collapsed into a single `{path}` and
  a literally repeated `/v1/v1/x` into `/v1/x`; they now document
  `/{path}/{path2}/leaf` and `/v1/v1/x` (#690).
- **An unresolved prefix placeholder no longer repeats a route's parameter
  name.** A group whose prefix is computed at runtime, over a route with its
  own `{path}`, gave `/{path}/folders/import/{path}`, an invalid template
  that merged two parameters into one. The prefix's placeholder is renamed
  (`/{path2}/folders/import/{path}`) and the route keeps its own name (#687).
- **A verb-first gorilla/mux chain no longer adds a phantom POST.**
  `r.Methods("PUT").Path("/x").HandlerFunc(h)` also documented `POST /x`, or
  `POST /{path}` under an unresolved prefix (#691).
- **A verb passed to a registration through a helper's parameter is
  resolved per call.** `func reg(r *mux.Router, m string) { r.Methods(m)… }`
  (or chi's `r.Method(m, …)`) documented every route as POST. Repeated calls
  of one helper no longer collapse into one, and a value that is not an HTTP
  verb keeps the POST default (#694).
- **A router mounted through `http.StripPrefix` is documented under its
  prefix.** gorilla/mux's
  `r.PathPrefix("/api").Handler(http.StripPrefix("/api", sub))` documented
  `sub`'s routes without `/api`. On net/http, chi and mux, middleware around
  the strip (`Handle("/api/", mw(http.StripPrefix("/api", sub)))`) also
  dropped the prefix and added a phantom `POST /api/` (#696, #734).
- **A net/http sub-mux mounted without `StripPrefix` keeps its own paths.**
  `mux.Handle("/p/", sub)` was documented under `/p` although `ServeMux`
  never strips the prefix, and a router passed as a handler invented a POST
  route at the mount pattern. Only `Handle(p, http.StripPrefix(p, sub))`
  composes the prefix now (#730).
- **Router-scope middleware secures only the router it is called on.**
  `admin.Use(auth)` also marked `public.GET(...)` in the same function as
  requiring bearer auth, while `local := admin; local.Use(auth)` secured
  nothing. Groups derived from the router still inherit its `Use` (#718).
- **A handler forwarded through `append(c.h, h...)` is documented.** The
  builder shape behind gitea's `Combo` left those routes empty, and a
  variadic parameter received only its first argument, so a middleware was
  documented as the endpoint (#612).
- **Responses inside a method handler are paired like a function's.**
  Methods recorded no control flow, so an early-return error in
  `func (h *H) Create(...)` could not be told apart from the success
  response; it now documents `201` and `400` as separate responses, and
  alternative arms become an `anyOf` (#617).
- **A status or `Content-Type` a handler sets before calling a helper
  applies to the body the helper writes.** `w.WriteHeader(201);
  writeItem(w, item)` documented the body under `200` or `default`, and a
  `Content-Type: application/pdf` set in the handler left a phantom `200`
  beside the helper's real status. A status or declaration set after the
  call, or in a branch that does not cover it, still does not apply
  (#622, #665).
- **A declared `Content-Type` becomes the media type of the body encoded
  after it.** `w.Header().Set("Content-Type", "application/problem+json")`
  followed by `json.NewEncoder(w).Encode(p)` documented the body under
  `application/json` plus an empty phantom `200`. chi's `render.JSON` is
  recognised as setting its own type, and a declaration in only one branch
  behaves as before (#652).
- **A plain-text writer reached through a method no longer documents a stray
  `application/json` body.** `ctx.PlainText(...)`,
  `http.Error(b.Resp, ...)` and interface-dispatched writes documented JSON
  beside `text/plain`, and an overridden `Content-Type` left phantom `200`
  bodies (#645).
- **A response argument derived from a parameter no longer documents the
  parameter's type.** A wrapper calling `http.Error(w, "bad "+r.URL.Path,
  400)` documented `*http.Request` as the response body; only an argument
  that is the parameter itself maps to it now, and redirects lose a bogus
  JSON string body (#659).
- **A helper's reads on a value it was handed stay on the routes that call
  it.** With `v := requestValues(r)` in two handlers and
  `readVerbose(v, &b)` in only one, `verbose` was documented as a query
  parameter on both routes (#649).

### Performance

- **A large project generates at about v0.5.11's CPU cost while documenting
  more routes.** Bare type names are resolved through one index built once
  instead of a scan of every package per lookup, enum detection indexes a
  package's constants once instead of rescanning the package per type, and
  handlers forwarded with `h...` inside the route they came from are no
  longer walked twice (#721, #722, #688). Against 0.5.11 on gitea, CPU work
  is within 2% and generation is about 20% faster in wall time, with 77 more
  paths documented; photoprism uses 3% less CPU. Peak memory on gitea is
  about 18% higher (3.35 GB to 3.95 GB); that is tracked in #742.

## [0.5.11] - 2026-10-10

More of what a handler sends gets documented, as what it is. Every renderer
variant now documents its body: echo's `*Pretty`/`*Blob`/`JSONP`/`Render`,
gin's `IndentedJSON` family, `JSONP` and `TOML`, fiber's `XML`/`JSONP`/`Render`,
and file downloads on every framework, which used to document nothing.
Redirects document their status instead of their URL as a JSON body. A
status held in a local variable resolves, routes registered from `init()`
are found, and a served `openapi.yaml` is documented as YAML rather than a
base64 JSON string. A `--config` file's lists now add to the built-in ones
instead of silently replacing them: on a ~720-operation service, a config
exported by an earlier release had disabled every pattern 0.5.10 added.

### Fixed

- **A status held in a local variable is documented.**
  `code := http.StatusConflict; c.JSON(code, v)` documented `default` on every
  framework, where the same status written inline documented `409`. A
  variable now resolves to the values that reach the call, judged on control
  flow rather than on every assignment the function makes. That also corrects
  two cases that read as alternatives: a value overwritten before the call
  (`code := 200; code = 201` documented both, now only `201`), and an arm that
  returns before the call (its value no longer leaks onto the success
  response). A value computed at runtime stays undetermined, including one
  from a call that merely mentions a status (`OptionalArg(status, 303)`). The
  same rule lets a path variable rewritten before a registration take the value
  it holds there, so a reused builder variable and a shadow declared in the
  registration's own block now resolve. (#579)

- **Every renderer variant documents what it writes.** The renderer patterns
  matched a closed list of names, so the variants outside it documented no
  response at all:
  - echo's `JSONPretty`, `JSONP`, `XMLPretty`, `Render`, the `JSONBlob`,
    `JSONPBlob`, `XMLBlob` and `HTMLBlob` raw-bytes variants, and `File`,
    `Attachment` and `Inline`;
  - gin's `IndentedJSON`, `SecureJSON`, `AsciiJSON`, `PureJSON`, `JSONP`,
    `TOML`, `File`, `FileAttachment` and `FileFromFS`;
  - fiber's `XML`, `JSONP`, `Render`, `SendFile` and `Download`;
  - net/http's `ServeFile`, `ServeFileFS` and `ServeContent`.

  Each now carries its own argument shape and media type. A file sender
  documents `200` with bytes under `*/*`, since the media type depends on the
  file. `Redirect` on echo, gin and fiber documents its status with no body;
  its URL used to be documented as a JSON body; fiber's 302 applies only
  when the status is omitted. gin's `c.Status(code)` and fiber's
  `c.SendStatus(code)` now document their status, where both used to document
  nothing; `SendStatus` also documents the status message fiber sends as a
  `text/plain` body. A status set before a file is sent carries the file on
  net/http, echo and fiber, which keep it; gin replaces it with 200. (#578)

- **Routes registered from an `init()` function are documented.** Expansion
  started only from `main`, and nothing calls `init`, so every route it
  registered was missing. That includes the plugin shape, an `init` in a
  package that `main` only blank-imports. Package `init` functions are now
  roots too, and a router group created inside one keeps its prefix
  (`v1 := r.Group("/v1")` in `init` used to document `/health` instead of
  `/v1/health`). Several `init` functions in one package are recorded as
  distinct functions (`init`, `init#1`, …), so a local group in one no longer
  hands its prefix to another's routes. Still open: routes registered from a package-level var
  initializer (`var _ = register(...)`, #581), and a group stored in a
  package-level var by one function and registered on from another (#582).
  (#580)

- **Raw bytes under a declared YAML, XML or text media type keep it.** A
  handler that sets `Content-Type: application/yaml` (or `application/xml`,
  `text/plain`) and writes the bytes itself was documented as
  `application/json` with a base64 string. The declaration was dropped on the
  grounds that a serializer would describe the body, even when none ran. The
  common case is a service serving its embedded `openapi.yaml`. The
  declaration is now kept tentatively, and pairing decides: beside raw bytes it
  is their media type, beside a serializer's body that body documents itself,
  and alone it documents nothing, as before. gin's `c.Data` and echo's `c.Blob`
  under those types are bytes too. `application/json` is unchanged. A
  declaration beside gin's `c.Writer.Write`, echo's `c.Response().Write` or
  fiber's `c.Send` still documents nothing, since those writes are not
  raw-body patterns yet (#576). A declaration written before a status
  (`Header().Set(...)`, `WriteHeader(201)`, `Write(b)`) now documents the 201
  it went out under instead of an unsent 200, and a branch-assigned status
  passed to `c.Data` keeps the bytes on every status it fans out to. A
  `Content-Type` set after `WriteHeader` is ignored, since the headers were
  already sent; it used to replace the written status with a 200. (#570)

- **A header read off an outbound exchange is not a request parameter.**
  `net/http.Header` is also the header map of every response an `http.Client`
  returns and every request a handler builds. `resp.Header.Get("Retry-After")`,
  inline or through a helper taking `http.Header`, was documented as a request
  header of each operation whose handler reached that client: 5 operations on
  one ~720-operation service. Header reads now apply #552's provenance rule:
  a header is documented only when its map can trace to the request, and a
  read whose origin cannot be placed is still kept. A `*http.Response` stops
  that walk wherever it meets one, so the response to a request built with
  `http.NewRequestWithContext(r.Context(), …)` is placed too, although that
  request was handed the request's context. Reading a header back off such an
  outbound request is still documented (#574). (#569)

- **A list in `--config` adds to the built-in list instead of replacing it.**
  #524 layered a config over the detected framework key by key, but a YAML list
  still decoded as a replacement. A config adding one response pattern for a
  house helper lost every built-in response pattern, and operations that were
  documented correctly fell to a bare `default:` object. A config frozen by
  `--output-config` kept replacing each later release's lists with its own, so
  on a ~720-operation service none of 0.5.10's media-type, destination-gate,
  header/cookie/form-param or `Handle`/`HandleFunc` patterns took effect. Both
  exited 0 with no warning. Every list under `framework:`, including the nested
  `requestContext`/`responseContext` ones, and `externalTypes` now puts the
  file's entries ahead of the built-ins: yours is tried first, the built-ins
  still handle every call yours does not claim, and a copy of a built-in changes
  nothing. `framework.replaceDefaults: [responsePatterns]` replaces a list on
  purpose, and a misspelt name fails the run. An entry that overrides a built-in
  for the same call is logged, which is how a stale exported pattern shows up.
  (#571)

### Documentation

- **`schema` is documented, and the merge section matches the tool.**
  CONFIGURATION.md gains the `schema:` section that LIMITATIONS.md linked to.
  "How config is loaded and merged" said a config replaced the detected
  defaults, which had not been true since #524. It now describes the layering
  and advises writing only what differs rather than starting from a full
  `--output-config` dump. (#572)

## [0.5.10] - 2026-09-22

Errors get documented, and what is documented is what the handler does. A
handler's error responses were mostly invisible whenever the framework, not a
context call, writes them: gin's abort family (**21 → 106 of 140 operations**
on one service now document their errors), and the errors echo and fiber
handlers return, constructed or sentinel. At the same time a run of fixes stops
apispec attributing to an operation what belongs to something else — a
third-party client's reply read as the request body, a configuration URI's
query read as parameters, an outbound request's Content-Type read as the
response's, one handler's statuses borrowed by its neighbour. `--strict` turns
the shortfalls a run already reports into a failing exit code for CI, a
`--config` file now layers over the detected framework instead of replacing
it, naming can be made short from the CLI, and apispecui is reorganised by
task. Two changes cut the work on a large service sharply: mount resolution no
longer scans the call graph per node (**25.5s → 0.02s**), and the #550 fix
drops tree expansion roughly 45×.

### Added

- **`--strict`: a shortfall can now fail the build.** Every condition it gates
  on was already detected, and all but one case already printed — what was
  missing is a consequence. In a 16-second CI log a `[security] … not mapped to
  a security scheme` line scrolls past, and its effect is invisible in the spec
  diff to anyone not already looking for it: an operation whose `security` block
  was dropped reads exactly like an operation that genuinely has none. The same
  goes for a route that lost its path, a response that lost its schema, and a
  package that never loaded.

  Five categories, gated together (`--strict`) or separately
  (`--strict=security,paths`, value attached with `=`): `security` (endpoints
  documented as public), `paths` (endpoints missing entirely), `schemas` (the
  operation without its shape), `truncation` (an operation that reads as
  finished and is not), `packages` (a shortfall of unknown size). Separate
  because they are not equally tolerable — a project may accept a truncated
  route while refusing to let an endpoint lose its documented authentication.

  Exit code **3**, not 1: a CI script has to be able to tell "apispec could not
  run" from "apispec ran and the result is below the bar", since the second is
  a spec to look at and the first is a build to fix. The spec is still written,
  and is byte-identical to a non-strict run — the flag decides an exit code,
  never a document — so a failing job can publish the artifact and diff it.

  One deliberate difference from the warning it promotes: the `security` gate
  fires even when no `securityMappings` are configured at all. The stderr line
  stays quiet there because auth detection is effectively off and it would be
  noise on every run; a gate that was asked for is not noise, and a project
  with auth middleware and no mappings is the worst case of this finding, not
  an exempt one. (#297)

- **`schema.nullableWhenNil`: a field the encoder writes as `null` says so.**
  A field whose zero value `encoding/json` writes as null — a nil pointer,
  slice, map or interface — with no `omitempty` is always written, and written
  as `null`. Documenting it as `type: array` claimed a shape the API does not
  guarantee, so a client validating against the document rejected a response
  the server legitimately sent.

  Not pointers alone, which is where this started: a nil `[]T` encodes as
  `null` exactly as a nil `*T` does, and `Items []Item` is on every list
  response there is, while `*[]string` is a double indirection almost nobody
  writes. A string and a fixed-size array cannot be nil and are never widened —
  `[]T` and `[2]T` differ on exactly this and both start with `[`, so the type
  is parsed rather than prefix-matched.

  Encoded as `anyOf: [{…}, {type: "null"}]` rather than
  `type: [string, "null"]`, because that is the only form a `$ref` can take —
  a `$ref` may carry no sibling keywords — and one shape for both saves a
  generated client from handling two. The union wraps the field, so a nil
  `[]string` admits null as an array while its items do not.

  The other half of `requiredFromJSONTags`, and they compose: the same field is
  always PRESENT and sometimes NULL. Enabling `required` WITHOUT this is the
  one combination worse than neither, since the document then insists a field
  is always there and never null while the server sends null.

  Opt-in partly because of a convention it cannot see: many Go services
  deliberately return `[]T{}` rather than nil, so `null` never appears on them
  and widening every array would be noise. (#368)

- **`schema.requiredFromJSONTags`: `required` derived from what encoding/json
  does.** A field with no `omitempty` and no `omitzero` is written on every
  encode, so it is always on the wire — and none of that reached the document.
  On a 452-schema service, **2,233 of 2,900 properties are always sent and not
  one said so**, so a generated TypeScript client null-checked every field and
  got no signal on the ones that really can be absent.

  Presence only: whether a value may be `null` is a separate statement and
  belongs to #368. A `*T` with no `omitempty` is always PRESENT — written as
  `null` — so it is required here and nullable there. A field promoted through
  an embedded POINTER is never required, because encoding/json writes nothing
  at all for a nil embed, which is the one thing the field's own tag cannot
  tell you, and a type that declares `MarshalJSON` contributes none at all
  because its declared fields are not the shape that reaches the wire.
  `validate:"required"` is merged with it rather than replaced.

  **Off by default, and opt-in rather than inferred**, because it states what
  the SERVER SENDS. That is exactly right for a response and an over-claim for
  a request body — a client is not bound by the server's struct tags, and the
  server decodes a payload that omits the field perfectly happily. A type used
  as both therefore declares more than the server enforces, which is a trade a
  project takes on knowingly. (#516)

- **A streamed response body is documented, with the media type the handler
  declares.** Response detection recognises a VALUE being encoded, so a handler
  that streams — a CSV writer, `io.Copy` from a file, any library writing to the
  response writer — had nothing for it to see, and the operation documented no
  success at all. On the reporting service that was 21 downloads and a CSV
  export, the export claiming an endpoint that can only fail.

  The signal is the handler's own `Content-Type`, not which writer it used.
  Enumerating writers does not scale — nine patterns still missed excelize,
  archive/zip and any house streamer — and could only guess the media type,
  where the header states it: a PDF download now documents `application/pdf`
  rather than a per-writer `application/octet-stream`. That closes the
  remaining half of #354 by construction.

  The spellings are config and per framework
  (`responseContext.contentTypeWrites`): net/http's `w.Header().Set`, gin's
  `c.Header`, fiber's `c.Set`, with echo reaching it through net/http — and a
  project with a house context declares its own. The body's schema says bytes
  rather than naming a Go type that was never encoded, and a declaration whose
  value is decided at runtime documents nothing rather than guessing.

  A declaration only counts when it is made ON THE RESPONSE, or a
  `Header().Set` on an *outbound* request would document a body on whatever
  operation reaches it. That check needs `responseContext.writerTypeRegexes`,
  and an empty list disables it — so gin, echo and fiber, which declared none,
  shipped this feature dead: a CSV export there still documented an endpoint
  that can only return 500. All three now declare their own writer (gin's
  `c.Writer`, echo's `c.Response()`, fiber's `c.Response().BodyWriter()` over
  fasthttp rather than net/http), with a fixture per framework. Zero drift on
  the other 138. (#517)

- **A returned error sentinel documents its status.** `return echo.ErrForbidden`
  and `return fiber.ErrNotFound` are answered by the framework's error handler
  with the status the value carries, but a sentinel is a package variable, not a
  call — and every response pattern matches calls — so the status was missing
  while the equivalent `echo.NewHTTPError(403, …)` was documented. A new
  `framework.errorSentinels` block describes them by the package (and type) that
  declares them and a name regex whose first group is a status name
  (`^Err(\w+)$`: `ErrForbidden` → 403); a name naming no status is skipped
  rather than guessed. echo documents the `*HTTPError` it renders, fiber the
  message as `text/plain`. Only the handler's own returns are read, and a status
  the route already documents keeps its description. The other frameworks have
  no such sentinels, so their output is unchanged. (#556)

### Changed

- **apispecui is organised by task.** Configure had grown to 27 collapsible
  sections behind a single divider. They now sit in five groups: Document;
  Types, naming & overrides; Security; Analysis & scope; Detection (advanced).
  A **Jump to** list in the left panel scrolls to each group. Insight's
  Overview reads from "what needs you" down to "how it was read", with a
  sticky jump bar over its five sections. It also gains a **Quality gate**
  card: the strict check every run already computes, per category, gated or
  not, so a gate's effect is visible before it is turned on. Alerts that
  config can fix (an unresolved type, unmapped auth middleware) now open the
  Configure group that fixes them instead of the top of the editor.

- **Insight's Overview is three layers instead of thirteen cards.** A one-line
  brief says whether the spec is in good shape. **Needs attention** is the one
  ranked list of what to do. It merges the old alerts, the per-route list,
  unmapped auth middleware and failing gated strict categories, counts each
  cause by distinct operation, and expands to the routes it affects; a route
  opens straight in the Endpoint view. **At a glance** is seven tiles with
  one anatomy (label, value, bar, caption) in two rows: how complete the spec
  is, and what the API is. Every tile opens the same side drawer for its
  detail, and ←/→ step between them, so detail is always in one place. The
  Resolution tile and the brief now show the same score, where they had
  shown two different percentages for one question.

### Fixed

- **A router placed in a struct literal keeps its mount prefix.**
  `&App{auth: AuthAPIs()}` followed by `root.Mount("/auth", a.auth)` documented
  every route of that router at the root: a keyed literal element is not an
  assignment statement, so the field was never linked to the call that built
  its router — on every version. Metadata now records a struct literal's keyed
  call element as the field store it is, rendered exactly as the explicit
  `app.auth = AuthAPIs()` would be, so the mount resolves the same way. Pointer
  and value literals, a literal returned directly, and one built in `main` are
  covered. A value passed through a type conversion — `Router(NewRouter())`,
  in a literal or an explicit store — now keeps the call it converts as its
  producer too; the conversion used to consume the store before the call inside
  it was reached. The option and setter styles (`WithAuthRouter(api())` storing
  the router in a field, or a setter doing so) are pinned by the same fixture:
  the #550 fix below briefly broke them during this cycle, before this release. Eleven projects byte-identical; no measurable cost on a 988-path
  service. (#565)

- **Naming is reachable from the CLI and the UI.** #298 made operationId and
  component naming a config choice with `full` as the default, but there was no
  flag for it. `--operation-id` (`full` | `receiver-method` | `method-path`) and
  `--schema-names` (`full` | `short`) now set it; a flag overrides the config,
  and a misspelt style is rejected. Short schema names also no longer leave a
  type fully qualified when it reached the analysis under two spellings
  (`pkg.T` and the internal `pkg-->T`) and collided with itself: six schemas on
  a real service, now zero of 445.

- **apispecui's config editor no longer has dead controls.** The Naming,
  Virtual hosts and "Document schemas from Go doc comments" controls were
  written by the editor and never sent to the server, so a UI run always used
  the defaults whatever was picked — and a loaded `apispec.yaml` lost those
  settings outside raw-YAML mode. They are now sent, loaded and saved, guarded
  by a test that fails when the editor writes a key the request does not
  carry. The UI also gains what only the CLI had: the `schema:` options
  (`requiredFromJSONTags`, `nullableWhenNil`), strict mode (every run reports
  its strict findings; ticked categories mark the run as failing the check),
  the package-selection switches, and the
  `--max-response-instances-per-key` limit.

- **A repeated body under an alternate media type no longer nests.** When a
  handler writes one status under two media types (HTML with JSON
  fallbacks), a body that arrived again for an alternate type already holding
  an `anyOf` was wrapped — `anyOf: [anyOf: [string, Err], Err]` — once per
  repeat, because the stored composition was compared as a whole and never
  looked like it contained the body. On gitea one handler repeated an error
  body 2,585 times: its 200 nested 5,176 levels deep and Swagger UI refused
  the whole document ("nesting exceeded maxDepth (100)"). Repeats are now
  compared member by member and new bodies are appended flat.

- **An inline struct literal is a response body.**
  `respondJSON(w, 200, struct{ Values []string }{…})` documented a 200 with no
  content at all, while the identical value assigned to a variable first
  resolved perfectly. It was the single miss among 575 statically-typed
  responses in a downstream consumer's review.

  The variable-vs-inline split golden rule #11 warns about for routers, showing
  up for values. A variable of an anonymous struct type has a synthetic type
  registered for it and an ident that names it; the literal had neither, so it
  reached the mapper as a bare composite whose fields live on a `struct_type`
  node nothing reads. A map literal through the same helper always worked,
  because a map IS described by its type expression — which is also why the fix
  reads the literal's own type first and leaves every other literal on the path
  it already took.

  Fixed at the metadata layer, where the fact was missing (golden rule #9):
  an inline anonymous struct now registers the same synthetic type a variable of
  one does, keyed on the literal's position, and the argument carries that name.
  A literal encoded directly also gains its **200** — the implicit-status rule
  needs a body to apply to, so the missing body had taken the status with it.
  Zero drift on 138 fixtures. (#515)

- **The unmapped-middleware warning is about auth again.** Every middleware in a
  `Use`/group/per-route slot was announced as *"auth middleware not mapped to a
  security scheme"* — and on a normal service most of it is logging, recovery,
  CORS, compression, rate limiting and timeouts. A real project reported 6 such
  warnings where 2 were real, and 16 on defaults; a warning that is mostly false
  trains people past the true one, and the true one is the most important thing
  apispec prints, because an auth middleware nobody mapped means **its routes
  are documented as public**. Recognised libraries were already skipped; a
  project's own middleware matched nothing, so all of it was reported.

  The split is now made on what the middleware's body DOES, never on its name —
  which would be the guess golden rule #9 forbids. Two signals count, and either
  is sufficient on its own: it READS a credential, or it REFUSES with 401.
  403 does not count: it means "not allowed", which is authorisation, and a
  security scheme documents authentication — counting it reported every role
  gate stacked after the real auth middleware (`RequireAuth` then
  `RequireRole`) as unmapped, and said routes carrying the scheme
  `RequireAuth` supplied were documented as public. A 403-only middleware on a
  house credential name drops to the verbose unclassified list; configure
  `refusalStatuses` to count it. Neither signal covers every authentication
  shape, and each catches what the other misses — session auth redirects to a
  login page and never writes 401, a middleware that returns an error for a
  shared renderer decides its status elsewhere, and no name table can know a
  house credential like `X-Acme-Request-Signature`. Refusing on its own is still
  not a signal: a rate limiter refuses too, with 429.

  Both signals come from what the CALL does, not from a value appearing
  somewhere in it: a credential name counts only as the argument of a by-name
  read, and a refusal status only where the framework's own response patterns
  say a status is written. Otherwise `log.Println("Authorization")`, a proxy
  middleware SETTING an outbound `Authorization` header, and `observe(403)` all
  read as authentication.

  Nothing is dropped. Middleware that shows neither signal is listed under
  `--verbose` and exposed on `SecurityDiagnostics`, so a project whose auth
  middleware fetches its credential somewhere the walk does not reach can still
  find it — the strict rule costs visibility, not the answer. The warning also
  states the consequence rather than only the condition. New
  `framework.credentialReads` is the table it decides by — the credential names,
  the calls that ARE a read whatever they are passed, and the refusal statuses —
  config-driven for a house credential, and the same surface issue #359 needs.
  (#520)


- **A `--config` file is MERGED over the detected framework's configuration,
  key by key.** It used to replace it wholesale, so a file setting only `info:`
  or `naming:` — the first thing anyone writes, and what the README suggests for
  readable operation ids — carried no route patterns and documented **zero paths
  while exiting 0**. Replacing was wrong in a subtler way too: a config that did
  name `routePatterns` silently lost the response, parameter and security
  patterns it never mentioned, and a `framework:` block describing only a
  request context lost everything else in it. A config now states what it wants
  to change and inherits the rest, at every level of nesting; map keys such as
  `securitySchemes` add to the detected ones rather than displacing them.

  Emptying a part is said out loud, because an omitted key and one written
  empty are otherwise the same value:

  ```yaml
  framework:
    routePatterns: []   # this project registers no routes my way
  ```

  `LoadAPISpecConfig` is unchanged for library callers — a file still parses on
  its own terms — and `LoadAPISpecConfigOnto` is the layering the CLI does.
  (#524)

- **The empty-spec diagnostic names the real cause.** It reported "with gin
  patterns in effect" from the *detected* framework — a fact independent of
  whether those patterns survived into the config that ran — so it asserted they
  were in effect at the exact moment a config had replaced them, and the
  follow-up line sent the reader looking for an unsupported router they did not
  have. It now reports the patterns actually in effect, and when there are none
  it says so instead of offering advice that cannot apply. (#524)

- **A serializer contributes a response only when its bytes reach the writer.**
  `json.Marshal(v)` takes a value and returns bytes, so nothing about the call
  says where those bytes go — and a response pattern naming one is therefore
  ungateable by `requireResponseDestination`, which has no writer argument to
  vet and no writer receiver to resolve. The shipped default never has to ask:
  it anchors on the write sink and traces back through
  `responseContext.bodyTransforms`, so a marshal no sink reaches is never found.
  A pattern the USER writes got none of that, and documented the body of every
  outbound request in the handler's call graph: on one real service, a mail
  provider's payload struct, an ERP credential struct and `context.Context`,
  56 spurious blocks in all. Such a match is now answered forwards instead —
  the result has to reach the response writer, in the function the call is
  written in. A project carrying the pattern gets the same document as one
  without it, so it no longer has to track each release's defaults to get a
  correct spec. (#519, follow-up to #294)

- **An operation declares only the path parameters its own template binds.**
  Parameters are attributed to a HANDLER, and a handler can be mounted at more
  than one template — `/codes/{codeId}/thing` and
  `/groups/{id}/codes/{codeId}/thing` in the same router. It reads the union of
  their names, so both were emitted on both operations, and the shorter one
  declared an `id` its path has nowhere to bind. That is not merely imprecise:
  OpenAPI requires every `in: path` parameter to appear in the template, so the
  operation is invalid — `redocly lint` reports `path-parameters-defined`, and a
  generated client gets a required argument it cannot place. Query, header and
  cookie parameters are untouched, being unbound to the template by nature.
  (#514)

- **A path variable no route declares is reported for every framework, not
  just gorilla/mux.** The diagnostic was driven by the map-key recovery, which
  only mux needs; everywhere else the name reached the route as a resolved
  parameter and nothing checked it, so a misspelled `chi.URLParam(r, "teamID")`
  was emitted as a real path parameter in silence. It is now dropped and
  reported. Conversely the warning no longer fires for a handler mounted at
  several templates, where each route legitimately lacks its sibling's names —
  it said "likely typo" about correct code on every such handler. (#514)

- **`json.RawMessage` documents any JSON value, not a string.** It is bytes
  copied into the document verbatim — object, array, number, string or null —
  and the marshaler fallback called it a string, which is the one answer that is
  almost never right: a client validating against the spec rejects every real
  payload, and a generated TypeScript client types the field as `string` and
  casts. It is a standard-library type with a fully known contract, so it joins
  the built-in registry next to `time.Time` and `uuid.UUID` rather than needing
  a `typeMapping` in every project, and it carries no "assumed string" note
  because nothing was assumed. The pointer and slice forms follow. A marshaler
  whose JSON form *is* knowable still resolves precisely. (#518)

- **An unconstrained schema is inlined instead of named.** A schema that
  constrains nothing has no content to share, so promoting it to a component
  published an empty definition and a `$ref` pointing at it. Schemas are now
  judged inline-or-named by whether they constrain anything, of which
  "primitive-shaped" was only the first half. (#518)

- **A third-party client's reply is no longer documented as the handler's
  request body.** A decoder wrapper is recognised by shape — a method forwarding
  its own parameter into a decode — and an outbound HTTP client has that shape
  too:

  ```go
  func (c *Ctx) Bind(dst any) error     { return json.NewDecoder(c.Req.Body).Decode(dst) }
  func (c *client) fetch(out any) error { return json.NewDecoder(resp.Body).Decode(out) }
  ```

  Only where the bytes come from tells them apart, which is what a request
  pattern's `requireRequestSource` asks at extraction time — and derivation
  never asked it, so the second produced a pattern as readily as the first.
  Every handler calling it then documented the provider's type, *replacing* the
  handler's own body rather than appearing beside it, with nothing on stderr.
  Derivation now resolves the inner decode's source: a method that reads the
  request derives as before, a method that reads what it is HANDED carries the
  check to its call sites (so the same helper given `r.Body` documents a body
  and given a file does not), and a method that reads anything else derives
  nothing. (#513)

- **A request body read into bytes before being unmarshalled is found.**
  `data, _ := io.ReadAll(r.Body)` followed by `json.Unmarshal(data, &v)` is an
  ordinary way to write a handler, and the source check could not see past the
  read — so it answered "not the request" exactly as it does for an outbound
  response, and the operation documented no body at all. A new
  `requestContext.bodyReaders` names the calls that turn a reader into bytes
  (`io.ReadAll`, `io/ioutil.ReadAll`), the mirror of
  `responseContext.bodyTransforms` on the way out; a decode of those bytes asks
  about the reader they came from. Serializer-level, so every framework shares
  them. Found through #513, and wrong on its own well before it: on gitea it
  recovers `POST /restore_repo`, which reads its body this way.

- **A variable assigned in a method body is visible to the resolvers that read
  it.** The canonical call-site assignment lookup reached a method's scope only
  through `ParentFunction`, i.e. only for a closure declared inside one, because
  methods live in `Type.Methods` rather than in the file's function table. For a
  call written directly in a method body, every local assigned in that body was
  invisible, and each resolver reading the lookup fell back to its "cannot tell"
  answer. (#513)

- **The request the chain names is found past the root.** A project's own
  context holds the request in a field, so `c.Req.Body` has a root typed
  `*Ctx`; reading the root's type alone answered "reads nothing from the
  request" for every project that owns a context type. Every prefix of the chain
  is now offered its turn as the request, driven by the configured
  `requestContext` alone, so a house context wrapping any framework's is covered
  by construction. (#513)

- **gin's abort family documents the status it writes.**
  `AbortWithStatusJSON`, `AbortWithStatus` and `AbortWithError` write a status —
  and for the JSON form a body — exactly as gin's renderers do, under names no
  renderer pattern matched. Every gin codebase that aborts from middleware or
  an error helper answers its errors through them, so on one service **119 of
  140 operations documented nothing but 200/default**; now 106 of 140 document
  their errors, 261 statuses in all. The status is traced through parameters,
  so a house `abort(c, code, msg)` helper documents each caller's own status;
  `AbortWithError` documents the status alone, since gin attaches the error to
  the context rather than rendering it. (#551)

- **An error an echo or fiber handler returns documents its status.**
  `return echo.NewHTTPError(404, "not found")` and `return fiber.NewError(409,
  msg)` are answered by the framework's error handler, and nothing is called on
  the context, so no response pattern saw them. The constructor is now a
  response whose body is the value it builds: echo's `*HTTPError` as echo
  renders it (`{"message": …}`), fiber's message as `text/plain`. The fiber todo
  recipe gains 11 statuses, each an error its services really return. (#556)

- **One handler no longer borrows another's responses and parameters.** A
  variable assigned inside a function with no call behind it (`name :=
  r.URL.Path`, `counts[k] += 1`) was linked to the call INVOKING that function —
  for a handler closure, the route registration — so reading it expanded every
  route the registration registers. On one service a passcode endpoint had
  been documenting a static route's 307 and a rate limiter's 401/429; three
  routes behind a capability guard carried a 401 and header borrowed from the
  auth middleware while their 14 siblings did not; a theme endpoint that writes
  no response documented 200, 400 and 404. A separate leak handed a pending
  assignment to the next call the walk met (`c := &Ctx{}` then `c.Do()` recorded
  `c.Do` as `c`'s producer). Both are gone, and tree work on a 988-path service
  drops roughly 45×. (#550)

- **A query key is a parameter only when it is read off the request.** The
  query pattern matched `Get` on ANY `url.Values`, so a configuration URI's
  `u.Query().Get("clientname")`, or an outbound request's own query, was
  documented as a parameter of the operation. A read now counts only when its
  receiver traces to the handler's request — through assignments, fields,
  method arguments, and what every caller of a helper passes it. (#552)

- **A Content-Type set on an outbound request is not the response's.** The
  streamed-body detection (#517) read any `Header().Set("Content-Type", …)` as
  the handler declaring its response, so a handler building an outbound
  request, or a reverse proxy rewriting what it forwards (`r.Header.Set(…)`),
  documented a response body it never sends. A header write now counts only
  where the header map is the response's. (#543)

- **Raw bytes take the media type the handler states.**
  `w.Header().Set("Content-Type", "application/pdf"); w.Write(pdf)` documented
  `200 application/json` with a base64 `{type: string, format: byte}` — what a
  generated client decodes as JSON, for a PDF. The declaration now says what
  the bytes are: `application/pdf`, `format: binary`. gin's `c.Data(code,
  contentType, data)` and echo's `c.Blob`, which state the media type in the
  call, were worse — the type argument was read as the body — and now document
  it too. A negotiated endpoint answering one status with bytes OR a typed body
  documents both representations. If you diff specs in CI, expect every export
  and download endpoint to move from `application/json` to its real media type.
  (#544)

- **A shared helper's writes are claimed per call site, not globally.** When a
  helper is called as `declare(w.Header())`, the tracker re-homes its calls
  under the argument's producer — and used to remove them from the helper for
  EVERY caller, so a second call site whose binding failed lost the helper's
  work outright. On one service 17 sign-in, OAuth and 2FA operations gain the
  redirect cookie they read through a shared helper. (#546)

- **A builder assigned to a variable keeps its path.** `r.Combo("/items").Get(h)`
  resolved; `vc := r.Combo("/items"); vc.Get(h)` did not, because a call on a
  variable has no chain parent. The receiver variable the invocation already
  records is now the binding, including for a builder declared in another
  package. (#506)

- **A method is found anywhere in its package, not only in the first file.**
  Tracing `cmd := builder.New().WithArgs(…)` into a method read only the file
  being processed and cached the miss package-wide, so a method declared in any
  file but the first was never found — the variable resolved to itself and the
  producer's bodies and parameters were silently absent. One service gains 300
  real proxy-header parameters across 60 operations, another two paths. (#380)

### Documentation

- **The README is now a getting-started document, not the manual.** It opens
  with a fit table — what APISpec is good at (internal type sources, CI drift
  checks, documenting an undocumented service), what needs review first
  (published contracts), and what it is the wrong tool for (spec-first
  workflows, runtime-assembled routes) — so a reader can decide in a minute.
  It also carries a worked before/after (Go in, OpenAPI out) and a triage table
  for a missing route. The reference material moved out, in full, to
  `docs/CAPABILITIES.md` (every shape resolved, with examples),
  `docs/LIMITATIONS.md` (what it cannot see, what it does not state, and the
  guardrails to add), `docs/TOOLS.md` (all flags and the `apispecui` HTTP API),
  `docs/CONFIGURATION.md` (wrapper detection, entrypoints, `requestContext` and
  doc-comment descriptions joined the reference there) and `CONTRIBUTING.md`
  (project layout, build and test).

- **`--config` semantics corrected.** `docs/CONFIGURATION.md` said a supplied
  config was merged *on top of* the detected framework defaults. It is not: the
  file replaces them, so a config carrying only a `naming` or `info` block
  matches no routes and documents nothing — filed as #524. Both the README and
  the reference now state that, and point at `--output-config` as the way to
  build a config.

### Performance

- **Mount resolution no longer scans the call graph per tracker node.**
  `findAssignmentFunction` walked every call-graph edge and every assignment on
  it for each mount extraction, and mounts are extracted once per node: 25.5s
  of CPU, 29% of a run on an 82K-edge service. An index built once per run now
  answers it (**25.5s → 0.02s**, spec mapping 1m07 → 55s), keeping the scan's
  first-match order, so the output is byte-identical. (#495)

## [0.5.9] - 2026-09-18

Routes that were silently missing. Three separate defects each dropped
registrations without a word — a builder's chains collapsing onto one route, a
nested registration overwriting a path the outer one had resolved, and a
re-extraction wiping the route outright — and together they cost **89 endpoints
on a ~900-route project (899 → 988 paths)**. The same project now documents the
same path set at every `--max-instances-per-key` setting, where it previously
differed by ten, so the tuning limit decides a route's detail rather than which
endpoints exist. What the limits *do* cost is now reported per endpoint instead
of as a count. Two allocation fixes take the run back to v0.5.8's wall clock
while carrying those extra routes.

### Added

- **The document says which endpoints an expansion limit cost.** Two reports
  gave a count and one example, so the endpoints they affected were
  undiscoverable: finding that `/{username}/{reponame}/compare` had quietly lost
  its `sort` and `template` query parameters took a four-point sweep of
  `--max-instances-per-key`, a diff of two specs and a control run. The two
  limits needed **opposite** treatments. The per-route node budget cuts a handful
  of subtrees, so they are now named. The instance cap fires in nearly every
  scope by design — listing them produced 1,219 entries on a 970-path project and
  buried the six that mattered — so what it *costs* is measured on the document
  instead: responses that rendered as `application/json: {}`. The common answer
  is the useful one, and it was previously impossible to get:
  `instance cap (75) dropped 25267970 call copies — no operation lost a response
  schema`. Exposed on `SecurityDiagnostics`, `Engine` and `Generator` so a CI
  gate can read it without parsing logs. (#296, #503)

- **An encode into a buffer that is flushed to the writer is a response.** The
  write-destination gate resolves a destination *backwards*, which answers where
  a value came from — and a buffer's answer is always "a buffer", for the one
  that becomes the response and the one that is thrown away alike. The question
  they differ on is forward: does anything take these bytes to a writer?
  `ResponseContext.BufferSinks` names the calls that do (`buf.WriteTo(w)`,
  `io.Copy(w, buf)`), config-driven and serializer-level so every net/http-family
  framework shares them. A resolved non-writer still fails, so a buffer flushed
  to another buffer or to a file stays undocumented. (#471)

- **A route constraint is read for what it says about a path parameter.** A
  purely numeric mux constraint (`{id:[0-9]+}`) now produces `type: integer`
  rather than an untyped string. (#345)

- **`naming`: choose how operationIds and component names are spelled.** Both
  default to the fully-qualified Go symbol, which is collision-free and
  reproducible — and also reproduces the module path, the internal package
  layout and unexported handler names in a document that is usually served over
  HTTP, in identifiers long enough that a generated client needs an alias for
  every type. `schemaNames: short` gives `LineInput`; `operationId:
  receiver-method` gives `estimateHandler.updateLine`, and `method-path` gives
  `putEstimatesByIdLine`, which carries no Go symbol at all. When short names
  collide — two packages with a `Components` type is ordinary — **every member
  of the group is qualified**, with the shortest package-path suffix that tells
  them apart, so no name wins for reasons a reader cannot see. The default is
  unchanged in every respect: a project that says nothing about naming gets the
  same document, byte for byte. (#298)

### Changed

- **`--max-instances-per-key` defaults to 75, down from 100.** The measurement
  that raised it does not reproduce: the nine empty response bodies it was based
  on were a *bug*, not a budget — a nested registration overwrote a resolved path
  with a placeholder, so a deeper walk produced worse output, and a re-extraction
  then wiped the route outright (both fixed below). Re-measured on the same
  metric across five projects, the count is **0 at every cap setting**, including
  on the service the raise was made for. Swept 25/50/75/100: nothing anywhere
  gains from 75 → 100, while 100 costs +34% wall on a 970-path project and +84%
  on another for a byte-identical document. It is not 25 because that is where
  two large services measurably lose parameters. A higher cap can also be
  actively worse: copies are charged against `--max-nodes-per-route`, so raising
  it truncates more route subtrees. (#224, #502)

- **Homebrew accepts any Go on PATH instead of installing its own keg.**
  `depends_on "go"` can only be satisfied by Homebrew's own build, so
  `brew install` pulled down the newest Go — hundreds of megabytes — onto
  machines that already had a working toolchain, and then did not use it: apispec
  shells out to whatever `go` PATH resolves to. The tap formulae now declare a
  requirement satisfied by `which("go")`, still fatal, so a machine with no Go is
  stopped at install time with a message rather than on the first run. (#492)

### Removed

- **The eager tracker tree and `--legacy-tracker` are gone.** The flag read like
  a safe fallback and was not one: measured against the default on three real
  services it produced identical output on two, and on the third it documented
  **194 of 280 routes** — 31% missing, with no warning — while running 1.6×
  slower; across the fixture suite it resolved four wiring shapes incorrectly.
  Deprecated in 0.5.8, removed here: `internal/spec/tracker.go` (~2000 lines),
  the flag, `EngineConfig.UseLazyTracker`, the UI's "Analysis engine" selector,
  and the five cross-engine parity tests, whose oracle no longer exists — every
  fixture involved keeps its own structural test, so the behaviour stays covered.
  Nothing in the output changes: all 108 fixtures and a 894-path real project
  generate byte-identically. If the analysis is missing something, please report
  it rather than reaching for an engine that documented less. (#425, closes #410
  and #286)

### Fixed

- **A builder's chains are separate routes, not one.** A builder registers
  every route it makes from one call site, so `r.Combo("/alpha").Get(a)` and
  `r.Combo("/beta").Get(b)` reach the same node with the same key and the same
  empty mount path. Both gates that dedupe the route walk keyed on exactly that
  and dropped every chain after the first — silently: no placeholder, no warning,
  just a document that stated one path confidently and omitted the others. On a
  970-path project this recovers **18 endpoints** — `/user/repos`,
  `/repositories/{id}`, an issue's reactions, deadline and dependencies — with
  none lost and no measurable time cost. (#465)

- **A nested registration no longer overwrites a path the outer one resolved.**
  Route extraction re-reads a route from its children, because that is how a
  chain-style route gets its path. A router *wrapper* descends into the same
  walk, and what it reaches is the same route one hop further from the literal —
  whose path operand is a local assigned from a call, which resolves to nothing.
  That placeholder replaced the caller's own `/assets/site-manifest.json`, and
  the route was dropped. Worse, it also defeated the diagnostic meant to catch
  it: because the placeholder *replaced* a resolved path, the route counted as
  documented and never reached the unresolved-registration report. Which
  endpoints this cost even depended on `--max-instances-per-key`, since a lower
  cap truncated the walk before it could overwrite anything. (#494)

- **A re-extraction fills a route in; it does not wipe it.** `ExtractRoute`
  replaced the whole `RouteInfo` whenever `File` or `Package` was empty, which
  conflates "not initialised yet" with "initialised but short one field" — so the
  second read discarded everything the first had resolved, before the guard above
  could defend it. With both fixed, a 970-path project documents the **same path
  set at every cap setting**, where it previously differed by ten and then two:
  the cap decides a route's detail again rather than which endpoints exist.
  (#498)

- **`Handle` is matched on net/http's receiver, not on the name alone.** The
  `^Handle$` route pattern carried no receiver constraint, unlike the
  `^HandleFunc$` pattern beside it — and `Handle` is what a house router calls
  its own registration method. Argument 0 of `Combo.Handle(listItems)` is the
  *handler*, and it was read as the path, so the route was documented at
  `{listItems}` while the real registration inside the method was never reached.
  It also ends a silence: that shape previously produced no path, no placeholder
  and no diagnostic at all. (#506)

- **An embedded struct contributes its fields.** A struct that embeds another
  documented none of the embedded fields, so any response whose type embeds a
  shared `Base`, `Meta` or `Envelope` was under-documented by exactly what the
  embed carries — silently. The rules are `encoding/json`'s rather than an
  approximation: an untagged embed promotes at one greater depth, a tagged embed
  is an ordinary field, an embedded non-struct contributes one field named for
  its type, and where names collide the shallowest wins — with a per-path visited
  set, so two embeds reaching one type are two candidates at equal depth and Go
  sends neither. Field order is recorded and honoured, because an embed declared
  first promotes its fields ahead of the outer ones. (#166, #487)

- **A status can carry more than one representation.** A handler that answers
  one status as JSON and another as XML had its alternates overwritten rather
  than merged. (#354, #470)

- **A wrapper's status parameter is not its response body.** A helper taking a
  status code had that argument read as the body type, and the status/body role
  collision resolved differently depending on which role arrived first. (#416,
  #484, #485)

- **Parameter accessors are covered evenly across frameworks.** The
  per-framework lists had drifted, so the same parameter source was detected on
  one router and silently dropped on the next — fiber had no header pattern at
  all, so no fiber handler could ever produce an `in: header` parameter. gin
  gains Cookie, GetQuery, QueryArray/QueryMap, GetPostForm, PostFormArray/Map and
  Params.ByName; fiber gains its header accessor and Queries; net/http gains
  Header.Values. Two knobs carry the fidelity: a multi-value accessor becomes an
  array of the single-value type, and a documented fallback
  (`DefaultQuery("page", "1")`) becomes `schema.default` and clears `required`.
  (#355, #365)

- **A ServeMux pattern's host is not part of the path.** Go 1.22 patterns are
  `[METHOD ][HOST]/[PATH]`, so a host folded into the path and emitted an
  endpoint no client calls. Hosts are read from the config (`hosts:`, plus any
  configured server URL) and never guessed, because a pattern that lost its
  leading slash is indistinguishable from one carrying a host. (#356)

- **A generic adapter's response type resolves from its instantiation**, and
  constructors survive on both sides of a type-parameter substitution. (#367,
  #477)

- **A package qualifier is evidence, so a miss does not answer with a twin.**
  A lookup that failed on the qualified name fell back to a same-named type from
  another package. (#447)

- **A handler forwarded through a wrapper parameter is followed**, including
  alternating parameter and wrapper hops, and the frame must be an invocation of
  the argument's own function rather than one that merely shares a parameter
  name. (#466, #467, #468)

- **A receiver's type identity includes its package.** `one.Combo` and
  `two.Combo` are both "Combo", and the bare-name collision is what put a
  migration's throwaway struct into a real schema. (#464)

- **A package's declared name is recorded**, and qualifiers resolve with it
  rather than with the directory name. (#458)

- **The verb matcher no longer matches inside a word.** A substring match made
  "get" fire inside "widget", which golden rule #8 forbids. (#283)

- **Security alternatives intersect, a user-defined scheme is kept, and derived
  keys are collision-safe.** Two api-key middlewares on one scope reading
  different places — a tenant key beside a user key — documented the first and
  silently dropped the second; once a scheme asserts a location that is a
  confidently wrong answer rather than a vague one. (#439, #441)

- **apispecui: the Configure tab renders again.** One escaped quote in a help
  string blanked the whole tab. Inside a JavaScript template literal `\"` is not
  an escape — it resolves to a plain `"` — so the attribute value ended early and
  the rest of the sentence was parsed as markup, where every bare `/` popped the
  element stack. The error surfaced at the template's last line with no mention
  of the string that caused it. A guard now forbids the sequence across every UI
  script, because nothing in the Go suite parses that markup: a whole tab can go
  blank with CI green. (#499)

- **The unanchored-response advisory names a remedy that applies.** It told the
  reader to add `recvType` or `requireResponseDestination` — but `json.Marshal`
  has no receiver and is handed no writer, so neither can work. It now names
  `calleePkgPatterns` and says that a serializer carrying no destination at all
  is one to drop. (#500)

- **A path held on a builder's receiver is resolved, not just reported.** The
  builder shape gives the path once, to a constructor, and reads it back off the
  receiver for each verb — `r.Combo("/items").Get(list).Post(create)` — so the
  registration itself has no path to read. #463 stopped the argument being
  rendered as a Go symbol, which left an honest `{pattern}`; this resolves what
  it stood for, by following the call chain back to the call that BUILT the
  receiver and reading the field out of the literal it returns. On a real
  project that recovered **33 endpoints** (899 paths → 932), turning collapsed
  placeholders into real routes like `/-/admin/auths/new` and
  `/notifications/threads/{id}`. Nothing is matched by name: a candidate call
  qualifies only by returning a composite literal of the receiver's type
  declaring that field, positional literals are matched against the struct's
  declared field order, and the value must resolve to a constant or to the
  argument bound to the parameter the literal stores — anything else stays a
  placeholder. (#461)

- **A path is never a rendered Go symbol.** When a path argument was a shape the
  resolver had no case for — a selector such as `c.pattern` or `settings.Path` —
  the argument was *rendered*, and rendering a selector yields a Go symbol. One
  real project had **60 paths** reading
  `/-/admin/auths/gitea.dev/modules/web.Combo.pattern`: endpoints that do not
  exist, with nothing to warn a reader, so a consumer would call a URL that
  404s. The internal type separator leaked too (`/recvfield-->Config.Path`).
  Such an argument now goes through the same value-resolution ladder as any
  other path, and becomes a declared `{placeholder}` when nothing resolves — the
  route stays addressable and visibly incomplete instead of fabricated. A path
  written as a literal is unaffected, which is 2389 of 2605 path arguments on
  that project. (#461)

- **operationIds are unique, and never prose.** An `operationId` identifies an
  operation and must be unique — a client generator turns it into a method name
  — but the fully-qualified handler symbol cannot carry that, because a shared
  middleware or wrapper genuinely *is* the resolved handler for many routes. One
  real project had **1109 operations under 700 ids**, `reqToken` alone
  accounting for 46, and 153 operations whose id was the string `invalid type`
  (go/types rendering a handler whose type did not check). A duplicated or
  unusable id is now replaced — for **every** route holding it, not the
  runners-up — by the operation's own method-and-path identity; an id that is
  unique and usable is left exactly as it was. On that project 617 of 1109 ids
  are untouched and the remaining 492 are repaired. A wrapped route and the same
  handler registered directly therefore no longer share an id: attribution is
  what the operation says (summary, request schema, responses), not its name.
  (#459)

- **One Go type now produces one component, and the right one.** A response type
  recovered from a call carried the package's *name* (`api.Issue`) while
  metadata's own type strings carry the import *path* (`example.com/api.Issue`),
  so the same type became two components — and the short-named one resolved to a
  **different type entirely**: its qualifier matches no package, so the lookup
  fell back to a bare-name scan and returned the first same-named declaration in
  package order. On gitea that was a migration's function-local
  `type User struct`, so `GET /user/` documented a User with **1 of its 22
  fields**; seven operations were affected and 31 duplicate or orphan schemas
  were emitted. A package-name qualifier is now resolved to its import path
  when exactly one package declares that name and the type; anything ambiguous
  is left untouched rather than guessed. Metadata now records each package's
  declared name, because the import path does not carry it — a module major
  version puts the package in a directory named `v2`, and `gopkg.in/yaml.v3`
  declares `package yaml` — so reading the name off the path left every
  versioned dependency broken. (#457)

- **A parameter name held in a local variable is documented, not dropped.**
  `key := "X-Request-ID"; r.Header.Get(key)` produced no parameter at all, while
  the same name written as a literal produced one — so a header or query
  parameter went missing with no warning depending only on how the name was
  spelled. Parameter names now go through the same value-resolution ladder as a
  registration path, which also resolves a name behind a type conversion.
  Constants were never affected (a package constant, a package variable and a
  constant in another package all resolved already). Unresolvable stays
  unresolved: a name the code rewrites on a branch, or one that cannot be
  evaluated, is left out rather than guessed, and a parameter is never emitted
  with an empty name. A field of a package-level struct value is still not
  resolved (#455). (#453)

- **apispecui: a symlink inside the analyzed module could no longer be used to
  read files outside it.** `GET /api/insight/source` serves source only from the
  analyzed module, GOROOT, or the module cache, but the check was lexical: for a
  link at `<module>/leak.go` pointing anywhere on disk, the relative path never
  left the module *as a string*, so the request was allowed and the linked
  file's contents were returned — reported under the in-module path. Two
  defects compounded, because the guard also validated one path while
  `SourceSnippet` re-derived and opened another. Containment is now decided on
  symlink-resolved paths on both sides, the resolved path is the one read, and a
  path that cannot be resolved fails closed instead of falling through to the
  lexical comparison. Resolving the roots as well matters: a module under a
  symlinked path (on macOS `/tmp` is `/private/tmp`) would otherwise be refused
  its own source. `apispecui` binds to localhost, so this needed a symlink in a
  repo the developer chose to analyze — plausible for an untrusted checkout,
  which is what the tool is for. (#424)

- **A metadata field that records no string now reads as absent, not as an
  arbitrary one.** Pooled strings are stored by index, and 0 was a valid index —
  the first string interned in a run — so any record that left an index field
  unset pointed at that string instead of at nothing. That is what published 211
  junk schema `description` values (#448), and it was silent by construction:
  the junk is plausible prose, and it changed with interning order, so it read
  as version drift rather than as a bug. Slot 0 of the pool is now reserved for
  the empty string, so the Go zero value means "no string" by construction.
  Every pool index shifts by one, which regenerates the metadata goldens; all
  109 fixture specs are byte-identical. (#449)

- **A parameter with no name is no longer emitted.** OpenAPI requires `name`,
  and a parameter without one cannot be sent, matched or validated. One was
  reaching a real project's spec, readable only because the unset name index
  resolved to a pooled string (`name: func_type`) — reserving pool slot 0
  exposed it. A `$ref` parameter is unaffected, since its name lives in the
  component it points at. Why a parameter is recorded without a name is tracked
  separately in #452. (#449)

- **An inline struct's schema no longer publishes an interned string as its doc
  comment.** An anonymous-struct request body carried a `description` that was
  never a comment: the synthetic type recorded no `Comments` index, and the zero
  value is a *valid* pool index — the first string interned in that run — so the
  body and every property of it were described as `literal`, `func_type`, or the
  type's own internal key. One real service published 211 of them. Because the
  text is "whatever was pooled first", it also moved with pooling order, so an
  unchanged project drifted between versions. Inline structs now say they have
  no comment; documented named types are unaffected. (#448)

- **A write the registration never sees no longer makes its path ambiguous.**
  Path variables are traced by agreement — every assignment visible at the call
  site has to agree, so an unreadable one is reported rather than guessed
  (#431) — but "visible" counted every write to that name anywhere in the
  function, including ones *below* the registration. `p := "/first";
  register(p); p = "/second"` therefore looked ambiguous and kept a placeholder.
  Writes that cannot reach the call are now excluded, using the control-flow
  regions the response pairing already relies on: source order alone would be
  wrong, because in `for { register(p); p = next(p) }` the write below the call
  is live on every iteration after the first, so that one is still counted and
  the path stays approximate. Half of #436; distinguishing two *bindings* of one
  name (an inner block's `p := …`) still needs a metadata fact that is not
  recorded, and `testdata/variable_path` pins it. (#436)

- **The call-graph diagram is deterministic.** Two generations of an unchanged
  project emitted the same `--diagram` file with a pair of node labels swapped,
  because a node's parameter labels were collected by ranging the call edge's
  parameter map. They are now collected in sorted order. The spec has been
  deterministic since #340 precisely so it can be committed and diffed in CI;
  the diagram is an output too, and a project that commits `diagram.html` was
  getting a spurious diff on every run. Content is unchanged — the same labels,
  in a stable order. (#443)

- **A credential is no longer documented twice.** The header read a security
  scheme was derived from was also emitted as an ordinary header parameter, so
  one `c.GetHeader("Authorization")` inside a middleware produced both
  `security: [bearerAuth]` and an `Authorization` parameter — different
  contracts in OpenAPI, so a generated client grew a second, manually-supplied
  argument beside the one the scheme drives. A header parameter is now dropped
  when a security scheme **on that same operation** consumes that header:
  `http`, `oauth2` and `openIdConnect` schemes consume `Authorization`, and an
  `apiKey` scheme consumes the header it names — which is knowable since #370.
  Everything else keeps its parameter, and that is the point: an apiKey that
  travels in a query parameter or a cookie consumes no header, an operation
  with no security has none to consume, and an explicitly public operation
  overrides the document's. Matching is case-insensitive, since the middleware
  and the handler are written by different hands, and the requirement list's
  ALTERNATIVES are intersected: where a client can authenticate one way that
  consumes the header and another way that does not, the parameter stays.
  (#412)

- **An apiKey scheme is documented where the credential actually travels.**
  `schemeAPIKey` was a constant — `in: header, name: Authorization` — so every
  API-key middleware was documented at echo's and fiber's *default* lookup, and
  a project that configures one (`KeyLookup: "query:api_key"`,
  `"cookie:token"`, `"header:X-API-Key"`) got a spec that reads as
  authoritative while sending the key to a place the server never looks. The
  scheme is now shaped from the middleware's own configuration, declared by the
  mapping rather than hardcoded per library (`lookupField`, `lookupArgIndex`),
  so a house middleware can describe itself the same way. Two groups configured
  differently become two schemes; a group left at the default keeps the default,
  including when another group configures one; and a lookup that is built at
  runtime — or names a source OpenAPI has no apiKey location for, such as a form
  field — keeps the default and is reported on stderr rather than presented as
  observed. Two api-key middlewares on one scope stay two credentials: both
  appear in the operation's requirement (an AND), where collapsing them by
  middleware identity documented the first and dropped the second. A scheme the
  user defined themselves is never reshaped; where it contradicts the code, the
  disagreement is reported. (#370)

- **A path wrapped in a type conversion no longer documents a phantom
  endpoint.** `r.Mount(string(prefix), sub)` rendered as the conversion's
  *target type*, so a path named `/string/…` appeared in the document: literal
  in appearance, carrying no warning, matching nothing. A conversion changes the
  type and never the string inside it, so it is now looked through — metadata
  records it as its own kind, so this reads a fact rather than guessing a shape.
  Getting the value out also needed the parameter under the conversion, which
  the tracker cannot bind for this shape (the walk reaches such a registration
  under a *different* helper's frame), so a last resolution step reads a
  parameter from the call sites of the function the registration is written in —
  only when every caller passes the same thing, so a helper mounted at two
  prefixes keeps its placeholder rather than adopting one. `mount_via_helper`
  now documents all four of its mount forms, including `/named/things`. (#433)

- **A registration path held in a variable is now read, instead of being
  reported as unknowable.** `p := "/users"` two lines above the registration is
  a statically-known path, and it was treated as unreadable: left out of the
  document (since the change below), or — when the whole path was one variable —
  rendered as the variable's *type*, so `/string` appeared as if it were an
  endpoint. A path argument that is a bare identifier now goes through the same
  resolution ladder as one operand of a concatenation, plus the variable's own
  assignments: a literal, an alias chain, a variable prefix with a literal tail,
  and a value assembled from parts that all resolve. Only when every assignment
  visible at the call site agrees — two branches assigning different paths stays
  reported, because picking one would document an endpoint the server may not
  serve, and so does a path assigned from a call. This also resolves a prefix
  passed to a mount helper as a parameter (`mountAt(prefix, r, sub)`), which had
  its own change-detector test. Measured on a real project: six phantom
  `/…/string` paths became flagged placeholders, with no route gained or lost.
  (#431)

- **A registration whose path is built at runtime is reported instead of
  documented at a placeholder path.** A route table
  (`mux.HandleFunc(rt.Method+" "+rt.Path, rt.Handler)`) was emitted as an
  operation at `/{Method} {Path}`, and a house router that carries its pattern
  on a returned object (`Combo("/x").Get(h).Post(h)`) at `/{pattern}` — paths no
  request can match, which fail a spec-lint gate, generate client methods for
  endpoints that do not exist, and keep the path count plausible while the real
  routes are missing. Such a registration is now named on stderr with its source
  position and returned by `Generator.UnresolvedPaths()`, and the "0 paths"
  message says which of the two things happened: nothing matched, or everything
  that matched builds its path at runtime. A *partly* resolved path is
  unaffected — an unresolved mount prefix, an unresolved segment before a
  literal tail, and an unreadable tail under a prefix that IS known (a catch-all
  seen through a wrapper) all still get their operation, with the placeholder
  flagged; measured on a real project, judging on the route's own path alone
  deleted three such operations. For the chained-wrapper shape this also makes two decisions agree: wrapper derivation
  already declined it as "incomplete, not applied", and the framework call
  inside the wrapper is no longer documented behind its back. A path held
  entirely in a local variable is now reported rather than documented under the
  variable's name; tracing it is #431. (#428)

- **A `switch r.Method` written in a method is now split into one operation per
  verb.** With #382 (closures) this completes the set: every handler shape —
  plain function, closure, and method with either receiver kind, in any package
  — splits. A method's dispatch had nowhere to live: `processFunctions` skips
  any declaration with a receiver, so `detectMethodDispatch` never ran for one,
  and `metadata.Method` had no field to hold the arms nor the line range to
  scope them with. It now carries both, and the spec layer resolves a method
  handler through the per-type methods table instead of giving up when
  `findFunctionByName` returns nothing. (#427)

- **A `switch r.Method` written in a closure is now split into one operation per
  verb.** The split worked for a named handler but not for the shape
  `http.HandleFunc("/x", func(w, r) { switch r.Method { … } })`: a function
  literal has no `Function` record, so its arms were folded into the enclosing
  declaration's — mixed with every other closure's — and unreachable from the
  route, which fell to the POST default carrying *every* arm's responses. So
  `GET /x` was undocumented while `POST /x` advertised a body only the GET arm
  writes. The dispatch of a closure is now recorded under the closure's own
  identity, with the range that scopes its arms; closures registered from a
  method are covered too. Attribution also follows the **call chain** rather
  than only the response statement, so arms that delegate
  (`case http.MethodGet: h.Get(w, r)`) get their bodies instead of losing them,
  and a registration that named its verb (`mux.HandleFunc("GET /x", h)`) stops
  documenting the arms the router never sends it. (#382)

### Performance

- **The response-call matcher is memoized, recovering a 45% regression.** It
  runs the configured response patterns over a call's name, and the lazy tree
  asks it per child spec — 15.7M nodes on a 970-path project, carrying a few
  thousand distinct names — with nothing caching the answer. On that project:
  **291s → 160s wall, 1.302T → 0.620T instructions retired**, output
  byte-identical. That was the whole of the regression the response budget had
  introduced. (#496)

- **The instance-cap report no longer renders its own label 31 million times.**
  `noteInstanceTruncation` took the scope as a rendered string, so every caller
  built it — a concatenation of two interned keys — on each refused copy, to
  produce one line of output naming the first. That was **6.89 GB, 42% of
  everything the run allocated**. It now takes the two handles and renders once.
  (#491)

## [0.5.8] - 2026-08-28

Released without a changelog entry; this section is written from the commit
range for the record.

Response fidelity and route discovery. A body written without `WriteHeader` is
documented as `200`, a response with no body carries no `content` block, and a
status write is carried by every body it dominates. Router groups created inline
keep their prefix, catch-all routes lose the router's wildcard, and a project
that does not build says so instead of reporting success over an empty document.
`--legacy-tracker` is deprecated here and removed in 0.5.9.

### Added

- **Type and field doc comments become schema descriptions.** A documented Go
  struct now produces a documented schema: the type's doc comment becomes the
  schema `description`, and each field's comment (doc block or trailing line
  comment) becomes its property's. Applies to every type kind, not just structs.
  Text is kept **verbatim**, leading identifier included — Go's naming
  convention is not reliable enough to edit automatically, and a wrong edit is
  worse than a slightly redundant sentence. A `json:"-"` field stays absent; a
  comment never resurrects a field the encoder skips. `excludeTypeComments: true`
  turns it off for projects that treat internal comments as private. (#366)

### Changed

- CI builds and tests on the latest 1.26.x rather than a pinned patch release.

### Deprecated

- **`--legacy-tracker` (the eager tracker tree) is deprecated and will be
  removed in a future release.** It reads like a safe fallback and is not one:
  on a real ~280-route service it documents **194 routes** — 31% missing, with
  no warning — and runs 1.6x slower; across the fixture suite it resolves four
  wiring shapes incorrectly. Selecting it now prints a deprecation warning, and
  the CLI, README and UI describe it accurately instead of offering it as a
  comparison/escape hatch. If the default engine is missing something, report it
  rather than switching — switching will usually document *fewer* routes. (#410)

### Fixed

- **A route registered with per-route middleware documented the middleware, not
  the handler.** gin and fiber take their handler chain variadically
  (`r.GET(path, mw, handler)`), so the endpoint handler is the *last* argument;
  a fixed argument position held the first middleware and the operation's
  identity was built from it — the middleware's name as the `operationId` and
  its doc comment as the summary. Not shared with echo, which puts the handler
  first and the middleware after, so this is per-framework rather than a global
  "last argument wins". Repaired four operations on a real fiber service.
  (#386)

- **A middleware wrapping the handler at the registration site replaced it.**
  The wrapped-call form (`mux.Handle(p, mw(http.HandlerFunc(h)))`) is now peeled
  to the handler underneath. (#364)

- **A router group created inline in a call argument lost its prefix.**
  `RegisterRouter(v1.Group("/mod"))` has no assignment to key on, so the
  callee's registrations hung outside the group and were documented at the root
  — where two modules registering the same relative path collapse into one, so
  an endpoint disappeared rather than merely moving. (#407)

- **A catch-all route kept the router's wildcard in the path.** `/scheduler*`
  was emitted verbatim, which no OpenAPI consumer can match; it now becomes a
  path parameter. (#403)

- **Fiber route constraints leaked into the path template.** `:id<int>` left the
  `<int>` tail in the emitted path, producing a key no request can match. The
  constraint is stripped; mapping it onto the parameter's type is still open.
  (#357)

- **A project that does not build now says so.** A package that failed to
  *parse* was dropped silently and the run reported success over a thin spec —
  the report existed but only reached the verbose logger. The reason now
  distinguishes "does not parse" (a syntax error in your own source) from "does
  not type-check" (often a missing generated file), and names the file and line.
  (#237)

- **An unmatched router no longer reports success over an empty document.**
  (#379)

- **A literal `nil` response body is documented as `type: "null"`** rather than
  as an unconstrained `{}`. (#404)

- **A response with no body carries no `content` block**, instead of
  `content: {application/json: {}}`. (#393)

- **A body written without `WriteHeader` is documented as `200`**, not
  `default`. (#369)

- **A status write is carried by every body it dominates**, so a second body
  under one status no longer falls through to `default`. (#391, #389)

- **A field with no schema mapping is no longer emitted as a null property**,
  which crashed ReDoc. (#395)

- **Spec output is deterministic on projects large enough to truncate.**
  Memoized first-match scans over the file and type maps could resolve
  differently between runs. (#340)

- **Insight metrics and the tracker-tree diagram describe the tree the spec was
  built from.** Both constructed an eager tree unconditionally while generation
  has used the lazy one by default for several releases, so on a real service
  the diagram was drawn from a tree missing a third of the routes. (#410)

### Performance

- **`LazyNode` is 72 bytes instead of 80**, one Go size class smaller. Node keys
  are interned to `int32` handles, which also turns the cycle check's ancestor
  walk and the per-scope instance counters into integer comparisons. Measured on
  a ~900-path project: mapping **-7.5%**, peak RSS **-4.4%**, output
  byte-identical.
- The extraction walk grows a node's child slice instead of sizing it from the
  plan, bounds the scan for a statement's enclosing frame, and finds a
  constructor's call edge through the caller index.

## [0.5.7] - 2026-08-15

Speed and completeness. The walk that builds the spec no longer visits code that
cannot contribute to it, which on the ~900-route project from 0.5.6 takes the
documented surface from **640 paths to 900** while halving peak memory. Four
separate causes of dangling `$ref`s are fixed, and a final pass now guarantees
the document resolves.

### Added

- **`$ref`s that the document cannot satisfy are repaired and reported.** A
  single unresolvable reference makes Swagger UI refuse the whole document, and
  the four causes fixed this cycle were all found the same way — by loading the
  output into a viewer, which is not a check anyone runs against their own
  project. Generation now ends by making the document internally consistent: a
  missing target is **repaired, not dropped**, since removing the reference
  would silently change an operation's shape. The report names the **Go** type,
  not the mangled component name, because that is what tells you which
  dependency to register under `externalTypes`. (#327)
- **Homebrew tap, and install instructions that install.** `brew install` now
  works for both binaries — `apispecui` is built, released and distributed the
  same way as `apispec` rather than being source-only. (#309, #335)

### Changed

- **`--max-instances-per-key` now defaults to 100 (was 25).** The reason is how
  25 failed, not how often: on a 374-route service, adding three handlers in an
  unrelated feature pushed a shared response helper past 25 copies and silently
  removed the response body of an endpoint nobody had touched. A threshold that
  moves when you edit somewhere else cannot be verified safe by any project. At
  100 that service documents all nine bodies it was missing, for about 1.1× the
  run time; this repo's own spec gains one body it had been missing. (#224)
- **Some projects pay for that and gain nothing.** The cost is uneven: medium
  projects show no measurable change, but a 163-route service emits a
  byte-identical spec and takes 1.8× as long (7s → 13s), because its instance
  cap fires millions of times inside error-formatting call diamonds that no
  response body depends on. If your spec is unchanged at
  `--max-instances-per-key 25`, set it explicitly — you give up only the
  guarantee that the number stays safe as the code grows. (#224)
- **Specs gain content on upgrade, so expect a reviewable diff.** Skipping
  subtrees that cannot contribute frees the per-route and instance budgets for
  the code that can, so responses and bodies that were being truncated away now
  appear. On this repo six of 36 routes were hitting the per-route limit and are
  no longer; on the ~900-route project the endpoint count rises by 260. Nothing
  is removed — the change is additive wherever it is not byte-identical. (#318)

### Fixed

- **A sixth framework would have been detected only by accident.** The supported
  set was written out six times in six shapes, one of them a bare
  `knownFrameworks = 5` bounding the detector's file walk — an unlinked
  restatement of a `switch` twenty lines below. Adding a sixth framework makes
  the early exit fire at five and abandon the walk, so the new framework
  resolves only in projects that happen not to import five others. It compiles,
  every test passes, and the spec just comes out thinner. There is now one
  registry. (#285)
- **The standard library was being treated as your project code.** For any
  domain-hosted module — essentially every real Go project — project-root
  inference produced no root at all and fell through to a heuristic that accepts
  any two-segment path whose first segment has no dot. Running against this
  repo, that classified `net/http`, `go/types`, `encoding/json` and nine others
  as project packages and appended them to `IncludePackages`. Packages are now
  classified by module path. (#282)
- **The components a route's `$ref`s point at are kept.** Five callers took the
  schema from `mapGoTypeToOpenAPISchema` and discarded the components map that
  went with it, so the references survived and their targets did not — always
  for types declared outside the analysed module, which have no metadata entry.
  A route reached through two traversal contexts also dropped one extraction's
  recorded types on merge; those are now unioned, since there is no "better"
  answer between two records of what was referenced. (#325)
- **Fixed-size arrays and untyped constants are no longer registered as
  components.** `[2]int64` reached the mapper carrying a package it was never
  in, defeating a ref gate that tests the raw key for `[]` or `map[`, and became
  a component named `_2int64`; `ok: true` in a map-literal response became one
  named `untyped-bool`. The gate now judges the parsed core, and both shapes are
  normalised on entry — an untyped constant becoming the type the Go spec fixes
  as its default, so `true` is a `bool` by derivation rather than by guess.
  (#326)
- **A type is re-qualified only when it carries no package of its own.** (#329)
- **Named container types record their underlying type.** `processTypeKind`
  recorded a target only for `*ast.Ident`, so a named map or slice reached the
  spec layer with nothing to build from and fell through to an opaque object.
  (#333)
- **The UI could crash with `fatal error: concurrent map writes`.** Two insight
  requests in flight at once — two browser tabs, or one tab firing the endpoint
  and export requests together — walked the same metadata and tracker tree
  simultaneously. Analysis memoizes as it walks (identifier caches, type-param
  maps, expansion plans), so a "read" writes, and the resulting map corruption
  killed the whole server process rather than failing one request. Insight
  analysis is now serialized. The CLI was never affected: it is single-threaded
  and does not pay for the fix.
- **Homebrew installs a working binary.** Go is a runtime dependency of the
  formula, not a build-time one. (#312)

### Performance

- **The expansion no longer builds subtrees that nothing can read.** The tracker
  materialises one node per path, so a callee reached along many paths is
  rebuilt once per path — measured on a 163-route service, 12,882 distinct
  callees unfolded into 7,147,505 nodes, of which **97.6% were in subtrees that
  matched no pattern at all**. Whether a subtree can contain anything a matcher
  accepts is a property of the call edge rather than of the path taken to reach
  it, so the answer is computed once over the plan graph — thousands of
  identities — instead of over the unfolded tree's millions. Nodes on the way to
  a match are still built, so provenance is unaffected.

  | | before | after |
  |---|---|---|
  | 163-route service, mapping stage | 6.06s | **2.67s** |
  | ↳ nodes materialised | 7,147,505 | **405,490** |
  | ↳ peak RSS | 1145 MB | **522 MB** |
  | ~900-route project, peak RSS | 8.24 GB | **4.86 GB** |
  | this repo, mapping stage | 6.58s | **0.58s** |

  (#318)
- **Function lookups are indexed instead of scanning every package.** Resolving
  a bare name sorted every package key and scanned every file of every package,
  per call, on a path the response-destination resolver reaches once per
  candidate per path. On a 163-route service that was 15% of CPU and 130MB of
  allocation on its own: **12.45s → 8.03s** end to end, spec byte-identical.
  (#322)
- **The extraction chain is carried on the stack instead of interned.** 2.1M
  chains were being retained for the life of each route walk to serve 610
  lookups of at most five frames. **−25% allocation, −16% wall clock.** (#319)
- **Lookup ordering is resolved once rather than per call**, and the
  enclosing-function-literal walk is pruned — **37% faster end to end** on the
  measured project. (#322, #225)

### Known issues

- **On a project large enough to truncate, output is not yet stable run to
  run.** The same command can document a route's responses in one run and omit
  them in the next: a truncation decision is broken by map-iteration order,
  which Go randomises per process. It predates this release, but is more visible
  now that far more content is documented and therefore sits near a budget
  boundary. Projects that do not exhaust a budget are unaffected and remain
  byte-identical between runs. (#340)

## [0.5.6] - 2026-08-08

The largest correctness release so far. On a ~900-route project the documented
surface goes from **12 paths to 640**.

### Changed

- **`--max-nodes` now bounds only route DISCOVERY.** The node budget is two
  budgets: `--max-nodes` bounds the walk that finds route registrations, and the
  new `--max-nodes-per-route` (default 1,000,000) bounds the detail expanded
  below each one. They fail differently and the warnings say which happened —
  spending the discovery budget means routes are **missing**; spending a route's
  budget means one **named** route is less detailed and no other route is
  affected. Existing flags keep working, but anyone who tuned `--max-nodes` is
  now tuning something narrower. (#291, #264)
- **Deep-route projects trade wall clock for coverage.** The per-route default is
  set by what it must not cost: at 20,000 three real projects silently lost
  request bodies and response schemas they had always documented. On a
  ~900-route project the default buys 12 → 640 paths for 46s → 166s; a project
  with no deep route pays nothing measurable. (#291)
- **Specs will change on upgrade.** Every change below adds or corrects
  documented content, so expect a reviewable diff: enum members appear, map
  envelopes gain properties, and bodies that were never responses disappear.

### Fixed

- **Route discovery no longer competes with route detail.** One global,
  depth-first node budget meant whatever expanded first spent it, so improving
  the call graph made the spec *worse*. The budgets are now independent: keys
  discovered inside a route's subtree are no longer charged to the walk that
  finds the next route. (#291, #264)
- **An enum is all of a type's constants**, not its largest `const` block. A
  32-value type was documented with 6 — and *which* 6 changed when a constant was
  added elsewhere, because the winner was the biggest block with ties to the
  earliest. Enum values are also deduplicated, since unioning blocks can bring
  together two constants sharing a value. (#292)
- **Map-literal envelopes keep their shape.** `map[string]any{"items": rows}` was
  emitted as `additionalProperties: {type: object}` — all the *type* can say —
  losing both the key and the payload's own component. Constant string keys
  become `properties` with each value resolved; a computed key leaves
  `additionalProperties` alongside the keys that did resolve, and runtime-built
  or non-string-keyed maps are unchanged. (#299, #295)
- **A `Mount` written inside a helper keeps its prefix.** The prefix reaches
  nested routes by tree containment, and with the mount one function deeper the
  sub-router was built at the call site — so the routes were documented at paths
  nothing serves. A prefix that is itself a parameter is still unresolved.
  (#304, #275)
- **A response body is no longer chosen by its type NAME.** `strings.Contains(name, "error")`
  decided which of two competing bodies filled the `default` slot, and the loser
  was dropped: it missed `ProblemDetails` and claimed `ErrorBudgetReport`.
  (#293, #287)
- **The net/http response catch-all is anchored on the writer.** It matched any
  call named `JSON`/`String`/`Data`/`File`/`Redirect` in any reached package and
  documented its second argument as the response — a default-config defect.
  `requireResponseDestination` gains `destFromAnyArg` for helpers with no agreed
  signature. (#305, #302)
- **A route's request body must come from code the route runs.** Two routes
  sharing a decode helper could be documented with each other's DTO. (#271, #269)
- **A concatenated registration path is folded, not lost.** `r.Post(opts.BaseURL+"/things", h)`
  — the shape every oapi-codegen server registers with — documented no path.
  (#277, #274)
- Declarations whose name reads like a test double are no longer erased from
  metadata. (#288)
- **apispecui was missing the per-route budget entirely** — not in the request
  limits, defaults, resolver or panel, so it could not be changed from the UI.
  Both node budgets are relabelled by the symptom they produce. (#306)
- The release workflow no longer rewrites `GO_VERSION` in `scripts/release.sh`:
  `VERSION="` is a substring of `GO_VERSION="`, and an unanchored `sed …/g`
  baked the release version into the reported Go version. (#307)

### Added

- **`--max-nodes-per-route`** (CLI and UI), plus per-route truncation reporting
  that names the route it cut short. (#291, #306)
- **Config lint for unanchored response patterns.** A pattern that extracts a
  body type but is anchored to nothing matches a bare call name anywhere in the
  call graph — on one real project a `^Marshal$` pattern documented a third-party
  provider's *request* struct as the response of 16 operations. Reported at
  config load; advisory, and no shipped preset trips it. (#303, #294)
- `docs/CONFIGURATION.md` gains an "Anchoring a response pattern" section, and
  `docs/INSTALLATION.md` now documents the pre-built per-platform binaries with
  verified commands and checksums. (#303, #307)

### Security

- The release workflow passed the pushed tag straight into `run:` blocks with
  `${{ }}`, so a tag containing shell metacharacters could execute on the runner.
  Untrusted values now arrive through `env:`. (#307)

### Performance

- Struct fields reordered so the hot ones stop paying for padding. (#278)

### Removed

- The dead `TypeResolver` and its plumbing. (#289)
- `inferMethodFromContext`, an unreachable mux-specific verb guess. (#290)

## [0.5.5] - 2026-07-30

### Added

- Expansion reporting now covers the work the tree actually does, not only the
  budget it spends. (#258, #247)
- A receiver-scoped pattern matches either receiver form. (#263, #260)

### Fixed

- The per-scope instance cap no longer truncates in silence — it counts refused
  copies and names the first scope and key. (#262, #224)
- A package qualifier belongs on a name, not on a container. (#261, #259)

### Reverted

- Both parts of the per-route node budget (#265, #266), which regressed real
  projects in two independent ways. Re-landed correctly in 0.5.6. (#268, #264)

## [0.5.4] - 2026-07-28

### Added

- Route registration is followed through func-typed struct fields. (#219, #143)
- Routes behind a CLI dispatcher resolve via entrypoint patterns. (#222, #220)
- `multipart/form-data` request bodies are documented. (#218, #207)
- Expansion limits are configurable from the UI, and a truncated run says so.
  (#234, #233)
- A project's own router and context patterns are derived instead of required.
  (#236, #235)
- The Insight dashboard shows frameworks, CLI entry points and per-status body
  resolution. (#227)

### Fixed

- Mount prefixes compose across framework boundaries. (#213, #138)
- The generated spec is independent of framework file order. (#217, #212)
- An enum is built from the constants of that type, deterministically. (#230, #229)
- A closure's identity is module-relative, so the spec is reproducible across
  machines. (#231, #216)
- Framework-specific patterns are scoped so secondary frameworks keep theirs.
  (#215, #211)
- A house router in front of the framework documents its real routes. (#232, #221)
- The declared caller/callee pattern filters actually filter. (#239, #238)
- The UI composes the same multi-framework config the engine does. (#223)

### Performance

- Positions are interned once per location rather than once per record.
  (#228, #226)

## [0.5.3] - 2026-07-22

### Added

- An ambiguous interface body maps to `oneOf`. (#210, #201)

### Fixed

- Operation summaries are sourced from method handlers' doc comments. (#205, #168)
- Handler-value routes are traced into their concrete method. (#206, #204, #178)
- Interface-typed request bodies resolve to the concrete type. (#208, #164)

## [0.5.2] - 2026-07-20

### Added

- Handler Go doc comments are mapped to the operation: the first line becomes
  `summary` and the remaining lines become `description`.
  ([#168](https://github.com/ehabterra/apispec/issues/168))
- Validator `dive` tag support — post-`dive` rules now constrain slice/map
  **elements** (`items.minimum`/`maximum`/…) while the rules before `dive`
  constrain the container.
  ([#165](https://github.com/ehabterra/apispec/issues/165))
- Struct-level (cross-field) validation expressed on a blank marker field
  (`_ struct{} \`validate:"gtefield=Min"\``) is surfaced as a note on the schema
  `description` instead of being silently dropped (OpenAPI has no native
  cross-field rule). ([#166](https://github.com/ehabterra/apispec/issues/166))
- Response status resolved through an error mapper's struct field and through
  cross-package error constructors/mappers.
  ([#187](https://github.com/ehabterra/apispec/issues/187),
  [#192](https://github.com/ehabterra/apispec/issues/192),
  [#155](https://github.com/ehabterra/apispec/issues/155))
- `.golangci.yml` pinning the linter set (the golangci-lint v2 `standard` set)
  so local `make lint` and CI agree and version bumps can't silently change the
  rules. ([#172](https://github.com/ehabterra/apispec/issues/172))
- `docs/CONFIGURATION.md` — field-by-field configuration reference.
  ([#172](https://github.com/ehabterra/apispec/issues/172))
- This `CHANGELOG.md`. ([#172](https://github.com/ehabterra/apispec/issues/172))

### Fixed

- Response over-detection: response detection is now anchored on the write to the
  response writer (`w.Write`/encoder-bound-to-`w`) and traces the written bytes
  back to their `json.Marshal` source. A `json.Marshal` whose result never
  reaches the writer — e.g. a downstream HTTP client's outbound-request marshal —
  is no longer emitted as a spurious `default` response.
  ([#195](https://github.com/ehabterra/apispec/issues/195))
- String `min`/`max` validator tags now map to `minLength`/`maxLength` (they
  constrain length in go-playground/validator), and slice `min`/`max` to
  `minItems`/`maxItems`, instead of being dropped or mis-applied as numeric
  `minimum`/`maximum`. ([#167](https://github.com/ehabterra/apispec/issues/167))
- A detected (decoded) JSON request body is now marked `required: true`.
  ([#167](https://github.com/ehabterra/apispec/issues/167))
- Response schema is gated by write-destination provenance, so a value encoded
  to a non-writer sink (a `bytes.Buffer`, a hash) is not treated as the response.
  ([#170](https://github.com/ehabterra/apispec/issues/170))
- Response value types resolve through two or more helper hops.
  ([#180](https://github.com/ehabterra/apispec/issues/180))
- `r.FormValue`-style reads resolve to a valid OpenAPI parameter location
  (query for GET/HEAD/DELETE, form body for POST/PUT/PATCH).
  ([#171](https://github.com/ehabterra/apispec/issues/171))

## [0.5.1] - 2026-07-17

### Fixed

- Bodyless status codes (1xx, 204, 205, 304) are no longer emitted with an
  invalid empty `content` block; the `content` block is omitted entirely per the
  OpenAPI spec. ([#169](https://github.com/ehabterra/apispec/issues/169))

## [0.5.0] - 2026-07-16

### Added

- Insight endpoint interface-decision reporting and an overview redesign.

### Fixed

- Lazy tracker no longer drops receiver-registered routes when middleware
  reassigns an `r`-named variable. ([#146](https://github.com/ehabterra/apispec/issues/146),
  thanks @JSap0914 in [#147](https://github.com/ehabterra/apispec/pull/147))
- Request bodies decoded through a `dec := json.NewDecoder(r.Body); dec.Decode(&dst)`
  wrapper now resolve to a `$ref`. ([#153](https://github.com/ehabterra/apispec/issues/153))
- Status codes threaded through helper chains, constructor fields, and
  constructor closures now resolve to concrete responses instead of `default`.
- chi `Method`/`Handle` route registration is now recognised.
- HTTP-method name inference matches whole camelCase words only ("get" no longer
  matches inside "widget").
- `[]byte` fields map to `{type: string, format: byte}`.

### Changed

- Route-matcher edge memoisation and imports-only detector pass for faster
  analysis on large projects.
- Coverage ratcheted to ~95% with a CI floor check.

## [0.4.0] - 2026-07-09

Baseline release. Static-analysis OpenAPI 3.1 generation for gin, echo, chi,
fiber, gorilla/mux, and net/http, with framework-agnostic auth detection, a
structured type model, and the `apispecui`/`apidiag` companion tools.

[Unreleased]: https://github.com/ehabterra/apispec/compare/v0.5.22...HEAD
[0.5.22]: https://github.com/ehabterra/apispec/compare/v0.5.21...v0.5.22
[0.5.21]: https://github.com/ehabterra/apispec/compare/v0.5.20...v0.5.21
[0.5.20]: https://github.com/ehabterra/apispec/compare/v0.5.19...v0.5.20
[0.5.19]: https://github.com/ehabterra/apispec/compare/v0.5.18...v0.5.19
[0.5.18]: https://github.com/ehabterra/apispec/compare/v0.5.17...v0.5.18
[0.5.17]: https://github.com/ehabterra/apispec/compare/v0.5.16...v0.5.17
[0.5.16]: https://github.com/ehabterra/apispec/compare/v0.5.15...v0.5.16
[0.5.15]: https://github.com/ehabterra/apispec/compare/v0.5.14...v0.5.15
[0.5.14]: https://github.com/ehabterra/apispec/compare/v0.5.13...v0.5.14
[0.5.13]: https://github.com/ehabterra/apispec/compare/v0.5.12...v0.5.13
[0.5.12]: https://github.com/ehabterra/apispec/compare/v0.5.11...v0.5.12
[0.5.11]: https://github.com/ehabterra/apispec/compare/v0.5.10...v0.5.11
[0.5.10]: https://github.com/ehabterra/apispec/compare/v0.5.9...v0.5.10
[0.5.9]: https://github.com/ehabterra/apispec/compare/v0.5.8...v0.5.9
[0.5.8]: https://github.com/ehabterra/apispec/compare/v0.5.7...v0.5.8
[0.5.7]: https://github.com/ehabterra/apispec/compare/v0.5.6...v0.5.7
[0.5.6]: https://github.com/ehabterra/apispec/compare/v0.5.5...v0.5.6
[0.5.5]: https://github.com/ehabterra/apispec/compare/v0.5.4...v0.5.5
[0.5.4]: https://github.com/ehabterra/apispec/compare/v0.5.3...v0.5.4
[0.5.3]: https://github.com/ehabterra/apispec/compare/v0.5.2...v0.5.3
[0.5.2]: https://github.com/ehabterra/apispec/compare/v0.5.1...v0.5.2
[0.5.1]: https://github.com/ehabterra/apispec/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/ehabterra/apispec/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/ehabterra/apispec/releases/tag/v0.4.0
