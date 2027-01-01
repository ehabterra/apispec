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

// echoContextType matches the handler's context in both major versions: v4
// declares echo.Context as an interface a handler takes by value, v5 as a
// struct it takes by pointer (`*echo.Context`), so the pointer is optional. It
// is spelled in front of the package for a type (`*pkg.Context`) and behind it
// for a method receiver (`pkg.*Context`), so both places allow it.
const echoContextType = `^\*?github\.com/labstack/echo(/v\d+)?\.\*?Context$`

// echoRequestContext is the RequestContext preset for the Echo framework:
// handlers receive an echo.Context whose Request() method yields the body.
var echoRequestContext = RequestContextConfig{
	TypeRegexes: []string{
		echoContextType,
		`^\*?net/http\.Request$`,
	},
	BodyAccessors: []string{
		`^Request\(\)\.Body$`,
		`^Body$`,
	},
	BodyReaders: stdlibBodyReaders(),
}

// echoV5Func scopes a pattern to v5's package functions (BindBody,
// PathParam[T], ...). A plain function's owner is its package path alone, so a
// Context method of the same name (`c.QueryParamOr("page", "1")`) is left out:
// its arguments sit one place earlier, and its default value would be read as
// the name.
const echoV5Func = `^github\.com/labstack/echo/v5$`

// echoV5Param reads one parameter from a v5 package function such as
// `echo.PathParam[int](c, "id")`: the context comes first, so the name is
// argument 1 and the type argument its schema.
func echoV5Param(call, in string, multi bool, def int) ParamPattern {
	return ParamPattern{
		CallRegex:       call,
		ParamIn:         in,
		ParamArgIndex:   1,
		Multi:           multi,
		DefaultArgIndex: def,
		TypeParam:       "T",
		RecvTypeRegex:   echoV5Func,
	}
}

// echoV5ParamPatterns are the parameter readers v5 adds: the package functions,
// and the Context methods that take a default (`c.QueryParamOr("page", "1")`).
func echoV5ParamPatterns() []ParamPattern {
	bind := func(call, tag, in string) ParamPattern {
		return ParamPattern{
			CallRegex:      call,
			TypeArgIndex:   1,
			StructBindings: []StructBinding{{Tag: tag, In: in}},
			RecvTypeRegex:  echoV5Func,
		}
	}
	methodOr := func(call, in string) ParamPattern {
		return ParamPattern{
			CallRegex:       call,
			ParamIn:         in,
			ParamArgIndex:   0,
			DefaultArgIndex: 1,
			RecvTypeRegex:   echoContextType,
		}
	}
	return []ParamPattern{
		echoV5Param(`^PathParam$`, "path", false, 0),
		echoV5Param(`^PathParamOr$`, "path", false, 2),
		echoV5Param(`^QueryParam$`, "query", false, 0),
		echoV5Param(`^QueryParamOr$`, "query", false, 2),
		echoV5Param(`^QueryParams(Or)?$`, "query", true, 0),
		echoV5Param(`^FormValue$`, "form", false, 0),
		echoV5Param(`^FormValueOr$`, "form", false, 2),
		echoV5Param(`^FormValues(Or)?$`, "form", true, 0),
		bind(`^BindPathValues$`, "param", "path"),
		bind(`^BindQueryParams$`, "query", "query"),
		bind(`^BindHeaders$`, "header", "header"),
		methodOr(`^ParamOr$`, "path"),
		methodOr(`^QueryParamOr$`, "query"),
		methodOr(`^FormValueOr$`, "form"),
	}
}

// echoBinderRecv scopes the patterns for echo's DefaultBinder methods.
const echoBinderRecv = `^github\.com/labstack/echo/v\d\.\*DefaultBinder$`

// DefaultEchoConfig returns a default configuration for the Echo framework.
func DefaultEchoConfig() *APISpecConfig {
	const echoContextRecv = echoContextType
	echoRenderer := ResponsePattern{
		StatusArgIndex: 0,
		TypeArgIndex:   1,
		TypeFromArg:    true,
		StatusFromArg:  true,
		Deref:          true,
		RecvTypeRegex:  echoContextRecv,
	}

	responsePatterns := netHTTPResponsePatterns()
	// echo's own writer, `c.Response()` (issue #576).
	responsePatterns = append(responsePatterns, responseWriterPatterns(
		`^github\.com/labstack/echo(/v\d+)?\.\*?Response$`, `^WriteHeader$`, `^Write$`, false, sniffedMedia)...)
	// echo's raw-bytes renderers state their own media type (issue #544), as
	// argument or, for the *Blob variants, by name (issue #578). JSONBlob is
	// under the default media type, so its bytes stay typed, as a raw write
	// declared application/json does.
	responsePatterns = append(responsePatterns, rawBodyRendererPatterns(echoContextRecv,
		rawBodyCall{call: `^Blob$`, mediaTypeArg: 1, contentArg: 2},
		rawBodyCall{call: `^Stream$`, mediaTypeArg: 1, reader: true},
		rawBodyCall{call: `^JSONBlob$`, contentArg: 1, mediaType: contentTypeJSON},
		rawBodyCall{call: `^JSONPBlob$`, contentArg: 2, mediaType: contentTypeJSONP},
		rawBodyCall{call: `^XMLBlob$`, contentArg: 1, mediaType: contentTypeXML},
		rawBodyCall{call: `^HTMLBlob$`, contentArg: 1, mediaType: contentTypeHTML},
	)...)
	// The typed variants (issue #578). Render's body is the rendered template:
	// text, whatever data fills it.
	responsePatterns = append(responsePatterns, typedRendererPatterns(echoRenderer,
		typedRendererCall{call: `^JSONPretty$`, typeArg: 1},
		typedRendererCall{call: `^JSONP$`, typeArg: 2, mediaType: contentTypeJSONP},
		typedRendererCall{call: `^XMLPretty$`, typeArg: 1, mediaType: contentTypeXML},
		typedRendererCall{call: `^Render$`, text: true, mediaType: contentTypeHTML},
	)...)
	responsePatterns = append(responsePatterns, rendererResponsePatterns(echoRenderer, true)...)
	responsePatterns = append(responsePatterns, statusOnlyPatterns(echoContextRecv,
		statusOnlyCall{call: `^Redirect$`, statusArg: 0},
	)...)
	responsePatterns = append(responsePatterns, fileSenderPatterns(echoContextRecv, true,
		`^File$`, `^Attachment$`, `^Inline$`,
	)...)
	responsePatterns = append(responsePatterns,
		// An error the handler RETURNS: echo's HTTPErrorHandler writes the
		// status it carries and serializes the *HTTPError itself
		// (`{"message": …}`). Echo handlers — and the middleware in front of
		// them — answer refusals this way rather than through the context
		// (issue #556).
		ResponsePattern{
			CallRegex:         `^NewHTTPError$`,
			CalleePkgPatterns: []string{`^github\.com/labstack/echo(/v\d+)?$`},
			StatusArgIndex:    0,
			StatusFromArg:     true,
			TypeArgIndex:      -1,
			TypeFromResult:    true,
			Deref:             true,
		},
		ResponsePattern{
			CallRegex:      `^(?i)(NoContent)$`,
			StatusArgIndex: 0,
			StatusFromArg:  true,
			TypeArgIndex:   -1,
			RecvTypeRegex:  echoContextType,
		},
	)
	responsePatterns = append(responsePatterns, nonJSONEncodePatterns()...)
	responsePatterns = append(responsePatterns, contentTypeResponsePattern(stdlibContentTypeWrites()))
	responsePatterns = append(responsePatterns, jsonEncodePattern(".*json(iter)?\\.\\*?Encoder"))

	return &APISpecConfig{
		Framework: FrameworkConfig{
			IgnoredHeaders: proxyHeaders(),
			RoutePatterns: []RoutePattern{
				{
					CallRegex:       `^(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$`,
					MethodFromCall:  true,
					PathFromArg:     true,
					HandlerFromArg:  true,
					PathArgIndex:    0,
					HandlerArgIndex: 1,
					RecvTypeRegex:   "^github\\.com/labstack/echo(/v\\d)?\\.\\*(Echo|Group)$",
				},
				{
					// echo: Add(method, path string, handler HandlerFunc,
					// middleware ...MiddlewareFunc) — the verb is the first
					// argument, the handler stays at its fixed index (issue
					// #766). A verb no OpenAPI path item can hold documents no
					// operation rather than a guessed one.
					CallRegex:       `^Add$`,
					MethodFromArg:   true,
					PathFromArg:     true,
					HandlerFromArg:  true,
					MethodArgIndex:  0,
					PathArgIndex:    1,
					HandlerArgIndex: 2,
					RecvTypeRegex:   "^github\\.com/labstack/echo(/v\\d)?\\.\\*(Echo|Group)$",
				},
				{
					// echo: Match(methods []string, path, handler,
					// middleware...) registers one handler for a list of
					// verbs, read from the slice literal (issue #772). A list
					// that is not statically known keeps the default.
					CallRegex:       `^Match$`,
					MethodFromArg:   true,
					PathFromArg:     true,
					HandlerFromArg:  true,
					MethodArgIndex:  0,
					PathArgIndex:    1,
					HandlerArgIndex: 2,
					RecvTypeRegex:   "^github\\.com/labstack/echo(/v\\d)?\\.\\*(Echo|Group)$",
				},
				{
					// echo: Any(path, handler, middleware...) serves every
					// verb. Like chi's verb-less Handle, it documents the
					// handler-name verb or the default without marking it
					// explicit, so a handler switching on the request method
					// splits into one operation per verb it serves.
					CallRegex:         `^Any$`,
					PathFromArg:       true,
					HandlerFromArg:    true,
					MethodFromHandler: true,
					MethodArgIndex:    -1,
					PathArgIndex:      0,
					HandlerArgIndex:   1,
					RecvTypeRegex:     "^github\\.com/labstack/echo(/v\\d)?\\.\\*(Echo|Group)$",
				},
				{
					// echo: Static(prefix, root) and StaticFS(prefix, fsys)
					// serve a directory tree on GET at prefix + "*" (issue
					// #799). echo's wildcard is unnamed — its handler reads
					// c.Param("*"), and `*` is no OpenAPI parameter name — so
					// it is documented as gin names it, `filepath`, keeping one
					// name across routers for the same thing. `/static*` also
					// matches `/staticx`; the template narrows it to the
					// subtree, the same narrowing convertCatchAll makes for
					// chi's `/files*`. The second argument is a directory or a
					// file system, not a handler, so the operation is
					// documented as file content with no invented schema.
					// Scoped to the router: c.File on Context is a response.
					CallRegex:       `^Static(FS)?$`,
					Method:          http.MethodGet,
					FileServer:      true,
					PathFromArg:     true,
					PathArgIndex:    0,
					HandlerArgIndex: -1,
					PathCatchAll:    "filepath",
					RecvTypeRegex:   "^github\\.com/labstack/echo(/v\\d)?\\.\\*(Echo|Group)$",
				},
				{
					// echo: File(path, file) and FileFS(path, file, fsys) serve
					// one file at exactly path.
					CallRegex:       `^File(FS)?$`,
					Method:          http.MethodGet,
					FileServer:      true,
					PathFromArg:     true,
					PathArgIndex:    0,
					HandlerArgIndex: -1,
					RecvTypeRegex:   "^github\\.com/labstack/echo(/v\\d)?\\.\\*(Echo|Group)$",
				},
			},
			RequestContext: echoRequestContext,
			ResponseContext: ResponseContextConfig{
				// NO ImplicitStatus: this framework's renderers always carry a
				// status, and a test pins that. The content-type pattern
				// carries its own DefaultStatus instead, so a streamed body
				// still gets one.
				// echo declares its media type through net/http: c.Response().Header().Set(k, v) — the stdlib entry covers it, so there is no shorthand to add.
				ContentTypeWrites: stdlibContentTypeWrites(),
				// echo's writer is `c.Response()`, an *echo.Response, which
				// implements http.ResponseWriter and is what a stream is handed.
				WriterTypeRegexes:           frameworkWriterTypes(`^\*?(github\.com/labstack/echo(/v\d+)?\.)?Response$`),
				WriterCompatibleTypeRegexes: writerCompatibleTypes(),
				SinkVarRegexes:              sinkVars(),
			},
			CredentialReads: frameworkCredentialReads(echoContextType, `^(GetHeader|GetQuery|Query|QueryParam|FormValue|PostForm|Param)$`),
			UpgradePatterns: frameworkUpgradePatterns(),
			// `return echo.ErrForbidden`: the HTTPErrorHandler writes the
			// status the sentinel carries and serializes the *HTTPError
			// (`{"message": …}`), exactly as for NewHTTPError (issue #556).
			ErrorSentinels: []ErrorSentinel{{
				PkgRegex:      `^github\.com/labstack/echo(/v\d+)?$`,
				TypeRegex:     `^\*github\.com/labstack/echo(/v\d+)?\.HTTPError$`,
				NameRegex:     `^Err(\w+)$`,
				BodyFromValue: true,
				Deref:         true,
			}, {
				// v5: the same names are a private `*httpError` that carries
				// only a status, so its type is no body. The error handler
				// still writes `{"message": …}`, the shape of HTTPError.
				PkgRegex:  `^github\.com/labstack/echo/v5$`,
				TypeRegex: `^\*github\.com/labstack/echo/v5\.httpError$`,
				NameRegex: `^Err(\w+)$`,
				BodyType:  `github.com/labstack/echo/v5.HTTPError`,
			}},
			RequestBodyPatterns: []RequestBodyPattern{
				{
					CallRegex:     `^(?i)(Bind)$`,
					TypeArgIndex:  0,
					TypeFromArg:   true,
					Deref:         true,
					RecvTypeRegex: echoContextType,
					// Reads the query string on a GET (see the ParamPattern
					// for the same call). A body a client sends there is
					// decoded too, but a GET is not documented with one.
					NoBodyForGetMethods: true,
				},
				{
					// v5: BindBody(c, &v) is a package function, with the
					// context first (v4 only has the method).
					CallRegex:     `^BindBody$`,
					TypeArgIndex:  1,
					TypeFromArg:   true,
					Deref:         true,
					RecvTypeRegex: echoV5Func,
				},
				jsonDecodeRequestPattern(".*json(iter)?\\.\\*Decoder"),
				jsonUnmarshalRequestPattern("json"),
			},
			ResponsePatterns: responsePatterns,
			ParamPatterns: append([]ParamPattern{
				{
					CallRegex:     "^Param$",
					ParamIn:       "path",
					ParamArgIndex: 0,
					RecvTypeRegex: echoContextType,
				},
				{
					CallRegex:     "^QueryParam$",
					ParamIn:       "query",
					ParamArgIndex: 0,
					RecvTypeRegex: echoContextType,
				},
				{
					CallRegex:     "^FormValue$",
					ParamIn:       "form",
					ParamArgIndex: 0,
					RecvTypeRegex: echoContextType,
				},
				{
					CallRegex:     "^Cookie$",
					ParamIn:       "cookie",
					ParamArgIndex: 0,
					RecvTypeRegex: echoContextType,
				},
				{
					// Whole-struct binding (issue #355). echo's Bind fills path
					// params always and the query string only for GET, DELETE
					// and HEAD; an untagged field binds nothing.
					CallRegex:    "^Bind$",
					TypeArgIndex: 0,
					StructBindings: []StructBinding{
						{Tag: "param", In: "path"},
						{Tag: "query", In: "query", Methods: []string{"GET", "DELETE", "HEAD"}},
					},
					RecvTypeRegex: echoContextType,
				},
				{
					// The binder's single-source methods, which take the
					// Context first: `(&echo.DefaultBinder{}).BindQueryParams(c, &q)`.
					CallRegex:      "^BindPathParams$",
					TypeArgIndex:   1,
					StructBindings: []StructBinding{{Tag: "param", In: "path"}},
					RecvTypeRegex:  echoBinderRecv,
				},
				{
					CallRegex:      "^BindQueryParams$",
					TypeArgIndex:   1,
					StructBindings: []StructBinding{{Tag: "query", In: "query"}},
					RecvTypeRegex:  echoBinderRecv,
				},
				{
					CallRegex:      "^BindHeaders$",
					TypeArgIndex:   1,
					StructBindings: []StructBinding{{Tag: "header", In: "header"}},
					RecvTypeRegex:  echoBinderRecv,
				},
			}, append(echoV5ParamPatterns(), ctxMultipartParamPatterns(echoContextType)...)...),
			SecurityPatterns: echoSecurityPatterns(),
			MountPatterns: []MountPattern{
				{
					CallRegex:      `^Group$`,
					PathFromArg:    true,
					RouterFromArg:  true,
					PathArgIndex:   0,
					RouterArgIndex: 1,
					IsMount:        true,
					RecvTypeRegex:  "^github\\.com/labstack/echo(/v\\d)?\\.\\*(Echo|Group)$",
				},
				strippedHandlerMount(`^Any$`, "^github\\.com/labstack/echo(/v\\d)?\\.\\*(Echo|Group)$"),
			},
		},
		Defaults: stdDefaults(http.StatusOK),
	}
}
