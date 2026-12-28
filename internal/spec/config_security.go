// Copyright 2026 Ehab Terra
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package spec

import (
	"sort"

	"github.com/ehabterra/apispec/internal/metadata"
)

// This file holds the auth/security presets. Two pure-data layers keep the
// engine framework-agnostic:
//
//  1. Framework SCOPE presets (chiSecurityPatterns, echoSecurityPatterns, ...):
//     how each framework attaches middleware (Use / Group / per-route). They
//     detect middleware and its reach but assign no scheme.
//  2. Library IDENTITY presets (securityLibraryBundles) selected by an import
//     detector (ApplySecurityPresets): map a known auth library's middleware to
//     a security scheme + catalog entry.
//
// Merge order is framework preset -> library presets -> user config, so the
// user's own SecurityMappings always win (they are matched first).

// ---- Framework scope presets -------------------------------------------------

// chiSecurityPatterns: chi attaches middleware via r.Use(mw...) on a Router/Mux,
// including inside Group(func(r){...}) closures.
func chiSecurityPatterns() []SecurityPattern {
	recv := `^github\.com/go-chi/chi(/v\d)?\.\*?(Router|Mux)$`
	return []SecurityPattern{
		{CallRegex: `^Use$`, Scope: SecurityScopeRouter, MiddlewareArgIndex: 0, MiddlewareVariadic: true, RecvTypeRegex: recv},
		// r.With(mw...) returns a router carrying the middleware and adding no
		// path. Chained, it guards the one route chained on it; held in a variable,
		// the routes registered directly on the variable (issue #1169).
		{CallRegex: `^With$`, Scope: SecurityScopeRoute, ScopeOnly: true, MiddlewareArgIndex: 0, MiddlewareVariadic: true, RecvTypeRegex: recv},
	}
}

// echoSecurityPatterns: e.Use(mw...) (router), e.Group("/x", mw...) (subtree),
// and e.GET("/x", h, mw...) (per-route, middleware after the handler). Any
// takes the same arguments; Add puts its verb first, so its middleware starts
// one argument later.
func echoSecurityPatterns() []SecurityPattern {
	recv := `^github\.com/labstack/echo(/v\d)?\.\*(Echo|Group)$`
	return []SecurityPattern{
		{CallRegex: `^Use$`, Scope: SecurityScopeRouter, MiddlewareArgIndex: 0, MiddlewareVariadic: true, RecvTypeRegex: recv},
		{CallRegex: `^Group$`, Scope: SecurityScopeSubtree, MiddlewareArgIndex: 1, MiddlewareVariadic: true, RecvTypeRegex: recv},
		{CallRegex: `^(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD|Any)$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 2, MiddlewareVariadic: true, RecvTypeRegex: recv},
		{CallRegex: `^Add$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 3, MiddlewareVariadic: true, RecvTypeRegex: recv},
		// Match takes its verb list first, so it lines up with Add.
		{CallRegex: `^Match$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 3, MiddlewareVariadic: true, RecvTypeRegex: recv},
		// The static-file registrations (issue #799): File(path, file, mw...)
		// on Echo, FileFS(path, file, fsys, mw...) on Echo and Group. Group's
		// File and both Static forms take no middleware.
		{CallRegex: `^File$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 2, MiddlewareVariadic: true, RecvTypeRegex: recv},
		{CallRegex: `^FileFS$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 3, MiddlewareVariadic: true, RecvTypeRegex: recv},
	}
}

// ginSecurityPatterns: r.Use(mw...) (router), r.Group("/x", mw...) (subtree)
// and per-route middleware, where the handler is the last variadic argument
// and is excluded so it is never mistaken for middleware.
func ginSecurityPatterns() []SecurityPattern {
	recv := ginRouterRecv
	return []SecurityPattern{
		{CallRegex: `^Use$`, Scope: SecurityScopeRouter, MiddlewareArgIndex: 0, MiddlewareVariadic: true, RecvTypeRegex: `^github\.com/gin-gonic/gin\.(\*(Engine|RouterGroup)|IRouter)$`},
		// gin.IRoutes is both the type of a router held in a variable or a
		// parameter and what a chained call returns. A Use on the variable guards
		// the router, so this comes before the chained one below: the first match
		// wins.
		{CallRegex: `^Use$`, Scope: SecurityScopeRouter, NotChained: true, MiddlewareArgIndex: 0, MiddlewareVariadic: true, RecvTypeRegex: `^github\.com/gin-gonic/gin\.IRoutes$`},
		// A Use chained on another call (`g.GET("/x", h).Use(mw).DELETE("/y", h)`)
		// is read for the registrations chained after it alone: what it was called
		// on is not a router whose other routes it could be scoped to.
		{CallRegex: `^Use$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 0, MiddlewareVariadic: true, RecvTypeRegex: `^github\.com/gin-gonic/gin\.IRoutes$`},
		{CallRegex: `^Group$`, Scope: SecurityScopeSubtree, MiddlewareArgIndex: 1, MiddlewareVariadic: true, RecvTypeRegex: recv},
		// r.GET("/x", mw..., handler): middleware are the args between the path
		// and the final handler arg. Any takes the same arguments; Handle puts
		// its verb first, so its middleware starts one argument later.
		{CallRegex: `^(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD|Any)$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 1, MiddlewareVariadic: true, MiddlewareExcludeLast: true, RecvTypeRegex: recv},
		{CallRegex: `^(Handle|Match)$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 2, MiddlewareVariadic: true, MiddlewareExcludeLast: true, RecvTypeRegex: recv},
	}
}

// fiberSecurityPatterns: app.Use([path,] mw...) (router) and
// app.Group("/x", mw...) (subtree). Path-string args are ignored because a
// literal does not resolve to a middleware identity.
func fiberSecurityPatterns() []SecurityPattern {
	recv := `^github\.com/gofiber/fiber(/v\d)?\.\*?(App|Router|Group)$`
	return []SecurityPattern{
		{CallRegex: `^Use$`, Scope: SecurityScopeRouter, MiddlewareArgIndex: 0, MiddlewareVariadic: true, RecvTypeRegex: recv},
		{CallRegex: `^Group$`, Scope: SecurityScopeSubtree, MiddlewareArgIndex: 1, MiddlewareVariadic: true, RecvTypeRegex: recv},
		// app.Get("/x", mw..., handler): middleware between the path and the
		// final handler arg. Add puts its verb first, so its middleware starts
		// one argument later.
		{CallRegex: `^(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD|All)$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 1, MiddlewareVariadic: true, MiddlewareExcludeLast: true, RecvTypeRegex: recv},
		{CallRegex: `^Add$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 2, MiddlewareVariadic: true, MiddlewareExcludeLast: true, RecvTypeRegex: recv},
		// v3's app.RouteChain("/x").Get(mw..., handler): the path is on the
		// chain, so the middleware starts one argument earlier. All on a chain
		// guards the verbs after it.
		{CallRegex: `^(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 0, MiddlewareVariadic: true, MiddlewareExcludeLast: true, RecvTypeRegex: fiberV3Register},
		{CallRegex: `^Add$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 1, MiddlewareVariadic: true, MiddlewareExcludeLast: true, RecvTypeRegex: fiberV3Register},
		{CallRegex: `^All$`, Scope: SecurityScopeRoute, MiddlewareArgIndex: 0, MiddlewareVariadic: true, RecvTypeRegex: fiberV3Register},
	}
}

// muxSecurityPatterns: gorilla/mux uses r.Use(mw...) on a Router (and on
// subrouters) — router scope — and also handler-wrapping via
// r.Handle("/x", auth(h)) — wrapper scope.
func muxSecurityPatterns() []SecurityPattern {
	return []SecurityPattern{
		{CallRegex: `^Use$`, Scope: SecurityScopeRouter, MiddlewareArgIndex: 0, MiddlewareVariadic: true, RecvTypeRegex: `^github\.com/gorilla/mux\.\*?Router$`},
		{CallRegex: `^(Handle|HandleFunc)$`, Scope: SecurityScopeWrapper, HandlerArgIndex: 1, RecvTypeRegex: `^github\.com/gorilla/mux\.\*?Router$`},
	}
}

// httprouterSecurityPatterns: httprouter has no middleware slot either, so auth
// wraps the handle: router.GET("/x", auth(h)), or
// router.Handler("GET", "/x", auth(h)) on the adapters, whose verb comes first.
func httprouterSecurityPatterns() []SecurityPattern {
	return []SecurityPattern{
		{CallRegex: `^(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$`, Scope: SecurityScopeWrapper, HandlerArgIndex: 1, RecvTypeRegex: httprouterRouterRecv},
		{CallRegex: `^Handle(r|rFunc)?$`, Scope: SecurityScopeWrapper, HandlerArgIndex: 2, RecvTypeRegex: httprouterRouterRecv},
	}
}

// httpSecurityPatterns: net/http has no dedicated middleware slot — auth is
// applied by wrapping the handler: mux.Handle("/x", auth(h)) or
// http.Handle("/x", auth(h)). This is the wrapper scope; whether the wrapping
// call is really auth is decided by look-through (does its body call a known
// auth library?), so handler factories like newUserHandler() are not misread as
// middleware.
func httpSecurityPatterns() []SecurityPattern {
	recv := `^net/http(\.\*ServeMux)?$`
	return []SecurityPattern{
		{CallRegex: `^Handle$`, Scope: SecurityScopeWrapper, HandlerArgIndex: 1, RecvTypeRegex: recv},
		{CallRegex: `^HandleFunc$`, Scope: SecurityScopeWrapper, HandlerArgIndex: 1, RecvTypeRegex: recv},
	}
}

// ---- Library identity presets + import detector ------------------------------

// securityLibraryBundle pairs an import-path detector with the security mappings
// and scheme catalog entries that library contributes.
type securityLibraryBundle struct {
	ImportRegexes []string                  // any match -> bundle applies
	Mappings      []SecurityMapping         // identity -> requirement
	Schemes       map[string]SecurityScheme // catalog entries (added only when referenced)
}

// Common scheme catalog entries reused across bundles.
var (
	schemeBearerJWT = SecurityScheme{Type: "http", Scheme: "bearer", BearerFormat: "JWT"}
	schemeBasic     = SecurityScheme{Type: "http", Scheme: "basic"}
	schemeAPIKey    = SecurityScheme{Type: "apiKey", In: "header", Name: "Authorization"}
)

// securityLibraryBundles returns the built-in library presets. The engine never
// references a specific library directly — it only consumes the merged
// SecurityMappings / SecuritySchemes these bundles produce.
func securityLibraryBundles() []securityLibraryBundle {
	bearer := func(fn, pkg string) SecurityMapping {
		return SecurityMapping{FunctionNameRegex: fn, PkgRegex: pkg, Schemes: []SecurityRequirement{{"bearerAuth": {}}}}
	}
	basic := func(fn, pkg string) SecurityMapping {
		return SecurityMapping{FunctionNameRegex: fn, PkgRegex: pkg, Schemes: []SecurityRequirement{{"basicAuth": {}}}}
	}
	// apiKey mappings name the configuration field that says where the key
	// travels: echo's KeyAuthConfig.KeyLookup and fiber's keyauth.Config
	// .KeyLookup share the grammar, and both default to header:Authorization
	// when unset — which is what the scheme keeps if nothing is configured
	// (issue #370).
	apiKey := func(fn, pkg string) SecurityMapping {
		return SecurityMapping{
			FunctionNameRegex: fn, PkgRegex: pkg,
			Schemes:     []SecurityRequirement{{"apiKeyAuth": {}}},
			LookupField: "KeyLookup",
		}
	}

	return []securityLibraryBundle{
		// Echo built-in JWT / BasicAuth / KeyAuth middleware.
		{
			ImportRegexes: []string{`^github\.com/labstack/echo(/v\d+)?/middleware$`},
			Mappings: []SecurityMapping{
				bearer(`^JWT(WithConfig)?$`, `^github\.com/labstack/echo(/v\d+)?/middleware$`),
				basic(`^BasicAuth(WithConfig)?$`, `^github\.com/labstack/echo(/v\d+)?/middleware$`),
				apiKey(`^KeyAuth(WithConfig)?$`, `^github\.com/labstack/echo(/v\d+)?/middleware$`),
			},
			Schemes: map[string]SecurityScheme{"bearerAuth": schemeBearerJWT, "basicAuth": schemeBasic, "apiKeyAuth": schemeAPIKey},
		},
		// echo-jwt module (github.com/labstack/echo-jwt).
		{
			ImportRegexes: []string{`^github\.com/labstack/echo-jwt(/v\d+)?$`},
			Mappings:      []SecurityMapping{bearer(`^(JWT|WithConfig)$`, `^github\.com/labstack/echo-jwt(/v\d+)?$`)},
			Schemes:       map[string]SecurityScheme{"bearerAuth": schemeBearerJWT},
		},
		// gin-jwt (appleboy): authMiddleware.MiddlewareFunc().
		{
			ImportRegexes: []string{`^github\.com/appleboy/gin-jwt(/v\d+)?$`},
			Mappings:      []SecurityMapping{bearer(`^MiddlewareFunc$`, `^github\.com/appleboy/gin-jwt(/v\d+)?$`)},
			Schemes:       map[string]SecurityScheme{"bearerAuth": schemeBearerJWT},
		},
		// gin built-in BasicAuth.
		{
			ImportRegexes: []string{`^github\.com/gin-gonic/gin$`},
			Mappings:      []SecurityMapping{basic(`^BasicAuth(ForRealm)?$`, `^github\.com/gin-gonic/gin$`)},
			Schemes:       map[string]SecurityScheme{"basicAuth": schemeBasic},
		},
		// Fiber JWT (gofiber/contrib/jwt and gofiber/jwt).
		{
			ImportRegexes: []string{`^github\.com/gofiber/(contrib/jwt|jwt(/v\d+)?)$`},
			Mappings:      []SecurityMapping{bearer(`^New$`, `^github\.com/gofiber/(contrib/jwt|jwt(/v\d+)?)$`)},
			Schemes:       map[string]SecurityScheme{"bearerAuth": schemeBearerJWT},
		},
		// Fiber built-in BasicAuth / KeyAuth.
		{
			ImportRegexes: []string{`^github\.com/gofiber/fiber(/v\d+)?/middleware/(basicauth|keyauth)$`},
			Mappings: []SecurityMapping{
				basic(`^New$`, `^github\.com/gofiber/fiber(/v\d+)?/middleware/basicauth$`),
				apiKey(`^New$`, `^github\.com/gofiber/fiber(/v\d+)?/middleware/keyauth$`),
			},
			Schemes: map[string]SecurityScheme{"basicAuth": schemeBasic, "apiKeyAuth": schemeAPIKey},
		},
		// JWT token libraries (golang-jwt, dgrijalva). These are not middleware
		// themselves but are called inside custom auth middleware; wrapper
		// look-through finds them. Only token *validation* functions are mapped
		// (Parse*), never issuance (New/SignedString), so a login handler that
		// mints a token is not mistaken for a protected route.
		{
			ImportRegexes: []string{`^github\.com/golang-jwt/jwt(/v\d+)?$`, `^github\.com/dgrijalva/jwt-go$`},
			Mappings: []SecurityMapping{
				bearer(`^Parse(WithClaims|FromRequest|FromRequestWithClaims)?$`, `^github\.com/(golang-jwt/jwt(/v\d+)?|dgrijalva/jwt-go)$`),
			},
			Schemes: map[string]SecurityScheme{"bearerAuth": schemeBearerJWT},
		},
		// auth0 net/http JWT middleware.
		{
			ImportRegexes: []string{`^github\.com/auth0/go-jwt-middleware(/v\d+)?$`},
			Mappings:      []SecurityMapping{bearer(`^New$`, `^github\.com/auth0/go-jwt-middleware(/v\d+)?$`)},
			Schemes:       map[string]SecurityScheme{"bearerAuth": schemeBearerJWT},
		},
	}
}

// ---- Non-auth middleware skip presets ----------------------------------------

// securitySkipBundles returns import-gated mappings that mark well-known
// NON-auth middleware (logging, recovery, CORS, compression, request-id, …) as
// skip:true, so they are not reported as unresolved when they share a router's
// Use/Group slot with real auth middleware. Each bundle targets a framework's
// own middleware package and deliberately excludes that package's auth
// middleware (JWT/BasicAuth/KeyAuth), which the library bundles map to schemes.
func securitySkipBundles() []securityLibraryBundle {
	skip := func(fn, pkg string) SecurityMapping {
		return SecurityMapping{FunctionNameRegex: fn, PkgRegex: pkg, Skip: true}
	}
	return []securityLibraryBundle{
		// chi middleware (BasicAuth excluded).
		{
			ImportRegexes: []string{`^github\.com/go-chi/chi(/v\d+)?/middleware$`},
			Mappings: []SecurityMapping{skip(
				`^(Logger|Recoverer|RequestID|RealIP|Compress|Timeout|Heartbeat|StripSlashes|RedirectSlashes|NoCache|GetHead|CleanPath|AllowContentType|AllowContentEncoding|SetHeader|Throttle|ThrottleBacklog|Sunset|ContentCharset|URLFormat|RouteHeaders|Profiler|WithValue)$`,
				`^github\.com/go-chi/chi(/v\d+)?/middleware$`)},
		},
		// echo middleware (JWT/BasicAuth/KeyAuth excluded).
		{
			ImportRegexes: []string{`^github\.com/labstack/echo(/v\d+)?/middleware$`},
			Mappings: []SecurityMapping{skip(
				`^(Logger|Recover|CORS|Gzip|RequestID|Secure|BodyLimit|BodyDump|RateLimiter|Decompress|Timeout|CSRF|Static|Rewrite|AddTrailingSlash|RemoveTrailingSlash|MethodOverride|ContextTimeout|Proxy|RequestLogger)(WithConfig)?$`,
				`^github\.com/labstack/echo(/v\d+)?/middleware$`)},
		},
		// gin built-in + gin-contrib (BasicAuth excluded).
		{
			ImportRegexes: []string{`^github\.com/gin-gonic/gin$`, `^github\.com/gin-contrib/.*$`},
			Mappings: []SecurityMapping{
				skip(`^(Logger|LoggerWithConfig|LoggerWithFormatter|LoggerWithWriter|Recovery|RecoveryWithWriter|CustomRecovery|ErrorLogger)$`, `^github\.com/gin-gonic/gin$`),
				skip(`^(New|Default)$`, `^github\.com/gin-contrib/.*$`),
			},
		},
		// fiber middleware packages (basicauth/keyauth/jwt excluded by path).
		{
			ImportRegexes: []string{`^github\.com/gofiber/fiber(/v\d+)?/middleware/(logger|recover|cors|compress|requestid|limiter|etag|favicon|helmet|csrf|cache|pprof|timeout|encryptcookie|earlydata|idempotency|skip)$`},
			Mappings: []SecurityMapping{skip(`^New$`,
				`^github\.com/gofiber/fiber(/v\d+)?/middleware/(logger|recover|cors|compress|requestid|limiter|etag|favicon|helmet|csrf|cache|pprof|timeout|encryptcookie|earlydata|idempotency|skip)$`)},
		},
		// gorilla handlers (utility middleware; no auth in this package).
		{
			ImportRegexes: []string{`^github\.com/gorilla/handlers$`},
			Mappings: []SecurityMapping{skip(
				`^(CORS|LoggingHandler|CombinedLoggingHandler|CompressHandler|CompressHandlerLevel|RecoveryHandler|ProxyHeaders|ContentTypeHandler|HTTPMethodOverrideHandler)$`,
				`^github\.com/gorilla/handlers$`)},
		},
	}
}

// ApplySecurityPresets merges built-in library presets into cfg based on the
// project's imports (from meta). It only adds mappings/schemes for libraries the
// project actually imports, keeping the engine agnostic and the spec lean.
// User-supplied SecurityMappings keep precedence: presets are appended after
// them and matched in order. Scheme definitions go into cfg.presetSchemes and
// are emitted only when referenced (see the mapper's reconciliation).
func ApplySecurityPresets(cfg *APISpecConfig, meta *metadata.Metadata) {
	if cfg == nil || cfg.presetsApplied {
		return
	}
	imports := collectImports(meta)
	if len(imports) == 0 {
		// No imports yet (e.g. called before metadata is ready) — don't latch
		// presetsApplied, so a later run with real imports can still apply.
		return
	}

	// Library identity bundles first, then non-auth skip bundles. Both are
	// appended after any user mappings (which keep precedence). Skip bundles add
	// no schemes.
	bundles := append(securityLibraryBundles(), securitySkipBundles()...)
	for _, bundle := range bundles {
		if !anyImportMatches(imports, bundle.ImportRegexes) {
			continue
		}
		cfg.SecurityMappings = append(cfg.SecurityMappings, bundle.Mappings...)
		if len(bundle.Schemes) > 0 && cfg.presetSchemes == nil {
			cfg.presetSchemes = make(map[string]SecurityScheme)
		}
		for name, scheme := range bundle.Schemes {
			if _, exists := cfg.presetSchemes[name]; !exists {
				cfg.presetSchemes[name] = scheme
			}
		}
	}
	// Latch only once imports have been seen, so reuse doesn't duplicate the
	// merged preset mappings.
	cfg.presetsApplied = true
}

// collectImports returns the unique set of import paths referenced anywhere in
// the metadata.
func collectImports(meta *metadata.Metadata) []string {
	if meta == nil || meta.StringPool == nil {
		return nil
	}
	seen := make(map[string]struct{})
	var out []string
	for _, pkg := range meta.Packages {
		for _, file := range pkg.Files {
			for _, pathIdx := range file.Imports {
				p := meta.StringPool.GetString(pathIdx)
				if p == "" {
					continue
				}
				if _, ok := seen[p]; !ok {
					seen[p] = struct{}{}
					out = append(out, p)
				}
			}
		}
	}
	// Sorted: the caller ranges the result, and both maps above are unordered.
	sort.Strings(out)
	return out
}

// anyImportMatches reports whether any import path matches any of the regexes.
func anyImportMatches(imports, regexes []string) bool {
	for _, expr := range regexes {
		re, err := cachedRegex(expr)
		if err != nil {
			continue
		}
		for _, imp := range imports {
			if re.MatchString(imp) {
				return true
			}
		}
	}
	return false
}
