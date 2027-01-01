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

import "net/http"

// mountableRouterTypeRegex matches the router types of every supported
// framework: what a mount pattern's RouterArgTypeRegex accepts where the same
// call takes a plain handler too (issue #138).
const mountableRouterTypeRegex = `^\*?(github\.com/go-chi/chi(/v\d)?\.(Mux|Router)|github\.com/gorilla/mux\.Router|net/http\.ServeMux|github\.com/labstack/echo(/v\d)?\.Echo|github\.com/gin-gonic/gin\.(Engine|RouterGroup)|github\.com/gofiber/fiber(/v\d)?\.App)$`

// strippedHandlerMount is the mount a call that registers a handler for every
// verb makes when the handler is a router behind a strip wrapper:
// `r.Any("/v/*p", gin.WrapH(http.StripPrefix("/v", api)))`. The router never
// strips what it matched, so the prefix is the one the wrapper removes. Without
// a wrapper the call stays the route it is. Only calls for every verb are
// mounts: `GET("/v/*p", …)` serves none of the other verbs api registers. Nor is
// a path without a wildcard one: `Any("/v/users", …)` serves none of its others.
func strippedHandlerMount(callRegex, recvTypeRegex string) MountPattern {
	return MountPattern{
		CallRegex:          callRegex,
		RouterFromArg:      true,
		RouterArgIndex:     1,
		IsMount:            true,
		RecvTypeRegex:      recvTypeRegex,
		RouterArgTypeRegex: mountableRouterTypeRegex,
		StripWrappers:      stdlibStripWrappers(),
		StripPathRegex:     `\*[^/]*$`,
	}
}

// stdlibStripWrappers are the standard library's prefix-stripping wrappers:
// `http.StripPrefix(prefix, h)`.
func stdlibStripWrappers() []StripWrapper {
	return []StripWrapper{{
		CallRegex:       `^StripPrefix$`,
		CalleePkgRegex:  `^net/http$`,
		PathArgIndex:    0,
		HandlerArgIndex: 1,
	}}
}

// netHTTPRequestContext is the RequestContext preset for plain net/http
// handlers. Chi and Mux share it because their handlers also bind to
// *http.Request; both refer to it directly within this package.
var netHTTPRequestContext = RequestContextConfig{
	TypeRegexes:   []string{`^\*?net/http\.Request$`},
	BodyAccessors: []string{`^Body$`},
	BodyReaders:   stdlibBodyReaders(),
}

// stdlibBodyReaders are the standard-library calls that turn a reader into
// bytes. Every framework's request context gets the same list: reaching for
// io.ReadAll before unmarshalling is a Go habit, not a router's (golden rule
// #5), and the handler writes it identically whichever router is in front.
//
// Kept as a function so no framework can mutate another's copy.
func stdlibBodyReaders() []BodyReader {
	return []BodyReader{
		{CallRegex: `^ReadAll$`, PkgRegex: `^io$`, SourceArgIndex: 0},
		// Pre-1.16 spelling, still widespread in projects that have not
		// migrated; io/ioutil.ReadAll simply forwards to io.ReadAll.
		{CallRegex: `^ReadAll$`, PkgRegex: `^io/ioutil$`, SourceArgIndex: 0},
	}
}

// netHTTPResponseContext is the ResponseContext preset for the net/http family
// (net/http, chi, mux — all encode to an http.ResponseWriter). The response
// writer is the handler's `w http.ResponseWriter` parameter; an encode is a
// response only when its destination traces back to it. The compatible list
// keeps `func writeJSON(w io.Writer, v)` helpers whose destination stays an
// io.Writer interface (could be the writer).
var netHTTPResponseContext = ResponseContextConfig{
	// Only the handler's parameter type. Independently-constructible concretes
	// (httptest.ResponseRecorder, net/http.response) are intentionally NOT
	// listed: a locally-built recorder is writer-typed but is not the handler's
	// response writer, so encoding to it must not count as the response
	// (provenance, not type — CodeRabbit review on PR #181).
	WriterTypeRegexes:           frameworkWriterTypes(),
	WriterCompatibleTypeRegexes: writerCompatibleTypes(),
	SinkVarRegexes:              sinkVars(),
	// Serializers whose result, when written to the response writer, carries the
	// response body's type on their payload argument (issue #195). Serializer-
	// level, not framework-level, so every net/http-family framework shares it.
	BodyTransforms: []BodyTransform{
		{CallRegex: `^Marshal$`, PkgRegex: `^encoding/json$`, ArgIndex: 0},
		{CallRegex: `^MarshalIndent$`, PkgRegex: `^encoding/json$`, ArgIndex: 0},
	},
	// The two ways a handler moves a buffer's bytes to the writer. Both put the
	// writer at argument 0; they differ only in where the buffer is. Serializer-
	// level like BodyTransforms above, so every net/http-family framework shares
	// them (issue #471).
	BufferSinks: []BufferSink{
		// buf.WriteTo(w) — bytes.Buffer, strings.Builder and every io.WriterTo.
		{CallRegex: `^WriteTo$`, BufferFromReceiver: true, WriterArgIndex: 0},
		// io.Copy(w, buf) and io.CopyBuffer(w, buf, scratch).
		{CallRegex: `^Copy(Buffer)?$`, PkgRegex: `^io$`, WriterArgIndex: 0, BufferArgIndex: 1},
	},
	// net/http: "If WriteHeader is not called explicitly, the first call to
	// Write will trigger an implicit WriteHeader(http.StatusOK)".
	ContentTypeWrites: stdlibContentTypeWrites(),
	ImplicitStatus:    http.StatusOK,
}

// stdlibHandlerResponsePatterns is the response surface of a plain net/http
// handler: whatever routes to it, the handler answers through its
// http.ResponseWriter the same way. net/http itself and httprouter, whose
// handlers are net/http handlers with a Params argument added, share it.
//
// net/http response patterns come from netHTTPResponsePatterns(); the only
// HTTP-specific renderer is the (?i)(JSON|String|XML|...) catch-all for the
// helper packages that wrap ResponseWriter.
func stdlibHandlerResponsePatterns() []ResponsePattern {
	responsePatterns := netHTTPResponsePatterns()
	responsePatterns = append(responsePatterns, rendererResponsePatterns(ResponsePattern{
		StatusArgIndex: 0,
		TypeArgIndex:   1,
		TypeFromArg:    true,
		Deref:          true,
		// Anchored on the writer being SOMEWHERE in the call (issue #302).
		// Unanchored, this matched any call with one of these names in any
		// reached package — a protobuf helper, an encoding library, anything
		// named Data or File — and documented its second argument as this
		// endpoint's response. There is no fixed writer position to name here,
		// because the helpers this exists for do not share a signature.
		RequireResponseDestination: true,
		DestFromAnyArg:             true,
	}, false)...)
	// http.ServeFile and its kin serve a file under 200 (issue #578).
	responsePatterns = append(responsePatterns, fileSenderPatterns(`^net/http$`, true,
		`^ServeFile$`, `^ServeFileFS$`, `^ServeContent$`,
	)...)
	responsePatterns = append(responsePatterns, nonJSONEncodePatterns()...)
	responsePatterns = append(responsePatterns, contentTypeResponsePattern(netHTTPResponseContext.ContentTypeWrites))
	responsePatterns = append(responsePatterns, jsonEncodePattern(""))
	return responsePatterns
}

// DefaultHTTPConfig returns a default configuration for net/http.
func DefaultHTTPConfig() *APISpecConfig {
	return &APISpecConfig{
		Framework: FrameworkConfig{
			IgnoredHeaders: proxyHeaders(),
			// A handler passed as a value (r.Handle("/x", h)) is invoked through
			// http.Handler; without this its body is unreachable (issue #204).
			HandlerInterfaceMethods: []string{"ServeHTTP"},
			RoutePatterns: []RoutePattern{
				{
					CallRegex:       `^HandleFunc$`,
					PathFromArg:     true,
					HandlerFromArg:  true,
					MethodFromPath:  true,
					PathArgIndex:    0,
					MethodArgIndex:  -1,
					HandlerArgIndex: 1,
					RecvTypeRegex:   "^net/http(\\.\\*ServeMux)?$",
				},
				{
					CallRegex:       `^Handle$`,
					PathFromArg:     true,
					HandlerFromArg:  true,
					MethodFromPath:  true,
					PathArgIndex:    0,
					MethodArgIndex:  -1,
					HandlerArgIndex: 1,
					// Scoped to net/http's own receiver, exactly as ^HandleFunc$
					// above is. Without it, `Handle` matched on the NAME alone —
					// and `Handle` is what a house router calls its own
					// registration method:
					//
					//	func (c *Combo) Handle(h http.HandlerFunc) *Combo {
					//		c.r.mux.HandleFunc(c.pattern, h)
					//	}
					//
					// That took argument 0 of `Combo.Handle(listItems)` as the
					// path — the HANDLER — and documented the route at
					// `{listItems}`, while the real registration inside the
					// method was never reached. A placeholder built from a
					// handler's name is not a path any client can call
					// (issue #506).
					RecvTypeRegex: `^net/http(\.\*ServeMux)?$`,
					// A router here is mounted, never served (issue #730).
					RouterHandlerTypeRegex: mountableRouterTypeRegex,
				},
			},
			SecurityPatterns: httpSecurityPatterns(),
			RequestContext:   netHTTPRequestContext,
			CredentialReads:  stdlibCredentialReads(),
			UpgradePatterns:  frameworkUpgradePatterns(),
			ResponseContext:  netHTTPResponseContext,
			MountPatterns: []MountPattern{
				{
					CallRegex:      `^Handle$`,
					PathFromArg:    true,
					RouterFromArg:  true,
					PathArgIndex:   0,
					RouterArgIndex: 1,
					IsMount:        true,
					RecvTypeRegex:  `^net/http(\.\*ServeMux)?$`,
					// Only a mounted ROUTER, never an ordinary handler (issue #138).
					RouterArgTypeRegex: mountableRouterTypeRegex,
					// ServeMux never strips the pattern it matched: a router
					// mounted with `Handle("/full/", full)` receives the full
					// request path, so its own patterns already spell it out and
					// composing `/full` in front documents `/full/full/c`, a path
					// nothing serves. Only `Handle(p, http.StripPrefix(s, sub))`
					// serves sub's routes under s (issue #730).
					StripWrappers: stdlibStripWrappers(),
				},
			},
			RequestBodyPatterns: []RequestBodyPattern{
				jsonDecodeRequestPattern(""),
				jsonUnmarshalRequestPattern(""),
			},
			ResponsePatterns: stdlibHandlerResponsePatterns(),
			ParamPatterns: append(append(stdlibRequestParamPatterns(),
				ParamPattern{
					// Go 1.22 ServeMux path wildcards: id := r.PathValue("id")
					CallRegex:     "^PathValue$",
					ParamIn:       "path",
					ParamArgIndex: 0,
					RecvType:      "net/http.*Request",
				}),
				append(requestMultipartParamPatterns(), gorillaSchemaParamPatterns()...)...),
		},
		Defaults: stdDefaults(http.StatusOK),
	}
}

// stdlibRequestParamPatterns are the parameter reads a net/http handler makes
// on its *http.Request, whatever router is in front of it. PathValue is not
// among them: only ServeMux fills it, so a router with its own path-parameter
// store (httprouter's Params) would document a parameter nothing sets.
func stdlibRequestParamPatterns() []ParamPattern {
	return []ParamPattern{
		{
			CallRegex:     "^FormValue$",
			ParamIn:       "form",
			ParamArgIndex: 0,
			// On *http.Request, not the router: scoping lets it survive
			// SecondaryView (issue #211).
			RecvType: "net/http.*Request",
		},
		{
			// r.Header.Get("X-Foo") — scope to the http.Header
			// receiver so package-level funcs that happen to be named
			// Get (e.g. http.Get(url), client.Get(url)) are not
			// mistaken for header reads. See body_source/sync.
			CallRegex:     "^Get$",
			ParamIn:       "header",
			ParamArgIndex: 0,
			RecvType:      "net/http.Header",
			// ...but only the REQUEST's headers: the same type carries the
			// response's, and `w.Header().Get(k)` reads what the server sends.
			// It is also the header map of every outbound exchange, so a
			// read must trace to the request: `resp.Header.Get(k)` on an
			// http.Client response is not a parameter (issue #569).
			ExcludeRecvOriginRegex: responseOriginRegex,
			RequireRequestOrigin:   true,
		},
		{
			// r.Header.Values("X-Foo") — the repeatable twin of Get, and
			// the same header either way: what differs is that the client
			// may send it more than once (issue #365).
			CallRegex:              "^Values$",
			ParamIn:                "header",
			ParamArgIndex:          0,
			Multi:                  true,
			RecvType:               "net/http.Header",
			ExcludeRecvOriginRegex: responseOriginRegex,
			RequireRequestOrigin:   true,
		},
		{
			// r.URL.Query().Get("q") — query parameter. Query()
			// returns net/url.Values, whose Get reads a query key —
			// of the REQUEST only when the Values came from it: any
			// URL a handler parses has a Query() too (issue #552).
			CallRegex:            "^Get$",
			ParamIn:              "query",
			ParamArgIndex:        0,
			RecvType:             "net/url.Values",
			RequireRequestOrigin: true,
		},
		{
			CallRegex:     "^Cookie$",
			ParamIn:       "cookie",
			ParamArgIndex: 0,
			// On *http.Request, not the router: scoping lets it survive
			// SecondaryView (issue #211).
			RecvType: "net/http.*Request",
		},
	}
}

// stdlibCredentialReads is the credential surface every Go HTTP service shares,
// whatever router is in front: the names a credential travels under, and the
// stdlib calls that fetch one whatever they are passed.
//
// Used ONLY to decide whether an unmapped middleware is worth reporting as a
// missing security scheme (issue #520) — never to decide what a scheme IS, and
// never to drop a parameter. The cost of a wrong answer is a warning shown or
// withheld, and a middleware this does not recognise is still reported at
// verbose level rather than dropped, so the rule can be strict without trading
// a false positive for a silent false negative.
//
// The same table is what issue #359 needs to attach a middleware's other
// effects to the routes it guards, which is why it is config rather than code.
func stdlibCredentialReads() CredentialReadConfig {
	return CredentialReadConfig{
		Accessors: []CredentialAccessor{
			// The whole credential, with no name given.
			//
			// The receiver is matched in BOTH spellings metadata uses for it:
			// a method call on *http.Request records RecvType as the bare
			// `*Request` with the path in Pkg, while a pattern elsewhere in
			// this file sees the qualified form. Pinning one of them made
			// `r.BasicAuth()` invisible to the classifier.
			{CallRegex: `^BasicAuth$`, PkgRegex: `^net/http$`, RecvTypeRegex: `^\*?(net/http\.)?Request$`, Scheme: "basic"},
			// A session cookie is a credential, and the read names it.
			{CallRegex: `^Cookie$`, PkgRegex: `^net/http$`, RecvTypeRegex: `^\*?(net/http\.)?Request$`},
		},
		// Where a name has to appear to mean anything. The receiver is what
		// makes these narrow: `Get` alone would match `cache.Get("…")`.
		NamedReads: []CredentialAccessor{
			// r.Header.Get(name) — metadata renders the receiver bare or
			// qualified depending on the call, so both are accepted.
			{CallRegex: `^Get$`, RecvTypeRegex: `^\*?(net/http\.)?Header$`},
			// r.URL.Query().Get(name)
			{CallRegex: `^Get$`, RecvTypeRegex: `^\*?(net/url\.)?Values$`},
			// r.FormValue(name) / r.PostFormValue(name)
			{CallRegex: `^(FormValue|PostFormValue)$`, RecvTypeRegex: `^\*?(net/http\.)?Request$`},
		},
		NameRegexes: []string{
			`(?i)^authorization$`,
			`(?i)^proxy-authorization$`,
			// The conventional API-key spellings, matched as WHOLE names so
			// `X-Request-Id` and `X-Api-Version` are not credentials.
			`(?i)^x-(api|auth|access|session)[-_]?(key|token|secret)$`,
			`(?i)^(api|auth|access)[-_]?(key|token)$`,
			`(?i)^x-(amz-security-token|goog-api-key)$`,
		},
		// 401 only. 401 is definitionally "not authenticated"; 403 is "not
		// allowed" — authorisation, which an OpenAPI security scheme does not
		// describe. Counting 403 reported every role gate stacked after the
		// real auth middleware (RequireAuth then RequireRole) as unmapped
		// authentication, and claimed its routes were documented as public
		// when they carried the scheme RequireAuth supplied. A 403-only
		// middleware on a house credential name is the cost: it drops to the
		// unclassified list instead of the warning.
		RefusalStatuses: []int{
			http.StatusUnauthorized,
		},
	}
}

// frameworkCredentialReads is stdlibCredentialReads plus a framework context's
// own cookie accessor — gin's and echo's `Cookie`, fiber's `Cookies` — which is
// the one credential read that carries no recognisable name of its own.
//
// Header and query accessors need no entry: they are ordinary calls, and
// callReadsCredential judges any call by the literal it is given, so
// `c.GetHeader("Authorization")` is recognised for every framework without one.
func frameworkCredentialReads(ctxRecvTypeRegex, readRegex string) CredentialReadConfig {
	cred := stdlibCredentialReads()
	cred.Accessors = append(cred.Accessors, CredentialAccessor{
		CallRegex:     `^Cookies?$`,
		RecvTypeRegex: ctxRecvTypeRegex,
	})
	// The context's own by-name reads, which are the framework's spelling of
	// `r.Header.Get`. Scoped to the context type, so a same-named method on
	// anything else is not one.
	cred.NamedReads = append(cred.NamedReads, CredentialAccessor{
		CallRegex:     readRegex,
		RecvTypeRegex: ctxRecvTypeRegex,
	})
	return cred
}

// stdlibContentTypeWrites is how a handler declares its media type through
// net/http's header map — `w.Header().Set("Content-Type", …)`.
//
// Every framework gets this one, because every framework's response writer is
// reachable as an http.Header somewhere: echo's `c.Response().Header().Set`
// and gin's `c.Writer.Header().Set` are both this call. Frameworks that ALSO
// offer a shorthand add it beside this rather than instead of it — see
// frameworkContentTypeWrites.
//
// The receiver is matched in both spellings metadata uses, since a method call
// records the bare type name with the path in Pkg.
func stdlibContentTypeWrites() []ContentTypeWrite {
	return []ContentTypeWrite{
		{CallRegex: `^Set$`, RecvTypeRegex: `^\*?(net/http\.)?Header$`, NameArgIndex: 0, ValueArgIndex: 1},
	}
}

// frameworkWriterTypes is the write-side provenance seed: the types a value has
// to trace back to for a write to be THE RESPONSE rather than a buffer, a log,
// or an outbound request.
//
// Every framework gets `net/http.ResponseWriter`, because every one of them
// exposes it — gin's `c.Writer`, echo's `c.Response()`, and a handler that
// takes `http.ResponseWriter` directly under any router. A framework whose own
// writer is a distinct type passes it here, and that list is what a project
// with a house writer extends.
//
// Naming these is not cosmetic: an empty list disables the resolver entirely,
// and a framework with no writer types documents NO streamed body, because the
// content-type pattern refuses to claim one it cannot place on the response
// (extractor.go, issue #517). gin, echo and fiber had none, so the streamed
// half of #517 worked on net/http, chi and mux alone.
//
// Independently-constructible concretes stay OUT, here as in net/http's own
// list: `httptest.NewRecorder()` is writer-typed and is not the handler's
// response, so provenance is to the handler's own writer, never to a type.
func frameworkWriterTypes(extra ...string) []string {
	out := make([]string, 0, len(extra)+1)
	out = append(out, `^net/http\.ResponseWriter$`)
	return append(out, extra...)
}

// writerCompatibleTypes are the interfaces a response writer satisfies. A
// destination that stays one of these is KEPT: `func writeCSV(w io.Writer, …)`
// could be writing the response, and the resolver drops only what it can prove
// is not (golden rule #7).
func writerCompatibleTypes() []string {
	return []string{
		`^io\.Writer$`,
		`^io\.WriteCloser$`,
		`^io\.ReadWriter$`,
	}
}

// sinkVars are the standard library's writers no response is read from.
func sinkVars() []string {
	return []string{
		`^io(/ioutil)?\.Discard$`,
		`^os\.Std(out|err)$`,
	}
}

// proxyHeaders are the request headers a proxy or load balancer sets, which an
// API client never sends (issue #1056). Names are compared without case.
func proxyHeaders() []string {
	return []string{
		"X-Forwarded-For",
		"X-Forwarded-Host",
		"X-Forwarded-Proto",
		"X-Forwarded-Protocol",
		"X-Forwarded-Ssl",
		"X-Forwarded-Port",
		"X-Real-IP",
		"X-Url-Scheme",
		"Front-End-Https",
		"Forwarded",
		"Via",
	}
}

// frameworkContentTypeWrites adds a framework's own shorthand for the same
// declaration — gin's `c.Header(k, v)`, fiber's `c.Set(k, v)` — scoped to its
// context type so a same-named method on anything else is not one.
//
// Kept as data rather than code because this is precisely the part that
// differs per router, and a project with a house context needs to be able to
// say so in its own config rather than wait for a release.
func frameworkContentTypeWrites(ctxRecvTypeRegex, callRegex string) []ContentTypeWrite {
	out := stdlibContentTypeWrites()
	if callRegex == "" || ctxRecvTypeRegex == "" {
		return out
	}
	return append(out, ContentTypeWrite{
		CallRegex:     callRegex,
		RecvTypeRegex: ctxRecvTypeRegex,
		NameArgIndex:  0,
		ValueArgIndex: 1,
	})
}
