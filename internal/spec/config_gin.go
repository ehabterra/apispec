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

// ginRequestContext is the RequestContext preset for the Gin framework:
// handlers receive a *gin.Context whose Request field carries the body.
var ginRequestContext = RequestContextConfig{
	TypeRegexes: []string{
		`^\*?github\.com/gin-gonic/gin\.Context$`,
		`^\*?net/http\.Request$`,
	},
	BodyAccessors: []string{
		`^Request\.Body$`,
		`^Body$`,
	},
	BodyReaders: stdlibBodyReaders(),
}

// ginRouterRecv is what a gin registration is made on: the engine or a group,
// or the interfaces they are handed around as. Each registration returns
// IRoutes, so that is the receiver of one chained on another (issue #871).
const ginRouterRecv = "^github\\.com/gin-gonic/gin\\.(\\*(Engine|RouterGroup)|IRouter|IRoutes)$"

// DefaultGinConfig returns a default configuration for the Gin framework.
func DefaultGinConfig() *APISpecConfig {
	// gin's request context, the receiver of its param/bind/response helpers.

	responsePatterns := netHTTPResponsePatterns()
	// gin's own writer, `c.Writer` (issue #576). Its WriteHeader only records
	// the status; WriteHeaderNow, on the first write, sends the headers.
	responsePatterns = append(responsePatterns, responseWriterPatterns(
		`^github\.com/gin-gonic/gin\.\*?ResponseWriter$`, `^WriteHeader$`, `^(Write|WriteString)$`, true, sniffedMedia)...)
	// gin's raw-bytes renderers state their own media type; ahead of the
	// catch-all, which would read `Data`'s media-type argument as its body.
	responsePatterns = append(responsePatterns, rawBodyRendererPatterns(ginContextRecv,
		rawBodyCall{call: `^Data$`, mediaTypeArg: 1, contentArg: 2},
		rawBodyCall{call: `^DataFromReader$`, mediaTypeArg: 2, reader: true},
	)...)
	// gin's abort family writes a status — and, for the JSON form, a body — the
	// same way its renderers do, under names no renderer pattern matches. Every
	// gin codebase that aborts from middleware or an error helper answers
	// through these, so without them its error responses went undocumented: on
	// one real project 120 of 140 operations showed only their 200 (issue #551).
	//
	//	AbortWithStatusJSON(code, obj)      status + JSON body
	//	AbortWithStatusPureJSON(code, obj)  the same, unescaped (gin >= 1.11)
	//	AbortWithStatus(code)               status only
	//	AbortWithError(code, err)           status only: the error is ATTACHED to
	//	                                    the context for middleware, not written
	responsePatterns = append(responsePatterns,
		ResponsePattern{
			CallRegex:      `^AbortWithStatus(Pure)?JSON$`,
			StatusArgIndex: 0,
			StatusFromArg:  true,
			TypeArgIndex:   1,
			TypeFromArg:    true,
			RecvTypeRegex:  ginContextRecv,
		},
		ResponsePattern{
			CallRegex:      `^AbortWith(Status|Error)$`,
			StatusArgIndex: 0,
			StatusFromArg:  true,
			TypeArgIndex:   -1,
			RecvTypeRegex:  ginContextRecv,
		},
	)
	// Scoped to gin's Context: this reads the status from arg 0, which is a
	// gin convention — unscoped it would misread a status-less call like
	// fiber's c.JSON(obj), which is why SecondaryView dropped it and a
	// secondary gin lost its responses (issue #211).
	ginRenderer := ResponsePattern{
		StatusArgIndex: 0,
		TypeArgIndex:   1,
		TypeFromArg:    true,
		StatusFromArg:  true,
		RecvTypeRegex:  ginContextRecv,
	}
	// The typed variants: each serializes obj like JSON does, under the media
	// type its name fixes (issue #578).
	responsePatterns = append(responsePatterns, typedRendererPatterns(ginRenderer,
		typedRendererCall{call: `^(Indented|Secure|Ascii|Pure)JSON$`, typeArg: 1},
		typedRendererCall{call: `^JSONP$`, typeArg: 1, mediaType: contentTypeJSONP},
		typedRendererCall{call: `^TOML$`, typeArg: 1, mediaType: contentTypeTOML},
	)...)
	responsePatterns = append(responsePatterns, rendererResponsePatterns(ginRenderer, true)...)
	// c.Status(code) sets the status a later body is sent under, like
	// WriteHeader, but sends no headers: a Content-Type set after it still
	// applies (issue #652). c.Redirect's location goes in a header, not the
	// body.
	responsePatterns = append(responsePatterns, statusOnlyPatterns(ginContextRecv,
		statusOnlyCall{call: `^Redirect$`, statusArg: 0},
		statusOnlyCall{call: `^Status$`, statusArg: 0, defersHeaders: true},
	)...)
	// c.SSEvent(name, message) sends one Server-Sent Event: it renders an
	// sse.Event, which sets Content-Type: text/event-stream itself, with
	// status -1 — no status of its own, so a c.Status ahead of it is the one
	// the stream goes out under, and 200 otherwise (issue #374). The body is
	// event frames, text no argument types: the message is one event's data,
	// not the response document.
	//
	// c.Stream is deliberately not a pattern: it only loops a step closure and
	// flushes, and sets no media type. The events its closure sends are the
	// SSEvent calls the walk reaches inside it; a closure that writes other
	// bytes is not an event stream.
	responsePatterns = append(responsePatterns, ResponsePattern{
		CallRegex:          `^SSEvent$`,
		RecvTypeRegex:      ginContextRecv,
		StatusArgIndex:     -1,
		TypeArgIndex:       -1,
		TextBody:           true,
		DefaultContentType: contentTypeEventStream,
		SetsContentType:    true,
		ImplicitStatus:     http.StatusOK,
	})
	responsePatterns = append(responsePatterns, fileSenderPatterns(ginContextRecv, false,
		`^File$`, `^FileAttachment$`, `^FileFromFS$`,
	)...)
	responsePatterns = append(responsePatterns, nonJSONEncodePatterns()...)
	responsePatterns = append(responsePatterns, contentTypeResponsePattern(frameworkContentTypeWrites(`^\*?(github\.com/gin-gonic/gin\.)?Context$`, `^Header$`)))
	responsePatterns = append(responsePatterns, jsonEncodePattern(""))

	return &APISpecConfig{
		Framework: FrameworkConfig{
			IgnoredHeaders: proxyHeaders(),
			RoutePatterns: []RoutePattern{
				{
					CallRegex:      `^(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$`,
					MethodFromCall: true,
					PathFromArg:    true,
					HandlerFromArg: true,
					PathArgIndex:   0,
					// gin: GET(relativePath string, handlers ...HandlerFunc) —
					// per-route middleware precedes the endpoint handler.
					HandlerArgIndex:   1,
					HandlerArgFromEnd: true,
					RecvTypeRegex:     ginRouterRecv,
				},
				{
					// gin: Handle(httpMethod, relativePath string, handlers
					// ...HandlerFunc) — the verb is the first argument (a
					// WebDAV router registers every route this way, issue
					// #766). A verb no OpenAPI path item can hold (PROPFIND)
					// documents no operation rather than a guessed one.
					CallRegex:         `^Handle$`,
					MethodFromArg:     true,
					PathFromArg:       true,
					HandlerFromArg:    true,
					MethodArgIndex:    0,
					PathArgIndex:      1,
					HandlerArgIndex:   2,
					HandlerArgFromEnd: true,
					RecvTypeRegex:     ginRouterRecv,
				},
				{
					// gin: Match(methods []string, relativePath string,
					// handlers ...HandlerFunc) registers one handler for a
					// list of verbs, read from the slice literal (issue
					// #772). A list that is not statically known keeps the
					// default.
					CallRegex:         `^Match$`,
					MethodFromArg:     true,
					PathFromArg:       true,
					HandlerFromArg:    true,
					MethodArgIndex:    0,
					PathArgIndex:      1,
					HandlerArgIndex:   2,
					HandlerArgFromEnd: true,
					RecvTypeRegex:     ginRouterRecv,
				},
				{
					// gin: Any(relativePath string, handlers ...HandlerFunc)
					// serves every verb. Like chi's and net/http's verb-less
					// Handle, it documents the handler-name verb or the
					// default without marking it explicit, so a handler that
					// switches on c.Request.Method splits into one operation
					// per verb it serves.
					CallRegex:         `^Any$`,
					PathFromArg:       true,
					HandlerFromArg:    true,
					MethodFromHandler: true,
					MethodArgIndex:    -1,
					PathArgIndex:      0,
					HandlerArgIndex:   1,
					HandlerArgFromEnd: true,
					RecvTypeRegex:     ginRouterRecv,
				},
				{
					// gin: Static(relativePath, root) and StaticFS(relativePath,
					// fs) serve a directory tree on GET (and HEAD) at
					// relativePath + "/*filepath" — the name gin's own handler
					// reads (issue #799). The second argument is a directory
					// or a file system, not a handler, so the operation is
					// documented as file content with no invented schema.
					// Scoped to the router: c.File on *Context is a response.
					CallRegex:       `^Static(FS)?$`,
					Method:          http.MethodGet,
					FileServer:      true,
					PathFromArg:     true,
					PathArgIndex:    0,
					HandlerArgIndex: -1,
					PathCatchAll:    "filepath",
					RecvTypeRegex:   ginRouterRecv,
				},
				{
					// gin: StaticFile(relativePath, filepath) and
					// StaticFileFS(relativePath, filepath, fs) serve one file
					// at exactly relativePath.
					CallRegex:       `^StaticFile(FS)?$`,
					Method:          http.MethodGet,
					FileServer:      true,
					PathFromArg:     true,
					PathArgIndex:    0,
					HandlerArgIndex: -1,
					RecvTypeRegex:   ginRouterRecv,
				},
			},
			RequestContext: ginRequestContext,
			ResponseContext: ResponseContextConfig{
				// NO ImplicitStatus: this framework's renderers always carry a
				// status, and a test pins that. The content-type pattern
				// carries its own DefaultStatus instead, so a streamed body
				// still gets one.
				// gin: c.Header("Content-Type", v).
				ContentTypeWrites: frameworkContentTypeWrites(`^\*?(github\.com/gin-gonic/gin\.)?Context$`, `^Header$`),
				// gin's writer is `c.Writer`, of gin's own ResponseWriter
				// interface, which embeds net/http's. Both spellings, since a
				// method call records the bare type name with the path in Pkg.
				WriterTypeRegexes:           frameworkWriterTypes(`^\*?(github\.com/gin-gonic/gin\.)?ResponseWriter$`),
				WriterCompatibleTypeRegexes: writerCompatibleTypes(),
				SinkVarRegexes:              sinkVars(),
			},
			CredentialReads: frameworkCredentialReads(`^github\.com/gin-gonic/gin\.\*?Context$`, `^(GetHeader|GetQuery|Query|QueryParam|FormValue|PostForm|Param)$`),
			UpgradePatterns: frameworkUpgradePatterns(),
			RequestBodyPatterns: append(ginRequestBodyPatterns(ginContextRecv),
				jsonDecodeRequestPattern(""),
				jsonUnmarshalRequestPattern(""),
			),
			ResponsePatterns: responsePatterns,
			// Receiver-scoped so they survive SecondaryView when gin is not the
			// primary framework: unscoped, every one of these was dropped and a
			// secondary gin documented its endpoints with no parameters at all
			// (issue #211). The scope is gin's own Context, which is the only
			// receiver these calls ever had.
			ParamPatterns: append([]ParamPattern{
				{
					CallRegex:     "^Param$",
					ParamIn:       "path",
					ParamArgIndex: 0,
					RecvTypeRegex: ginContextRecv,
				},
				{
					CallRegex:     "^Query$",
					ParamIn:       "query",
					ParamArgIndex: 0,
					RecvTypeRegex: ginContextRecv,
				},
				{
					CallRegex:       "^DefaultQuery$",
					ParamIn:         "query",
					ParamArgIndex:   0,
					DefaultArgIndex: 1,
					RecvTypeRegex:   ginContextRecv,
				},
				{
					// The comma-ok twin of Query: the same parameter, with the
					// handler additionally checking whether it was sent.
					CallRegex:     "^GetQuery$",
					ParamIn:       "query",
					ParamArgIndex: 0,
					RecvTypeRegex: ginContextRecv,
				},
				{
					// Repeatable query keys: ?tag=a&tag=b.
					//
					// QueryMap is NOT here. It also takes a name, but returns
					// map[string]string — the deep-object form (?ids[a]=1&ids[b]=2)
					// — and an array schema would misdescribe it. That shape needs
					// its own encoding and stays out (issue #365).
					CallRegex:     "^QueryArray$",
					ParamIn:       "query",
					ParamArgIndex: 0,
					Multi:         true,
					RecvTypeRegex: ginContextRecv,
				},
				{
					CallRegex:     "^GetHeader$",
					ParamIn:       "header",
					ParamArgIndex: 0,
					RecvTypeRegex: ginContextRecv,
				},
				{
					CallRegex:     "^Cookie$",
					ParamIn:       "cookie",
					ParamArgIndex: 0,
					RecvTypeRegex: ginContextRecv,
				},
				{
					// gin's alternate path accessor. Its receiver is the Params
					// SLICE rather than the Context, which is why every
					// Context-scoped pattern above misses it.
					CallRegex:     "^ByName$",
					ParamIn:       "path",
					ParamArgIndex: 0,
					RecvTypeRegex: "^github\\.com/gin-gonic/gin\\.Params$",
				},
				{
					// gin's form-value read. The other configs all had their
					// FormValue equivalent (#171); gin's was missing, so a gin
					// form body documented no fields at all — including the text
					// parts of a multipart upload (issue #207).
					CallRegex:     "^(PostForm|GetPostForm)$",
					ParamIn:       paramInForm,
					ParamArgIndex: 0,
					RecvTypeRegex: ginContextRecv,
				},
				{
					CallRegex:       "^DefaultPostForm$",
					ParamIn:         paramInForm,
					ParamArgIndex:   0,
					DefaultArgIndex: 1,
					RecvTypeRegex:   ginContextRecv,
				},
				{
					CallRegex:     "^PostFormArray$",
					ParamIn:       paramInForm,
					ParamArgIndex: 0,
					Multi:         true,
					RecvTypeRegex: ginContextRecv,
				},
				{
					// Whole-struct binding: the struct's tags name the
					// parameters (issue #355). gin reads an untagged field under
					// its Go name; its `binding` key is ValidateTags.
					CallRegex:      "^(ShouldBindQuery|BindQuery)$",
					TypeArgIndex:   0,
					StructBindings: []StructBinding{{Tag: "form", In: "query", UntaggedByName: true}},
					RecvTypeRegex:  ginContextRecv,
				},
				{
					CallRegex:      "^(ShouldBindUri|BindUri)$",
					TypeArgIndex:   0,
					StructBindings: []StructBinding{{Tag: "uri", In: "path", UntaggedByName: true}},
					RecvTypeRegex:  ginContextRecv,
				},
				{
					CallRegex:      "^(ShouldBindHeader|BindHeader)$",
					TypeArgIndex:   0,
					StructBindings: []StructBinding{{Tag: "header", In: "header", UntaggedByName: true}},
					RecvTypeRegex:  ginContextRecv,
				},
				{
					// On GET these read the query string (issue #1080).
					CallRegex:    ginAutoBindRegex,
					TypeArgIndex: 0,
					StructBindings: []StructBinding{{
						Tag: "form", In: "query", UntaggedByName: true,
						Methods: []string{http.MethodGet}, InsteadOfBody: true,
					}},
					RecvTypeRegex: ginContextRecv,
				},
				{
					// Explicit-binder variants: binding.Query and binding.Header
					// read parameters rather than a request body (issue #1080).
					CallRegex:    "^(BindWith|MustBindWith|ShouldBindWith)$",
					TypeArgIndex: 0,
					StructBindings: []StructBinding{
						{
							Tag:            "form",
							In:             "query",
							UntaggedByName: true,
							SourcePkgRegex: ginBindingPkgRegex,
							SourceRegex:    `^Query$`,
							SourceArgIndex: 1,
						},
						{
							// binding.FormPost reads the body alone, on any verb.
							Tag:            "form",
							In:             "query",
							UntaggedByName: true,
							Methods:        []string{http.MethodGet},
							InsteadOfBody:  true,
							SourcePkgRegex: ginBindingPkgRegex,
							SourceRegex:    `^Form$`,
							SourceArgIndex: 1,
						},
						{
							Tag:            "header",
							In:             "header",
							UntaggedByName: true,
							SourcePkgRegex: ginBindingPkgRegex,
							SourceRegex:    `^Header$`,
							SourceArgIndex: 1,
						},
					},
					RecvTypeRegex: ginContextRecv,
				},
			}, ctxMultipartParamPatterns(ginContextRecv)...),
			SecurityPatterns: ginSecurityPatterns(),
			// gin validates with `binding:"required,min=3"`, not `validate:`.
			ValidateTags: []string{"binding"},
			MountPatterns: []MountPattern{
				{
					CallRegex:      `^Group$`,
					PathFromArg:    true,
					RouterFromArg:  true,
					PathArgIndex:   0,
					RouterArgIndex: 1,
					IsMount:        true,
					RecvTypeRegex:  ginRouterRecv,
				},
				strippedHandlerMount(`^Any$`, ginRouterRecv),
			},
		},
		Defaults: stdDefaults(http.StatusOK),
		ExternalTypes: []ExternalType{
			{
				Name: "github.com/gin-gonic/gin.H",
				OpenAPIType: &Schema{
					Type:                 "object",
					AdditionalProperties: &Schema{},
				},
			},
		},
	}
}

const ginAutoBindRegex = `^(?i)(Bind|ShouldBind)$`

const ginContextRecv = "^github\\.com/gin-gonic/gin\\.\\*Context$"

const ginBindingPkgRegex = `^github\.com/gin-gonic/gin/binding$`

// ginRequestBodyPatterns lists gin's body-binding helpers on *gin.Context:
// the fixed-format shortcuts (including ShouldBindBodyWith* and Bind*) plus
// the explicit-binder calls (MustBindWith, ShouldBindWith, BindWith,
// ShouldBindBodyWith) whose second argument selects the media type or marks a
// parameter-only binder such as binding.Query / binding.Header (issue #1080).
func ginRequestBodyPatterns(recvTypeRegex string) []RequestBodyPattern {
	body := func(callRegex, contentType string) RequestBodyPattern {
		return RequestBodyPattern{
			CallRegex:          callRegex,
			TypeArgIndex:       0,
			TypeFromArg:        true,
			Deref:              true,
			DefaultContentType: contentType,
			RecvTypeRegex:      recvTypeRegex,
		}
	}
	// BindXML and BindYAML keep the schema they had before the others were read.
	unproved := func(p RequestBodyPattern) RequestBodyPattern {
		p.HideUnprovedNames = true
		return p
	}
	auto := body(ginAutoBindRegex, "")
	auto.NoBodyForGetMethods = true // reads the query string there
	return []RequestBodyPattern{
		auto,
		body(`^(?i)(BindJSON|ShouldBindJSON|ShouldBindBodyWithJSON)$`, contentTypeJSON),
		body(`^(?i)BindXML$`, contentTypeXML),
		unproved(body(`^(?i)(ShouldBindXML|ShouldBindBodyWithXML)$`, contentTypeXML)),
		body(`^(?i)BindYAML$`, contentTypeYAML),
		unproved(body(`^(?i)(ShouldBindYAML|ShouldBindBodyWithYAML)$`, contentTypeYAML)),
		unproved(body(`^(?i)(BindTOML|ShouldBindTOML|ShouldBindBodyWithTOML)$`, contentTypeTOML)),
		body(`^(?i)(BindForm)$`, contentTypeFormURLEncoded),
		body(`^(?i)(BindPlain|ShouldBindPlain|ShouldBindBodyWithPlain)$`, contentTypePlain),
		{
			CallRegex:         `^(BindWith|MustBindWith|ShouldBindWith|ShouldBindBodyWith)$`,
			TypeArgIndex:      0,
			TypeFromArg:       true,
			Deref:             true,
			RecvTypeRegex:     recvTypeRegex,
			MediaTypeArgIndex: 1,

			HideUnprovedNames: true,
			MediaTypeBindings: []MediaTypeBinding{
				{PkgRegex: ginBindingPkgRegex, NameRegex: `^JSON$`, ContentType: contentTypeJSON},
				{PkgRegex: ginBindingPkgRegex, NameRegex: `^XML$`, ContentType: contentTypeXML},
				{PkgRegex: ginBindingPkgRegex, NameRegex: `^YAML$`, ContentType: contentTypeYAML},
				{PkgRegex: ginBindingPkgRegex, NameRegex: `^TOML$`, ContentType: contentTypeTOML},
				{PkgRegex: ginBindingPkgRegex, NameRegex: `^ProtoBuf$`, ContentType: contentTypeProtobuf},
				{PkgRegex: ginBindingPkgRegex, NameRegex: `^MsgPack$`, ContentType: contentTypeGinMsgPack},
				{PkgRegex: ginBindingPkgRegex, NameRegex: `^Plain$`, ContentType: contentTypePlain},
				{PkgRegex: ginBindingPkgRegex, NameRegex: `^Form$`, ContentType: contentTypeFormURLEncoded, NoBodyForGetMethods: true},
				{PkgRegex: ginBindingPkgRegex, NameRegex: `^FormPost$`, ContentType: contentTypeFormURLEncoded, NoBodyForGetMethods: true},
				{PkgRegex: ginBindingPkgRegex, NameRegex: `^FormMultipart$`, ContentType: contentTypeMultipartForm},
				{PkgRegex: ginBindingPkgRegex, NameRegex: `^(Query|Header|Uri)$`, NonBody: true},
			},
		},
	}
}
