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

// fiberRequestContext is the RequestContext preset for the Fiber framework:
// handlers receive a *fiber.Ctx whose Body() method yields the bytes.
var fiberRequestContext = RequestContextConfig{
	TypeRegexes: []string{
		`^\*?github\.com/gofiber/fiber(/v\d+)?\.Ctx$`,
	},
	BodyAccessors: []string{
		`^Body\(\)$`,
	},
	BodyReaders: stdlibBodyReaders(),
}

// fiberCtxRecv is fiber's context, the receiver of its renderers. v2 hands a
// handler the struct pointer `*fiber.Ctx`; v3 hands it the interface
// `fiber.Ctx`, whose response half is also reachable as `c.Res()` (`fiber.Res`).
// v3's types cannot appear in a v2 project, so widening the expression leaves
// v2 output as it was.
const fiberCtxRecv = `^github\.com/gofiber/fiber(/v\d)?\.(\*Ctx|Ctx|Res)$`

// The two binary encodings v3's MsgPack and CBOR write, under the names fiber
// gives their media types.
const (
	contentTypeMsgPack = "application/vnd.msgpack"
	contentTypeCBOR    = "application/cbor"
)

// fiberV2CtxRecv is v2's context alone, for the calls v3 changed the meaning
// of: v2's `c.Redirect(location, status...)` writes the redirect, while v3's
// `c.Redirect()` only returns the object whose To/Route/Back do.
const fiberV2CtxRecv = `^github\.com/gofiber/fiber(/v\d)?\.\*Ctx$`

// fiberV3Pkg is the v3 package path. v3's package functions that take the
// context (`fiber.Params[int](c, "id")`) have no receiver to match: a plain
// function's owner in RecvTypeRegex is its package path alone, which is also
// what keeps them apart from the same-named methods, whose arguments sit one
// place earlier.
const fiberV3Pkg = `^github\.com/gofiber/fiber/v3$`

// fiberV3Read is the receiver of v3's request reads: the context itself and
// its `c.Req()` half.
const fiberV3Read = `^github\.com/gofiber/fiber/v3\.(Ctx|Req)$`

// fiberV3Bind and fiberV3Redirect are the objects `c.Bind()` and `c.Redirect()`
// return.
const (
	fiberV3Bind     = `^github\.com/gofiber/fiber/v3\.\*Bind$`
	fiberV3Redirect = `^github\.com/gofiber/fiber/v3\.\*Redirect$`
)

// fiberV3Register is the value RouteChain returns. Its verb methods take the
// handler and not the path; the path was given to RouteChain.
const fiberV3Register = `^github\.com/gofiber/fiber/v3\.\*?(Register|Registering)$`

// fiberV3RouteChainRecv is every receiver RouteChain is declared on, including
// the Register a nested chain returns.
const fiberV3RouteChainRecv = `^github\.com/gofiber/fiber/v3\.\*?(App|Router|Group|Register|Registering)$`

// DefaultFiberConfig returns a default configuration for the Fiber framework.
func DefaultFiberConfig() *APISpecConfig {
	responsePatterns := netHTTPResponsePatterns()
	// fiber's writer is the Ctx itself: Send, Write and WriteString write
	// bytes verbatim, and its status is `c.Status`, below (issue #576).
	// fasthttp does not sniff: undeclared bytes go out as text/plain unless
	// the app sets DisableDefaultContentType (issue #596).
	responsePatterns = append(responsePatterns, responseWriterPatterns(fiberCtxRecv, "", `^(Send|Write|Writef|WriteString)$`, false,
		undeclaredMedia{contentType: contentTypeText})...)
	responsePatterns = append(responsePatterns,
		ResponsePattern{
			CallRegex:      `^JSON$`,
			StatusArgIndex: -1, // Fiber's c.JSON does not take status, only data
			TypeArgIndex:   0,
			TypeFromArg:    true,
			Deref:          true,
			RecvTypeRegex:  fiberCtxRecv,
			// fasthttp's SetContentType: a Content-Type set before it is
			// replaced, not adopted (issue #652).
			SetsContentType: true,
		},
		ResponsePattern{
			CallRegex:      `^Status$`,
			StatusArgIndex: 0,
			StatusFromArg:  true,
			TypeArgIndex:   -1,
			RecvTypeRegex:  fiberCtxRecv,
			// fasthttp sends the headers when the handler returns.
			DefersHeaders: true,
		},
		// An error the handler RETURNS: fiber's default ErrorHandler writes
		// the status it carries and sends its message as plain text
		// (issue #556).
		ResponsePattern{
			CallRegex:          `^NewError$`,
			CalleePkgPatterns:  []string{`^github\.com/gofiber/fiber(/v\d+)?$`},
			StatusArgIndex:     0,
			StatusFromArg:      true,
			TypeArgIndex:       1,
			TypeFromArg:        true,
			DefaultContentType: contentTypeText,
		},
		ResponsePattern{
			CallRegex:      `^SendString$`,
			StatusArgIndex: -1,
			TypeArgIndex:   0,
			TypeFromArg:    true,
			RecvTypeRegex:  fiberCtxRecv,
			// c.SendString writes a string body, which fiber sends as
			// text/plain; documenting it as JSON says the consumer should parse
			// it (issue #354). It writes the body alone, so a Content-Type the
			// handler set first is the one that goes out (issue #956).
			DefaultContentType:        contentTypeText,
			DefaultContentTypeIfUnset: true,
		},
		// c.Context() is fasthttp's *RequestCtx. Its SetBodyStream(Writer)
		// streams the body with no Content-Type of its own, so fasthttp sends
		// text/plain unless the handler declared one (issue #902).
		ResponsePattern{
			CallRegex:                 `^SetBodyStream(Writer)?$`,
			RecvTypeRegex:             `^\*?github\.com/valyala/fasthttp\.\*?RequestCtx$`,
			StatusArgIndex:            -1,
			TypeArgIndex:              -1,
			TextBody:                  true,
			DefaultContentType:        contentTypeText,
			DefaultContentTypeIfUnset: true,
			// The stream is written before the handler returns, so a header
			// set after it (c.Set("X-Mode", ...)) still goes out.
			DefersHeaders: true,
		},
	)
	// Fiber's renderers take no status: the value is the only argument that
	// matters, and the config's ImplicitStatus supplies the 200 (issue #578).
	// JSONP names text/javascript, not echo's and gin's application/javascript
	// (review of #584).
	responsePatterns = append(responsePatterns, typedRendererPatterns(ResponsePattern{
		StatusArgIndex:  -1,
		Deref:           true,
		RecvTypeRegex:   fiberCtxRecv,
		SetsContentType: true,
	},
		typedRendererCall{call: `^XML$`, typeArg: 0, mediaType: contentTypeXML},
		typedRendererCall{call: `^JSONP$`, typeArg: 0, mediaType: contentTypeJSONPText},
		typedRendererCall{call: `^Render$`, text: true, mediaType: contentTypeHTML},
		// v3 adds two more binary encodings of a value.
		typedRendererCall{call: `^MsgPack$`, typeArg: 0, mediaType: contentTypeMsgPack},
		typedRendererCall{call: `^CBOR$`, typeArg: 0, mediaType: contentTypeCBOR},
	)...)
	responsePatterns = append(responsePatterns, fiberV3ResponsePatterns()...)
	// Redirect's status is optional and defaults to 302 (issue #578).
	responsePatterns = append(responsePatterns, statusOnlyPatterns(fiberV2CtxRecv,
		statusOnlyCall{call: `^Redirect$`, statusArg: 1, defaultStatus: http.StatusFound, defersHeaders: true},
	)...)
	// SendStatus never read its argument — the pattern had no StatusFromArg —
	// so `c.SendStatus(404)` documented nothing (issue #578). Nor is it
	// status-only: with no body written yet it sends the status message as
	// text/plain, fasthttp's default media type (review of #584). The mapper
	// drops it again on the statuses that carry no body (204, 304).
	responsePatterns = append(responsePatterns, ResponsePattern{
		CallRegex:          `^SendStatus$`,
		RecvTypeRegex:      fiberCtxRecv,
		StatusArgIndex:     0,
		StatusFromArg:      true,
		TypeArgIndex:       -1,
		TextBody:           true,
		DefaultContentType: contentTypeText,
	})
	responsePatterns = append(responsePatterns, fileSenderPatterns(fiberCtxRecv, true,
		`^SendFile$`, `^Download$`,
	)...)
	responsePatterns = append(responsePatterns, nonJSONEncodePatterns()...)
	responsePatterns = append(responsePatterns, contentTypeResponsePattern(fiberContentTypeWrites()))
	responsePatterns = append(responsePatterns, jsonEncodePattern(".*json(iter)?\\.\\*?Encoder"))
	// No call on the Ctx puts the headers on the wire: fasthttp buffers the
	// whole response and sends it when the handler returns, so a header set
	// between two renders, or after a status, still goes out (issue #363).
	for i := range responsePatterns {
		if responsePatterns[i].RecvTypeRegex == fiberCtxRecv {
			responsePatterns[i].DefersHeaders = true
		}
	}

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
					// fiber: Get(path string, handlers ...Handler) — the chain is
					// variadic and the endpoint handler is last, as in gin.
					HandlerArgIndex:   1,
					HandlerArgFromEnd: true,
					RecvTypeRegex:     `^github\.com/gofiber/fiber(/v\d)?\.\*?(App|Router|Group)$`,
				},
				{
					// fiber: Add(method, path string, handlers ...Handler) —
					// the verb is the first argument and the endpoint handler
					// is last (issue #766). A verb no OpenAPI path item can
					// hold documents no operation rather than a guessed one.
					CallRegex:         `^Add$`,
					MethodFromArg:     true,
					PathFromArg:       true,
					HandlerFromArg:    true,
					MethodArgIndex:    0,
					PathArgIndex:      1,
					HandlerArgIndex:   2,
					HandlerArgFromEnd: true,
					RecvTypeRegex:     `^github\.com/gofiber/fiber(/v\d)?\.\*?(App|Router|Group)$`,
				},
				{
					// fiber: All(path, handlers...) serves every verb. Like
					// chi's verb-less Handle, it documents the handler-name verb
					// or the default without marking it explicit.
					CallRegex:         `^All$`,
					PathFromArg:       true,
					HandlerFromArg:    true,
					MethodFromHandler: true,
					MethodArgIndex:    -1,
					PathArgIndex:      0,
					HandlerArgIndex:   1,
					HandlerArgFromEnd: true,
					RecvTypeRegex:     `^github\.com/gofiber/fiber(/v\d)?\.\*?(App|Router|Group)$`,
				},
				{
					// fiber v3: RouteChain(path).Get(handler) registers on the
					// Register the chain returns. The verb call has no path
					// argument; the path is the RouteChain mount (issue #1123).
					CallRegex:         `^(?i)(GET|POST|PUT|DELETE|PATCH|OPTIONS|HEAD)$`,
					MethodFromCall:    true,
					HandlerFromArg:    true,
					HandlerArgIndex:   0,
					HandlerArgFromEnd: true,
					PathFromMount:     true,
					RecvTypeRegex:     fiberV3Register,
				},
				{
					// Register.Add(methods, handler, handlers...) — the verb
					// list is the first argument and there is no path.
					CallRegex:         `^Add$`,
					MethodFromArg:     true,
					HandlerFromArg:    true,
					MethodArgIndex:    0,
					HandlerArgIndex:   1,
					HandlerArgFromEnd: true,
					PathFromMount:     true,
					RecvTypeRegex:     fiberV3Register,
				},
				{
					// Register.All(handler, handlers...) serves every verb,
					// like App.All.
					CallRegex:         `^All$`,
					HandlerFromArg:    true,
					MethodFromHandler: true,
					MethodArgIndex:    -1,
					HandlerArgIndex:   0,
					HandlerArgFromEnd: true,
					PathFromMount:     true,
					RecvTypeRegex:     fiberV3Register,
				},
			},
			RequestContext:  fiberRequestContext,
			CredentialReads: frameworkCredentialReads(`^github\.com/gofiber/fiber(/v\d+)?\.\*?(Ctx|Req)$`, `^(Get|GetHeader|GetQuery|Query|QueryParam|FormValue|PostForm|Param)$`),
			UpgradePatterns: frameworkUpgradePatterns(),
			// `return fiber.ErrNotFound`: the default ErrorHandler writes the
			// status the *fiber.Error carries and sends its message — the status
			// text — as plain text (issue #556).
			ErrorSentinels: []ErrorSentinel{{
				PkgRegex:    `^github\.com/gofiber/fiber(/v\d+)?$`,
				TypeRegex:   `^\*github\.com/gofiber/fiber(/v\d+)?\.Error$`,
				NameRegex:   `^Err(\w+)$`,
				BodyType:    "string",
				ContentType: contentTypeText,
			}},
			// c.JSON(v) and c.SendString(v) carry no status: fiber sends the
			// context's status, which is 200 unless c.Status(...) set one — and
			// that call pairs with the body through the ^Status$ pattern above
			// (issue #369). Declared here rather than inherited from the stdlib
			// layer so an explicit fiber config behaves the same.
			ResponseContext: ResponseContextConfig{
				ImplicitStatus: http.StatusOK,
				// fiber: c.Set("Content-Type", v).
				ContentTypeWrites: fiberContentTypeWrites(),
				// fiber does not use net/http at all: a stream is handed
				// `c.Response().BodyWriter()` (an io.Writer over fasthttp's
				// response) or the Ctx itself, which has Write/WriteString. So
				// the Ctx IS a writer here, unlike gin's and echo's contexts
				// which merely expose one.
				WriterTypeRegexes: frameworkWriterTypes(
					`^\*?(github\.com/gofiber/fiber(/v\d+)?\.)?(Ctx|Res)$`,
					`^\*?(github\.com/valyala/fasthttp\.)?Response$`,
				),
				WriterCompatibleTypeRegexes: writerCompatibleTypes(),
				SinkVarRegexes:              sinkVars(),
			},
			RequestBodyPatterns: []RequestBodyPattern{
				{
					CallRegex:     `^BodyParser$`,
					TypeArgIndex:  0,
					TypeFromArg:   true,
					Deref:         true,
					RecvTypeRegex: `^github\.com/gofiber/fiber(/v\d)?\.\*?Ctx$`,
				},
				{
					// v3: c.Bind().Body(&v) reads by the request's media type and
					// c.Bind().JSON(&v) as JSON; the body is documented as JSON,
					// as BodyParser's is. The XML, MsgPack and CBOR binders are
					// not read: their media type would be documented wrongly.
					CallRegex:     `^(Body|JSON|All)$`,
					TypeArgIndex:  0,
					TypeFromArg:   true,
					Deref:         true,
					RecvTypeRegex: fiberV3Bind,
				},
				jsonDecodeRequestPattern(".*json(iter)?\\.\\*?Decoder"),
				jsonUnmarshalRequestPattern("json"),
			},
			ResponsePatterns: responsePatterns,
			ParamPatterns: append([]ParamPattern{
				{
					CallRegex:     "^Params$",
					ParamIn:       "path",
					ParamArgIndex: 0,
					RecvTypeRegex: `^github\.com/gofiber/fiber(/v\d)?\.\*Ctx$`,
				},
				{
					CallRegex:     "^Query$",
					ParamIn:       "query",
					ParamArgIndex: 0,
					RecvTypeRegex: `^github\.com/gofiber/fiber(/v\d)?\.\*Ctx$`,
				},
				{
					CallRegex:     "^FormValue$",
					ParamIn:       "form",
					ParamArgIndex: 0,
					RecvTypeRegex: `^github\.com/gofiber/fiber(/v\d)?\.\*Ctx$`,
				},
				{
					CallRegex:     "^Cookies$",
					ParamIn:       "cookie",
					ParamArgIndex: 0,
					RecvTypeRegex: `^github\.com/gofiber/fiber(/v\d)?\.\*Ctx$`,
				},
				{
					// fiber spells the request-header read `Get`, and the config
					// had no header pattern at all — so no fiber handler could
					// ever produce an `in: header` parameter, and a required
					// tenant or API-version header was invisible to every client
					// generated from the document (issue #365).
					//
					// Scoped to fiber's own Ctx, which is what keeps it from
					// matching the many other `Get` methods in a project.
					CallRegex:     "^Get$",
					ParamIn:       "header",
					ParamArgIndex: 0,
					RecvTypeRegex: `^github\.com/gofiber/fiber(/v\d)?\.\*Ctx$`,
				},
				// No pattern for Queries(): it takes no argument and returns
				// every query pair as a map, so it names no parameter.
				{
					// Whole-struct binding (issue #355): the struct's tags name
					// the parameters, and fiber reads an untagged field under
					// its Go name.
					CallRegex:      "^QueryParser$",
					TypeArgIndex:   0,
					StructBindings: []StructBinding{{Tag: "query", In: "query", UntaggedByName: true}},
					RecvTypeRegex:  `^github\.com/gofiber/fiber(/v\d)?\.\*Ctx$`,
				},
				{
					CallRegex:      "^ParamsParser$",
					TypeArgIndex:   0,
					StructBindings: []StructBinding{{Tag: "params", In: "path", UntaggedByName: true}},
					RecvTypeRegex:  `^github\.com/gofiber/fiber(/v\d)?\.\*Ctx$`,
				},
				{
					CallRegex:      "^ReqHeaderParser$",
					TypeArgIndex:   0,
					StructBindings: []StructBinding{{Tag: "reqHeader", In: "header", UntaggedByName: true}},
					RecvTypeRegex:  `^github\.com/gofiber/fiber(/v\d)?\.\*Ctx$`,
				},
			}, append(fiberV3ParamPatterns(), ctxMultipartParamPatterns(`^github\.com/gofiber/fiber(/v\d)?\.\*Ctx$`)...)...),
			SecurityPatterns: fiberSecurityPatterns(),
			MountPatterns: []MountPattern{
				{
					CallRegex:      `^Mount$`,
					PathFromArg:    true,
					RouterFromArg:  true,
					PathArgIndex:   0,
					RouterArgIndex: 1,
					IsMount:        true,
					// Scoped like the sibling ^Group$ pattern, so it survives
					// SecondaryView when fiber is not primary (issue #211).
					RecvTypeRegex: `^github\.com/gofiber/fiber(/v\d)?\.\*?(App|Router|Group)$`,
				},
				{
					CallRegex:      `^Group$`,
					PathFromArg:    true,
					RouterFromArg:  true,
					PathArgIndex:   0,
					RouterArgIndex: 1,
					IsMount:        true,
					RecvTypeRegex:  `^github\.com/gofiber/fiber(/v\d)?\.\*?(App|Router|Group)$`,
				},
				{
					// fiber: Route(prefix, fn, name...) hands fn a router
					// mounted at the prefix, like chi's Route (issue #998).
					CallRegex:      `^Route$`,
					PathFromArg:    true,
					RouterFromArg:  true,
					PathArgIndex:   0,
					RouterArgIndex: 1,
					IsMount:        true,
					RecvTypeRegex:  `^github\.com/gofiber/fiber(/v\d)?\.\*?(App|Router|Group)$`,
				},
				{
					// v3 RouteChain(path) returns a Register scoped to path.
					// There is no router argument: the verb calls hang under
					// the chain, and under a variable the chain was assigned to.
					CallRegex:      `^RouteChain$`,
					PathFromArg:    true,
					PathArgIndex:   0,
					RouterFromArg:  false,
					RouterArgIndex: -1,
					IsMount:        true,
					JoinEmptyPath:  true,
					RecvTypeRegex:  fiberV3RouteChainRecv,
				},
				{
					// v3 has no Mount: Use(prefix, subApp) mounts, and the same
					// call with a handler is middleware, so the argument's type
					// decides.
					CallRegex:          `^Use$`,
					PathFromArg:        true,
					RouterFromArg:      true,
					PathArgIndex:       0,
					RouterArgIndex:     1,
					IsMount:            true,
					RecvTypeRegex:      `^github\.com/gofiber/fiber/v3\.\*?(App|Router|Group)$`,
					RouterArgTypeRegex: `^\*?github\.com/gofiber/fiber/v3\.\*?App$`,
				},
				{
					CallRegex:     `^Use$`,
					PathFromArg:   false,
					RouterFromArg: false,
					IsMount:       false,
					RecvTypeRegex: `^github\.com/gofiber/fiber(/v\d)?\.\*?(App|Router|Group)$`,
				},
			},
		},
		Defaults: stdDefaults(http.StatusOK),
		ExternalTypes: []ExternalType{
			{
				Name: "github.com/gofiber/fiber.Map",
				OpenAPIType: &Schema{
					Type: "object",
				},
			},
		},
	}
}

// fiberV3ResponsePatterns are the response writes v3 added or changed.
func fiberV3ResponsePatterns() []ResponsePattern {
	// Neither call takes a status: the call itself fixes it, which is what
	// DefaultStatus says with no argument to read.
	fixed := func(call, recv string, status int) ResponsePattern {
		return ResponsePattern{
			CallRegex:      call,
			RecvTypeRegex:  recv,
			StatusArgIndex: -1,
			TypeArgIndex:   -1,
			DefaultStatus:  status,
			DefersHeaders:  true,
		}
	}
	// The send is a 302 unless Status(code) on the same object says otherwise.
	// The two are not paired, so a redirect with a Status documents both codes.
	redirect := fixed(`^(To|Route|Back)$`, fiberV3Redirect, http.StatusFound)
	patterns := []ResponsePattern{
		// c.NoContent() sends 204 and no body.
		fixed(`^NoContent$`, fiberCtxRecv, http.StatusNoContent),
		// c.Redirect() returns the object that sends: To, Route and Back.
		redirect,
		{
			// c.Redirect().Status(301) states the code the send then uses.
			CallRegex:      `^Status$`,
			RecvTypeRegex:  fiberV3Redirect,
			StatusArgIndex: 0,
			StatusFromArg:  true,
			TypeArgIndex:   -1,
			DefersHeaders:  true,
		},
	}
	// c.Error(status, message...) builds the *fiber.Error the handler returns,
	// like fiber.NewError: the default ErrorHandler sends its message as text.
	return append(patterns, ResponsePattern{
		CallRegex:          `^Error$`,
		RecvTypeRegex:      fiberCtxRecv,
		StatusArgIndex:     0,
		StatusFromArg:      true,
		TypeArgIndex:       1,
		TypeFromArg:        true,
		DefaultContentType: contentTypeText,
		DefersHeaders:      true,
	})
}

// fiberV3ParamPatterns are the request reads of v3's context, kept apart from
// v2's: every one of them takes an optional default after the name, and the
// package functions take the context first.
func fiberV3ParamPatterns() []ParamPattern {
	method := func(call, in string) ParamPattern {
		return ParamPattern{CallRegex: call, ParamIn: in, ParamArgIndex: 0, DefaultArgIndex: 1, RecvTypeRegex: fiberV3Read}
	}
	// A package function names its parameter in argument 1 and takes the
	// default in argument 2. Its type argument is the parameter's schema.
	function := func(call, in string) ParamPattern {
		return ParamPattern{CallRegex: call, ParamIn: in, ParamArgIndex: 1, DefaultArgIndex: 2, TypeParam: "V", RecvTypeRegex: fiberV3Pkg}
	}
	bind := func(call, tag, in string) ParamPattern {
		return ParamPattern{
			CallRegex:      call,
			TypeArgIndex:   0,
			StructBindings: []StructBinding{{Tag: tag, In: in, UntaggedByName: true}},
			RecvTypeRegex:  fiberV3Bind,
		}
	}
	return append([]ParamPattern{
		method(`^Params$`, "path"),
		method(`^Query$`, "query"),
		method(`^FormValue$`, "form"),
		method(`^Cookies$`, "cookie"),
		method(`^Get$`, "header"),
		{CallRegex: `^(GetAll|HasHeader|HasHeaderValue)$`, ParamIn: "header", ParamArgIndex: 0, RecvTypeRegex: fiberV3Read},
		function(`^Params$`, "path"),
		function(`^Query$`, "query"),
		function(`^GetReqHeader$`, "header"),
		bind(`^Query$`, "query", "query"),
		bind(`^URI$`, "uri", "path"),
		bind(`^Header$`, "header", "header"),
		bind(`^Cookie$`, "cookie", "cookie"),
		bind(`^Form$`, "form", "form"),
		{
			// All fills the struct from every source in turn. A field with no
			// tag for a source cannot be placed in one, so only the tagged
			// ones name a parameter.
			CallRegex:    `^All$`,
			TypeArgIndex: 0,
			StructBindings: []StructBinding{
				{Tag: "uri", In: "path"},
				{Tag: "query", In: "query"},
				{Tag: "header", In: "header"},
				{Tag: "cookie", In: "cookie"},
			},
			RecvTypeRegex: fiberV3Bind,
		},
	}, ctxMultipartParamPatterns(fiberV3Read)...)
}

// fiberContentTypeWrites are the ways a fiber handler declares its media type:
// `c.Set("Content-Type", v)` beside net/http's header map, fasthttp's own
// `SetContentType(v)` on the request context or the response header, and
// `c.Type(ext)`, which takes a file extension rather than a media type.
//
// The last two name Content-Type by themselves, so they carry no name argument
// (ContentTypeWrite.ValueOnly). Declared through them, a handler's text body
// goes out under that type and not under fasthttp's text/plain default (issue
// #956).
func fiberContentTypeWrites() []ContentTypeWrite {
	return append(frameworkContentTypeWrites(`^\*?(github\.com/gofiber/fiber(/v\d+)?\.)?(Ctx|Res)$`, `^Set$`),
		ContentTypeWrite{
			CallRegex:     `^SetContentType$`,
			RecvTypeRegex: `^\*?(github\.com/valyala/fasthttp\.)?(RequestCtx|ResponseHeader)$`,
			ValueOnly:     true,
		},
		ContentTypeWrite{
			CallRegex:      `^Type$`,
			RecvTypeRegex:  `^\*?(github\.com/gofiber/fiber(/v\d+)?\.)?(Ctx|Res)$`,
			ValueOnly:      true,
			ExtensionValue: true,
		},
	)
}
