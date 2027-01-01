// Copyright 2025 Ehab Terra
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
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/ehabterra/apispec/pkg/patterns"
)

const (
	defaultRequestContentType  = "application/json"
	defaultResponseContentType = "application/json"
	defaultResponseStatus      = 200

	// Request media types the mapper can synthesize from form reads. A Go
	// handler never names either one — they are inferred from *how* it reads the
	// body: FormValue alone is urlencoded, a file part or an explicit
	// ParseMultipartForm/MultipartForm call makes it multipart (issue #207).
	contentTypeFormURLEncoded = "application/x-www-form-urlencoded"
	contentTypeMultipartForm  = "multipart/form-data"

	// Response media types a RENDERER names outright. Unlike the two above,
	// these are not inferred from how the handler behaves — `c.XML(…)` and
	// `xml.NewEncoder(w).Encode(…)` say what they write, and documenting them
	// as JSON is a statement the consumer will act on and be wrong about
	// (issue #354).
	contentTypeCSV        = "text/csv"
	contentTypeOctet      = "application/octet-stream"
	contentTypeXML        = "application/xml"
	contentTypeYAML       = "application/yaml"
	contentTypeText       = "text/plain; charset=utf-8"
	contentTypeHTML       = "text/html; charset=utf-8"
	contentTypeProtobuf   = "application/x-protobuf"
	contentTypeGinMsgPack = "application/x-msgpack"
	contentTypeJSON       = "application/json"
	contentTypePlain      = "text/plain"
	contentTypeJSONP      = "application/javascript; charset=utf-8"
	// fiber's JSONP names the older text/javascript (MIMETextJavaScriptCharsetUTF8).
	contentTypeJSONPText = "text/javascript; charset=utf-8"
	contentTypeTOML      = "application/toml"
	// gin's SSEvent renders an sse.Event, whose WriteContentType sets this
	// header unconditionally (issue #374).
	contentTypeEventStream = "text/event-stream"

	// contentTypeAny is a media type range, not a media type: what a file
	// sender writes depends on the file, which is a runtime value (issue #578).
	// Naming one — even application/octet-stream — would be a statement about
	// every file the endpoint serves.
	contentTypeAny = "*/*"

	// Sentinel ParamPattern.ParamIn values. These are not OpenAPI parameter
	// locations: the mapper consumes them (resolveFormParams) and turns them
	// into a request body, so none of them can reach the output as an `in:`.
	paramInForm      = "form"
	paramInPostForm  = "postForm"
	paramInFormFile  = "formFile"
	paramInMultipart = "multipart"
)

// FrameworkConfig defines framework-specific extraction patterns
type FrameworkConfig struct {
	// Route extraction patterns
	RoutePatterns []RoutePattern `yaml:"routePatterns" json:"routePatterns,omitempty"`

	// HandlerInterfaceMethods names the method(s) through which this framework
	// invokes a handler passed as a *value* rather than as a function — net/http
	// and the routers built on it take an `http.Handler` and call `ServeHTTP`.
	// A registration like `r.Method(GET, "/health", deps.Health)` names no method
	// at all, so without this the handler's body is unreachable and the route
	// yields no params, request body, response, or summary (issue #204).
	// Frameworks whose handlers are plain func types (gin, echo, fiber) leave
	// this empty. Expansion only follows a method the concrete type actually
	// declares, so an unrelated value in a handler position resolves to nothing
	// rather than to a guess.
	HandlerInterfaceMethods []string `yaml:"handlerInterfaceMethods,omitempty" json:"handlerInterfaceMethods,omitempty"`

	// Request body extraction patterns
	RequestBodyPatterns []RequestBodyPattern `yaml:"requestBodyPatterns" json:"requestBodyPatterns,omitempty"`

	// Response extraction patterns
	ResponsePatterns []ResponsePattern `yaml:"responsePatterns" json:"responsePatterns,omitempty"`

	// Parameter extraction patterns
	ParamPatterns []ParamPattern `yaml:"paramPatterns" json:"paramPatterns,omitempty"`

	// Mount/subrouter patterns
	MountPatterns []MountPattern `yaml:"mountPatterns" json:"mountPatterns,omitempty"`

	// EntrypointPatterns name func-typed struct fields whose stored value is a
	// program entrypoint invoked by a library dispatcher rather than by any call
	// in this module — `&cli.Command{Action: runWeb}`, `&cobra.Command{RunE: …}`.
	// A function parked in such a field has no incoming call edge, so tree
	// expansion from main can never reach it (issue #220).
	EntrypointPatterns []EntrypointPattern `yaml:"entrypointPatterns,omitempty" json:"entrypointPatterns,omitempty"`

	// Security/auth middleware patterns. These recognise middleware-application
	// calls (e.g. r.Use, r.With, Group(mw...), per-route middleware args, or
	// handler-wrapping) and describe the SCOPE over which the middleware
	// applies. The engine stays framework-agnostic: which scheme a given
	// middleware maps to is resolved separately via APISpecConfig.SecurityMappings.
	SecurityPatterns []SecurityPattern `yaml:"securityPatterns" json:"securityPatterns,omitempty"`

	// RequestContext describes how to recognise the request-bearing parameter
	// of a handler and the accessor chain that yields its body. Used to gate
	// generic decoders (json.Decode, json.Unmarshal, render.DecodeJSON, ...)
	// so they are only treated as request-body extraction when the bytes
	// actually originate from an HTTP request.
	// CredentialReads describe how a middleware takes a credential out of a
	// request, which is what tells an auth middleware apart from the logging,
	// recovery, CORS and rate-limiting ones that share its slot. Used to decide
	// whether an unmapped middleware is reported as a missing security scheme
	// (issue #520) — never to decide what a scheme IS.
	CredentialReads CredentialReadConfig `yaml:"credentialReads,omitempty" json:"credentialReads,omitzero"`

	RequestContext RequestContextConfig `yaml:"requestContext,omitempty" json:"requestContext,omitempty"`

	// ResponseContext is the write-side mirror of RequestContext: it identifies
	// the HTTP response writer so a generic encoder (json.NewEncoder(x).Encode(v))
	// is only treated as a response when x traces to the response writer. Used to
	// gate ResponsePattern.RequireResponseDestination. See issue #170.
	ResponseContext ResponseContextConfig `yaml:"responseContext,omitempty" json:"responseContext,omitempty"`

	// ValidateTags names the struct-tag keys this framework validates with,
	// read with go-playground/validator rule syntax alongside the standard
	// `validate` key. gin spells it `binding`. Both the body schemas and the
	// struct-bound parameters read it: a schema serves its type wherever it
	// appears, so the key cannot belong to any one pattern (issue #600).
	ValidateTags ValidateTagList `yaml:"validateTags,omitempty" json:"validateTags,omitzero"`

	// IgnoredHeaders names the request headers that are NOT documented as
	// header parameters, compared without case. A proxy sets the well-known
	// ones (X-Forwarded-*, X-Real-IP, ...) and an API client never sends them,
	// yet a handler that reads them — gitea's getRequestScheme — would put each
	// on every operation that calls it (issue #1056). Only request header
	// PARAMETERS are affected: response headers, security schemes, a lookup
	// field and a header a securityMappings entry relies on are read elsewhere.
	//
	// Layered like validateTags: a config file's entries are added to the
	// built-in list, `replaceDefaults: [ignoredHeaders]` replaces it, and an
	// explicitly empty list (`ignoredHeaders: []`) documents every header, so it
	// is written even when empty: --output-config must not turn it back into the
	// default on the next load.
	IgnoredHeaders []string `yaml:"ignoredHeaders" json:"ignoredHeaders"`

	// ErrorSentinels describe the error VALUES a handler returns that the
	// framework's error handler turns into a response — echo's
	// `return echo.ErrForbidden`, fiber's `return fiber.ErrNotFound` (issue
	// #556). A returned sentinel is a package variable, not a call, so no
	// ResponsePattern can see it.
	ErrorSentinels ErrorSentinelList `yaml:"errorSentinels,omitempty" json:"errorSentinels,omitzero"`

	// UpgradePatterns name the calls that take a request's connection over for
	// another protocol: gorilla/websocket's Upgrader.Upgrade, coder/websocket's
	// Accept. After one, the exchange ends in 101 Switching Protocols and what
	// the handler sends is no longer an HTTP response, so no response pattern
	// can describe the endpoint (issue #371). Every framework shares one seed
	// (frameworkUpgradePatterns), since the libraries are router-agnostic.
	// An empty list is kept apart from an absent one in both encodings (see
	// UpgradePatternList).
	UpgradePatterns UpgradePatternList `yaml:"upgradePatterns,omitempty" json:"upgradePatterns,omitzero"`

	// ReplaceDefaults names the lists in this block that REPLACE the detected
	// framework's built-in list instead of being added to it — `responsePatterns`,
	// or a nested one as `responseContext.writerTypeRegexes`. Read from a config
	// file only: a list a file names is otherwise layered over the built-ins, so
	// adding one pattern cannot cost the rest (issue #571).
	ReplaceDefaults []string `yaml:"replaceDefaults,omitempty" json:"replaceDefaults,omitempty"`
}

// ErrorSentinel matches a package-level error variable that a handler returns,
// and says what the framework's error handler writes for it.
//
// Only the handler's OWN return statements are read. A helper that returns a
// sentinel may have its error swallowed or replaced before the handler returns,
// and counting it would document a status the endpoint might never send
// (golden rule #7).
type ErrorSentinel struct {
	// PkgRegex matches the package that declares the variable.
	PkgRegex string `yaml:"pkgRegex" json:"pkgRegex,omitempty"`
	// TypeRegex matches the variable's static type, so only values the error
	// handler renders with their own status count. echo also exports plain
	// `errors.New` sentinels (ErrCookieNotFound), which carry no status.
	TypeRegex string `yaml:"typeRegex,omitempty" json:"typeRegex,omitempty"`
	// NameRegex matches the variable's name and must capture the status's
	// name in its first group: `^Err(\w+)$` reads ErrForbidden as
	// StatusForbidden, resolved through the same status-by-name table
	// `http.StatusForbidden` is. A name with no such status is skipped rather
	// than guessed.
	NameRegex string `yaml:"nameRegex" json:"nameRegex,omitempty"`
	// BodyFromValue documents the variable's own type as the body (echo
	// serializes the *HTTPError itself); Deref strips its pointer.
	BodyFromValue bool `yaml:"bodyFromValue,omitempty" json:"bodyFromValue,omitempty"`
	Deref         bool `yaml:"deref,omitempty" json:"deref,omitempty"`
	// BodyType is a fixed Go type for the body when it is not the value's
	// (fiber sends the status text: "string").
	BodyType string `yaml:"bodyType,omitempty" json:"bodyType,omitempty"`
	// ContentType is the media type the error handler writes; empty means the
	// configured default response content type.
	ContentType string `yaml:"contentType,omitempty" json:"contentType,omitempty"`
}

// ConnectionKind names what a route's connection becomes once its handler has
// run, when that is not an ordinary HTTP response. The zero value is an
// ordinary route.
type ConnectionKind string

// ConnectionWebSocket marks a route whose handler upgrades the connection to
// the WebSocket protocol.
const ConnectionWebSocket ConnectionKind = "websocket"

// ValidateTagList is FrameworkConfig.ValidateTags. Like UpgradePatternList,
// nil means the framework's preset stays and an explicit empty list means no
// extra validator tag keys. IsZero makes yaml.v3's omitempty and
// encoding/json's omitzero leave out only nil, so an empty list is written as
// [] and survives Save config and Load config.
type ValidateTagList []string

// IsZero reports whether the list is absent rather than empty.
func (l ValidateTagList) IsZero() bool { return l == nil }

// ErrorSentinelList is FrameworkConfig.ErrorSentinels with the same
// omitted-versus-empty rule as UpgradePatternList: nil leaves the framework's
// sentinels in place, while an explicit empty list writes [].
type ErrorSentinelList []ErrorSentinel

// IsZero reports whether the list is absent rather than empty.
func (l ErrorSentinelList) IsZero() bool { return l == nil }

// UpgradePatternList is FrameworkConfig.UpgradePatterns. A nil list and an
// empty one mean different things there: nil leaves the framework's seed in
// place, while an empty list switches upgrade detection off. omitempty drops
// both from YAML and JSON alike, so a config saved or handed to the editor
// with detection off came back with the seed on the next load. IsZero is what
// yaml.v3's omitempty and encoding/json's omitzero consult, so only nil is
// left out and an empty list is written as [].
type UpgradePatternList []UpgradePattern

// IsZero reports whether the list is absent rather than empty.
func (l UpgradePatternList) IsZero() bool { return l == nil }

// UpgradePattern matches a call that switches the route's connection to
// another protocol.
//
// It is matched on the route's own control flow, like a request body: the
// handler or a helper it calls must make the call. Holding an Upgrader, or
// declaring a helper that upgrades and never calling it, marks nothing.
type UpgradePattern struct {
	// CallRegex matches the callee's name, e.g. `^Upgrade$`. Required.
	CallRegex string `yaml:"callRegex" json:"callRegex,omitempty"`
	// PkgRegex matches the callee's package, which is how a package function
	// such as coder/websocket's Accept is scoped.
	PkgRegex string `yaml:"pkgRegex,omitempty" json:"pkgRegex,omitempty"`
	// RecvTypeRegex matches the method's receiver, in either the recorded or
	// the written-against form (see recvForms), e.g.
	// `^github\.com/gorilla/websocket\.\*?Upgrader$`. One of PkgRegex and
	// RecvTypeRegex is required: an unscoped entry would claim every Upgrade
	// method in the module, so it claims nothing.
	RecvTypeRegex string `yaml:"recvTypeRegex,omitempty" json:"recvTypeRegex,omitempty"`
	// Kind is the connection the call produces. Empty means websocket, the
	// only kind an upgrade documents today; an entry naming another kind is
	// ignored rather than documented as something it is not.
	Kind ConnectionKind `yaml:"kind,omitempty" json:"kind,omitempty"`
}

// EntrypointPattern declares that a function stored into a named struct field is
// an entrypoint: something a library calls back, with no call edge from this
// module to prove it (issue #220).
//
// This is what makes CLI-dispatched projects documentable. In gitea, photoprism
// and any urfave/cli or cobra program, every route registration hangs off
// `Action`/`RunE`, and the dispatcher that invokes it lives in the library — a
// package apispec never loads. There is no call edge to follow, so the whole
// registration subtree is unreachable from main and the project documents zero
// routes.
//
// Matching deliberately needs nothing from the owning package. The *literal* is
// written in the analysed module (`&cli.Command{Action: runWeb}`), so metadata
// records its type name (`github.com/urfave/cli/v2.Command`) and the field's
// value even though urfave/cli itself is never analysed. That is also why the
// field's declared type is not consulted: for an external struct there is no
// field list to consult, and `Action` is the named type `cli.ActionFunc` rather
// than a literal `func(...)` anyway.
//
// Config-driven on purpose (golden rule #5): presets ship for the common command
// libraries (config_entrypoints.go) keyed on the project's imports, and a project
// with a house dispatcher declares its own field without touching apispec.
type EntrypointPattern struct {
	// FieldRegex matches the field name holding the function, e.g. `^Action$`
	// or `^(Run|RunE)$`.
	FieldRegex string `yaml:"fieldRegex,omitempty" json:"fieldRegex,omitempty"`

	// RecvType / RecvTypeRegex constrain the struct type that owns the field, as
	// rendered in metadata: `github.com/urfave/cli/v2.Command`. An unconstrained
	// pattern would claim every same-named field in the project, so one of these
	// should always be set.
	RecvType      string `yaml:"recvType,omitempty" json:"recvType,omitempty"`
	RecvTypeRegex string `yaml:"recvTypeRegex,omitempty" json:"recvTypeRegex,omitempty"`
}

// ResponseContextConfig identifies the HTTP response writer for a framework so
// an encoder's write destination can be traced to it — the write-side mirror of
// RequestContextConfig (issue #170). Classification is by PROVENANCE, not type
// guessing: the response writer is the handler's writer parameter (e.g.
// net/http's `w`), and an encode is a response only when its destination traces
// (through parameters, assignments, and struct construction) back to a value of
// that type. Values that don't — a bytes.Buffer, a hash — are not the response.
type ResponseContextConfig struct {
	// WriterTypeRegexes match the (fully-qualified) types that ARE an HTTP
	// response writer (the handler's writer parameter). A destination whose
	// provenance reaches a value of one of these types is the response.
	// Examples:
	//   net/http -> "^net/http\\.ResponseWriter$"
	//   gin      -> "^github\\.com/gin-gonic/gin\\.ResponseWriter$"
	WriterTypeRegexes []string `yaml:"writerTypeRegexes,omitempty" json:"writerTypeRegexes,omitempty"`

	// WriterCompatibleTypeRegexes match interface types a response writer
	// satisfies (chiefly io.Writer). A destination that stays one of these —
	// because it could not be resolved to a concrete value — could be the
	// writer, so the response is kept (honest over wrong).
	WriterCompatibleTypeRegexes []string `yaml:"writerCompatibleTypeRegexes,omitempty" json:"writerCompatibleTypeRegexes,omitempty"`

	// SinkVarRegexes match package-level variables, as `pkgpath.Name`, that hold
	// a writer which is never the response: `io.Discard`, `os.Stderr`. An encode
	// into one, or into a variable that only ever holds one, documents no body,
	// although its declared type is a compatible interface like io.Writer. Left
	// unset, the standard library's apply.
	SinkVarRegexes []string `yaml:"sinkVarRegexes,omitempty" json:"sinkVarRegexes,omitempty"`

	// BodyTransforms describe serialization calls whose result is a response
	// body. When a write sink writes their result — the decoupled shape
	// `b, _ := json.Marshal(v); w.Write(b)`, or `w.Write(encode(v))` — the body
	// type is resolved from the transform's payload argument (v), not from the
	// []byte the sink literally receives. Anchoring response detection on the
	// write sink and tracing back through these transforms is what removes the
	// marshal-anywhere over-detection (issue #195): a json.Marshal whose result
	// never reaches a sink (a downstream client's outbound request) is simply
	// never a response.
	BodyTransforms []BodyTransform `yaml:"bodyTransforms,omitempty" json:"bodyTransforms,omitempty"`

	// BufferSinks describe calls that flush a BUFFER's contents to a writer.
	//
	// The write-destination gate resolves an encode's destination backwards —
	// through assignments, parameters and struct construction — to see whether
	// it is the response writer. That sees one hop, so it cannot tell these
	// apart, and both encode into a *bytes.Buffer:
	//
	//	xml.NewEncoder(buf).Encode(v); buf.WriteTo(w)   // the buffer IS the response
	//	yaml.NewEncoder(&buf).Encode(v); return buf     // the buffer is internal
	//
	// A buffer named here as reaching a writer makes the first one a response
	// without making the second one one. Measured on a 930-path project: the
	// first shape is 18 correct application/xml responses that were dropped,
	// and every yaml encode reached from a route there wrote away from the wire
	// (issue #471).
	//
	// Serializer-level rather than framework-level, like BodyTransforms: a
	// handler reaches for bytes.Buffer the same way under every router.
	BufferSinks []BufferSink `yaml:"bufferSinks,omitempty" json:"bufferSinks,omitempty"`

	// ContentTypeWrites name the calls by which a handler DECLARES the media
	// type of its response — `w.Header().Set("Content-Type", …)`,
	// gin's `c.Header(k, v)`, fiber's `c.Set(k, v)`.
	//
	// This is how a streamed body is found at all. Response detection
	// recognises a VALUE being encoded, so a handler that streams — a CSV
	// writer, io.Copy from a file, any library writing to w — has nothing for
	// it to see, and the operation documents no success at all (issue #517).
	//
	// Enumerating the writers instead was the first attempt and does not
	// scale: nine patterns still missed excelize, PDF libraries, archive/zip
	// and any house streamer, and each one deduced the media type where the
	// header states it. One call every such handler makes beats a list that
	// grows forever, and it carries the EXACT type — `application/pdf` rather
	// than a per-writer `application/octet-stream` guess (issue #354).
	//
	// The same calls naming any OTHER header document it as a response header
	// (issue #363): one vocabulary for every header a handler sets, so a house
	// setter listed here documents its headers as well as its media type.
	ContentTypeWrites []ContentTypeWrite `yaml:"contentTypeWrites,omitempty" json:"contentTypeWrites,omitempty"`

	// ImplicitStatus is the status the framework sends when a handler writes a
	// body without stating one — net/http's first Write sends 200. It fills
	// exactly that gap: a body write whose pattern carries no status source at
	// all (`json.NewEncoder(w).Encode(v)`, `w.Write(b)`) and that no explicit
	// status write on its own call chain claims.
	//
	// This is not a guess standing in for an unresolved status, and must not
	// become one: a pattern that HAS a status argument which failed to resolve
	// keeps landing under "default", because there the status genuinely could
	// not be determined (golden rule #7). Zero disables it, which is right for
	// frameworks whose renderers always carry the status (`c.JSON(200, v)`).
	//
	// See issue #369: without it the most common Go handler shape documents its
	// success body under "default", which client generators map to the ERROR
	// branch — so the endpoint gets no typed success return.
	ImplicitStatus int `yaml:"implicitStatus,omitempty" json:"implicitStatus,omitempty"`
}

// BodyTransform matches a serialization call (by callee function name and
// package) whose result is a serialized response body, and names the argument
// that carries the payload whose type the schema should document. Used by the
// write-sink resolver to trace a written []byte back to its source value.
type BodyTransform struct {
	// CallRegex matches the callee function name, e.g. "^Marshal(Indent)?$".
	CallRegex string `yaml:"callRegex,omitempty" json:"callRegex,omitempty"`
	// PkgRegex matches the callee package path, e.g. "^encoding/json$". Empty
	// matches any package.
	PkgRegex string `yaml:"pkgRegex,omitempty" json:"pkgRegex,omitempty"`
	// ArgIndex is the position of the payload argument (json.Marshal(v) -> 0).
	ArgIndex int `yaml:"argIndex,omitempty" json:"argIndex,omitempty"`
}

// BufferSink describes one call that moves a buffer's bytes to a writer, so a
// destination that is "only" a buffer can still be shown to reach the response.
type BufferSink struct {
	// CallRegex matches the callee function name, e.g. "^WriteTo$".
	CallRegex string `yaml:"callRegex,omitempty" json:"callRegex,omitempty"`
	// PkgRegex matches the callee package path, e.g. "^io$". Empty matches any.
	PkgRegex string `yaml:"pkgRegex,omitempty" json:"pkgRegex,omitempty"`

	// WriterArgIndex is the argument the bytes go TO — `io.Copy(w, buf)` and
	// `buf.WriteTo(w)` both put the writer at 0.
	WriterArgIndex int `yaml:"writerArgIndex,omitempty" json:"writerArgIndex,omitempty"`

	// BufferFromReceiver says the buffer is the call's RECEIVER (buf.WriteTo(w)).
	BufferFromReceiver bool `yaml:"bufferFromReceiver,omitempty" json:"bufferFromReceiver,omitempty"`
	// BufferArgIndex is where the buffer sits when it is an argument
	// (io.Copy(w, buf) -> 1). Ignored when BufferFromReceiver is set.
	BufferArgIndex int `yaml:"bufferArgIndex,omitempty" json:"bufferArgIndex,omitempty"`
}

// ContentTypeWrite describes one call that sets a response header, so the
// Content-Type it names can be read off it — and any other header it names
// documented as a response header (issue #363).
type ContentTypeWrite struct {
	// CallRegex matches the callee name, e.g. "^Set$".
	CallRegex string `yaml:"callRegex,omitempty" json:"callRegex,omitempty"`
	// RecvTypeRegex matches what the call is made ON, e.g. net/http.Header.
	RecvTypeRegex string `yaml:"recvTypeRegex,omitempty" json:"recvTypeRegex,omitempty"`
	// NameArgIndex is the argument holding the header NAME, and ValueArgIndex
	// the one holding its value. A call is a content-type declaration only
	// when the name argument is literally Content-Type — a header write is not
	// the signal, and the header it names is. Any other constant name is a
	// response header.
	NameArgIndex  int `yaml:"nameArgIndex,omitempty" json:"nameArgIndex,omitempty"`
	ValueArgIndex int `yaml:"valueArgIndex,omitempty" json:"valueArgIndex,omitempty"`
	// ValueOnly marks a setter that always names Content-Type, so there is no
	// name argument (NameArgIndex is ignored) and the value is argument
	// ValueArgIndex: fasthttp's `ctx.SetContentType(v)`. Such a call is never a
	// response header, whatever its value, and a value the analysis cannot read
	// is still a declaration — one whose media type is unknown.
	ValueOnly bool `yaml:"valueOnly,omitempty" json:"valueOnly,omitempty"`
	// ExtensionValue marks a ValueOnly setter whose argument is a file
	// extension, not a media type: fiber's `c.Type("json")`. It is read through
	// a fixed table (contentTypeByExtension), never the host's mime database,
	// so the same source documents the same spec on every machine. An extension
	// the table lacks, or one decided at runtime, declares an unknown media type
	// rather than a guessed one (golden rule #7).
	ExtensionValue bool `yaml:"extensionValue,omitempty" json:"extensionValue,omitempty"`
}

// contentTypeByExtension is what a ContentTypeWrite with ExtensionValue reads
// an extension through. It is a fixed table of the common extensions, with the
// values fiber's own table gives them, and never the host's mime database: the
// same source has to document the same spec on every machine, and the host's
// answer differs by OS. An extension absent here is unknown, not guessed.
var contentTypeByExtension = map[string]string{
	"html": "text/html",
	"htm":  "text/html",
	"css":  "text/css",
	"js":   "text/javascript",
	"txt":  "text/plain",
	"csv":  "text/csv",
	"xml":  "application/xml",
	"json": "application/json",
	"pdf":  "application/pdf",
	"png":  "image/png",
	"jpg":  "image/jpeg",
	"jpeg": "image/jpeg",
	"gif":  "image/gif",
	"svg":  "image/svg+xml",
}

// mediaTypeOfExtension reads a file extension, with or without its dot, through
// contentTypeByExtension.
func mediaTypeOfExtension(ext string) (string, bool) {
	mt, ok := contentTypeByExtension[strings.ToLower(strings.TrimPrefix(ext, "."))]
	return mt, ok
}

// RequestContextConfig describes the types and accessors that identify an
// HTTP request body source for a framework.
type RequestContextConfig struct {
	// TypeRegexes match the (fully-qualified) types of handler parameters that
	// carry an HTTP request. The leftmost root of a body-source expression
	// must have one of these types for the chain to be considered a body
	// source. Example for net/http: "^\\*?net/http\\.Request$".
	TypeRegexes []string `yaml:"typeRegexes,omitempty" json:"typeRegexes,omitempty"`

	// BodyAccessors are regexes matched against the dot-joined accessor chain
	// applied to a request-context root. The chain is the sequence of
	// selectors/calls between the root ident and the leaf expression, with
	// method calls rendered as "Name()". Examples:
	//   net/http -> "^Body$"
	//   gin      -> "^Request\\.Body$"
	//   echo     -> "^Request\\(\\)\\.Body$"
	//   fiber    -> "^Body\\(\\)$"
	BodyAccessors []string `yaml:"bodyAccessors,omitempty" json:"bodyAccessors,omitempty"`

	// BodyReaders describe calls that READ a reader into bytes, so a decode of
	// those bytes is still a decode of whatever was read:
	//
	//	data, _ := io.ReadAll(r.Body)
	//	json.Unmarshal(data, &v)        // -> a request body
	//
	// Without them the source check answers "not the request" for the read
	// form exactly as it does for an outbound response, conflating "provably
	// not" with "cannot see" — and that costs the request body of every handler
	// written this way (issue #513).
	//
	// The mirror of ResponseContext.BodyTransforms, which unwraps a serializer
	// on the way out, and named for the same two reasons: a walk into every
	// call a value came from runs an origin trace per argument (10% of a run on
	// a large project, measured), and naming the readers keeps the rule
	// declarative. Serializer-level, so every framework shares them.
	BodyReaders []BodyReader `yaml:"bodyReaders,omitempty" json:"bodyReaders,omitempty"`
}

// BodyReader describes one call that reads a reader's bytes, for tracing a
// decode back past it to the reader it was given.
type BodyReader struct {
	// CallRegex matches the callee function name, e.g. "^ReadAll$".
	CallRegex string `yaml:"callRegex,omitempty" json:"callRegex,omitempty"`
	// PkgRegex matches the callee package path, e.g. "^io$". Empty matches any.
	PkgRegex string `yaml:"pkgRegex,omitempty" json:"pkgRegex,omitempty"`
	// SourceArgIndex is the reader argument (io.ReadAll(src) -> 0).
	SourceArgIndex int `yaml:"sourceArgIndex,omitempty" json:"sourceArgIndex,omitempty"`
}

// CredentialReadConfig names the two shapes a credential read takes. Both are
// data, extended by a project whose middleware reads a credential some other
// way; the same table is what issue #359 needs to attach a middleware's other
// effects (its 401, its rate-limit headers) to the routes it guards.
type CredentialReadConfig struct {
	// Accessors are calls that ARE a credential read whatever they are passed:
	// `r.BasicAuth()`, `c.Cookie(name)`, a library's token extractor.
	Accessors CredentialAccessorList `yaml:"accessors,omitempty" json:"accessors,omitzero"`

	// NameRegexes are matched against the string LITERALS a call is given, so
	// `r.Header.Get("Authorization")` counts and `r.Header.Get("X-Request-Id")`
	// does not. The header read is not the signal; the header it names is.
	NameRegexes CredentialNameRegexList `yaml:"nameRegexes,omitempty" json:"nameRegexes,omitzero"`

	// NamedReads are the calls that READ something out of the request by name —
	// `r.Header.Get(x)`, `c.GetHeader(x)`, `c.QueryParam(x)`. A credential name
	// counts only as the argument of one of these.
	//
	// Without that, any literal anywhere was the signal, so
	// `log.Debug("Authorization")` or a proxy middleware SETTING an outbound
	// `Authorization` header read as authentication. The name is evidence about
	// what is being read; it says nothing on its own.
	NamedReads CredentialAccessorList `yaml:"namedReads,omitempty" json:"namedReads,omitzero"`

	// RefusalStatuses are the statuses whose meaning IS "this request is not
	// authenticated" — a second, independent signal, sufficient on its own.
	// 403 is deliberately absent by default: it means "not allowed", which is
	// authorisation, and a security scheme documents authentication.
	//
	// The two catch different things, which is why both are kept. A name table
	// is a guess about spelling and cannot know a house credential
	// (`X-Acme-Request-Signature`); a status is semantic and needs no table.
	// But a status is often written somewhere else entirely — session auth
	// REDIRECTS to a login page and never writes 401, and a middleware that
	// returns an error for echo's HTTPErrorHandler or a house `renderErr` to
	// render decides the status outside its own call graph. Either signal alone
	// leaves real auth middleware unreported, and an unreported one means its
	// routes are documented as public.
	RefusalStatuses CredentialRefusalStatusList `yaml:"refusalStatuses,omitempty" json:"refusalStatuses,omitzero"`
}

// CredentialAccessorList is the accessor list type for both credential
// accessors and named reads. Nil means the list was omitted; a non-nil empty
// list means it was explicitly cleared. IsZero makes yaml.v3's omitempty and
// encoding/json's omitzero leave out only nil, so an empty list is written as
// [] and survives Save config and Load config.
type CredentialAccessorList []CredentialAccessor

// IsZero reports whether the list is absent rather than empty.
func (l CredentialAccessorList) IsZero() bool { return l == nil }

// CredentialNameRegexList is the credential name-regex list type with the same
// omitted-versus-empty rule as CredentialAccessorList.
type CredentialNameRegexList []string

// IsZero reports whether the list is absent rather than empty.
func (l CredentialNameRegexList) IsZero() bool { return l == nil }

// CredentialRefusalStatusList is the refusal-status list type with the same
// omitted-versus-empty rule as CredentialAccessorList.
type CredentialRefusalStatusList []int

// IsZero reports whether the list is absent rather than empty.
func (l CredentialRefusalStatusList) IsZero() bool { return l == nil }

// IsZero reports whether the whole credential-read block is absent. A block
// with any explicitly empty list is not zero, so it is written instead of
// being dropped as an omitted block.
func (c CredentialReadConfig) IsZero() bool {
	return c.Accessors == nil && c.NameRegexes == nil &&
		c.NamedReads == nil && c.RefusalStatuses == nil
}

func (c CredentialReadConfig) empty() bool {
	return len(c.Accessors) == 0 && len(c.NameRegexes) == 0 &&
		len(c.NamedReads) == 0 && len(c.RefusalStatuses) == 0
}

// refuses reports whether code is one of the configured refusal statuses.
func (c CredentialReadConfig) refuses(code int) bool {
	for _, want := range c.RefusalStatuses {
		if want == code {
			return true
		}
	}
	return false
}

// CredentialAccessor matches a call that reads a credential. An empty field
// matches anything, and a wholly empty accessor matches nothing.
type CredentialAccessor struct {
	CallRegex     string `yaml:"callRegex,omitempty" json:"callRegex,omitempty"`
	PkgRegex      string `yaml:"pkgRegex,omitempty" json:"pkgRegex,omitempty"`
	RecvTypeRegex string `yaml:"recvTypeRegex,omitempty" json:"recvTypeRegex,omitempty"`
	// Scheme is the HTTP authentication scheme the call reads, when it can only
	// be one: "basic" for `r.BasicAuth()`. It is what lets a middleware that
	// answers 401 without it be documented without a mapping (issue #373).
	Scheme string `yaml:"scheme,omitempty" json:"scheme,omitempty"`
}

// SchemaConfig carries the schema-shaping choices a project can make.
type SchemaConfig struct {
	// RequiredFromJSONTags derives `required` from what encoding/json does: a
	// field with no `omitempty`/`omitzero` is always written, so it is always
	// on the wire.
	//
	// Off by default, and opt-in rather than inferred, because it states what
	// the SERVER SENDS. That is exactly right for a response and an
	// over-claim for a request body — a client is not bound by the server's
	// struct tags, and the server decodes a payload that omits the field
	// perfectly happily. A type used as both therefore declares more than the
	// server enforces, which is the trade a project takes on knowingly when it
	// turns this on. `validate:"required"` remains the way to say a REQUEST
	// field is mandatory, and is merged with this rather than replaced.
	//
	// Measured on a 452-schema service: 2,233 of 2,900 properties are always
	// on the wire and none of them said so, so a generated TypeScript client
	// null-checked every one (issue #516).
	RequiredFromJSONTags bool `yaml:"requiredFromJSONTags,omitempty" json:"requiredFromJSONTags,omitempty"`

	// NullableWhenNil admits `null` for a field whose zero value encoding/json
	// writes as null — a nil pointer, slice, map or interface — when it has no
	// `omitempty`. Without it the document claims a shape the API does not
	// guarantee, and a client validating against it rejects a response the
	// server legitimately sends (issue #368).
	//
	// Not pointers alone: a nil `[]T` is written as `null` exactly as a nil
	// `*T` is, and `Items []Item` is on every list response there is. A string
	// and a fixed-size array cannot be nil and are never widened.
	//
	// Opt-in partly because of a convention it cannot see: many Go services
	// deliberately return `[]T{}` rather than nil, so `null` never appears on
	// them and widening every array would be noise.
	//
	// The other half of RequiredFromJSONTags, and they compose: the same field
	// is always PRESENT and sometimes NULL. Turning on `required` without this
	// is the one combination that is worse than neither, so a project enabling
	// that should enable this too.
	NullableWhenNil bool `yaml:"nullableWhenNil,omitempty" json:"nullableWhenNil,omitempty"`
}

// MethodMapping defines how to extract HTTP methods from function names
type MethodMapping struct {
	Patterns []string `yaml:"patterns,omitempty" json:"patterns,omitempty"` // Function name patterns (e.g., ["get", "list", "show"])
	Method   string   `yaml:"method,omitempty" json:"method,omitempty"`     // HTTP method (e.g., "GET")
	Priority int      `yaml:"priority,omitempty" json:"priority,omitempty"` // Higher priority = checked first
}

// MethodExtractionConfig defines how to extract HTTP methods
type MethodExtractionConfig struct {
	// Method mappings from function names
	MethodMappings []MethodMapping `yaml:"methodMappings,omitempty" json:"methodMappings,omitempty"`

	// Extraction strategy
	UsePrefix     bool `yaml:"usePrefix,omitempty" json:"usePrefix,omitempty"`         // Check for prefix matches (getUser -> GET)
	UseContains   bool `yaml:"useContains,omitempty" json:"useContains,omitempty"`     // Check for contains matches (userGet -> GET)
	CaseSensitive bool `yaml:"caseSensitive,omitempty" json:"caseSensitive,omitempty"` // Case sensitive matching

	// Fallback behavior
	DefaultMethod string `yaml:"defaultMethod,omitempty" json:"defaultMethod,omitempty"` // Default method when none found
}

// RoutePattern defines how to extract route information
type RoutePattern struct {
	// Function call patterns to match
	CallRegex         string `yaml:"callRegex,omitempty" json:"callRegex,omitempty"`                 // e.g., '^BindJSON$'
	FunctionNameRegex string `yaml:"functionNameRegex,omitempty" json:"functionNameRegex,omitempty"` // e.g., '.*Handler$'
	RecvType          string `yaml:"recvType,omitempty" json:"recvType,omitempty"`                   // e.g., 'context.Context'
	RecvTypeRegex     string `yaml:"recvTypeRegex,omitempty" json:"recvTypeRegex,omitempty"`         // e.g., '^context\.Context$'

	// Argument extraction hints
	MethodArgIndex  int `yaml:"methodArgIndex,omitempty" json:"methodArgIndex,omitempty"`   // Which arg contains HTTP method
	PathArgIndex    int `yaml:"pathArgIndex,omitempty" json:"pathArgIndex,omitempty"`       // Which arg contains path
	HandlerArgIndex int `yaml:"handlerArgIndex,omitempty" json:"handlerArgIndex,omitempty"` // Which arg contains handler

	// HandlerArgFromEnd marks a registrar that takes its handler chain
	// VARIADICALLY, with the endpoint handler last: gin's and fiber's
	// `GET(path, mw1, mw2, handler)`. On such a call HandlerArgIndex names
	// where the chain starts, not where the handler is, so reading it directly
	// yields the first MIDDLEWARE and the whole operation is built from it —
	// the middleware's doc comment as the summary, its own header and param
	// reads as the operation's parameters, and the handler's request body and
	// responses missing (issue #386).
	//
	// This cannot be a global "last argument wins" rule, which is why it is a
	// per-config option: echo is the mirror image, `GET(path, h, mw...)`, where
	// the handler stays at the fixed index and the middleware follows it.
	HandlerArgFromEnd bool `yaml:"handlerArgFromEnd,omitempty" json:"handlerArgFromEnd,omitempty"`

	// RouterHandlerTypeRegex names the argument types that make a registration
	// no route at all: its handler is a ROUTER, mounted rather than served.
	// net/http's `Handle(p, sub)` takes a sub-mux as readily as a handler, and a
	// sub-mux that is not stripped (issue #730) serves its own routes at their
	// own paths. The mount pattern declines it, and without this gate the same
	// call fell through to a route at p whose handler is the router, an
	// operation nothing serves. The argument is judged as a mount's router
	// argument is: one wrapper call is looked through, so a middleware around
	// a router (`Handle(p, logMW(sub))`) is no route either, and a local holding
	// one is judged by its assignment. A router behind a strip wrapper is
	// declined here and taken by the mount pattern; a strip wrapper around a
	// non-router (a FileServer) stays a route. Empty means every handler
	// argument is a handler.
	RouterHandlerTypeRegex string `yaml:"routerHandlerTypeRegex,omitempty" json:"routerHandlerTypeRegex,omitempty"`

	// Extraction hints
	MethodFromCall    bool `yaml:"methodFromCall,omitempty" json:"methodFromCall,omitempty"`       // Extract method from function name
	MethodFromHandler bool `yaml:"methodFromHandler,omitempty" json:"methodFromHandler,omitempty"` // Extract method from handler function name
	MethodFromPath    bool `yaml:"methodFromPath,omitempty" json:"methodFromPath,omitempty"`       // Extract method from a leading verb in the path arg (Go 1.22 ServeMux: "GET /users/{id}")

	// MethodFromArg reads the verb from the argument at MethodArgIndex, which may
	// name SEVERAL, comma-separated: a house router's `Methods("GET,POST", path,
	// h)` registers both, and one route per verb is emitted. Without this a
	// registrar whose verb travels as an argument had no way to say so and fell
	// back to the POST default (issue #221).
	//
	// It is worth stating explicitly even though MethodArgIndex was already read
	// as a fallback: that read is implicit (the index defaults to 0, so it
	// inspects the first argument of every verb-less pattern) and it accepts only
	// a single verb.
	MethodFromArg bool `yaml:"methodFromArg,omitempty" json:"methodFromArg,omitempty"`

	// MethodArgVariadic reads a verb from every argument at MethodArgIndex and
	// after it, for a registrar that takes them as a variadic parameter:
	// gorilla/mux's `Methods("GET", "POST")`, or `Methods(verbs...)` (issue
	// #870). An argument that names no verb the analysis can read is left out.
	MethodArgVariadic bool `yaml:"methodArgVariadic,omitempty" json:"methodArgVariadic,omitempty"`

	// Method is the one verb a call registers by its nature, for a registrar
	// that names it nowhere: httprouter's `ServeFiles(path, fs)` always serves
	// GET, with the verb in neither the call name nor an argument, so without
	// this the route fell to the POST default or, with no handler, vanished.
	//
	// It is an explicit verb source (golden rule #8): the route is marked
	// MethodExplicit, so `switch r.Method` splitting and name inference stay
	// off. It outranks MethodFromCall/MethodFromArg when a hand-written config
	// sets both, because a pattern that fixes its verb has nothing left to read.
	Method string `yaml:"method,omitempty" json:"method,omitempty"`

	// FileServer marks a call that serves files from a file system rather than
	// running a handler, so its operation answers with file bytes and a
	// not-found. It is separate from a missing handler argument: a handlerless
	// registrar that is not a file server (a redirect, say) must not inherit
	// file responses just because it has no handler to read.
	FileServer bool `yaml:"fileServer,omitempty" json:"fileServer,omitempty"`

	// PathCatchAll names the catch-all parameter a registrar appends to the
	// path it is given: gin's `Static("/assets", dir)` serves `/assets/*filepath`,
	// echo's `Static("/static", dir)` serves `/static*`, yet the call names only
	// the prefix. httprouter's ServeFiles needs none of this because its caller
	// writes `/*filepath` into the literal.
	//
	// It is appended to the registration's own path, after that path resolves
	// and before any group prefix is joined, so a mount composes exactly as for
	// a literal catch-all. A trailing slash on the prefix is absorbed rather
	// than doubled.
	PathCatchAll string `yaml:"pathCatchAll,omitempty" json:"pathCatchAll,omitempty"`

	PathFromArg    bool `yaml:"pathFromArg,omitempty" json:"pathFromArg,omitempty"`       // Extract path from argument
	HandlerFromArg bool `yaml:"handlerFromArg,omitempty" json:"handlerFromArg,omitempty"` // Extract handler from argument

	// PathFromMount marks a registration that takes no path of its own: the
	// path is the enclosing mount prefix. fiber v3's
	// `RouteChain("/events").Get(h)` stores "/events" on the chain and the
	// verb call takes only the handler. The route is documented only below
	// that mount; with no mount it is not documented at "/" (issue #1123).
	PathFromMount bool `yaml:"pathFromMount,omitempty" json:"pathFromMount,omitempty"`

	// Method extraction configuration
	MethodExtraction *MethodExtractionConfig `yaml:"methodExtraction,omitempty" json:"methodExtraction,omitempty"`

	// Package/type filtering: narrow this pattern by where the call is MADE and
	// what it is made on. Each list is a set of alternatives, an empty list is no
	// constraint, and they are include filters. See callScope (call_scope.go).
	CallerPkgPatterns      []string `yaml:"callerPkgPatterns,omitempty" json:"callerPkgPatterns,omitempty"`
	CallerRecvTypePatterns []string `yaml:"callerRecvTypePatterns,omitempty" json:"callerRecvTypePatterns,omitempty"`
	CalleePkgPatterns      []string `yaml:"calleePkgPatterns,omitempty" json:"calleePkgPatterns,omitempty"`
	CalleeRecvTypePatterns []string `yaml:"calleeRecvTypePatterns,omitempty" json:"calleeRecvTypePatterns,omitempty"`

	// configLayer marks an entry a config FILE added over the built-in list
	// (issue #571): 0 for a built-in, and one more than the highest layer
	// already present for each file loaded on top, so a later file outranks an
	// earlier one as well as the built-ins. Route matchers pick the most
	// specific pattern rather than the first, so without it a user's pattern
	// would lose every overlap to a more specific built-in and have its
	// extraction overwritten. Set by layerFrameworkLists; never read from or
	// written to a file.
	ConfigLayer int `yaml:"-" json:"configLayer,omitempty"`
}

// HandlerArgIndexFor resolves which argument of a registration call holds the
// handler, given how many arguments that call actually has. It reports false
// when the call carries no such argument, so callers replace the old
// `len(args) > HandlerArgIndex` bound check with it rather than adding to it.
//
// The resolved index is never before HandlerArgIndex: on a variadic registrar a
// call with no middleware has its handler exactly there, and clamping keeps a
// malformed one-argument call from resolving the handler to the path.
func (p *RoutePattern) HandlerArgIndexFor(nargs int) (int, bool) {
	idx := p.HandlerArgIndex
	// Rejected before the variadic adjustment, not after: a negative index names
	// no argument, and letting it fall through would turn "there is no handler
	// here" into "the handler is the last argument" — attributing one where the
	// config said there is none. Both fields are user-editable, so the
	// combination is reachable from a hand-written config.
	if idx < 0 {
		return 0, false
	}
	if p.HandlerArgFromEnd && nargs-1 > idx {
		idx = nargs - 1
	}
	if idx >= nargs {
		return 0, false
	}
	return idx, true
}

// RequestBodyPattern defines how to extract request body information
type RequestBodyPattern struct {
	// Function call patterns to match
	CallRegex         string `yaml:"callRegex,omitempty" json:"callRegex,omitempty"`
	FunctionNameRegex string `yaml:"functionNameRegex,omitempty" json:"functionNameRegex,omitempty"`
	RecvType          string `yaml:"recvType,omitempty" json:"recvType,omitempty"`
	RecvTypeRegex     string `yaml:"recvTypeRegex,omitempty" json:"recvTypeRegex,omitempty"`

	// Argument extraction hints
	TypeArgIndex int `yaml:"typeArgIndex,omitempty" json:"typeArgIndex,omitempty"` // Which arg contains type info

	// Extraction hints
	TypeFromArg    bool `yaml:"typeFromArg,omitempty" json:"typeFromArg,omitempty"`       // Extract type from argument
	TypeFromReturn bool `yaml:"typeFromReturn,omitempty" json:"typeFromReturn,omitempty"` // Extract type from return value
	Deref          bool `yaml:"deref,omitempty" json:"deref,omitempty"`                   // Dereference pointer types

	// DefaultContentType overrides Defaults.RequestContentType when set — e.g.
	// "application/xml" for gin's BindXML/ShouldBindXML, or
	// "application/x-www-form-urlencoded" for BindForm.
	DefaultContentType string `yaml:"defaultContentType,omitempty" json:"defaultContentType,omitempty"`

	// MediaTypeArgIndex is the argument that selects the binder/format when one
	// call serves several representations — gin's `c.MustBindWith(&in, binding.XML)`
	// puts the binder at index 1. Consulted only when MediaTypeBindings is set.
	MediaTypeArgIndex int `yaml:"mediaTypeArgIndex,omitempty" json:"mediaTypeArgIndex,omitempty"`

	// MediaTypeBindings maps a binder symbol at MediaTypeArgIndex (matched by
	// declaring package and name, following local variables and wrapper
	// parameters) to the request media type it decodes, or marks it NonBody so
	// parameter-only binders (gin's binding.Query, binding.Header) emit no
	// requestBody (issue #1080). When the argument matches no entry (a custom
	// or dynamic binder), DefaultContentType / Defaults.RequestContentType applies.
	MediaTypeBindings []MediaTypeBinding `yaml:"mediaTypeBindings,omitempty" json:"mediaTypeBindings,omitempty"`

	// NoBodyForGetMethods makes the pattern decline a GET route: the call reads its
	// parameters there, and only reads a body on the other methods — gin's
	// `c.Bind`.
	NoBodyForGetMethods bool `yaml:"noBodyForGetMethods,omitempty" json:"noBodyForGetMethods,omitempty"`

	// HideUnprovedNames lists no field names in an XML or YAML body, nor in a
	// form or TOML body that lays out unlike its schema (see hidesNames).
	HideUnprovedNames bool `yaml:"hideUnprovedNames,omitempty" json:"hideUnprovedNames,omitempty"`

	// Body-source verification. When RequireRequestSource is true, the
	// matcher only accepts the call if its data source can be traced back to
	// a request-context body accessor (see FrameworkConfig.RequestContext).
	// Use BodyFromReceiver for chained decoders like *json.Decoder.Decode,
	// whose source is the argument given to json.NewDecoder. Otherwise the
	// source is taken from Args[BodySourceArgIndex].
	RequireRequestSource bool `yaml:"requireRequestSource,omitempty" json:"requireRequestSource,omitempty"`
	BodyFromReceiver     bool `yaml:"bodyFromReceiver,omitempty" json:"bodyFromReceiver,omitempty"`
	BodySourceArgIndex   int  `yaml:"bodySourceArgIndex,omitempty" json:"bodySourceArgIndex,omitempty"`

	// Context-aware validation
	AllowForGetMethods bool `yaml:"allowForGetMethods,omitempty" json:"allowForGetMethods,omitempty"` // Allow this pattern for GET/HEAD methods

	// Package/type filtering: narrow this pattern by where the call is MADE and
	// what it is made on. Each list is a set of alternatives, an empty list is no
	// constraint, and they are include filters. See callScope (call_scope.go).
	CallerPkgPatterns      []string `yaml:"callerPkgPatterns,omitempty" json:"callerPkgPatterns,omitempty"`
	CallerRecvTypePatterns []string `yaml:"callerRecvTypePatterns,omitempty" json:"callerRecvTypePatterns,omitempty"`
	CalleePkgPatterns      []string `yaml:"calleePkgPatterns,omitempty" json:"calleePkgPatterns,omitempty"`
	CalleeRecvTypePatterns []string `yaml:"calleeRecvTypePatterns,omitempty" json:"calleeRecvTypePatterns,omitempty"`
}

// MediaTypeBinding maps a binder symbol passed as an argument — gin's
// `binding.JSON`, `binding.Form`, `binding.Query` — to the request media type
// it decodes, or marks it as a non-body binder (issue #1080).
type MediaTypeBinding struct {
	// PkgRegex matches the symbol's declaring package path (e.g.
	// `^github\.com/gin-gonic/gin/binding$`). Empty matches any package.
	PkgRegex string `yaml:"pkgRegex,omitempty" json:"pkgRegex,omitempty"`
	// NameRegex matches the symbol's name (e.g. `^JSON$`, `^(Form|FormPost)$`).
	NameRegex string `yaml:"nameRegex" json:"nameRegex"`
	// ContentType is the OpenAPI media type this binder decodes. Ignored when
	// NonBody is true.
	ContentType string `yaml:"contentType,omitempty" json:"contentType,omitempty"`
	// NonBody marks a binder that reads parameters rather than a request body
	// (gin's binding.Query, binding.Header), so a RequestBodyPattern declines
	// the call instead of emitting a false requestBody.
	NonBody bool `yaml:"nonBody,omitempty" json:"nonBody,omitempty"`
	// NoBodyForGetMethods is NonBody on a GET route only: gin's binding.Form.
	NoBodyForGetMethods bool `yaml:"noBodyForGetMethods,omitempty" json:"noBodyForGetMethods,omitempty"`
}

// ResponsePattern defines how to extract response information
type ResponsePattern struct {
	// Function call patterns to match
	CallRegex         string `yaml:"callRegex,omitempty" json:"callRegex,omitempty"`
	FunctionNameRegex string `yaml:"functionNameRegex,omitempty" json:"functionNameRegex,omitempty"`
	RecvType          string `yaml:"recvType,omitempty" json:"recvType,omitempty"`
	RecvTypeRegex     string `yaml:"recvTypeRegex,omitempty" json:"recvTypeRegex,omitempty"`

	// Argument extraction hints
	StatusArgIndex int `yaml:"statusArgIndex,omitempty" json:"statusArgIndex,omitempty"` // Which arg contains status code
	TypeArgIndex   int `yaml:"typeArgIndex,omitempty" json:"typeArgIndex,omitempty"`     // Which arg contains type info

	// Extraction hints
	StatusFromArg bool `yaml:"statusFromArg,omitempty" json:"statusFromArg,omitempty"` // Extract status from argument
	TypeFromArg   bool `yaml:"typeFromArg,omitempty" json:"typeFromArg,omitempty"`     // Extract type from argument
	Deref         bool `yaml:"deref,omitempty" json:"deref,omitempty"`                 // Dereference pointer types
	// DefaultStatus specifies a fallback status code when it can't be extracted from args
	DefaultStatus int `yaml:"defaultStatus,omitempty" json:"defaultStatus,omitempty"`
	// DefaultContentType overrides the config default content type when set
	DefaultContentType string `yaml:"defaultContentType,omitempty" json:"defaultContentType,omitempty"`

	// DropUnresolvedDestination turns the write-destination gate from
	// permissive into strict FOR THIS PATTERN: an encode whose destination
	// cannot be resolved is dropped instead of kept.
	//
	// The default is permissive on purpose — an unresolvable destination is
	// usually a resolution gap, not evidence of a non-response, and dropping on
	// it would lose real bodies. That bet is only safe when the pattern is
	// already likely to be a response: a JSON encoder in a web handler almost
	// always is. It inverts for the formats a project mostly uses AWAY from the
	// wire — measured on a large real project, every yaml encode reached from a
	// route wrote to a buffer or a file (a workflow serializer, a migration
	// dumper) and not one wrote a response. Keeping those on an unresolved
	// destination documents endpoints that answer YAML and do not exist
	// (issue #354).
	//
	// It costs the encodes that reach the response THROUGH a buffer, which the
	// gate cannot see either way — issue #471; recovering those is what would
	// let this be turned back off.
	DropUnresolvedDestination bool `yaml:"dropUnresolvedDestination,omitempty" json:"dropUnresolvedDestination,omitempty"`

	// RequireResponseDestination gates the pattern on write-destination: the
	// encoded value is only a response when its destination writer traces (via
	// parameters, assignments, struct construction) to the HTTP response writer
	// described by ResponseContext. Disambiguates generic encoders
	// (json.NewEncoder(x).Encode(v)) that may write to a bytes.Buffer, a hash, a
	// log — not the response. Symmetric with RequestBodyPattern.RequireRequestSource.
	RequireResponseDestination bool `yaml:"requireResponseDestination,omitempty" json:"requireResponseDestination,omitempty"`
	// DestFromAnyArg satisfies RequireResponseDestination when ANY argument of the
	// call traces to the response writer, instead of one named position.
	//
	// It exists for catch-all patterns, which match helpers with no agreed
	// signature — `render.JSON(w, r, v)`, `writeJSON(w, status, v)`, `c.JSON(status,
	// v)` — so no single DestArgIndex describes them. What IS true of all of them is
	// that a helper which writes the response must have been handed the writer
	// somewhere. A call where no argument reaches it is not writing this response
	// (issue #302).
	//
	// Deliberately conservative in the same way ShouldDrop is: an argument whose
	// provenance cannot be resolved counts as possibly-the-writer, so the pattern
	// keeps matching rather than dropping a real response on ignorance.
	//
	// The name is a guess where the helper's own code is read, and that code wins:
	// an argument it sends as the status is no body, and a body it writes has the
	// status it writes it with (issue #1290).
	DestFromAnyArg bool `yaml:"destFromAnyArg,omitempty" json:"destFromAnyArg,omitempty"`
	// DestFromReceiver resolves the write destination from the encoder factory
	// receiver — for json.NewEncoder(x).Encode(v), the destination is
	// NewEncoder's first argument x. Mirrors RequestBodyPattern.BodyFromReceiver.
	DestFromReceiver bool `yaml:"destFromReceiver,omitempty" json:"destFromReceiver,omitempty"`

	// ContentTypeFromHeaderWrite marks the pattern whose matching and media
	// type both come from ResponseContext.ContentTypeWrites, because neither
	// can be expressed as a regex over the callee: the call is recognised by
	// its header-NAME argument, and its media type read from the value beside
	// it.
	ContentTypeFromHeaderWrite bool `yaml:"contentTypeFromHeaderWrite,omitempty" json:"contentTypeFromHeaderWrite,omitempty"`

	// RawBody marks a call that writes its argument's BYTES verbatim —
	// `w.Write(b)`, gin's `c.Data`, echo's `c.Blob`. The Go type of what it
	// writes is a byte slice, which states no media type, so a body it writes
	// untransformed takes the media type the handler declares for that status
	// (a `Content-Type` header write, or ContentTypeArgIndex) rather than
	// Defaults.ResponseContentType. Bytes traced back through a
	// ResponseContext.BodyTransforms serializer are not raw: they are that
	// serializer's document (issue #544).
	RawBody bool `yaml:"rawBody,omitempty" json:"rawBody,omitempty"`

	// SetsContentType marks a call that writes the Content-Type header itself,
	// replacing one the handler set before it — fiber's `c.JSON` calls
	// SetContentType unconditionally. A serializer without it leaves the
	// header to the handler: net/http's json.Encoder writes none, and gin's
	// and echo's renderers set theirs only when none is set. A Content-Type
	// declared ahead of such a call is the media type its body goes out
	// under (issue #652), so this is what stops that declaration being
	// adopted where the server overwrites it.
	SetsContentType bool `yaml:"setsContentType,omitempty" json:"setsContentType,omitempty"`

	// DefersHeaders marks a status-only call that records the status without
	// sending the headers: they go out with the first body write, so a
	// Content-Type set after the call still reaches the client. gin's
	// `c.Status` and its writer's WriteHeader, fiber's `c.Status` and chi's
	// `render.Status` work this way. Without it a status write commits the
	// headers, as net/http's WriteHeader and echo's Response.WriteHeader do,
	// and a declaration after it is ignored.
	DefersHeaders bool `yaml:"defersHeaders,omitempty" json:"defersHeaders,omitempty"`

	// DeclaredContentType is the media type a responder declares in the
	// Content-Type header itself before writing its body — a derived
	// `func (r responder) Problem(w, status, v)` that sets
	// application/problem+json and then encodes v. The call sends its body
	// under that type whatever its caller declared, so it implies
	// SetsContentType.
	//
	// Not DefaultContentType: that one makes the call a serializer OF its
	// media type (see serializerCovers), which would turn every other
	// declaration of the type tentative — and a declaration beside a body
	// it does not describe is dropped.
	DeclaredContentType string `yaml:"declaredContentType,omitempty" json:"declaredContentType,omitempty"`

	// DefaultContentTypeIfUnset makes DefaultContentType a fallback rather than
	// a statement: the call sets that media type only when the response has no
	// Content-Type yet, so a handler's own declaration ahead of it is what the
	// body goes out under. fiber's `c.SendString` writes the body alone and
	// leaves fasthttp's text/plain default to apply; gin's and echo's
	// `c.String` write theirs through a `writeContentType` that sets the header
	// only when it is empty. A call that overwrites the header (chi's
	// `render.PlainText`, fiber's `c.JSON`) is not this — it stays a fixed
	// DefaultContentType or SetsContentType.
	//
	// Such a body adopts a declaration whatever media type it names, including
	// the ones a serializer produces (see ResponseInfo.DeclarationOnly): the
	// call leaves a header that is already set alone.
	DefaultContentTypeIfUnset bool `yaml:"defaultContentTypeIfUnset,omitempty" json:"defaultContentTypeIfUnset,omitempty"`

	// SerializedBodyOnly marks a derived responder whose body parameter is
	// forwarded into a RawBody write: the method writes whatever bytes its
	// caller hands it. Those bytes are a document only where the caller
	// produced them with a BodyTransforms serializer (`bs := json.Marshal(v);
	// b.Blob(201, bs)` sends v), and that is a fact about each call site. Where
	// they are not, the call contributes no body: their media type is the one
	// the method declares before writing, or the server's sniff, and the walk
	// inside the method documents that — a body here would repeat it under the
	// JSON default (issue #645).
	SerializedBodyOnly bool `yaml:"serializedBodyOnly,omitempty" json:"serializedBodyOnly,omitempty"`

	// SniffContentType and UndeclaredContentType say what media type a RawBody
	// writer's server sends when the handler declares none. Without either, the
	// bytes were documented as the byte slice's JSON rendering — a base64
	// string under the default media type — which nothing on the wire ever is
	// (issue #596).
	//
	// SniffContentType: the server sniffs the first bytes written, as net/http
	// does with http.DetectContentType (and so gin's and echo's writers, which
	// write through it). A constant argument is sniffed exactly as the server
	// will; anything else depends on bytes the analysis cannot see.
	//
	// UndeclaredContentType: the server sends this media type whatever the
	// bytes are — fasthttp's `text/plain; charset=utf-8`.
	SniffContentType      bool   `yaml:"sniffContentType,omitempty" json:"sniffContentType,omitempty"`
	UndeclaredContentType string `yaml:"undeclaredContentType,omitempty" json:"undeclaredContentType,omitempty"`

	// TypeFromResult takes the body type from the call's own RESULT rather
	// than from an argument: the value a framework's error handler renders
	// when the handler returns it — echo's `echo.NewHTTPError(code, msg)` is
	// serialized as the *echo.HTTPError it constructs (issue #556). Deref
	// strips the pointer as it does for an argument.
	TypeFromResult bool `yaml:"typeFromResult,omitempty" json:"typeFromResult,omitempty"`

	// ContentTypeFromArg reads the media type from the call's argument at
	// ContentTypeArgIndex — gin's `c.Data(code, contentType, data)`, echo's
	// `c.Blob(code, contentType, b)`. The call states what it writes, so that
	// replaces Defaults.ResponseContentType, and raw bytes written under a media
	// type no serializer describes are documented as binary.
	ContentTypeFromArg  bool `yaml:"contentTypeFromArg,omitempty" json:"contentTypeFromArg,omitempty"`
	ContentTypeArgIndex int  `yaml:"contentTypeArgIndex,omitempty" json:"contentTypeArgIndex,omitempty"`

	// ImplicitStatus is the status a body from this pattern takes when no
	// explicit status write claims it during pairing. It overrides the
	// framework-wide ResponseContext.ImplicitStatus, which is 0 for routers
	// whose renderers always carry a status.
	ImplicitStatus int `yaml:"implicitStatus,omitempty" json:"implicitStatus,omitempty"`

	// OpaqueBody says this call writes a body whose content is BYTES rather
	// than a Go value serialised into them — `csv.NewWriter(w).Write(row)`,
	// `io.Copy(w, f)`. Such a call carries no body type to resolve and no
	// status of its own, which is the exact combination ExtractResponse treats
	// as "nothing to document" and drops. It IS something to document: the
	// operation returns a body, of the pattern's content type, and its schema
	// says bytes instead of naming a Go type that was never encoded
	// (issue #517).
	OpaqueBody bool `yaml:"opaqueBody,omitempty" json:"opaqueBody,omitempty"`

	// TextBody says this call writes TEXT that no argument types: a rendered
	// template (`c.Render(200, "page", data)`), or the status message fiber's
	// `c.SendStatus(404)` sends as the body. The schema is a string. Reading it
	// off an argument instead would type the page as the data that fills it
	// (issue #578).
	TextBody bool `yaml:"textBody,omitempty" json:"textBody,omitempty"`

	// Package/type filtering: narrow this pattern by where the call is MADE and
	// what it is made on. Each list is a set of alternatives, an empty list is no
	// constraint, and they are include filters. See callScope (call_scope.go).
	CallerPkgPatterns      []string `yaml:"callerPkgPatterns,omitempty" json:"callerPkgPatterns,omitempty"`
	CallerRecvTypePatterns []string `yaml:"callerRecvTypePatterns,omitempty" json:"callerRecvTypePatterns,omitempty"`
	CalleePkgPatterns      []string `yaml:"calleePkgPatterns,omitempty" json:"calleePkgPatterns,omitempty"`
	CalleeRecvTypePatterns []string `yaml:"calleeRecvTypePatterns,omitempty" json:"calleeRecvTypePatterns,omitempty"`
}

// ParamPattern defines how to extract parameter information
type ParamPattern struct {
	// Function call patterns to match
	CallRegex         string `yaml:"callRegex,omitempty" json:"callRegex,omitempty"`
	FunctionNameRegex string `yaml:"functionNameRegex,omitempty" json:"functionNameRegex,omitempty"`
	RecvType          string `yaml:"recvType,omitempty" json:"recvType,omitempty"`
	RecvTypeRegex     string `yaml:"recvTypeRegex,omitempty" json:"recvTypeRegex,omitempty"`

	// Parameter location and extraction. Besides the four OpenAPI locations,
	// ParamIn accepts three sentinels that the mapper resolves into a request
	// body rather than a parameter (see resolveFormParams):
	//   paramInForm      — a form value, ambiguous between query and body until
	//                      the HTTP method is known (issue #171)
	//   paramInPostForm  — a form value read from the body only, dropped when the
	//                      operation has no form body
	//   paramInFormFile  — a file part; contributes a binary property and makes
	//                      the body multipart (issue #207)
	//   paramInMultipart — a marker call (ParseMultipartForm/MultipartForm) that
	//                      only says "the body is multipart"; emits no parameter
	ParamIn       string `yaml:"paramIn,omitempty" json:"paramIn,omitempty"`             // path, query, header, cookie, form, formFile, multipart
	ParamArgIndex int    `yaml:"paramArgIndex,omitempty" json:"paramArgIndex,omitempty"` // Which arg contains parameter
	TypeArgIndex  int    `yaml:"typeArgIndex,omitempty" json:"typeArgIndex,omitempty"`   // Which arg contains type info

	// Extraction hints
	TypeFromArg bool `yaml:"typeFromArg,omitempty" json:"typeFromArg,omitempty"` // Extract type from argument
	Deref       bool `yaml:"deref,omitempty" json:"deref,omitempty"`             // Dereference pointer types

	// Multi marks an accessor that returns MANY values for one key —
	// `c.QueryArray("tag")`, `r.URL.Query()["tag"]`, `Header.Values(k)`. The
	// parameter is the same parameter; what differs is that the client may
	// repeat it, so the schema becomes an array of the single-value type.
	// OpenAPI's default style for query and header (form/simple, explode true)
	// already describes the repeated-key form, so nothing else has to be said.
	Multi bool `yaml:"multi,omitempty" json:"multi,omitempty"`

	// DefaultArgIndex names the argument holding this accessor's fallback value
	// — the "1" in `c.DefaultQuery("page", "1")`. A literal there becomes the
	// schema's `default`, and the parameter is no longer required: the handler
	// has said what it does when the client omits it.
	//
	// Zero means "no default", which is unambiguous because index 0 is always
	// the parameter NAME; a fallback can never be the first argument.
	DefaultArgIndex int `yaml:"defaultArgIndex,omitempty" json:"defaultArgIndex,omitempty"`

	// TypeParam names the type parameter of a generic accessor that is the type
	// it parses the value to: the "T" of `func QueryParam[T any](…) (T, error)`,
	// so `echo.QueryParam[int](c, "page")` is an integer. Only integers, floats
	// and booleans are read: any other type is parsed from text by rules of its
	// own (a time layout, UnmarshalText), and the parameter stays a string.
	TypeParam string `yaml:"typeParam,omitempty" json:"typeParam,omitempty"`

	// NameFromMapKey extracts parameter names from the string-literal keys used
	// to index this call's map result inside the handler, rather than from a
	// call argument. This is the gorilla/mux idiom `mux.Vars(r)["id"]`, where
	// the parameter name is a map key, not an argument. Only keys that also
	// appear as `{placeholder}` segments in the route path are emitted.
	NameFromMapKey bool `yaml:"nameFromMapKey,omitempty" json:"nameFromMapKey,omitempty"`

	// StructBindings makes this a whole-struct binding: the call fills the
	// struct at TypeArgIndex — `c.ShouldBindQuery(&q)`, `c.QueryParser(&q)` —
	// and the struct's tags, not a call argument, name the parameters. Each
	// entry reads one tag key into one location, so a binder that fills several
	// locations from one struct (echo's Bind: `param` and `query`) lists one
	// entry per key. ParamIn and ParamArgIndex are not consulted (issue #355).
	StructBindings []StructBinding `yaml:"structBindings,omitempty" json:"structBindings,omitempty"`

	// ExcludeRecvOriginRegex rejects the match when the receiver's ORIGIN — the
	// calls it is chained onto, or the assignment a variable receiver came from —
	// is a type matching this regex.
	//
	// It exists because some types sit on both sides of an exchange:
	// `net/http.Header` is the header map of the request and of the response
	// alike, so `Get` on it only reads a request parameter by provenance.
	// `r.Header.Get(k)` reads what a client sent; `w.Header().Get(k)` and
	// `c.Response().Header().Get(k)` read back what the server is about to send,
	// and documenting those tells clients to send a header the API never looks at.
	//
	// Provenance, not type: an origin that does not resolve keeps the parameter
	// (golden rule #7 — only a proven response origin drops it).
	ExcludeRecvOriginRegex string `yaml:"excludeRecvOriginRegex,omitempty" json:"excludeRecvOriginRegex,omitempty"`

	// RequireRequestOrigin keeps the read only when its receiver can come from
	// the request: a value of a RequestContext type, directly or through the
	// calls, fields, variables and parameters it was reached by. It drops a read
	// whose receiver was provably built elsewhere — `url.Parse(cfg).Query()`, a
	// url.Values literal — and keeps one it cannot place (issue #552).
	RequireRequestOrigin bool `yaml:"requireRequestOrigin,omitempty" json:"requireRequestOrigin,omitempty"`

	// Package/type filtering: narrow this pattern by where the call is MADE and
	// what it is made on. Each list is a set of alternatives, an empty list is no
	// constraint, and they are include filters. See callScope (call_scope.go).
	CallerPkgPatterns      []string `yaml:"callerPkgPatterns,omitempty" json:"callerPkgPatterns,omitempty"`
	CallerRecvTypePatterns []string `yaml:"callerRecvTypePatterns,omitempty" json:"callerRecvTypePatterns,omitempty"`
	CalleePkgPatterns      []string `yaml:"calleePkgPatterns,omitempty" json:"calleePkgPatterns,omitempty"`
	CalleeRecvTypePatterns []string `yaml:"calleeRecvTypePatterns,omitempty" json:"calleeRecvTypePatterns,omitempty"`
}

// StructBinding is one tag key a whole-struct binder reads, and where the
// values it names come from. See ParamPattern.StructBindings.
type StructBinding struct {
	// Tag is the struct-tag key naming the parameter: `form`, `uri`, `query`.
	Tag string `yaml:"tag" json:"tag"`
	// In is the OpenAPI location the tag reads from: path, query, header, cookie.
	In string `yaml:"in" json:"in"`
	// UntaggedByName binds an exported field with no such tag under its Go
	// field name, which is what gin's and fiber's binders do. Without it an
	// untagged field binds nothing (echo).
	UntaggedByName bool `yaml:"untaggedByName,omitempty" json:"untaggedByName,omitempty"`
	// Methods limits the binding to routes with one of these HTTP methods —
	// echo's Bind reads the query string only for GET, DELETE and HEAD. Empty
	// means every method.
	Methods []string `yaml:"methods,omitempty" json:"methods,omitempty"`
	// InsteadOfBody marks parameters the call reads only where it reads no body:
	// gin's ShouldBind takes the query string on GET. A route whose verb is a
	// guess (gin's Any) stands for the other verbs too and is documented with
	// the body, so it doesn't get them.
	InsteadOfBody bool `yaml:"insteadOfBody,omitempty" json:"insteadOfBody,omitempty"`

	// SourceRegex makes the location depend on what the binder decodes FROM.
	// A decoder handed a map — gorilla/schema's `Decode(&q, src)` — reads
	// whatever it is given, so `r.URL.Query()` binds query parameters and
	// `r.PostForm` a form body. The binding applies only when the argument at
	// SourceArgIndex is produced by a call or field whose name matches, and
	// is not provably built outside the request (`u.Query()` on a URL parsed
	// from configuration documents nothing). Empty means no source check
	// (issue #602).
	//
	// When SourcePkgRegex is also set, the argument at SourceArgIndex is matched
	// as a package-qualified binder symbol (e.g. gin's `binding.Query` in
	// `c.ShouldBindWith(&q, binding.Query)`) by its declaring package and name
	// rather than as a request-derived data map (issue #1080).
	SourcePkgRegex string `yaml:"sourcePkgRegex,omitempty" json:"sourcePkgRegex,omitempty"`
	SourceRegex    string `yaml:"sourceRegex,omitempty" json:"sourceRegex,omitempty"`
	SourceArgIndex int    `yaml:"sourceArgIndex,omitempty" json:"sourceArgIndex,omitempty"`

	// OptionRequired and OptionDefault read the binder's own tag options:
	// gorilla/schema's `schema:"page,required"` and `schema:"page,default:1"`.
	// OptionDefault is the option's prefix, separator included; its value
	// becomes the schema's `default` and clears `required`, as a fallback the
	// handler supplies does. Empty means the binder has no such option.
	OptionRequired string `yaml:"optionRequired,omitempty" json:"optionRequired,omitempty"`
	OptionDefault  string `yaml:"optionDefault,omitempty" json:"optionDefault,omitempty"`
}

// StripWrapper names a call that serves a handler with a prefix removed from
// the request path, such as `http.StripPrefix(prefix, h)`. See
// MountPattern.StripWrappers.
type StripWrapper struct {
	// CallRegex matches the wrapper function's name, CalleePkgRegex the
	// package it is declared in. Both are required to match.
	CallRegex      string `yaml:"callRegex" json:"callRegex"`
	CalleePkgRegex string `yaml:"calleePkgRegex" json:"calleePkgRegex"`
	// PathArgIndex is the stripped prefix, HandlerArgIndex the wrapped handler.
	// The wrapped handler is judged against the owning pattern's
	// RouterArgTypeRegex, which is why a stripped FileServer is no mount.
	PathArgIndex    int `yaml:"pathArgIndex" json:"pathArgIndex"`
	HandlerArgIndex int `yaml:"handlerArgIndex" json:"handlerArgIndex"`
}

// MountPattern defines how to extract mount/subrouter information
type MountPattern struct {
	// Function call patterns to match
	CallRegex         string `yaml:"callRegex,omitempty" json:"callRegex,omitempty"`
	FunctionNameRegex string `yaml:"functionNameRegex,omitempty" json:"functionNameRegex,omitempty"`
	RecvType          string `yaml:"recvType,omitempty" json:"recvType,omitempty"`
	RecvTypeRegex     string `yaml:"recvTypeRegex,omitempty" json:"recvTypeRegex,omitempty"`

	// Argument extraction hints
	PathArgIndex   int `yaml:"pathArgIndex,omitempty" json:"pathArgIndex,omitempty"`     // Which arg contains mount path
	RouterArgIndex int `yaml:"routerArgIndex,omitempty" json:"routerArgIndex,omitempty"` // Which arg contains router

	// Extraction hints
	PathFromArg   bool `yaml:"pathFromArg,omitempty" json:"pathFromArg,omitempty"`     // Extract path from argument
	RouterFromArg bool `yaml:"routerFromArg,omitempty" json:"routerFromArg,omitempty"` // Extract router from argument
	IsMount       bool `yaml:"isMount,omitempty" json:"isMount,omitempty"`             // This is a mount operation

	// RouterArgTypeRegex gates the pattern on the TYPE of the router argument.
	// Required where one call registers both routes and mounts: net/http's
	// `mux.Handle(path, h)` takes a plain handler *and* a mounted sub-router,
	// and matching on the call name alone would swallow every ordinary route
	// (issue #138). A pass-through wrapper is looked through, so
	// `http.StripPrefix("/api", api)` is judged by the router inside it.
	// Empty means the pattern does not discriminate on the argument type.
	RouterArgTypeRegex string `yaml:"routerArgTypeRegex,omitempty" json:"routerArgTypeRegex,omitempty"`

	// JoinEmptyPath keeps a mount whose path is empty. fiber v3
	// `RouteChain("")` still serves at the enclosing prefix, and at `/` on
	// the app, so the empty path has to join. Other mounts with an empty
	// path keep the earlier prefix and do not join (issue #1123).
	JoinEmptyPath bool `yaml:"joinEmptyPath,omitempty" json:"joinEmptyPath,omitempty"`

	// PathCatchAll makes this mount a route of its own when a handler is
	// registered on its result without a path: gorilla/mux's
	// `r.PathPrefix("/files/").Handler(h)` serves every path under /files/. It
	// names the catch-all parameter appended to the prefix, as
	// RoutePattern.PathCatchAll does. A registration that has a path, and one on
	// a mount further in (`PathPrefix("/api").Subrouter()`), are not affected.
	PathCatchAll string `yaml:"pathCatchAll,omitempty" json:"pathCatchAll,omitempty"`

	// StripWrappers make the pattern a STRIPPED mount (issue #696): it matches
	// only when its router argument is one of these wrapper calls around a
	// router — inline, or a local the call is assigned to — and the mount path
	// is the prefix the wrapper strips, not a path of the matched call.
	//
	// It exists for routers that never strip what they matched. gorilla/mux's
	// `PathPrefix("/api").Handler(sub)` only gates dispatch: sub sees the full
	// request path, so its `/users` route is served at `/users` and composing
	// `/api` in front of it would document a path nothing serves. Only
	// `.Handler(http.StripPrefix("/api", sub))` serves sub's routes under the
	// prefix, and the prefix is the one the wrapper removes from the request
	// path the router received — the whole path matched so far, which is why
	// the stripped prefix REPLACES the enclosing one rather than joining it.
	// Empty means an ordinary mount.
	StripWrappers []StripWrapper `yaml:"stripWrappers,omitempty" json:"stripWrappers,omitempty"`

	// StripPathRegex limits a stripped mount to calls whose own path, the one at
	// PathArgIndex, matches: gin's `Any("/v/*p", …)` hands the router every path
	// below /v, `Any("/v/users", …)` that one alone, so the latter is a route.
	StripPathRegex string `yaml:"stripPathRegex,omitempty" json:"stripPathRegex,omitempty"`

	// Package/type filtering: narrow this pattern by where the call is MADE and
	// what it is made on. Each list is a set of alternatives, an empty list is no
	// constraint, and they are include filters. See callScope (call_scope.go).
	CallerPkgPatterns      []string `yaml:"callerPkgPatterns,omitempty" json:"callerPkgPatterns,omitempty"`
	CallerRecvTypePatterns []string `yaml:"callerRecvTypePatterns,omitempty" json:"callerRecvTypePatterns,omitempty"`
	CalleePkgPatterns      []string `yaml:"calleePkgPatterns,omitempty" json:"calleePkgPatterns,omitempty"`
	CalleeRecvTypePatterns []string `yaml:"calleeRecvTypePatterns,omitempty" json:"calleeRecvTypePatterns,omitempty"`

	// configLayer: see RoutePattern.configLayer.
	ConfigLayer int `yaml:"-" json:"configLayer,omitempty"`

	// argsOnly scopes the prefix to the call's ARGUMENTS. A project router's
	// own Mount method (detectForwardingMounts, #611) is expanded into its body
	// at every call site, and that body may register on the receiver itself
	// (`r.chiRouter.Mount("/health", …)` beside the forwarded sub-router); the
	// caller's prefix belongs to the router it passed in, not to those. A
	// framework mount has no body below it, and a derived group mount needs the
	// prefix in its body, where it runs the group's closure — so only the
	// forwarding derivation sets it.
	argsOnly bool
}

// Security scope values for SecurityPattern.Scope. They describe how far the
// middleware matched by a SecurityPattern reaches.
const (
	// SecurityScopeRouter: middleware applies to routes registered on the SAME
	// receiver/router, in the same scope, AFTER this call (e.g. chi/echo/gin/mux
	// `Use`). Correlation keys on (caller function/closure, callee recvType) and
	// source-position ordering — not on the receiver variable name, which is not
	// always populated.
	SecurityScopeRouter = "router"
	// SecurityScopeSubtree: middleware applies to everything in the mounted
	// subtree (Group/Route closures, echo/gin/fiber Group(mw...)).
	SecurityScopeSubtree = "subtree"
	// SecurityScopeRoute: middleware applies to this single route registration
	// call only (chi `With`, echo/gin/fiber per-route middleware args).
	SecurityScopeRoute = "route"
	// SecurityScopeWrapper: the handler argument is wrapped by an auth function;
	// the wrapping call's identity is the middleware (net/http, mux Handle).
	SecurityScopeWrapper = "wrapper"
)

// responseOriginRegex matches the types a `net/http.Header` read can come
// FROM that make it a response header rather than a request parameter — the
// server's own outgoing headers (`w.Header().Get(k)`,
// `c.Response().Header().Get(k)`), and the headers of a response an
// http.Client returned (`resp.Header.Get(k)`, issue #569).
//
// Every framework's writer belongs in one regex because the header pattern
// itself is shared: net/http's `Get` on `net/http.Header` is merged into every
// project that imports net/http, so it fires inside echo and gin handlers too
// (the SecondaryView merge, issue #211). Matching the pattern's own framework
// only would leave exactly the case seen in the wild — an echo handler reading
// `c.Response().Header()` — undetected. Both receiver spellings are accepted:
// `pkg.*T` as a callee receiver renders it, `*pkg.T` as go/types renders it.
//
// A pattern that also sets RequireRequestOrigin asks this of every value on the
// way back to the request, not only of the receiver's own origin, so a header
// map handed to a helper is placed too (see requestOriginWalker.foreignType).
const responseOriginRegex = `^\*?(net/http\.\*?(ResponseWriter|Response)` +
	`|github\.com/labstack/echo(/v\d+)?\.\*?Response` +
	`|github\.com/gin-gonic/gin\.\*?ResponseWriter)$`

// SecurityPattern defines how to recognise an auth/security middleware
// application and the scope over which it applies. It mirrors MountPattern's
// matcher fields; the resulting OpenAPI scheme is resolved separately through
// SecurityMapping so the engine never hardcodes a framework or library.
type SecurityPattern struct {
	// Function call patterns to match (same matcher fields as other patterns).
	CallRegex         string `yaml:"callRegex,omitempty" json:"callRegex,omitempty"` // e.g. '^Use$', '^With$', '^Group$'
	FunctionNameRegex string `yaml:"functionNameRegex,omitempty" json:"functionNameRegex,omitempty"`
	RecvType          string `yaml:"recvType,omitempty" json:"recvType,omitempty"`
	RecvTypeRegex     string `yaml:"recvTypeRegex,omitempty" json:"recvTypeRegex,omitempty"` // e.g. chi.*Mux / echo.*(Echo|Group)

	// NotChained limits the pattern to calls that are not made on another call's
	// result: `r.Use(mw)` matches, `r.GET("/x", h).Use(mw)` does not. It tells
	// the two apart where both receivers have the same type.
	NotChained bool `yaml:"notChained,omitempty" json:"notChained,omitempty"`

	// Scope describes how far the matched middleware reaches. One of the
	// SecurityScope* constants (router|subtree|route|wrapper).
	Scope string `yaml:"scope,omitempty" json:"scope,omitempty"`

	// Argument extraction hints — where the middleware value(s) live on the call.
	MiddlewareArgIndex    int  `yaml:"middlewareArgIndex,omitempty" json:"middlewareArgIndex,omitempty"`       // index of the first middleware arg
	MiddlewareVariadic    bool `yaml:"middlewareVariadic,omitempty" json:"middlewareVariadic,omitempty"`       // collect args from MiddlewareArgIndex..end
	MiddlewareExcludeLast bool `yaml:"middlewareExcludeLast,omitempty" json:"middlewareExcludeLast,omitempty"` // with variadic: skip the final arg (the handler), for gin/fiber per-route mw
	MiddlewareFromRecv    bool `yaml:"middlewareFromRecv,omitempty" json:"middlewareFromRecv,omitempty"`       // the middleware value is the receiver (rare)
	HandlerArgIndex       int  `yaml:"handlerArgIndex,omitempty" json:"handlerArgIndex,omitempty"`             // wrapped/guarded handler arg (scope=wrapper/route)

	// Package/type filtering: narrow this pattern by where the call is MADE and
	// what it is made on. Each list is a set of alternatives, an empty list is no
	// constraint, and they are include filters. See callScope (call_scope.go).
	CallerPkgPatterns      []string `yaml:"callerPkgPatterns,omitempty" json:"callerPkgPatterns,omitempty"`
	CallerRecvTypePatterns []string `yaml:"callerRecvTypePatterns,omitempty" json:"callerRecvTypePatterns,omitempty"`
	CalleePkgPatterns      []string `yaml:"calleePkgPatterns,omitempty" json:"calleePkgPatterns,omitempty"`
	CalleeRecvTypePatterns []string `yaml:"calleeRecvTypePatterns,omitempty" json:"calleeRecvTypePatterns,omitempty"`

	// configLayer: see RoutePattern.configLayer.
	ConfigLayer int `yaml:"-" json:"configLayer,omitempty"`
}

// SecurityMapping resolves a middleware *identity* (the function, constructor,
// or method value applied as middleware) to one or more OpenAPI security
// requirements. It is framework-agnostic and shared across frameworks; default
// presets ship these for well-known libraries (selected by an import detector)
// and users can override or extend them.
type SecurityMapping struct {
	// Match the resolved middleware identity. Empty fields are ignored.
	FunctionNameRegex string `yaml:"functionNameRegex,omitempty" json:"functionNameRegex,omitempty"` // e.g. '^authMiddleware$', '^New$'
	PkgRegex          string `yaml:"pkgRegex,omitempty" json:"pkgRegex,omitempty"`                   // e.g. 'github.com/golang-jwt/.*'
	RecvTypeRegex     string `yaml:"recvTypeRegex,omitempty" json:"recvTypeRegex,omitempty"`         // for method-value middleware (h.authMiddleware)

	// Resulting requirement(s). Entries in Schemes are ANDed (all required).
	// SchemesAnyOf contributes alternative requirement objects (OR).
	Schemes      []SecurityRequirement   `yaml:"schemes,omitempty" json:"schemes,omitempty"`
	SchemesAnyOf [][]SecurityRequirement `yaml:"schemesAnyOf,omitempty" json:"schemesAnyOf,omitempty"`

	// LookupField names the field of the middleware's own configuration that
	// says WHERE the credential travels — echo's `KeyAuthConfig.KeyLookup`,
	// fiber's `keyauth.Config.KeyLookup` — written in the library's own grammar
	// ("header:X-API-Key", "query:api_key", "cookie:token").
	//
	// Without it an apiKey scheme can only be documented at the library's
	// DEFAULT location, which is wrong for every project that configures one:
	// a generated client sends `Authorization:` to an API that reads
	// `?api_key=`, and the spec looks authoritative while being wrong (issue
	// #370). Empty leaves the mapping's scheme exactly as declared.
	//
	// LookupArgIndex is which argument holds that configuration; 0 (the
	// default) is the config struct of every middleware seen so far.
	LookupField    string `yaml:"lookupField,omitempty" json:"lookupField,omitempty"`
	LookupArgIndex int    `yaml:"lookupArgIndex,omitempty" json:"lookupArgIndex,omitempty"`

	// Public marks the matched scope as explicitly unauthenticated: it clears
	// inherited security for the affected route(s)/subtree (e.g. a skipper or
	// AllowUnauthenticated middleware), yielding `security: []`.
	Public bool `yaml:"public,omitempty" json:"public,omitempty"`

	// Skip marks the matched middleware as known non-security (e.g. logging,
	// CORS, recovery, request-id, compression). It is treated as resolved so it
	// emits no scheme, does not affect inherited security, and — unlike a plain
	// unmapped middleware — is NOT reported in the unresolved diagnostics. Use it
	// to silence noise from utility middleware that share a router's Use/Group
	// slot with real auth middleware. Mutually exclusive with schemes/public.
	Skip bool `yaml:"skip,omitempty" json:"skip,omitempty"`
}

// validSecurityScopes is the set of accepted SecurityPattern.Scope values.
var validSecurityScopes = map[string]bool{
	SecurityScopeRouter:  true,
	SecurityScopeSubtree: true,
	SecurityScopeRoute:   true,
	SecurityScopeWrapper: true,
}

// ValidateSecurity checks the auth/security patterns and mappings for obvious
// mistakes: unknown scopes, patterns/mappings that can never match, and regexes
// that do not compile. It returns the first error encountered. It is a no-op
// when no security patterns/mappings are configured, so existing configs are
// unaffected. Call it on any config built outside LoadAPISpecConfig (e.g. the
// UI's structured/raw paths) to enforce the same checks.
func (c *APISpecConfig) ValidateSecurity() error {
	compile := func(field, expr string) error {
		if expr == "" {
			return nil
		}
		if _, err := regexp.Compile(expr); err != nil {
			return fmt.Errorf("securityConfig: invalid regex in %s %q: %w", field, expr, err)
		}
		return nil
	}

	for i, p := range c.Framework.SecurityPatterns {
		if !validSecurityScopes[p.Scope] {
			return fmt.Errorf("securityPatterns[%d]: invalid scope %q (want router|subtree|route|wrapper)", i, p.Scope)
		}
		if p.CallRegex == "" && p.FunctionNameRegex == "" && p.RecvType == "" && p.RecvTypeRegex == "" {
			return fmt.Errorf("securityPatterns[%d]: needs at least one matcher (callRegex/functionNameRegex/recvType/recvTypeRegex)", i)
		}
		for _, f := range []struct{ name, expr string }{
			{"callRegex", p.CallRegex}, {"functionNameRegex", p.FunctionNameRegex}, {"recvTypeRegex", p.RecvTypeRegex},
		} {
			if err := compile(fmt.Sprintf("securityPatterns[%d].%s", i, f.name), f.expr); err != nil {
				return err
			}
		}
	}

	for i, m := range c.SecurityMappings {
		if m.FunctionNameRegex == "" && m.PkgRegex == "" && m.RecvTypeRegex == "" {
			return fmt.Errorf("securityMappings[%d]: needs at least one identity matcher (functionNameRegex/pkgRegex/recvTypeRegex)", i)
		}
		if m.Skip && (m.Public || len(m.Schemes) > 0 || len(m.SchemesAnyOf) > 0) {
			return fmt.Errorf("securityMappings[%d]: skip:true is mutually exclusive with schemes/schemesAnyOf/public", i)
		}
		if !m.Skip && !m.Public && len(m.Schemes) == 0 && len(m.SchemesAnyOf) == 0 {
			return fmt.Errorf("securityMappings[%d]: needs schemes, schemesAnyOf, public:true, or skip:true", i)
		}
		// A lookup shapes the scheme this mapping declares, so there has to be
		// one to shape, and an argument index has to exist to read it from.
		if m.LookupField != "" && len(m.Schemes) == 0 {
			return fmt.Errorf("securityMappings[%d]: lookupField needs schemes to shape (it sets an apiKey scheme's in/name)", i)
		}
		if m.LookupArgIndex < 0 {
			return fmt.Errorf("securityMappings[%d]: lookupArgIndex must not be negative", i)
		}
		if m.LookupArgIndex > 0 && m.LookupField == "" {
			return fmt.Errorf("securityMappings[%d]: lookupArgIndex has no effect without lookupField", i)
		}
		// Reject blank scheme keys: `schemes: [{"": []}]` would emit an invalid
		// OpenAPI security requirement.
		for j, req := range m.Schemes {
			if err := checkSchemeKeys(fmt.Sprintf("securityMappings[%d].schemes[%d]", i, j), req); err != nil {
				return err
			}
		}
		for j, grp := range m.SchemesAnyOf {
			for k, req := range grp {
				if err := checkSchemeKeys(fmt.Sprintf("securityMappings[%d].schemesAnyOf[%d][%d]", i, j, k), req); err != nil {
					return err
				}
			}
		}
		for _, f := range []struct{ name, expr string }{
			{"functionNameRegex", m.FunctionNameRegex}, {"pkgRegex", m.PkgRegex}, {"recvTypeRegex", m.RecvTypeRegex},
		} {
			if err := compile(fmt.Sprintf("securityMappings[%d].%s", i, f.name), f.expr); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkSchemeKeys rejects blank/whitespace-only scheme names in a security
// requirement object.
func checkSchemeKeys(where string, req SecurityRequirement) error {
	for name := range req {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("%s: blank security scheme name", where)
		}
	}
	return nil
}

// TypeMapping maps Go types to OpenAPI schemas
type TypeMapping struct {
	GoType      string  `yaml:"goType" json:"goType,omitempty"`
	OpenAPIType *Schema `yaml:"openapiType" json:"openapiType,omitempty"`
}

// Override provides manual overrides for specific functions
type Override struct {
	FunctionName   string   `yaml:"functionName" json:"functionName,omitempty"`
	Summary        string   `yaml:"summary,omitempty" json:"summary,omitempty"`
	Description    string   `yaml:"description,omitempty" json:"description,omitempty"`
	ResponseStatus int      `yaml:"responseStatus,omitempty" json:"responseStatus,omitempty"`
	ResponseType   string   `yaml:"responseType,omitempty" json:"responseType,omitempty"`
	Tags           []string `yaml:"tags,omitempty" json:"tags,omitempty"`
}

// IncludeExclude defines what to include/exclude
type IncludeExclude struct {
	Files     []string `yaml:"files" json:"files,omitempty"`
	Packages  []string `yaml:"packages" json:"packages,omitempty"`
	Functions []string `yaml:"functions" json:"functions,omitempty"`
	Types     []string `yaml:"types" json:"types,omitempty"`
}

// matchesPattern checks if a path matches a gitignore-style pattern
func matchesPattern(pattern, path string) bool {
	return patterns.Match(pattern, path)
}

// ShouldIncludeFile checks if a file should be included based on include/exclude patterns
func (ie *IncludeExclude) ShouldIncludeFile(filePath string) bool {
	// If no patterns specified, include everything
	if len(ie.Files) == 0 {
		return true
	}

	// Check if file matches any include pattern
	for _, pattern := range ie.Files {
		if matchesPattern(pattern, filePath) {
			return true
		}
	}
	return false
}

// ShouldIncludePackage checks if a package should be included based on include/exclude patterns
func (ie *IncludeExclude) ShouldIncludePackage(pkgPath string) bool {
	// If no patterns specified, include everything
	if len(ie.Packages) == 0 {
		return true
	}

	// Check if package matches any include pattern
	for _, pattern := range ie.Packages {
		if matchesPattern(pattern, pkgPath) {
			return true
		}
	}
	return false
}

// ShouldIncludeFunction checks if a function should be included based on include/exclude patterns
func (ie *IncludeExclude) ShouldIncludeFunction(funcName string) bool {
	// If no patterns specified, include everything
	if len(ie.Functions) == 0 {
		return true
	}

	// Check if function matches any include pattern
	for _, pattern := range ie.Functions {
		if matchesPattern(pattern, funcName) {
			return true
		}
	}
	return false
}

// ShouldIncludeType checks if a type should be included based on include/exclude patterns
func (ie *IncludeExclude) ShouldIncludeType(typeName string) bool {
	// If no patterns specified, include everything
	if len(ie.Types) == 0 {
		return true
	}

	// Check if type matches any include pattern
	for _, pattern := range ie.Types {
		if matchesPattern(pattern, typeName) {
			return true
		}
	}
	return false
}

// ShouldExcludeFile checks if a file should be excluded based on exclude patterns
func (ie *IncludeExclude) ShouldExcludeFile(filePath string) bool {
	// If no patterns specified, exclude nothing
	if len(ie.Files) == 0 {
		return false
	}

	// Check if file matches any exclude pattern
	for _, pattern := range ie.Files {
		if matchesPattern(pattern, filePath) {
			return true
		}
	}
	return false
}

// ShouldExcludePackage checks if a package should be excluded based on exclude patterns
func (ie *IncludeExclude) ShouldExcludePackage(pkgPath string) bool {
	// If no patterns specified, exclude nothing
	if len(ie.Packages) == 0 {
		return false
	}

	// Check if package matches any exclude pattern
	for _, pattern := range ie.Packages {
		if matchesPattern(pattern, pkgPath) {
			return true
		}
	}
	return false
}

// ShouldExcludeFunction checks if a function should be excluded based on exclude patterns
func (ie *IncludeExclude) ShouldExcludeFunction(funcName string) bool {
	// If no patterns specified, exclude nothing
	if len(ie.Functions) == 0 {
		return false
	}

	// Check if function matches any exclude pattern
	for _, pattern := range ie.Functions {
		if matchesPattern(pattern, funcName) {
			return true
		}
	}
	return false
}

// ShouldExcludeType checks if a type should be excluded based on exclude patterns
func (ie *IncludeExclude) ShouldExcludeType(typeName string) bool {
	// If no patterns specified, exclude nothing
	if len(ie.Types) == 0 {
		return false
	}

	// Check if type matches any exclude pattern
	for _, pattern := range ie.Types {
		if matchesPattern(pattern, typeName) {
			return true
		}
	}
	return false
}

// Defaults provides default values
type Defaults struct {
	RequestContentType  string `yaml:"requestContentType,omitempty" json:"requestContentType,omitempty"`
	ResponseContentType string `yaml:"responseContentType,omitempty" json:"responseContentType,omitempty"`
	ResponseStatus      int    `yaml:"responseStatus,omitempty" json:"responseStatus,omitempty"`
}

// Naming selects how operationIds and component names are spelled.
//
// The default for both is "full": the fully-qualified Go symbol, which is
// collision-free and reproducible. It also reproduces the module path, the
// internal package layout and unexported handler names in a document that is
// usually served over HTTP, and it makes 80-character TypeScript identifiers
// downstream — so it is a choice rather than a law (issue #298).
type Naming struct {
	// OperationID is "full" (default), "receiver-method" or "method-path".
	OperationID string `yaml:"operationId,omitempty" json:"operationId,omitempty"`
	// SchemaNames is "full" (default) or "short".
	SchemaNames string `yaml:"schemaNames,omitempty" json:"schemaNames,omitempty"`
}

// Naming style values.
const (
	NamingFull           = "full"
	NamingShort          = "short"
	NamingReceiverMethod = "receiver-method"
	NamingMethodPath     = "method-path"
)

// ExternalType defines an external type that should be treated as known
type ExternalType struct {
	Name        string  `yaml:"name" json:"name,omitempty"`               // Full type name (e.g., "primitive.ObjectID")
	OpenAPIType *Schema `yaml:"openapiType" json:"openapiType,omitempty"` // OpenAPI schema for this type
	Description string  `yaml:"description,omitempty" json:"description,omitempty"`
}

// APISpecConfig is the main configuration struct
type APISpecConfig struct {
	// Framework-specific patterns
	Framework FrameworkConfig `yaml:"framework" json:"framework,omitempty"`

	// Type mappings
	TypeMapping []TypeMapping `yaml:"typeMapping" json:"typeMapping,omitempty"`

	// External types that should be treated as known
	ExternalTypes []ExternalType `yaml:"externalTypes" json:"externalTypes,omitempty"`

	// Manual overrides
	Overrides []Override `yaml:"overrides" json:"overrides,omitempty"`

	// Include/exclude filters
	Include IncludeExclude `yaml:"include" json:"include,omitempty"`
	Exclude IncludeExclude `yaml:"exclude" json:"exclude,omitempty"`

	// Defaults
	Defaults Defaults `yaml:"defaults" json:"defaults,omitempty"`

	// Schema selects how a Go type's schema is shaped beyond its field set.
	Schema SchemaConfig `yaml:"schema,omitempty" json:"schema,omitempty"`

	// Naming selects how operationIds and component names are spelled
	// (issue #298). Both default to the fully-qualified Go symbol.
	Naming Naming `yaml:"naming,omitempty" json:"naming,omitempty"`

	// Hosts names the virtual hosts this project's routes are registered
	// under, so a registration pattern that carries one — a Go 1.22 ServeMux
	// pattern is "[METHOD ][HOST]/[PATH]" — is documented at its real path
	// rather than at `/api.example.com/items` (issue #356).
	//
	// The router model reads the host off the pattern by itself, for the routes it
	// knows. This is for the others.
	//
	// Declared rather than inferred. A path reaching the matcher has already
	// been through resolution and may have lost its leading slash, so Go's own
	// rule (everything before the first "/" is the host) would read "v1" as the
	// host of "v1/users" and delete a real segment; deciding by the shape of the
	// text is the same guess in another form (golden rule #7). Hosts named in
	// Servers count too, since a project that declares its servers has already
	// said what its hosts are.
	Hosts []string `yaml:"hosts,omitempty" json:"hosts,omitempty"`

	// OpenAPI metadata
	Info            Info                      `yaml:"info" json:"info,omitempty"`
	Servers         []Server                  `yaml:"servers" json:"servers,omitempty"`
	Security        []SecurityRequirement     `yaml:"security" json:"security,omitempty"`
	SecuritySchemes map[string]SecurityScheme `yaml:"securitySchemes" json:"securitySchemes,omitempty"`

	// SecurityMappings resolve detected auth middleware to security schemes
	// (see SecurityMapping). Framework-agnostic; merged from library presets and
	// user config. Works together with Framework.SecurityPatterns (scope).
	SecurityMappings []SecurityMapping `yaml:"securityMappings" json:"securityMappings,omitempty"`

	// presetSchemes holds securityScheme definitions contributed by library
	// presets (see config_security.go). They are added to the output components
	// only when actually referenced by a resolved operation, so unused presets
	// don't bloat the spec. Not serialized.
	presetSchemes map[string]SecurityScheme `yaml:"-" json:"-"`

	// presetsApplied guards ApplySecurityPresets against appending the same
	// library mappings twice when a config is reused across runs. Not serialized.
	presetsApplied bool                   `yaml:"-" json:"-"`
	Tags           []Tag                  `yaml:"tags" json:"tags,omitempty"`
	ExternalDocs   *ExternalDocumentation `yaml:"externalDocs" json:"externalDocs,omitempty"`

	// ExcludeTypeComments suppresses schema and property `description` text
	// taken from Go doc comments (issue #366).
	//
	// Phrased as an OPT-OUT so the zero value documents the schemas: a comment
	// on an exported type of a served API is written to be read, and a spec
	// that silently drops it is the surprising behaviour. Projects that treat
	// internal comments as private set this.
	ExcludeTypeComments bool `yaml:"excludeTypeComments,omitempty" json:"excludeTypeComments,omitempty"`
}

// typeCommentsEnabled reports whether doc comments should reach schema
// descriptions. Nil config documents them, matching the zero value.
func (c *APISpecConfig) typeCommentsEnabled() bool {
	return c == nil || !c.ExcludeTypeComments
}

// ShouldIncludeFile checks if a file should be included based on include/exclude filters
func (c *APISpecConfig) ShouldIncludeFile(filePath string) bool {
	// First check exclude patterns (exclude takes precedence)
	if c.Exclude.ShouldExcludeFile(filePath) {
		return false
	}

	// Then check include patterns
	return c.Include.ShouldIncludeFile(filePath)
}

// ShouldIncludePackage checks if a package should be included based on include/exclude filters
func (c *APISpecConfig) ShouldIncludePackage(pkgPath string) bool {
	// First check exclude patterns (exclude takes precedence)
	if c.Exclude.ShouldExcludePackage(pkgPath) {
		return false
	}

	// Then check include patterns
	return c.Include.ShouldIncludePackage(pkgPath)
}

// ShouldIncludeFunction checks if a function should be included based on include/exclude filters
func (c *APISpecConfig) ShouldIncludeFunction(funcName string) bool {
	// First check exclude patterns (exclude takes precedence)
	if c.Exclude.ShouldExcludeFunction(funcName) {
		return false
	}

	// Then check include patterns
	return c.Include.ShouldIncludeFunction(funcName)
}

// ShouldIncludeType checks if a type should be included based on include/exclude filters
func (c *APISpecConfig) ShouldIncludeType(typeName string) bool {
	// First check exclude patterns (exclude takes precedence)
	if c.Exclude.ShouldExcludeType(typeName) {
		return false
	}

	// Then check include patterns
	return c.Include.ShouldIncludeType(typeName)
}

// MatchPattern checks if a pattern matches a value
func (p *RoutePattern) MatchPattern(pattern, value string) bool {
	if pattern == "" {
		return false
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false
	}
	return re.MatchString(value)
}

// MatchFunctionName checks if the function name regex matches
func (p *RoutePattern) MatchFunctionName(functionName string) bool {
	return p.MatchPattern(p.FunctionNameRegex, functionName)
}

// The four per-framework RequestContext presets — netHTTPRequestContext,
// ginRequestContext, echoRequestContext, fiberRequestContext — used to
// live in this file. They now sit next to the framework default that owns
// them, in config_http.go, config_gin.go, config_echo.go, config_fiber.go.
// Chi and Mux reference netHTTPRequestContext from config_http.go directly
// (same package, no import needed).

// Shared pattern helpers used by the framework defaults. These collapse
// duplication that previously sat in every Default*Config function — for
// example the five net/http ResponseWriter patterns were copied verbatim
// across all six configs, drifting slightly over time (audit finding #3 /
// #11). Each helper returns a fresh value so callers can append to it
// without worrying about shared mutable state.

// netHTTPResponsePatterns returns the standard ResponseWriter and net/http
// helper response patterns. Identical across every framework default.
func netHTTPResponsePatterns() []ResponsePattern {
	return append(responseWriterPatterns(`^net/http\.ResponseWriter$`, `^WriteHeader$`, `^Write$`, false, sniffedMedia),
		ResponsePattern{
			CallRegex:          `^Error$`,
			StatusArgIndex:     2,
			StatusFromArg:      true,
			TypeFromArg:        true,
			TypeArgIndex:       1,
			RecvTypeRegex:      `^net/http$`,
			DefaultContentType: "text/plain; charset=utf-8",
		},
		ResponsePattern{
			CallRegex:      `^NotFound$`,
			StatusArgIndex: -1, // Always 404
			StatusFromArg:  false,
			TypeArgIndex:   -1,
			RecvTypeRegex:  `^net/http$`,
			DefaultStatus:  http.StatusNotFound,
		},
		ResponsePattern{
			CallRegex:      `^Redirect$`,
			StatusArgIndex: 3,
			StatusFromArg:  true,
			TypeArgIndex:   -1,
			RecvTypeRegex:  `^net/http$`,
		},
	)
}

// responseWriterPatterns are a response writer's own two calls: the one that
// commits a status and the one that writes bytes verbatim. net/http's
// `w.WriteHeader`/`w.Write` were the only ones, so the frameworks' own writers —
// gin's `c.Writer`, echo's `c.Response()`, fiber's `c.Send` — wrote nothing a
// pattern saw: a status they set was lost, and a declared media type had no
// raw write to pair with (issue #576).
//
// One constructor for every framework (golden rule #5): what differs is the
// writer's type, the names of its calls, and how its server picks a media type
// the handler did not declare. writeHeaderCall is empty for a writer whose
// status is set elsewhere (fiber's `c.Status`); headersDeferred marks a writer
// whose WriteHeader only records the status (see ResponsePattern.DefersHeaders).
func responseWriterPatterns(recvTypeRegex, writeHeaderCall, writeCall string, headersDeferred bool, undeclared undeclaredMedia) []ResponsePattern {
	var out []ResponsePattern
	if writeHeaderCall != "" {
		out = append(out, ResponsePattern{
			CallRegex:      writeHeaderCall,
			StatusArgIndex: 0,
			StatusFromArg:  true,
			TypeArgIndex:   -1,
			RecvTypeRegex:  recvTypeRegex,
			DefersHeaders:  headersDeferred,
		})
	}
	return append(out, ResponsePattern{
		CallRegex:             writeCall,
		TypeArgIndex:          0,
		TypeFromArg:           true,
		Deref:                 true,
		RecvTypeRegex:         recvTypeRegex,
		RawBody:               true,
		SniffContentType:      undeclared.sniff,
		UndeclaredContentType: undeclared.contentType,
		// A write with no status before it goes out as 200 on every one of
		// these servers (gin's WriteHeaderNow, echo's Response.Write). gin and
		// echo set no framework-wide ImplicitStatus, since their renderers
		// carry one, so the writer states its own (issue #596).
		ImplicitStatus: http.StatusOK,
	})
}

// undeclaredMedia is how a writer's server picks the media type of bytes the
// handler declared none for (see ResponsePattern.SniffContentType).
type undeclaredMedia struct {
	sniff       bool
	contentType string
}

// sniffedMedia is net/http's rule, which every writer built on it inherits.
var sniffedMedia = undeclaredMedia{sniff: true}

// Response detection for json.Marshal is intentionally NOT a standalone
// pattern. json.Marshal(v) returns []byte with no writer argument, so matching
// it in isolation over-detects: a Marshal reachable anywhere (e.g. a downstream
// client marshaling its OUTBOUND request) would be treated as a response.
// Instead, detection is anchored on the write sink — the ^Write$ pattern —
// which traces the written []byte back through ResponseContext.BodyTransforms to
// the marshaled value's type (see unwrapWriteSink, issue #195). A marshal whose
// result never reaches a sink is therefore never a response, structurally.

// jsonEncodePattern returns the json.Encoder.Encode response pattern.
// recvTypeRegex varies between frameworks: pass "" to match any receiver,
// or `.*json(iter)?\.\*?Encoder` to restrict to JSON encoders specifically.
func jsonEncodePattern(recvTypeRegex string) ResponsePattern {
	return encodePattern(recvTypeRegex, "")
}

// encodePattern is jsonEncodePattern generalised over WHICH encoder writes.
//
// Every encoder in the ecosystem spells the call `Encode`, so the call name
// cannot tell them apart — only the receiver can. A config that matches
// `^Encode$` with no receiver scope therefore documents
// `xml.NewEncoder(w).Encode(v)` as JSON, and one scoped to the json encoders
// does not document it at all (issue #354).
//
// contentType is empty for JSON, which leaves the response on
// Defaults.ResponseContentType — the knob a project sets to say what its JSON
// endpoints serve (`application/hal+json`, a vendor type). A non-JSON encoder
// overrides it, because there the media type is a fact about the encoder, not
// a project default.
func encodePattern(recvTypeRegex, contentType string) ResponsePattern {
	return ResponsePattern{
		CallRegex:          `^Encode$`,
		TypeArgIndex:       0,
		TypeFromArg:        true,
		Deref:              true,
		RecvTypeRegex:      recvTypeRegex,
		DefaultContentType: contentType,
		// A non-JSON encode is documented only when its destination can be
		// shown to be the response writer (see DropUnresolvedDestination).
		DropUnresolvedDestination: contentType != "",
		// Gate on write destination: json.NewEncoder(x).Encode(v) is a response
		// only when x traces to the response writer (issue #170). Inert unless
		// the framework config populates ResponseContext.
		RequireResponseDestination: true,
		DestFromReceiver:           true,
	}
}

// nonJSONEncodePatterns returns the Encode patterns for the encoders that do
// NOT write JSON, to be placed AHEAD of the JSON one.
//
// Order is the whole mechanism: responseMatcherIndex takes the FIRST matcher
// that accepts an edge, not the highest-priority one, so a receiver-scoped
// encoder only wins while it precedes the unscoped `^Encode$`. Behind it, it is
// unreachable.
//
// Framework-agnostic by construction (golden rule #5): the receiver is the
// encoder's own package, so the same two patterns serve net/http, chi, mux,
// gin, echo and fiber — a handler reaches for `encoding/xml` the same way in
// all of them.
func nonJSONEncodePatterns() []ResponsePattern {
	return []ResponsePattern{
		encodePattern(`^encoding/xml\.\*?Encoder$`, contentTypeXML),
		// The yaml packages in common use (gopkg.in/yaml.v2 and v3,
		// sigs.k8s.io/yaml, goccy/go-yaml) all expose *Encoder, and none of
		// them is in the stdlib, so the path cannot be pinned the way xml's can.
		encodePattern(`.*yaml.*\.\*?Encoder$`, contentTypeYAML),
	}
}

// contentTypeResponsePattern is the response pattern for a handler DECLARING
// its media type — `w.Header().Set("Content-Type", "text/csv")`.
//
// This is how a STREAMED body is documented. Response detection recognises a
// value being encoded, so a handler that streams has nothing for it to see and
// the operation documented no success at all (issue #517). The first attempt
// enumerated the writers — csv, gzip, bufio, io.Copy, fmt.Fprint, ServeContent
// — which does not scale past the stdlib and deduced the media type where the
// header states it.
//
// Carries no body TYPE: what reaches the wire is bytes, and the schema says so
// rather than naming a Go value that was never encoded. Its status comes from
// ImplicitStatus, since declaring a media type states no status.
//
// The calls themselves are config (ResponseContext.ContentTypeWrites), so
// gin's `c.Header(k, v)` and fiber's `c.Set(k, v)` are entries rather than
// special cases; this pattern is the response side of reading them.
func contentTypeResponsePattern(writes []ContentTypeWrite) ResponsePattern {
	return ResponsePattern{
		// DERIVED from the configured writes, never a fixed list. MatchNode
		// applies this before ExtractResponse can look at the header NAME
		// argument, so a hardcoded `^(Set|Header|Type)$` silently discarded any
		// project that configured its own setter — `SetContentType` on a house
		// context would never have been evaluated, which defeats the point of
		// the calls being configuration at all.
		CallRegex:                  anyCallRegex(writes),
		ContentTypeFromHeaderWrite: true,
		TypeArgIndex:               -1,
		OpaqueBody:                 true,
		// The declaration is about the RESPONSE only when it is made on the
		// response writer. Without that, a `Header().Set("Content-Type", …)`
		// on an OUTBOUND request — the shape issues #513 and #519 are about,
		// pointed a third way — becomes an opaque body on the operation that
		// reaches it.
		//
		// These two fields alone do NOT enforce it: they place a destination
		// through the encoder-factory shape, which no header write has, so the
		// gate admitted every one (issue #543). What enforces it is
		// responseDestResolver.HeaderWriteDetached, applied where
		// ContentTypeFromHeaderWrite is handled in ExtractResponse; these stay
		// so the pattern declares the same intent as every other gated one.
		RequireResponseDestination: true,
		DestFromReceiver:           true,
		// See the note on DefaultStatus vs ImplicitStatus in the PR: this
		// resolves the status so the streamed body appears at all.
		DefaultStatus: http.StatusOK,
	}
}

// matchNothingRegex matches no input at all — a character class that requires
// one character which is neither whitespace nor non-whitespace. `$^` does NOT
// do this: it matches the empty string, so an unconfigured pattern would have
// claimed every call whose name renders empty.
const matchNothingRegex = `[^\s\S]`

// anyCallRegex ORs the configured call patterns into one, so the coarse filter
// admits exactly the calls the configuration names and nothing else. Returns a
// regex matching nothing when there are none, which keeps the pattern inert
// rather than matching everything.
func anyCallRegex(writes []ContentTypeWrite) string {
	parts := make([]string, 0, len(writes))
	seen := map[string]struct{}{}
	for _, w := range writes {
		if w.CallRegex == "" {
			continue
		}
		if _, dup := seen[w.CallRegex]; dup {
			continue
		}
		seen[w.CallRegex] = struct{}{}
		parts = append(parts, "(?:"+w.CallRegex+")")
	}
	if len(parts) == 0 {
		return matchNothingRegex
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}

// rendererMediaTypes maps a renderer method NAME to the media type that
// renderer writes.
//
// Only the renderers whose media type is knowable FROM THE NAME are listed.
// Deliberately absent:
//
//   - JSON — left to Defaults.ResponseContentType, so a project serving
//     `application/hal+json` keeps saying so.
//   - Data — takes its content type as an argument, so the name says nothing.
//
// Those keep the catch-all and today's default rather than a guess (golden
// rule #7). File senders and redirects do not share the catch-all's
// `(status, body)` shape at all and have their own constructors
// (fileSenderPatterns, statusOnlyPatterns).
//
// ifUnset marks a renderer that sets its media type only when the handler has
// declared none (see ResponsePattern.DefaultContentTypeIfUnset) wherever it is
// found, which is String. The others depend on the framework: gin and echo
// write all of them that way, so their configs pass keepsDeclared, while a
// net/http helper of the same name may overwrite the header.
var rendererMediaTypes = []struct {
	call      string
	mediaType string
	ifUnset   bool
}{
	{"XML", contentTypeXML, false},
	{"YAML", contentTypeYAML, false},
	{"String", contentTypeText, true},
	{"HTML", contentTypeHTML, false},
	{"ProtoBuf", contentTypeProtobuf, false},
}

// rawBodyRendererPatterns are a framework's calls that write BYTES under a
// media type they are handed as an argument, and must precede its renderer
// catch-all: the catch-all reads the body from argument 1, which on these calls
// is the media type, so `c.Data(200, "application/pdf", b)` was documented as a
// JSON string (issue #544).
//
// One constructor for every framework (golden rule #5): what differs is the call
// name, the receiver, and where the media type and the content sit.
func rawBodyRendererPatterns(recvTypeRegex string, calls ...rawBodyCall) []ResponsePattern {
	out := make([]ResponsePattern, 0, len(calls))
	for _, c := range calls {
		p := ResponsePattern{
			CallRegex:           c.call,
			RecvTypeRegex:       recvTypeRegex,
			StatusArgIndex:      0,
			StatusFromArg:       true,
			ContentTypeFromArg:  true,
			ContentTypeArgIndex: c.mediaTypeArg,
			TypeArgIndex:        -1,
		}
		if c.mediaType != "" {
			// The name states the media type (`XMLBlob`): no argument to read.
			p.ContentTypeFromArg = false
			p.ContentTypeArgIndex = 0
			p.DefaultContentType = c.mediaType
		}
		if c.reader {
			// A reader streams whatever it holds: there is no value to type.
			p.OpaqueBody = true
		} else {
			p.TypeArgIndex = c.contentArg
			p.TypeFromArg = true
			p.RawBody = true
		}
		out = append(out, p)
	}
	return out
}

// rawBodyCall locates one raw-bytes renderer's arguments.
type rawBodyCall struct {
	call         string
	mediaTypeArg int
	contentArg   int
	reader       bool   // the content is an io.Reader streamed as-is
	mediaType    string // fixed by the call's name (`XMLBlob`); mediaTypeArg is then unused
}

// rendererCatchAllCalls are the renderer names that keep the shared pattern
// because their media type is not derivable from the call (see
// rendererMediaTypes).
//
// File and Redirect used to be here, and the catch-all's `(status, body)`
// shape fits neither: `c.File(path)` has no status to match, so it documented
// nothing, and `c.Redirect(302, url)` documented its URL as a JSON body
// (issue #578).
const rendererCatchAllCalls = `^(?i)(JSON|Data)$`

// typedRendererCall is one renderer variant that serializes a value under a
// media type its name fixes: `JSONPretty`, `IndentedJSON`, `XMLPretty`,
// `JSONP`, `TOML`. The names are a closed list per framework, and each variant
// sits its value in a different argument (echo's `JSONP(code, callback, i)`
// against gin's `JSONP(code, obj)`), so the variant states where (issue #578).
type typedRendererCall struct {
	call      string
	mediaType string // empty keeps Defaults.ResponseContentType, as JSON does
	typeArg   int
	text      bool // writes text no argument types (Render); typeArg is unused
}

// typedRendererPatterns builds one pattern per variant from the framework's
// renderer pattern: base supplies the receiver scope and status position, the
// variant its value's argument and media type.
func typedRendererPatterns(base ResponsePattern, calls ...typedRendererCall) []ResponsePattern {
	out := make([]ResponsePattern, 0, len(calls))
	for _, c := range calls {
		p := base
		p.CallRegex = c.call
		p.TypeArgIndex = c.typeArg
		p.TypeFromArg = true
		if c.text {
			p.TypeArgIndex = -1
			p.TypeFromArg = false
			p.TextBody = true
		}
		p.DefaultContentType = c.mediaType
		out = append(out, p)
	}
	return out
}

// statusOnlyCall is a call that sends a status and no body: a redirect
// (`c.Redirect(302, url)`, whose URL goes in the Location header, not the
// body) or a bare status setter (gin's `c.Status(204)`). defaultStatus covers a
// status argument the call may omit — fiber's `c.Redirect(url)` sends 302 — and
// applies only when it IS omitted: a status that is passed but does not resolve
// stays unresolved rather than becoming 302 (review of #584).
type statusOnlyCall struct {
	call          string
	statusArg     int
	defaultStatus int
	defersHeaders bool
}

// statusOnlyPatterns builds the status-only patterns for one receiver.
func statusOnlyPatterns(recvTypeRegex string, calls ...statusOnlyCall) []ResponsePattern {
	out := make([]ResponsePattern, 0, len(calls))
	for _, c := range calls {
		out = append(out, ResponsePattern{
			CallRegex:      c.call,
			RecvTypeRegex:  recvTypeRegex,
			StatusArgIndex: c.statusArg,
			StatusFromArg:  true,
			TypeArgIndex:   -1,
			DefaultStatus:  c.defaultStatus,
			DefersHeaders:  c.defersHeaders,
		})
	}
	return out
}

// fileSenderPatterns are the calls that serve a file: `c.File(path)`,
// `c.Attachment(path, name)`, `http.ServeFile(w, r, path)`. None takes a
// status. The body is the file's bytes, under a media type that depends on the
// file — a runtime value — so it is documented as a media type range
// (contentTypeAny) rather than a guess (issue #578).
//
// Whether a status the handler set first survives is the framework's call, and
// they differ (review of #584). Under net/http, echo and fiber it does: the
// first WriteHeader commits (echo's Response, net/http), and fiber's SendFile
// restores a status the handler set. gin's writer lets the file server's own
// WriteHeader(200) replace one set earlier, so a gin file is always 200.
// writtenStatusWins says which: the 200 is then implicit, claimable by a
// status write that dominates the call, rather than the call's own.
func fileSenderPatterns(recvTypeRegex string, writtenStatusWins bool, calls ...string) []ResponsePattern {
	out := make([]ResponsePattern, 0, len(calls))
	for _, c := range calls {
		p := ResponsePattern{
			CallRegex:          c,
			RecvTypeRegex:      recvTypeRegex,
			StatusArgIndex:     -1,
			TypeArgIndex:       -1,
			OpaqueBody:         true,
			DefaultContentType: contentTypeAny,
		}
		if writtenStatusWins {
			p.ImplicitStatus = http.StatusOK
		} else {
			p.DefaultStatus = http.StatusOK
		}
		out = append(out, p)
	}
	return out
}

// rendererResponsePatterns expands one renderer catch-all into a pattern per
// renderer, each carrying what that renderer actually writes.
//
// base supplies everything else the framework's renderer pattern needs — the
// receiver scope, the status/type argument positions, the write-destination
// gate — so the split changes the media type and nothing else. Callers pass
// the pattern they used to write out by hand.
func rendererResponsePatterns(base ResponsePattern, keepsDeclared bool) []ResponsePattern {
	out := make([]ResponsePattern, 0, len(rendererMediaTypes)+1)
	for _, r := range rendererMediaTypes {
		p := base
		p.CallRegex = `^(?i)` + r.call + `$`
		p.DefaultContentType = r.mediaType
		p.DefaultContentTypeIfUnset = r.ifUnset || keepsDeclared
		out = append(out, p)
	}
	p := base
	p.CallRegex = rendererCatchAllCalls
	return append(out, p)
}

// jsonDecodeRequestPattern returns the json.Decoder.Decode request-body
// pattern. recvTypeRegex varies between frameworks (some restrict to
// *Decoder, some accept any receiver).
func jsonDecodeRequestPattern(recvTypeRegex string) RequestBodyPattern {
	return RequestBodyPattern{
		CallRegex:            `^Decode$`,
		TypeArgIndex:         0,
		TypeFromArg:          true,
		Deref:                true,
		RecvTypeRegex:        recvTypeRegex,
		RequireRequestSource: true,
		BodyFromReceiver:     true,
	}
}

// jsonUnmarshalRequestPattern returns the encoding/json.Unmarshal
// request-body pattern. recvTypeRegex varies similarly to Decode.
func jsonUnmarshalRequestPattern(recvTypeRegex string) RequestBodyPattern {
	return RequestBodyPattern{
		CallRegex:            `^Unmarshal$`,
		TypeArgIndex:         1,
		TypeFromArg:          true,
		Deref:                true,
		RecvTypeRegex:        recvTypeRegex,
		RequireRequestSource: true,
		BodySourceArgIndex:   0,
	}
}

// requestMultipartParamPatterns returns the multipart reads available on
// *http.Request, shared by every net/http-based config (net/http, chi,
// gorilla/mux) — `file, hdr, err := r.FormFile("avatar")` for a file part, and
// `r.ParseMultipartForm(n)` / `r.MultipartReader()` as markers that say the body
// is multipart even when no part is read by name (issue #207).
//
// Receiver-scoped, both because that is what these calls always were and so they
// survive SecondaryView in a mixed-framework project (issue #211).
func requestMultipartParamPatterns() []ParamPattern {
	const requestRecv = "net/http.*Request"
	return []ParamPattern{
		{
			CallRegex:     "^FormFile$",
			ParamIn:       paramInFormFile,
			ParamArgIndex: 0,
			RecvType:      requestRecv,
		},
		{
			CallRegex: "^(ParseMultipartForm|MultipartReader)$",
			ParamIn:   paramInMultipart,
			RecvType:  requestRecv,
		},
	}
}

// gorillaSchemaParamPatterns returns the struct binding of gorilla/schema, the
// decoder the net/http-based routers (net/http, chi, gorilla/mux) bind a query
// string or form into a struct with: `decoder.Decode(&q, r.URL.Query())`.
//
// Decode reads whatever map it is handed, so the location is the SOURCE's: the
// request's query is query parameters, its parsed form is a form body that
// resolves by method like FormValue (#171). A source of any other kind
// documents nothing. gorilla/schema binds an untagged field under its Go name,
// and reads `,required` and `,default:<v>` options (issue #602).
//
// The tag is gorilla/schema's default, `schema`. A project that renames it
// with SetAliasTag configures its own pattern.
func gorillaSchemaParamPatterns() []ParamPattern {
	binding := func(in, source string) StructBinding {
		return StructBinding{
			Tag:            "schema",
			In:             in,
			UntaggedByName: true,
			SourceRegex:    source,
			SourceArgIndex: 1,
			OptionRequired: "required",
			OptionDefault:  "default:",
		}
	}
	return []ParamPattern{{
		CallRegex:    "^Decode$",
		TypeArgIndex: 0,
		StructBindings: []StructBinding{
			binding("query", "^Query$"),
			binding(paramInForm, "^(Form|PostForm)$"),
		},
		RecvType: "github.com/gorilla/schema.*Decoder",
	}}
}

// ctxMultipartParamPatterns returns the same two multipart reads for frameworks
// that expose them on their own request context (gin, echo, fiber:
// `c.FormFile("avatar")`, `c.MultipartForm()`), scoped to that context type.
func ctxMultipartParamPatterns(recvTypeRegex string) []ParamPattern {
	return []ParamPattern{
		{
			CallRegex:     "^FormFile$",
			ParamIn:       paramInFormFile,
			ParamArgIndex: 0,
			RecvTypeRegex: recvTypeRegex,
		},
		{
			CallRegex:     "^MultipartForm$",
			ParamIn:       paramInMultipart,
			RecvTypeRegex: recvTypeRegex,
		},
	}
}

// stdDefaults returns the Defaults block shared by every framework config,
// parameterised on responseStatus (HTTP-style defaults all use 200; Chi's
// older config kept its own constant — preserved here for parity).
func stdDefaults(responseStatus int) Defaults {
	return Defaults{
		RequestContentType:  defaultRequestContentType,
		ResponseContentType: defaultResponseContentType,
		ResponseStatus:      responseStatus,
	}
}

// UnanchoredResponsePatterns reports response patterns that extract a body type
// but are anchored to nothing, so they match a bare call NAME anywhere in the
// handler's call graph (issue #294).
//
// The shape that motivated this is a hand-written or exported-then-frozen
// pattern for a serializer:
//
//	responsePatterns:
//	  - callRegex: ^Marshal$
//	    typeFromArg: true
//
// json.Marshal returns bytes. It has no destination argument, so
// RequireResponseDestination cannot gate it and no receiver type distinguishes
// one call from another — which means the pattern also matches the body a client
// marshals for an OUTBOUND request. Measured on a ~500-route service, one such
// pattern put a third-party provider's request struct on 16 operations as their
// response, and accounted for 40 of the 41 spurious `default:` blocks in that
// spec; removing it took the count to 1.
//
// Every shipped framework preset anchors its response patterns — to the response
// writer's type, to the framework's render package, or (for the generic encoder)
// to requireResponseDestination — so this reports nothing for a default config.
// It is advisory rather than an error: a pattern like this is usually a mistake,
// but a project whose serializer really is only ever reached from a response
// path is entitled to keep it, and refusing to run would be worse than saying so.
//
// The test is structural, NOT a list of serializer names: the question is whether
// the pattern has ANY way to tell a response from an unrelated call, and a
// name-based test of the user's own regex would be the guessing this exists to
// stop.
func (c *APISpecConfig) UnanchoredResponsePatterns() []string {
	var out []string
	for i, p := range c.Framework.ResponsePatterns {
		if !p.TypeFromArg {
			continue // claims no body type, so it cannot misattribute one
		}
		anchored := p.RecvType != "" || p.RecvTypeRegex != "" || p.FunctionNameRegex != "" ||
			p.RequireResponseDestination ||
			len(p.CallerPkgPatterns) > 0 || len(p.CallerRecvTypePatterns) > 0 ||
			len(p.CalleePkgPatterns) > 0 || len(p.CalleeRecvTypePatterns) > 0
		if anchored {
			continue
		}
		out = append(out, fmt.Sprintf("responsePatterns[%d] (callRegex %q)", i, p.CallRegex))
	}
	return out
}

// knownHosts returns the virtual hosts a route registration may carry: those
// named in Hosts, plus the host of every configured server URL.
//
// Servers are included because declaring `servers: [{url: https://api.example.com}]`
// already says what the project's hosts are, and requiring the same name twice
// would be a trap rather than a safeguard. A server URL that does not parse, or
// that is relative (OpenAPI allows both), simply contributes nothing.
func (c *APISpecConfig) knownHosts() []string {
	if c == nil {
		return nil
	}
	hosts := make([]string, 0, len(c.Hosts)+len(c.Servers))
	hosts = append(hosts, c.Hosts...)
	for _, s := range c.Servers {
		u, err := url.Parse(s.URL)
		if err != nil || u.Host == "" {
			continue
		}
		hosts = append(hosts, u.Host)
	}
	if len(hosts) == 0 {
		return nil
	}
	return hosts
}

// AdoptFrameworkPatterns fills in the detected framework's configuration when
// this one expresses no opinion about routing.
//
// This exists for a config built in CODE. A config read from a file is layered
// over the composed defaults key by key as it is parsed (see
// LoadAPISpecConfigOnto), which is a real merge and needs nothing here. A
// struct handed to the library has no document behind it, so there is no way to
// tell a field the caller left alone from one they set to nothing — all that
// can be asked is whether it carries any routing opinion at all.
//
// base is left untouched where this config states something of its own.
func (c *APISpecConfig) AdoptFrameworkPatterns(composed *APISpecConfig) {
	if c == nil || composed == nil || c.hasFrameworkOpinion() {
		return
	}
	c.Framework = composed.Framework
	if c.Defaults.ResponseContentType == "" {
		c.Defaults.ResponseContentType = composed.Defaults.ResponseContentType
	}
	if c.Defaults.RequestContentType == "" {
		c.Defaults.RequestContentType = composed.Defaults.RequestContentType
	}
}

// hasFrameworkOpinion reports whether this config's framework block says
// anything at all.
//
// The library API is full of code-built configs —
// `NewGenerator(DefaultChiConfig())`, or that with its patterns narrowed — and
// replacing a caller's deliberately scoped configuration with the detected
// defaults would be the same silent loss #524 is about, pointed the other way.
//
// Asked of the WHOLE struct rather than of a list of fields worth caring about.
// The first version enumerated the pattern slices and missed
// HandlerInterfaceMethods, the RequestContext accessors and most of
// ResponseContext — so a config setting only one of those had its entire
// framework block replaced and the setting silently discarded. Any field added
// later would have joined them; this cannot drift, and
// TestHasFrameworkOpinionCoversEveryField fails if a field is ever added that
// reflection cannot see.
func (c *APISpecConfig) hasFrameworkOpinion() bool {
	return !reflect.ValueOf(c.Framework).IsZero()
}
