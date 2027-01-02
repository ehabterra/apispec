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
	"cmp"
	"encoding/binary"
	"fmt"
	"github.com/ehabterra/apispec/internal/guard"
	"hash/maphash"
	"maps"
	"net/http"
	"net/textproto"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
	"github.com/ehabterra/apispec/internal/typemodel"
)

const (
	// TypeSep aliases the type model's package/type separator; the single
	// source of truth is internal/typemodel.
	TypeSep    = typemodel.Sep
	defaultSep = "."

	// unresolvedStatus marks a ResponseInfo whose HTTP status could not be
	// pinned to a concrete code; buildResponses maps any StatusCode < 0 to the
	// OpenAPI "default" response. Used for the residue of a branched status set
	// with a non-constant branch (issue #155).
	unresolvedStatus = -1
)

// RouteInfo represents extracted route information
type RouteInfo struct {
	Path string
	// PathEmpty records a registration whose path is the empty string, which
	// frameworks serve at the enclosing prefix itself (`users.GET("", h)` is
	// /users). Path stays "" so joinPaths can tell it from an explicit "/";
	// this flag is what marks it as set rather than not-yet-extracted.
	PathEmpty bool
	// PathFromMount records a registration whose path is the enclosing mount
	// (fiber v3 RouteChain). Without that mount the route is not documented.
	PathFromMount bool `json:"-"`

	// mayServeRouter records a handler that is a router on some path to the
	// registration: what is served below the prefix is then not known.
	mayServeRouter bool
	MountPath      string
	Method         string
	Handler        string
	// HandlerNone marks a registration that serves without a handler function
	// (httprouter's ServeFiles takes a file system). It stands in for the
	// handler in IsValid, and the operation carries no handler-derived summary,
	// body or operationId: the id falls back to the method-and-path form.
	HandlerNone bool
	// FileServer marks a registration whose pattern declares it serves files,
	// which selects the file-content responses. Handler absence alone does not.
	FileServer bool
	// chained holds the calls that start the next registrations in the statement
	// this route is registered in (startsNextRegistration).
	chained  []TrackerNodeInterface
	Package  string
	File     string
	Function string
	// HandlerVariable marks a handler that is a local or a parameter. Function
	// is then the variable's name, and a declared function of that name is
	// another thing: nothing about it is the route's (issue #874).
	HandlerVariable bool
	Summary         string
	// Description is the operation's long description, sourced from the handler's
	// Go doc comment (issue #168) when not otherwise set.
	Description string
	Tags        []string
	Request     *RequestInfo
	Response    map[string]*ResponseInfo
	Params      []Parameter

	indexParams []Parameter

	// requestReads holds every body the walk met, in walk order, where Request
	// is the one preferred among them. A handler dispatching on r.Method can
	// read a different body in each arm, and which of them a verb keeps is only
	// known once the route is split (see routeScopedToArm, issue #834).
	requestReads []*RequestInfo

	// OperationIDSuffix disambiguates the operationId when one handler yields
	// several operations (e.g. an r.Method dispatch split into GET/POST). Empty
	// for ordinary routes. Appended as "_<suffix>" to the computed operationId.
	OperationIDSuffix string

	// ExtraMethods carries the remaining verbs when one registration names
	// several — a house router's `Methods("GET,POST", path, h)` (issue #221).
	// Method holds the first; expandMultiVerbRoutes turns the rest into their own
	// routes once the set is collected, so nothing downstream has to know that a
	// registration can be plural.
	ExtraMethods []string

	UsedTypes map[string]*Schema
	Metadata  *metadata.Metadata

	// Resolved router group prefix (if any)
	GroupPrefix string

	// SecuritySchemeShapes records, per scheme name in Security, where the
	// middleware's own configuration says the credential travels — echo's
	// `KeyLookup: "query:api_key"` and friends (issue #370). Absent for a
	// scheme documented at its library default. The mapper turns these into the
	// emitted scheme definitions, and splits the name when one project uses
	// several shapes.
	//
	// A LIST per scheme name, because one scope can apply two api-key
	// middlewares that read different places (a tenant key beside a user key).
	// Both credentials are required, so both belong in the requirement; keeping
	// one shape per name documented the first and silently dropped the second.
	SecuritySchemeShapes map[string][]apiKeyShape

	// Security holds the per-operation OpenAPI security requirements resolved
	// from auth middleware detected in scope. Semantics:
	//   nil          -> no per-operation security; the operation inherits the
	//                   document-level `security`.
	//   non-nil empty-> explicitly public (overrides global); renders as
	//                   `security: []`.
	//   non-empty    -> the operation is protected by these requirements.
	Security []SecurityRequirement

	// Connection is what the handler turns the connection into when that is
	// not an ordinary HTTP response — a WebSocket upgrade (issue #371). Empty
	// for an ordinary route. A kind rather than a flag, since a handler that
	// streams server-sent events is the same kind of fact.
	Connection ConnectionKind
	// ConnectionSites hold one chain per upgrade call: the call sites the
	// walk passed through to reach it, the call's own site last. A handler
	// dispatching on r.Method gives the upgrade only to the verbs one of
	// these chains reaches (see routeScopedToArm). Chains stay apart because
	// each is judged whole: merged, a GET arm's upgrade would deny POST one
	// it makes ahead of the switch. Distinct chains, in walk order.
	ConnectionSites [][]codePos

	// FIELD ORDER: the bools live together at the end so they share one padding
	// word rather than each rounding the struct up on its own.

	// Multipart records that the handler reads a multipart body — a file part
	// (FormFile) or an explicit ParseMultipartForm/MultipartForm call. It is what
	// separates multipart/form-data from application/x-www-form-urlencoded, a
	// distinction no Go signature states (issue #207); the form reads themselves
	// look identical in both.
	Multipart bool

	// MethodExplicit is true when Method was resolved from the registration
	// (a verb-carrying call/arg/path, e.g. router.GET or "GET /x"), and false
	// when it fell back to the default. Only verb-less routes are eligible for
	// r.Method-dispatch splitting — a router that registers a concrete verb
	// won't dispatch the other verbs to the handler.
	MethodExplicit bool
	// MethodGuessed is true when Method is a stand-in no source named: the
	// ExtractRoute POST default, or a verb read off the handler's name. It is
	// what lets a WebSocket upgrade (always GET, RFC 6455) outrank those two
	// links of the method chain without touching a verb the registration or an
	// r.Method switch actually carried. Cleared on every split arm, whose verb
	// is the switch's.
	MethodGuessed bool
	// ownPattern is set when a pattern of the project's config found the route:
	// its verb is what that pattern says.
	ownPattern bool

	// DynamicParams names path placeholders synthesized from unresolvable
	// call expressions (issue #34). The mapper uses these to emit one
	// shared component parameter per name and $ref it from each operation
	// instead of inlining a fresh declaration on every route.
	DynamicParams []string

	// PathUnresolved marks a route whose OWN path contributed nothing but such
	// placeholders — a registration read from a table, or one a house router
	// carries on an object. Set where the path is resolved, since only there is
	// the route's own contribution separable from the mount chain's.
	//
	// It is an input to the omission decision, not the decision: a route whose
	// tail is unreadable under a prefix that IS known stays documented, because
	// the endpoint is still locatable. undocumentablePath owns the rule
	// (issue #428).
	PathUnresolved bool

	// VerbsUnknown marks a route registered for a package verb list that
	// loaded code changes. It is reported instead of documented unless the
	// verbs were read some other way.
	VerbsUnknown bool

	// GroupUnknown marks a route a function literal registers on a router of the
	// function around it that the facts cannot tell: the literal may run after
	// the variable was given another group (issue #1061). Its prefix is not
	// known, so it is reported instead of documented under none.
	GroupUnknown bool

	// VariableUnknown marks a route registered in a function that is called
	// through a variable (issue #999), when that call does not tell its path.
	// Reported instead of documented under a guess, like GroupUnknown.
	VariableUnknown bool

	// Listed marks a registration made for every entry of a list that is only
	// filled when the program runs, with the path in the entry (issue #1085). It
	// stands for routes nobody can count, so it is reported instead of documented
	// as one of them.
	Listed bool

	// PrefixUnknown marks one whose call does not tell which router it is given.
	// It is documented at the path that is known, and reported.
	PrefixUnknown bool

	// PathCatchAllAppended marks a route whose last segment is the catch-all
	// RoutePattern.PathCatchAll added, not one the program wrote. It reads as
	// a template parameter like any other, so without the mark an unreadable
	// prefix — `Static(assetPrefix(), dir)`, `/{assetPrefix}/{filepath}` —
	// would look partly resolved and be documented at the root, where nothing
	// about its location is known. undocumentablePath sets it aside.
	PathCatchAllAppended bool

	// HandlerUnbound marks a route whose handler argument followed every hop
	// it could and still names a parameter or local rather than a function
	// (see handlerUnbound). Function then renders that name's TYPE —
	// `gin.HandlerFunc` — which identifies nothing, so the mapper does not
	// make an operationId of it. Function is empty for a spread chain that has
	// no such name either (`ms[:1]...`).
	HandlerUnbound bool

	// handlerVar is the variable that the registration call names as its
	// handler, before it is followed to a value. Empty for anything else.
	handlerVar string
	// wrapsVariable marks a handler that is a middleware call around a
	// variable, logging(h): the name is the wrapper's, and what answers is not
	// known.
	wrapsVariable bool

	// HandlerLiteral is the type of a handler written as a composite literal
	// (`Handle("/x", health{})`), whose rendered Function names no declaration.
	// Set only for that shape; the summary resolves the method from it.
	HandlerLiteral handlerValueRef

	// Node is the tracker-tree node where this route was matched (the route
	// registration call). Its subtree is the interface-resolved handler flow;
	// the insight view traverses it to build the resolution trace. Not part of
	// the spec output.
	Node TrackerNodeInterface `json:"-"`
}

// OpenAPIPath returns the route's effective OpenAPI path (mount + path,
// converted to {param} form) — the same key buildPathsFromRoutes emits, so
// callers can match a RouteInfo to an OpenAPI path.
func (r *RouteInfo) OpenAPIPath() string {
	path, _ := convertPathToOpenAPI(joinPaths(r.MountPath, r.Path))
	return path
}

func NewRouteInfo() *RouteInfo {
	return &RouteInfo{
		Response:  make(map[string]*ResponseInfo),
		UsedTypes: make(map[string]*Schema),
	}
}

// IsValid checks if the route info is valid
func (r *RouteInfo) IsValid() bool {
	return r.hasPath() && (r.Handler != "" || r.HandlerNone || r.HandlerUnbound)
}

// hasPath reports whether a registration path has been extracted, counting an
// empty one (see PathEmpty).
func (r *RouteInfo) hasPath() bool {
	return r.Path != "" || r.PathEmpty
}

// RequestInfo represents request information
type RequestInfo struct {
	Schema *Schema

	// OneOfTypes holds the concrete types a polymorphic body resolves to
	// (issue #201). BodyType stays the interface — it is the Go type, and
	// several consumers key off it — but component collection marks these
	// instead, so the interface is not emitted as a component that nothing
	// references.
	OneOfTypes []string

	ContentType string
	BodyType    string

	// Alternates holds additional media types this operation accepts when a
	// handler binds more than one representation (e.g. a gin helper switching
	// between binding.JSON and binding.Form, issue #1080). Mirrors
	// ResponseInfo.Alternates.
	Alternates map[string]*Schema

	// Preserve the original binds for per-method selection before applying
	// the same-media tie rule.
	binds []*RequestInfo

	// noBodyOnGet marks a read that takes no body when the request is a GET.
	noBodyOnGet bool

	// File and Line locate the call site that produced this request body, used
	// to attribute it to an r.Method dispatch branch (see splitMethodDispatchRoutes).
	File string
	Line int

	// EntrySites are the call sites the walk passed through to reach this body,
	// the statement's own site last. See ResponseInfo.EntrySites.
	EntrySites []codePos
}

// ResponseInfo represents response information
type ResponseInfo struct {
	Schema *Schema

	// OneOfTypes holds the concrete types a polymorphic body resolves to
	// (issue #201). BodyType stays the interface — it is the Go type, and
	// several consumers key off it — but component collection marks these
	// instead, so the interface is not emitted as a component that nothing
	// references.
	OneOfTypes []string

	ContentType string
	BodyType    string

	// Alternates holds the OTHER media types this one status can carry, keyed
	// by content type — the representations a content-negotiating handler picks
	// between:
	//
	//	if r.Header.Get("Accept") == "application/xml" {
	//		xml.NewEncoder(w).Encode(item); return
	//	}
	//	json.NewEncoder(w).Encode(item)
	//
	// Both fragments are found and typed correctly, and a status is one map key,
	// so the second used to be merged away: whichever the walk saw last won, and
	// the document advertised one representation as if it were the only one
	// (issue #470). ContentType and Schema stay the primary pair — every
	// existing consumer reads them unchanged — and this carries the rest.
	//
	// Not a slice of ResponseInfo: nothing else about these fragments differs,
	// and a second ResponseInfo would invite the status, entry sites and
	// description to diverge from the response they belong to.
	Alternates map[string]*Schema

	// File and Line locate the call site that produced this response, used to
	// attribute it to an r.Method dispatch branch (see splitMethodDispatchRoutes).
	File string
	Line int

	// EntrySites are the call sites the walk passed through to reach this
	// response — the frames entered from the route down, the statement's own
	// site last.
	//
	// Attribution needs them because the statement itself is usually NOT in the
	// handler: `case http.MethodGet: h.Get(w, r)` writes its body inside h.Get,
	// whose position says nothing about which arm reached it. The site that does
	// is the call written in the arm, which is one of these (issue #382).
	EntrySites []codePos

	StatusCode int

	// ImplicitStatus is the status this body takes if no explicit status write
	// claims it during pairing — the framework's ImplicitStatus, stamped only on
	// bodies whose pattern carries no status source (see ResponseContextConfig).
	// Zero means "leave it undetermined", which is what lands under "default".
	ImplicitStatus int

	// StatusInFrame marks a status resolved from the call site's own argument —
	// a literal or constant written right there — rather than traced through a
	// parameter or a struct field several frames up.
	//
	// Only an in-frame status has an identity the pairing can trust for more
	// than one body. A shared responder (`func (ctx *Context) JSON(status int,
	// obj any)`) writes ONE `WriteHeader(status)` statement for every call in
	// the program, and which status that is depends on the invocation — a
	// distinction the tracker cannot make reliably (issue #389). Treating those
	// as one status carrying several bodies documented an LFS list endpoint's
	// 200 with the error type, measured on gitea.
	StatusInFrame bool

	// MediaTypeDeclared marks a response whose media type the handler STATED
	// with a Content-Type header write, and RawBytes one written verbatim by a
	// RawBody pattern whose bytes no serializer produced. A raw write names no
	// media type of its own, so on one status the declaration is the one that
	// says what the bytes are (issue #544).
	MediaTypeDeclared bool
	RawBytes          bool
	// RawMediaType is the media type the server sends RawBytes under when
	// nothing declares one — sniffed from a constant argument, or the server's
	// fixed default. Empty when it depends on bytes the analysis cannot see
	// (see documentUndeclaredRawBytes).
	RawMediaType string
	// mediaTypeByName marks raw bytes whose media type is only what the helper's
	// name says (see writtenByCode). It is no declaration: one of the handler's
	// or the helper's that is in effect describes the bytes, and without one
	// they are a body of that type beside whatever else the status carries.
	mediaTypeByName bool

	// DeclarationOnly marks a Content-Type declaration for a media type a
	// serializer can produce (application/xml, application/yaml, text/plain).
	// Whether it describes the body depends on what else the operation writes,
	// which one call cannot see, so pairing decides (issue #570): beside raw
	// bytes it is the body's media type, and the declaration keeps the slot;
	// beside any other body that body describes itself; alone it documents
	// nothing, since an unresolved serializer body is unresolved, not bytes.
	DeclarationOnly bool

	// HeaderDeclaration marks the Content-Type header write itself, as opposed
	// to a body that states its own media type (`c.Data(200, "application/pdf",
	// b)`). The write sends no status: the one it carries is the pattern's
	// default, so on a chain whose raw bytes went out under another status the
	// declaration belongs to THAT status (review of #577).
	HeaderDeclaration bool

	// MediaTypeFromHeader marks a serializer's body whose media type is
	// whatever the response's Content-Type header says when it goes out: the
	// call fixes no media type and writes no header of its own (see
	// ResponsePattern.SetsContentType). Its ContentType is only the default
	// that applies when the handler declares none, so a declaration in effect
	// on its chain is its media type (issue #652).
	MediaTypeFromHeader bool

	// DefaultIfUnset marks a body whose ContentType is a fallback that applies
	// only when the handler declared no Content-Type before it (see
	// ResponsePattern.DefaultContentTypeIfUnset). The call keeps a header that
	// is already set, so a declaration in effect on its chain is its media type
	// even when that is one a serializer produces, which adoption otherwise
	// refuses (issues #956, #968).
	DefaultIfUnset bool

	// UnknownMediaType marks a Content-Type declaration whose media type the
	// analysis cannot read: a Content-Type value decided at runtime, or `c.Type(ext)`
	// with an unlisted extension (ContentTypeWrite.ExtensionValue). It is always
	// DeclarationOnly. A body
	// that adopts it goes out under a media type nothing here can name, so it
	// is documented without `content` rather than under a guess.
	UnknownMediaType bool
	runtimeByName    bool

	// DefersHeaders marks a status write that leaves the headers open (see
	// ResponsePattern.DefersHeaders): a Content-Type declared after it still
	// describes the body that follows.
	DefersHeaders bool

	// HeaderWrite marks a fragment that is a response header write rather than
	// a response (issue #363): pairing attaches it to the responses it is sent
	// with, and it is never stored itself.
	HeaderWrite *ResponseHeaderWrite

	// Headers are the response headers this response is sent with, keyed by
	// their canonical MIME form so two spellings of one header are one entry.
	Headers map[string]ResponseHeaderWrite

	// StatusUnresolved marks a status WRITE whose value could not be read
	// (`w.WriteHeader(computeStatus())`). Pairing knows by it that the handler
	// does set a status on this chain, which stops a body written afterwards
	// from claiming the framework's implicit status (issue #369). A body written
	// under it documents the write; one nothing documents is stored as a
	// response of undetermined status with no body (issue #828), and keeps this
	// mark so the mapper does not mistake it for an unresolved body.
	StatusUnresolved bool

	// bodyUnread marks an unresolved status written by a call that also sends a
	// body, which could not be read either: echo's `c.JSON(errorResponse(err))`
	// passes both as one call's results. Documented as a response with no body
	// it would claim an empty answer where one is always sent.
	bodyUnread bool

	// underUnread marks a body of undetermined status that documents an
	// unresolved status write. The handler states a status there, so the mapper
	// keeps the response beside the statuses it can read, even when the body's
	// own schema says nothing.
	underUnread bool

	// detached reports whether the writer this is written to is provably not
	// the response's (see WriterDetached); nil when nothing needs asking. Read
	// off by pairing, which asks it of few writes and clears it on all: kept, it
	// would keep the write's node alive.
	detached func() bool
}

// ResponseHeaderWrite is one response header a handler sets.
type ResponseHeaderWrite struct {
	// Name is the header as the handler spells it.
	Name string
	// Example is the constant value it is set to; "" when the value is decided
	// at runtime, or when two writes reaching one response set it to
	// different constants and neither is the example.
	Example string
	// detached reports whether the header map written is provably not the
	// response's (HeaderWriteDetached, issue #543); nil when nothing needs
	// asking. Set on the write as extracted, never on a response's Headers.
	detached func() bool
	// origins are the writes of this header: the handler statement each runs
	// through, and the value it sets. One status slot can hold the responses
	// of several `switch r.Method` arms, and a method-dispatch split keeps
	// the slot for each of them: a header set on GET's arm is GET's alone,
	// while one set ahead of the switch is every method's (see
	// routeScopedToArm). The values are kept per write, not folded into
	// Example, so that split can settle the example of each method's copy:
	// GET's `X-Mode: read` and POST's `X-Mode: write` disagree only across
	// operations.
	origins []headerSetAt
}

// headerSetAt is one write of a response header: the handler statement it
// runs through and the value it sets.
type headerSetAt struct {
	top     codePos
	example string
}

// originsExample is the example writes agree on: their common value, and none
// when they set different ones (or any is decided at runtime), since no one
// value is what the client sees.
func originsExample(origins []headerSetAt) string {
	if len(origins) == 0 {
		return ""
	}
	for _, o := range origins {
		if o.example != origins[0].example {
			return ""
		}
	}
	return origins[0].example
}

// mountVisit is a mount call, the prefix around it and the one it mounts at: a
// helper that mounts what it is given is one call for every router.
type mountVisit struct {
	edge          *metadata.CallGraphEdge
	outer, prefix string
}

// Extractor provides a cleaner, more modular approach to extraction
type Extractor struct {
	run    *guard.Guard  // the run's; nil outside one
	placed []PlacedRoute // where the program serves its routes (placeRoutes)
	// unreadHandlers are the routes documented without their handler.
	unreadHandlers []PlacedRoute
	// unmetRoutes are the ones no registration was found for (walkUnmet).
	unmetRoutes []PlacedRoute

	tree            TrackerTreeInterface
	cfg             *APISpecConfig
	contextProvider ContextProvider
	schemaMapper    SchemaMapper
	overrideApplier OverrideApplier

	// Pattern matchers
	routeMatchers    []RoutePatternMatcher
	mountMatchers    []MountPatternMatcher
	securityMatchers []SecurityPatternMatcher
	requestMatchers  []RequestPatternMatcher
	responseMatchers []ResponsePatternMatcher
	paramMatchers    []ParamPatternMatcher

	// securityUnresolved collects auth middleware that was detected but matched
	// no SecurityMapping, deduped by identity. Surfaced as a warning (CLI) and
	// to the UI for interactive mapping.
	securityUnresolved []MiddlewareRef
	// securityReports are the entries of these lists, by a key of their own, and
	// securingAt is the registration whose security is being read.
	securityReports map[reportKey]*securityReport
	securingAt      string
	// placing is set while routes are put where the router model has them, and
	// settledSites are the registrations whose guards it knows.
	placing      bool
	settledSites map[string]bool

	// securityUnclassified collects unmapped middleware that shows no auth
	// signal at all — logging, recovery, rate limiting. Kept apart from
	// securityUnresolved so the warning can be about auth while these are still
	// reported, at verbose level, rather than dropped (issue #520).
	securityUnclassified []MiddlewareRef

	// securityUnread collects variables that may hold middleware whose value
	// could not be read at all, so the routes behind them are documented without
	// any security the variable may carry.
	securityUnread []MiddlewareRef
	// withUnguarded lists the With calls whose routes are documented without the
	// security their middleware carries (with_report.go).
	withUnguarded []string
	// securityCovered collects variables a mapping naming only a package or
	// receiver matches, which decides nothing about what they hold.
	securityCovered []MiddlewareRef

	// mwReadsCred memoizes readsCredential per function BaseID.
	mwReadsCred map[string]bool
	// mwInferred memoizes inferSecurity per function.
	mwInferred map[string]inferredSecurity
	// inferred are the credentials the routes' requirements name by their key
	// until nameInferredSchemes gives them a scheme name.
	inferred map[string]credential
	// writerTypeREs are the types an argument may have for the call to be able
	// to write a response (callHandsRefusalToLibrary), compiled once.
	writerTypeREs []*regexp.Regexp

	// freshFields memoizes fieldWritesFresh per field name.
	freshFields map[string]bool

	// pathParamMismatches collects handlers that read a map-key path variable
	// (e.g. mux.Vars(r)["userId"]) whose key is not declared as a `{placeholder}`
	// in the route path — a likely typo, since the read will always be empty.
	pathParamMismatches  []PathParamMismatch
	pathParamMismatchSet map[string]struct{}

	// parentFnIndex maps a function's BaseID to call edges made inside func
	// literals lexically nested in it (keyed by ParentFunction). Lets wrapper
	// look-through reach a library call that lives in the closure a middleware
	// returns — the dominant net/http/echo idiom. Built lazily.
	parentFnIndex map[string][]*metadata.CallGraphEdge
	edgesByFile   map[string][]*metadata.CallGraphEdge

	// mountEdge is the call edge of the innermost mount whose prefix the current
	// walk has joined. Set and restored by handleMountNode around the subtree it
	// walks, so it lives on the Go stack like the rest of the walk's context;
	// read only by that function's re-visit check.
	mountEdge *metadata.CallGraphEdge

	// mountNode is the node whose prefix mountEdge joined. A helper writes one
	// Mount call, so two calls of that helper share the edge. The node, and
	// what hangs under it, is the invocation (issue #1248).
	mountNode TrackerNodeInterface

	// joinedMounts are the mount nodes whose prefix this walk has joined and
	// not yet left. Two routers that mount each other through one helper reach
	// a node already on this list. Joining it again lengthens the path and the
	// walk does not end.
	joinedMounts []TrackerNodeInterface

	// applied lists every mount whose prefix the path holds, innermost first.
	// Set and restored by handleMountNode, with mountEdge.
	applied *appliedMount

	// stripBase is the prefix composed at the innermost enclosing stripped
	// mount, empty outside one: the part of the request path a strip wrapper
	// already removed before the router the walk is in saw it. A nested strip
	// prefix spells out only what was matched below that boundary, so it
	// composes onto stripBase, not onto the whole enclosing prefix (issue
	// #696). Set and restored by handleMountNode, like mountEdge.
	stripBase stripBase

	// scope is the innermost enclosing sub-router a verb-only call narrows
	// (`g := r.Methods("GET").Subrouter()`).
	scope verbScope

	// fieldScope narrows the walk of a linked producer subtree to the routes
	// registered on the one field a mount selected (issue #631); nil outside
	// such a walk. Set and restored by handleMountNode, like mountEdge.
	fieldScope *fieldScope

	// fwdFrames interns the forwarding frames that more than one call
	// contributes to (composeFrame), so a route-walk visit names one in O(1).
	// fwdChains[id-1] is the link frame id was interned from, and fwdTrimmed
	// memoizes each chain without its oldest call (trimOldest).
	fwdFrames  map[fwdLink]int32
	fwdChains  []fwdLink
	fwdTrimmed map[int32]int32
	// fwdBindings interns the parameter bindings of forward-only calls
	// (rebind): fwdBindingIDs names each by its canonical form, and
	// fwdBindings[id-1] maps a parameter to the frame argument it holds.
	fwdBindingIDs map[string]int32
	fwdBindings   []map[string]string

	// scc is the call graph's SCC condensation, built lazily and shared by
	// every reachability summary (docs/TRACKER_REDESIGN.md step 3).
	scc *metadata.CallGraphSCC
	// callDepthsByFn caches handlerCallDepths per handler function: the BFS
	// is over the whole call graph and pairAndFillResponses runs once per
	// route extraction context.
	callDepthsByFn map[string]map[string]int
	// blocks indexes the recorded control-flow regions of every file, for the
	// dominance question response pairing asks. Built once, on first use.
	blocks *blockIndex
	// handlerFans memoizes handlerFanOf per argument.
	handlerFans map[*metadata.CallArgument]handlerFan
	// extractedRouteIDs marks route identities whose subtree walk has
	// already run in this extraction. Fragment extraction is pure, so a
	// re-visit of the same (function, mount, path, method) through another
	// traversal context reproduces byte-identical results — skip the walk.
	extractedRouteIDs map[string]bool
	// routeVisits counts the registrations reached, repeats included, and
	// mountsWithRoutes are the stripped mounts at least one was reached through.
	routeVisits      int
	mountsWithRoutes map[mountVisit]bool

	// Per-edge matcher-verdict memos. The MatchNode implementations of the
	// response/request/param matcher families are pure functions of the call
	// edge (callee name/receiver/package and caller name), and the lazy tree
	// visits the same edge through many node copies — memoizing the FIRST
	// matching matcher index per edge (-1 = none) removes the dominant
	// repeated regex work from route-subtree walks. Extraction itself stays
	// per-node: it depends on the node's ancestry.
	respMatcherByEdge  map[*metadata.CallGraphEdge]int16
	reqMatcherByEdge   map[*metadata.CallGraphEdge]int16
	paramMatcherByEdge map[*metadata.CallGraphEdge]int16
	// upgradeByEdge is the same memo for the upgrade patterns (upgradeKind).
	upgradeByEdge map[*metadata.CallGraphEdge]int16
	// Route matching keeps ALL matching indexes (not just the first):
	// executeRoutePattern arbitrates between them by priority and extraction
	// success. Multi-framework config merging multiplied the route-matcher
	// count, which made the per-node linear scan visible on large-project
	// profiles; matching depends only on edge facts, so it memoizes cleanly.
	routeMatchersByEdge map[*metadata.CallGraphEdge][]int16
	// reachSets caches, per accessor pattern, which function BaseIDs
	// transitively reach a matching call. See reachability.go.
	reachSets map[string]map[string]bool
	// mwResolved memoizes, per function BaseID, the mapping-matching
	// middleware refs transitively reachable through it. See reachability.go.
	mwResolved map[string][]MiddlewareRef
	mwOnStack  map[string]bool
}

// NewExtractor creates a new refactored extractor
func NewExtractor(tree TrackerTreeInterface, cfg *APISpecConfig) *Extractor {
	contextProvider := NewContextProvider(tree.GetMetadata())
	run := tree.GetMetadata().Guard()
	schemaMapper := NewSchemaMapper(cfg)
	overrideApplier := NewOverrideApplier(cfg)

	extractor := &Extractor{
		run:             run,
		tree:            tree,
		cfg:             cfg,
		contextProvider: contextProvider,
		schemaMapper:    schemaMapper,
		overrideApplier: overrideApplier,
	}

	// Initialize pattern matchers
	extractor.initializePatternMatchers()

	return extractor
}

// initializePatternMatchers initializes all pattern matchers
func (e *Extractor) initializePatternMatchers() {
	// Initialize route matchers
	for _, pattern := range e.cfg.Framework.RoutePatterns {
		matcher := NewRoutePatternMatcher(pattern, e.cfg, e.contextProvider)
		e.routeMatchers = append(e.routeMatchers, matcher)
	}

	// Initialize mount matchers
	for _, pattern := range e.cfg.Framework.MountPatterns {
		matcher := NewMountPatternMatcher(pattern, e.cfg, e.contextProvider)
		e.mountMatchers = append(e.mountMatchers, matcher)
	}

	// Initialize security matchers
	for _, pattern := range e.cfg.Framework.SecurityPatterns {
		matcher := NewSecurityPatternMatcher(pattern, e.cfg, e.contextProvider)
		e.securityMatchers = append(e.securityMatchers, matcher)
	}

	// Initialize request matchers
	for _, pattern := range e.cfg.Framework.RequestBodyPatterns {
		matcher := NewRequestPatternMatcher(pattern, e.cfg, e.contextProvider)
		e.requestMatchers = append(e.requestMatchers, matcher)
	}

	// Initialize response matchers
	for _, pattern := range e.cfg.Framework.ResponsePatterns {
		matcher := NewResponsePatternMatcher(pattern, e.cfg, e.contextProvider)
		e.responseMatchers = append(e.responseMatchers, matcher)
	}

	// Initialize param matchers
	for _, pattern := range e.cfg.Framework.ParamPatterns {
		matcher := NewParamPatternMatcher(pattern, e.cfg, e.contextProvider)
		e.paramMatchers = append(e.paramMatchers, matcher)
	}
}

// ExtractRoutes extracts all routes from the tracker tree
func (e *Extractor) ExtractRoutes() []*RouteInfo {
	// Installed before the first expansion, not at tree construction, because
	// the matcher families belong to the extractor. The tree expands nothing
	// until walked, so this is in time (issue #318, prune.go).
	e.enableBarrenPruning()
	e.watchPlacedCalls()

	routes := make([]*RouteInfo, 0)
	for _, root := range e.tree.GetRoots() {
		e.traverseForRoutes(root, "", nil, nil, nil, &routes)
	}
	routes = e.walkUnmet(routes)
	routes = mergeSameRoutes(e.placeRoutes(dropSubsumedMountPrefixes(dropPathlessCopies(routes)), e.placed))

	// One registration naming several verbs becomes one route per verb. Done
	// before dispatch splitting so both passes see a set where a route has exactly
	// one method (issue #221).
	routes = expandMultiVerbRoutes(routes)

	// Split handlers that dispatch on r.Method (switch/if) into one route per
	// HTTP method, before the per-route diagnostics below run on the settled set.
	routes = splitMethodDispatchRoutes(routes)

	// Between dispatch splitting and the guesses (golden rule #8).
	routes = preferKnownHandler(dropDeadParams(mergeSettledDuplicates(applyUpgradeMethod(routes))))

	e.dropDocumented(routes)

	// Last of the verb passes: each route is now one operation.
	dropNoBodyForGet(routes)

	// Diagnose map-key path-variable reads whose key matches no path placeholder.
	// Done over the finalised route set so method/path are settled (handleRouteNode
	// runs on transient, pre-dedup route objects).
	for _, r := range routes {
		e.recordPathVarKeyMismatches(r)
	}
	e.reportWithRouters(routes)
	return routes
}

// dropSubsumedMountPrefixes removes spurious partially-mounted duplicates of a
// route. A nested mount (e.g. main mounts /api → handler, handler mounts /user
// → userRoutes) is reached by the traversal through several contexts, so the
// same handler can be emitted at every *subset* of its mount chain
// (/api/user/{id} but also /api/{id}, /user/{id}, /{id}). Only the most-mounted
// one is real.
//
// A route is dropped when, for the same registration call site, Function,
// Method and Path, another route exists whose mount-path segments are a strict
// ordered *superset*: i.e. this route's segments are a subsequence of the
// other's. Genuine multi-mounts of the same sub-router at distinct prefixes
// (e.g. /v2/api and /{mountPoint}) are not subsequences of each other, so both
// survive.
//
// The call site is what makes a pair an echo rather than two endpoints (issue
// #614). An echo is ONE registration reached through several contexts; two
// registrations whose prefixes merely extend each other
//
//	repo.GET("/attachments/:uuid", h)
//	repo.Group("/issues/:index").GET("/attachments/:uuid", h)
//
// share every other field of the key and have subsequence mounts too, and the
// shorter one is a real endpoint. Segments alone cannot tell them apart.
//
// Nor is a copy an echo when the two hang under different groups one variable
// may hold (issue #1071): after `if admin { g = g.Group("/admin") }`, `g.GET`
// is one registration that serves /base/x on some runs and /base/admin/x on
// others.
func dropSubsumedMountPrefixes(routes []*RouteInfo) []*RouteInfo {
	type key struct{ site, fn, method, path string }
	groups := make(map[key][]int)
	segs := make([][]string, len(routes))
	for i, r := range routes {
		segs[i] = mountSegments(r.MountPath)
		k := key{registrationSite(r), r.Function, r.Method, r.Path}
		groups[k] = append(groups[k], i)
	}

	drop := make([]bool, len(routes))
	// echoOf reports whether i's segments are a strictly shorter subsequence of
	// j's (j is the more-complete mount of the same handler).
	echoOf := func(i, j int) bool {
		return len(segs[i]) < len(segs[j]) && isSubsequence(segs[i], segs[j]) &&
			!alternativeGroups(routes[i], routes[j])
	}
	for _, idxs := range groups {
		if len(idxs) < 2 {
			continue
		}
		for _, i := range idxs {
			for _, j := range idxs {
				if i == j {
					continue
				}
				if echoOf(i, j) {
					drop[i] = true
					break
				}
			}
		}
	}

	// A dropped duplicate is the same handler reached through a partial
	// mount context, and its extraction resolved real fragments (error
	// bodies, defaults) that the surviving context may not have walked.
	// Fold each dropped route into its survivors before discarding, so the
	// output does not depend on which traversal context wins subsumption.
	// Only a survivor whose prefix holds the dropped one's is the same route:
	// where a variable may hold /api or /api/private, a copy at /private carries
	// that group's security, which /api does not have (issue #1071).
	// (Safe now that fragments are extracted purely and paired by frame —
	// there is no order-dependent junk left to amplify.)
	for _, idxs := range groups {
		var keep, dropped []int
		for _, i := range idxs {
			if drop[i] {
				dropped = append(dropped, i)
			} else {
				keep = append(keep, i)
			}
		}
		for _, di := range dropped {
			for _, ki := range keep {
				if isSubsequence(segs[di], segs[ki]) {
					mergeRouteExtraction(routes[ki], routes[di])
				}
			}
		}
	}

	out := routes[:0]
	for i, r := range routes {
		if !drop[i] {
			out = append(out, r)
		}
	}
	return out
}

// alternativeGroups reports whether a and b, two copies of one registration,
// hang under different groups a variable may hold, each with everything its
// group is made from (see LazyNode.groupLineage).
func alternativeGroups(a, b *RouteInfo) bool {
	an, ok := a.Node.(*LazyNode)
	if !ok {
		return false
	}
	bn, ok := b.Node.(*LazyNode)
	if !ok {
		return false
	}
	al, ok := an.groupLineage()
	if !ok {
		return false
	}
	bl, ok := bn.groupLineage()
	return ok && !slices.Equal(al, bl)
}

// registrationSite identifies the registration call a route was matched at:
// the callee's instance ID, which carries the call's source position. Echo
// copies of one registration are different tree nodes over the same call-graph
// edge, so they share it; separate registrations do not. A route with no
// matched edge (only hand-built ones in tests) has no site, and all such
// routes are judged together as before.
func registrationSite(r *RouteInfo) string {
	if r.Node == nil {
		return ""
	}
	if edge := r.Node.GetEdge(); edge != nil {
		return edge.Callee.ID()
	}
	return ""
}

// mountSegments splits a mount path into its non-empty segments
// ("/api/user/" → ["api","user"], "" → []).
func mountSegments(mountPath string) []string {
	mountPath = strings.Trim(mountPath, "/")
	if mountPath == "" {
		return nil
	}
	return strings.Split(mountPath, "/")
}

// isSubsequence reports whether a appears as an ordered (not necessarily
// contiguous) subsequence of b.
func isSubsequence(a, b []string) bool {
	if len(a) == 0 {
		return true
	}
	i := 0
	for _, x := range b {
		if x == a[i] {
			if i++; i == len(a) {
				return true
			}
		}
	}
	return false
}

// traverseForRoutes traverses the tree to find routes
func (e *Extractor) traverseForRoutes(node TrackerNodeInterface, mountPath string, mountTags []string, mountDynParams []string, mountMW []MiddlewareRef, routes *[]*RouteInfo) {
	e.traverseForRoutesWithVisited(node, fwdFrame{}, mountPath, mountTags, mountDynParams, mountMW, routes, make(map[string]bool))
}

// traverseForRoutesWithVisited traverses with visited tracking to prevent cycles.
//
// parentFrame is the forwarding frame node's parent hands its children (see
// forwardingFrames), carried down the walk rather than recomputed from the
// ancestry. A walk that enters a subtree out of containment — a mounted router
// reached through its assignment or its caller's argument — passes the zero
// frame: the stack above it is not the subtree's ancestry, so the frame starts
// over at the subtree.
func (e *Extractor) traverseForRoutesWithVisited(node TrackerNodeInterface, parentFrame fwdFrame, mountPath string, mountTags []string, mountDynParams []string, mountMW []MiddlewareRef, routes *[]*RouteInfo, visited map[string]bool) {
	e.run.Check()
	if node == nil {
		return
	}
	// A mount chained onto a pathFromMount registration, or onto the mount
	// that gave that registration its path, is walked from that registration
	// with the prefix already applied. Reaching it again with no prefix would
	// document the inner path alone (issue #1123).
	if e.chainedMountMissingPrefix(node, mountPath) {
		return
	}

	// Prevent infinite recursion. The key includes mountPath so the same
	// sub-router can be mounted at multiple prefixes (each visit walks
	// the sub-tree under a different mount). Cycles within a single mount
	// context still short-circuit because mountPath only changes when a
	// Mount call introduces a new prefix — see issue #34 follow-up.
	// Inside a field-scoped link, a call on another part of the produced value
	// is not walked at all, and one made on the field itself takes its whole
	// subtree with it: everything below belongs to the field. See fieldScope.
	if s := e.fieldScope; s != nil {
		switch s.classify(e, node) {
		case fieldOff:
			return
		case fieldOn:
			e.fieldScope = nil
			e.traverseForRoutesWithVisited(node, parentFrame, mountPath, mountTags, mountDynParams, mountMW, routes, visited)
			e.fieldScope = s
			return
		}
	}

	read, frame := e.forwardingFrames(node, parentFrame)
	nodeKey := visitKey(node, read, mountPath)
	if s := e.fieldScope; s != nil {
		// Two fields of one value mounted at the same prefix walk the same
		// producer subtree; a call shared by both (`rs.Setup()`) must be
		// entered once per field, or the second field's routes are lost.
		nodeKey += s.key
	}
	if len(e.scope.verbs) > 0 {
		nodeKey += "|" + strings.Join(e.scope.verbs, ",")
	}
	if visited[nodeKey] {
		return
	}
	visited[nodeKey] = true

	routeInfo := NewRouteInfo()
	if len(e.scope.verbs) > 0 {
		routeInfo.Method, routeInfo.ExtraMethods = e.scope.verbs[0], slices.Clone(e.scope.verbs[1:])
		routeInfo.MethodExplicit = true
	}

	// A router handed to a prefix unstripped is given the whole request path, so
	// its routes keep their own (issue #832).
	if e.servesUnstripped(node) {
		mountPath, mountDynParams, mountTags = e.stripBase.path, e.stripBase.dynParams, nil
		if mountPath != "" {
			mountTags = []string{mountPath}
		}
	}

	// Check for mount patterns first
	if mountInfo, isMount := e.executeMountPattern(node); isMount {
		again, before := node.GetEdge() == e.mountEdge, e.routeVisits
		e.handleMountNode(node, frame, mountInfo, mountPath, mountTags, mountDynParams, mountMW, routes, visited)
		if len(mountInfo.Pattern.StripWrappers) == 0 || again {
			return
		}
		// A router behind a strip wrapper whose routes are not found is still a
		// handler: the call stays the route it is without the mount
		// (`r.Any("/v/*p", gin.WrapH(http.StripPrefix("/v", s.api)))`).
		visit := mountVisit{node.GetEdge(), mountPath, mountInfo.Path}
		if e.routeVisits > before {
			if e.mountsWithRoutes == nil {
				e.mountsWithRoutes = map[mountVisit]bool{}
			}
			e.mountsWithRoutes[visit] = true
		} else if !e.mountsWithRoutes[visit] && e.executeRoutePattern(node, routeInfo) {
			e.handleRouteNode(node, read, routeInfo, mountPath, mountTags, mountDynParams, mountMW, routes)
		}
	} else if scope := e.subRouterScope(node); scope.router != "" {
		// Not a route: the routes are the ones registered on the sub-router.
		// Its verbs replace an enclosing sub-router's.
		outer := e.scope
		e.scope = scope
		for _, child := range node.GetChildren() {
			e.traverseForRoutesWithVisited(child, frame, mountPath, mountTags, mountDynParams, mountMW, routes, visited)
		}
		e.scope = outer
	} else if isRoute := !e.continuesVerbModifier(node) && e.executeRoutePattern(node, routeInfo); isRoute {
		// A pathFromMount registration belongs to the mount that holds its
		// path. Reached from the function, or from an outer group, the same
		// call would be documented at that outer prefix (issue #1123).
		if routeInfo.PathFromMount && !e.pathFromMountReached(node) {
			return
		}
		// Check for route patterns
		e.handleRouteNode(node, read, routeInfo, mountPath, mountTags, mountDynParams, mountMW, routes)
		for _, next := range routeInfo.chained {
			e.traverseForRoutesWithVisited(next, frame, mountPath, mountTags, mountDynParams, mountMW, routes, visited)
		}
	} else {
		// Continue traversing children. Router-scoped auth middleware (e.g.
		// chi/echo `Use`) applies to its sibling routes/mounts that share the
		// same caller scope, so gather it per-caller and fold it into each
		// child's carried security.
		children := e.fieldScopedChildren(node.GetChildren())
		mountMW = mergeMW(mountMW, e.copiedRouterSecurity(node))
		routerByCaller := e.collectRouterSecurityByCaller(children)
		for _, child := range children {
			childMW := mergeMW(mountMW, e.routerSecurityFor(routerByCaller, child))
			e.traverseForRoutesWithVisited(child, frame, mountPath, mountTags, mountDynParams, childMW, routes, visited)
		}
	}
}

// copiedRouterSecurity is the router-scope middleware (`Use`) of the router a
// helper's argument stands for when the variable holds a plain copy of it. The
// helper's routes hang where it is called, not under that router's node, which
// is where a direct registration on the variable finds the `Use` as a sibling;
// without it the copy is documented open while the server guards it (#1199).
func (e *Extractor) copiedRouterSecurity(node TrackerNodeInterface) []MiddlewareRef {
	n, ok := node.(*LazyNode)
	if !ok || len(e.securityMatchers) == 0 {
		return nil
	}
	id := n.copiedProducerID()
	if id == "" {
		return nil
	}
	var refs []MiddlewareRef
	for _, edge := range n.tree.receiverChildren[id] {
		var bestPriority int
		var best []MiddlewareRef
		found := false
		for _, m := range e.securityMatchers {
			if m.Scope() != SecurityScopeRouter || !m.MatchEdge(edge) {
				continue
			}
			if p := m.GetPriority(); !found || p > bestPriority {
				best, bestPriority, found = m.ExtractMiddlewareFromEdge(edge), p, true
			}
		}
		refs = append(refs, best...)
	}
	return refs
}

// verbScope is a sub-router that serves only some verbs: every route registered
// on it is served for those, unless it names its own. router is the identity of
// the call that makes it.
type verbScope struct {
	verbs  []string
	router string
}

// subRouterScope returns the scope a verb-only call opens when a sub-router is
// made further down its chain (`r.Methods("GET").Schemes("https").Subrouter()`),
// and the zero scope when the call qualifies one registration.
func (e *Extractor) subRouterScope(node TrackerNodeInterface) verbScope {
	if node.GetArgument() != nil || node.GetEdge() == nil {
		return verbScope{}
	}
	for _, i := range e.routeMatchersFor(node) {
		if !e.routeMatchers[i].IsVerbModifier(node.GetEdge(), node) {
			continue
		}
		info := NewRouteInfo()
		if router := e.chainedSubRouter(node); router != "" && e.routeMatchers[i].ExtractRoute(node, info) {
			return verbScope{verbs: append([]string{info.Method}, info.ExtraMethods...), router: router}
		}
	}
	return verbScope{}
}

// chainedSubRouter returns the identity of the call chained after node's that
// makes a router of its own, as opposed to mounting one it is given.
func (e *Extractor) chainedSubRouter(node TrackerNodeInterface) string {
	for _, next := range node.GetChildren() {
		if !chainedOn(node, next) {
			continue
		}
		if info, ok := e.executeMountPattern(next); ok {
			if info.RouterArg == nil {
				return next.GetEdge().Callee.ID()
			}
			continue
		}
		if router := e.chainedSubRouter(next); router != "" {
			return router
		}
	}
	return ""
}

// executeMountPattern executes mount pattern matching
func (e *Extractor) executeMountPattern(node TrackerNodeInterface) (MountInfo, bool) {
	var bestMatch MountInfo
	var bestPriority int
	var found bool

	for _, matcher := range e.mountMatchers {
		if matcher.MatchNode(node) {
			priority := matcher.GetPriority()
			if !found || priority > bestPriority {
				mountInfo := matcher.ExtractMount(node)
				bestMatch = mountInfo
				bestPriority = priority
				found = true
			}
		}
	}

	return bestMatch, found
}

// continuesVerbModifier reports whether the node's call is chained after a call
// that only supplies the registration's verb — `r.Methods("GET").Path("/x")
// .HandlerFunc(h)`. The tracker also reaches `Path` and `HandlerFunc` as
// registrations in their own right, with the head of the chain cut off; read
// that way they carry a path but no verb, take the POST default, and document
// an operation that does not exist (issue #691). The head's own walk already
// reaches them as chain children, with the verb, so the continuation must not
// start a second route. Decided on the chain link, never on the rendered path.
func (e *Extractor) continuesVerbModifier(node TrackerNodeInterface) bool {
	if node == nil || node.GetEdge() == nil {
		return false
	}
	for parent := node.GetEdge().ChainParent; parent != nil; parent = parent.ChainParent {
		// What is called on the sub-router registers by itself, with the verb
		// as its scope. Matched by identity, as in chainedOn.
		if e.scope.router != "" && parent.Callee.ID() == e.scope.router {
			return false
		}
		for _, m := range e.routeMatchers {
			if m.IsVerbModifier(parent, node) {
				return true
			}
		}
	}
	return false
}

// registersRoute reports whether node's call registers a whole route by itself.
func (e *Extractor) registersRoute(node TrackerNodeInterface) bool {
	if node == nil || node.GetArgument() != nil {
		return false
	}
	for _, i := range e.routeMatchersFor(node) {
		if e.routeMatchers[i].RegistersRoute(node.GetEdge()) {
			return true
		}
	}
	return false
}

// chainedOn reports whether next is a call made on the result of node's call.
// The link is matched by identity, not by pointer: ChainParent is taken while
// the call graph is still being built.
func chainedOn(node, next TrackerNodeInterface) bool {
	if node == nil || next == nil || next.GetArgument() != nil {
		return false
	}
	edge, on := next.GetEdge(), node.GetEdge()
	return edge != nil && on != nil && edge.ChainParent != nil &&
		edge.ChainParent.Callee.ID() == on.Callee.ID()
}

// calledOnResultVariable reports whether next is a call made, in the same
// function, on the variable on's result was assigned to.
func calledOnResultVariable(on, next *metadata.CallGraphEdge) bool {
	return on.CalleeRecvVarName != "" && next.CalleeVarName == on.CalleeRecvVarName &&
		next.Caller.BaseID() == on.Caller.BaseID()
}

// madeOnResultOf reports whether next, a child of node, is made on what
// registration returned: chained on it, or called on a variable that holds it,
// with any calls in between (`Get(…).Use(mw).Delete(…)`) made on it too. A chain
// written further in is not: a house router's `Get` runs
// `r.mux.With(mw).Method(verb, pattern, h)`, which registers the same route.
func madeOnResultOf(registration, node, next TrackerNodeInterface) bool {
	if registration == nil || node == nil || next == nil || next.GetArgument() != nil {
		return false
	}
	first, on, edge := registration.GetEdge(), node.GetEdge(), next.GetEdge()
	if first == nil || on == nil || edge == nil || !chainedOn(node, next) && !calledOnResultVariable(on, edge) {
		return false
	}
	// The calls in between are read from their edges: the tree does not hang a
	// chained call under the one it is chained on.
	for ; ; on = on.ChainParent {
		if on.Callee.ID() == first.Callee.ID() {
			return true
		}
		if on.ChainParent == nil {
			return calledOnResultVariable(first, on)
		}
	}
}

// pathFromMountReached reports whether node is registered on the mount whose
// prefix the current walk has joined. The call is chained on that mount, or
// made on a variable that holds the mount or a later call on it.
func (e *Extractor) pathFromMountReached(node TrackerNodeInterface) bool {
	if e.mountEdge == nil || node == nil || node.GetEdge() == nil {
		return false
	}
	for cur := node.GetEdge(); cur != nil; cur = cur.ChainParent {
		if cur != node.GetEdge() {
			if sameMountCall(cur, e.mountEdge) {
				return true
			}
			// An inner mount owns the path. A call on the outer mount's
			// variable is not this registration's mount.
			if _, isMount := e.executeMountPattern(newEdgeNode(cur)); isMount {
				return false
			}
		}
		// Only a call made on the variable is on the mount's result. A later
		// call in the same chain can still name that variable, and treating
		// it as the mount documents the verb at the prefix around the chain.
		// A copy of that variable is the same receiver (issue #718).
		if cur.ChainParent == nil && e.calledOnMountVariable(e.mountEdge, cur) {
			return true
		}
	}
	return false
}

// servesUnstripped reports whether node registers a router, without a strip
// wrapper, on a mount that would serve its whole prefix with a handler:
// `r.PathPrefix("/api").Handler(sub)`.
func (e *Extractor) servesUnstripped(node TrackerNodeInterface) bool {
	if node.GetEdge() == nil || node.GetArgument() != nil || e.mountEdge == nil {
		return false
	}
	for _, matcher := range e.routeMatchers {
		if impl, ok := matcher.(*RoutePatternMatcherImpl); ok && impl.mountsRouter(node.GetEdge()) {
			if _, stripped := e.executeMountPattern(node); stripped {
				return false
			}
			return e.catchAllOfMount(node) != ""
		}
	}
	return false
}

// mountCatchAll returns the catch-all name of the mount node is registered on
// with no path of its own, and "" when there is none. A path given earlier in
// the same statement is the route's own: the Handler call of
// `api.Methods("GET").Path("/x").Handler(h)`, met alone, serves no prefix.
func (e *Extractor) mountCatchAll(node TrackerNodeInterface) string {
	name := e.catchAllOfMount(node)
	if name == "" {
		return ""
	}
	for on := node.GetEdge().ChainParent; on != nil; on = on.ChainParent {
		for _, matcher := range e.routeMatchers {
			if impl, ok := matcher.(*RoutePatternMatcherImpl); ok && impl.pattern.PathFromArg && impl.MatchEdge(on) {
				return ""
			}
		}
	}
	return name
}

// prefixLaterInChain reads the prefixes that the calls chained after node give,
// and the catch-all name of the last one.
func (e *Extractor) prefixLaterInChain(node TrackerNodeInterface) (prefix MountInfo, catchAll string) {
	if node.GetEdge() == nil {
		return prefix, ""
	}
	on := node.GetEdge().Callee.ID()
	for _, child := range node.GetChildren() {
		if child.GetArgument() != nil || child.GetEdge() == nil || child.GetEdge().ChainParent == nil || child.GetEdge().ChainParent.Callee.ID() != on {
			continue
		}
		prefix, catchAll = e.prefixLaterInChain(child)
		if info, ok := e.executeMountPattern(child); ok && info.Pattern.PathCatchAll != "" {
			// As for a mount in a mount: a name that one of them declares
			// stays, and a synthesized one yields to it.
			info.Path, info.DynamicParams = disambiguateDynamicNames(
				info.Path, info.DynamicParams, realParamNames(prefix.Path, prefix.DynamicParams), prefix.Path)
			prefix.Path, prefix.DynamicParams = disambiguateDynamicNames(
				prefix.Path, prefix.DynamicParams, templateParamNames(info.Path, info.DynamicParams))
			prefix.Path = joinPaths(info.Path, prefix.Path)
			prefix.DynamicParams = appendUniqueStrings(info.DynamicParams, prefix.DynamicParams...)
			if catchAll == "" {
				catchAll = info.Pattern.PathCatchAll
			}
		}
		if catchAll != "" {
			break
		}
	}
	return prefix, catchAll
}

// catchAllOfMount returns MountPattern.PathCatchAll of the mount node is
// registered on.
func (e *Extractor) catchAllOfMount(node TrackerNodeInterface) string {
	if !e.pathFromMountReached(node) {
		return ""
	}
	info, ok := e.executeMountPattern(newEdgeNode(e.mountEdge))
	if !ok {
		return ""
	}
	return info.Pattern.PathCatchAll
}

// calledOnMountVariable reports whether next is a call on the variable that
// holds on's result, or on a local copy of that variable.
func (e *Extractor) calledOnMountVariable(on, next *metadata.CallGraphEdge) bool {
	if calledOnResultVariable(on, next) {
		return true
	}
	if on == nil || next == nil || on.CalleeRecvVarName == "" || next.CalleeVarName == "" {
		return false
	}
	if next.Caller.BaseID() != on.Caller.BaseID() {
		return false
	}
	impl, _ := e.contextProvider.(*ContextProviderImpl)
	if impl == nil {
		return false
	}
	return impl.identAlias(next, next.CalleeVarName) == on.CalleeRecvVarName
}

// mountJoined reports whether node is a mount whose prefix this walk has
// joined and not yet left.
func (e *Extractor) mountJoined(node TrackerNodeInterface) bool {
	for _, joined := range e.joinedMounts {
		if joined == node {
			return true
		}
	}
	return false
}

// revisitOfJoinedMount reports whether node is the mount whose prefix this
// walk already joined, or an argument node hanging under that mount. Both
// carry the mount's call edge. A second call of a helper that writes that
// Mount once carries the same edge and is a different node, under the
// helper call that entered it (issue #1248).
func (e *Extractor) revisitOfJoinedMount(node TrackerNodeInterface) bool {
	if e.mountNode == nil || node == nil || node.GetEdge() == nil || e.mountEdge == nil {
		return false
	}
	if node.GetEdge() != e.mountEdge {
		return false
	}
	for cur := node; cur != nil; cur = cur.GetParent() {
		if cur == e.mountNode {
			return true
		}
	}
	return false
}

// sameMountCall reports whether two edges are the same mount call. Callee.ID
// is not enough: every call in one chained statement can share the statement
// position, so RouteChain("/b") and RouteChain("/c") would look like one call.
func sameMountCall(a, b *metadata.CallGraphEdge) bool {
	if a == nil || b == nil {
		return false
	}
	if a == b {
		return true
	}
	// ChainDepth separates those calls: each step of the chain is one deeper.
	// The path literal is on the argument's value; Raw and Position are empty
	// for a literal written in that statement.
	if a.Callee.ID() != b.Callee.ID() || a.ChainDepth != b.ChainDepth || len(a.Args) != len(b.Args) {
		return false
	}
	for i := range a.Args {
		if a.Args[i].GetValue() != b.Args[i].GetValue() || a.Args[i].GetRaw() != b.Args[i].GetRaw() || a.Args[i].GetPosition() != b.Args[i].GetPosition() {
			return false
		}
	}
	return true
}

// chainedMountMissingPrefix reports whether node is a mount written on the
// result of a pathFromMount registration or of the mount that registration
// takes its path from, reached with no prefix. The prefixed visit starts from
// that registration; this one would document only the inner mount path.
func (e *Extractor) chainedMountMissingPrefix(node TrackerNodeInterface, mountPath string) bool {
	if mountPath != "" || node == nil || node.GetArgument() != nil {
		return false
	}
	edge := node.GetEdge()
	if edge == nil || edge.ChainParent == nil {
		return false
	}
	if _, isMount := e.executeMountPattern(node); !isMount {
		return false
	}
	// Walk past empty parent mounts. `Group("").Group("/x")` has no earlier
	// prefix, so the visit with no prefix is the real one.
	// `Group("/api").Group("").RouteChain("/events")` does: the unprefixed
	// visit would document `/events` beside `/api/events`.
	for parent := edge.ChainParent; parent != nil; parent = parent.ChainParent {
		for _, matcher := range e.routeMatchers {
			impl, ok := matcher.(*RoutePatternMatcherImpl)
			if ok && impl.pattern.PathFromMount && impl.MatchEdge(parent) {
				return true
			}
		}
		parentInfo, parentMount := e.executeMountPattern(newEdgeNode(parent))
		if !parentMount {
			return false
		}
		if parentInfo.Path != "" {
			return true
		}
	}
	return false
}

// startsNextRegistration reports whether next begins another route, or another
// group, in the statement node registers one in. fiber's and gin's methods
// return the router: `app.Get("/x", get).Delete("/y", del)` is two routes,
// where mux's `HandleFunc("/x", h).Methods("GET")` is one in two calls (issue
// #871). Only a call after a registration complete in itself can be another. It
// need not be chained: in `ch := v1.GET("/a", get); ch.POST("/b", create)` the
// second is made on a variable that holds the first one's result.
func (e *Extractor) startsNextRegistration(route *RouteInfo, node, next TrackerNodeInterface) bool {
	if !madeOnResultOf(route.Node, node, next) || !e.registersRoute(route.Node) {
		return false
	}
	if e.registersRoute(next) {
		return true
	}
	_, isMount := e.executeMountPattern(next)
	return isMount
}

// executeRoutePattern executes route pattern matching
func (e *Extractor) executeRoutePattern(node TrackerNodeInterface, routeInfo *RouteInfo) bool {
	var bestPriority int
	var found bool

	for _, i := range e.routeMatchersFor(node) {
		matcher := e.routeMatchers[i]
		priority := matcher.GetPriority()
		if !found || priority > bestPriority {
			found = matcher.ExtractRoute(node, routeInfo)
			if found {
				bestPriority = priority
			}
		}
	}

	if found {
		if list := verbListChainOf(e.contextProvider, e.cfg, node.GetEdge()); list != nil && list.changed {
			routeInfo.VerbsUnknown = true
		}
		if tree, ok := e.tree.(interface {
			groupUnknownAt(*metadata.CallGraphEdge) bool
		}); ok && tree.groupUnknownAt(node.GetEdge()) {
			routeInfo.GroupUnknown = true
		}
		if n, ok := node.(*LazyNode); ok {
			routeInfo.VariableUnknown = n.pathUnknown(routeInfo.Path)
			routeInfo.PrefixUnknown = n.routerUnknown(e.applied)
		}
	}

	return found
}

// routeMatchersFor returns the indexes of route matchers accepting the
// node's edge, in matcher order, memoized per edge (nil = none). Route
// MatchNode reads only edge facts (callee name/receiver/package, caller
// name), never node ancestry, so the set is a property of the edge.
func (e *Extractor) routeMatchersFor(node TrackerNodeInterface) []int16 {
	if node == nil || node.GetEdge() == nil {
		return nil
	}
	edge := node.GetEdge()
	if idxs, ok := e.routeMatchersByEdge[edge]; ok {
		return idxs
	}
	var idxs []int16
	for i, matcher := range e.routeMatchers {
		if matcher.MatchNode(node) {
			idxs = append(idxs, int16(i))
		}
	}
	if e.routeMatchersByEdge == nil {
		e.routeMatchersByEdge = map[*metadata.CallGraphEdge][]int16{}
	}
	e.routeMatchersByEdge[edge] = idxs
	return idxs
}

// collectNodeSecurity runs the security matchers on a single node and returns
// the middleware refs of the best-priority match plus its scope. matched is
// false when no security pattern applies (the common case).
func (e *Extractor) collectNodeSecurity(node TrackerNodeInterface) (refs []MiddlewareRef, scope string, matched bool) {
	var bestPriority int
	for _, m := range e.securityMatchers {
		if !m.MatchNode(node) {
			continue
		}
		priority := m.GetPriority()
		if !matched || priority > bestPriority {
			refs = m.ExtractMiddleware(node)
			scope = m.Scope()
			bestPriority = priority
			matched = true
		}
	}
	return refs, scope, matched
}

// callerKey identifies the enclosing function/closure of a node's call. Closure
// bodies are flattened into the tree, so a node's siblings may belong to
// different callers; router-scope middleware must only reach siblings sharing
// its caller (e.g. chi `rg.Use` inside a Group(func(rg){...}) closure applies to
// the group's routes, not to a Mount registered on the outer router).
func (e *Extractor) callerKey(node TrackerNodeInterface) string {
	if node == nil || node.GetEdge() == nil {
		return ""
	}
	return e.callKey(&node.GetEdge().Caller)
}

// callKey is callerKey for the function itself.
func (e *Extractor) callKey(fn *metadata.Call) string {
	return e.contextProvider.GetString(fn.Name) + "|" + e.contextProvider.GetString(fn.Pkg)
}

// collectChainSecurity walks the route's chain-parent edges (e.g. the With in
// r.With(mw).Get(...)) and collects route-scope middleware declared on them.
// Because the chain links a route to exactly the calls it is chained on, this
// guards only that route — no leakage to sibling routes.
func (e *Extractor) collectChainSecurity(node TrackerNodeInterface) []MiddlewareRef {
	if node == nil || len(e.securityMatchers) == 0 {
		return nil
	}
	edge := node.GetEdge()
	if edge == nil {
		return nil
	}
	var refs []MiddlewareRef
	for parent := edge.ChainParent; parent != nil; parent = parent.ChainParent {
		// Middleware given to another route in the statement guards that one. A
		// Use further up the chain still guards this one, and so does a call
		// that is both, such as fiber v3 RouteChain("/x").All(mw).Get(h).
		registers := slices.ContainsFunc(e.routeMatchers, func(m RoutePatternMatcher) bool { return m.RegistersRoute(parent) })
		var bestPriority int
		var bestRefs []MiddlewareRef
		var found bool
		for _, m := range e.securityMatchers {
			if m.Scope() != SecurityScopeRoute || registers && !m.GuardsChain() || !m.MatchEdge(parent) {
				continue
			}
			if p := m.GetPriority(); !found || p > bestPriority {
				bestRefs = m.ExtractMiddlewareFromEdge(parent)
				bestPriority = p
				found = true
			}
		}
		refs = append(refs, bestRefs...)
	}
	return refs
}

// routerUse is one router-scope middleware call (`admin.Use(auth)`) with the
// router it is called on, the zero routerRecv where that cannot be named.
type routerUse struct {
	refs []MiddlewareRef
	recv routerRecv
	// from and caller are set for a `Use` a function literal makes on a variable
	// of the function around it: that function, and the literal it is written in.
	from, caller, name string
}

// capturedUses is where collectRouterSecurityByCaller lists those, whichever
// literal they are written in: no function is named so.
const capturedUses = "\x00captured"

// collectRouterSecurityByCaller gathers router-scope middleware (e.g. `Use`)
// from a set of sibling nodes, grouped by their caller, so each sibling only
// inherits middleware declared in its own enclosing scope. This is an
// over-approximation of Go's "applies to routes registered after this call":
// in real code Use precedes the routes it guards, so folding it into every
// same-caller sibling is correct in practice. Which of those siblings a Use
// reaches is narrowed by the router it is called on — see routerSecurityFor.
func (e *Extractor) collectRouterSecurityByCaller(children []TrackerNodeInterface) map[string][]routerUse {
	if len(e.securityMatchers) == 0 {
		return nil
	}
	var byCaller map[string][]routerUse
	for _, child := range children {
		if refs, scope, ok := e.collectNodeSecurity(child); ok && scope == SecurityScopeRouter && len(refs) > 0 {
			if byCaller == nil {
				byCaller = make(map[string][]routerUse)
			}
			k := e.callerKey(child)
			use := routerUse{refs: refs, recv: e.receiverOf(child)}
			if edge := child.GetEdge(); edge != nil && edge.Capture != nil {
				use.from, use.caller, use.name = e.callKey(&edge.Capture.From), k, chainHead(edge).CalleeVarName
				byCaller[capturedUses] = append(byCaller[capturedUses], use)
			}
			byCaller[k] = append(byCaller[k], use)
		}
	}
	return byCaller
}

// routerSecurityFor returns the router-scope middleware of child's caller that
// applies to child.
//
// The scope means "routes registered on the SAME router", and the caller alone
// does not say that: one function routinely wires two routers
// (`admin.Use(auth); pub.Get(...); admin.Get(...)`), and where nothing nests
// their registrations under their producers they all sit here as siblings, so
// admin's auth was put on pub's routes (issue #718). Two different variables a
// router call is made on are two routers — a copy of one is resolved to it
// (identAlias) — so a route, mount or router middleware call on another
// variable is left out. So is one on another field of the same variable
// (`p.Admin.Use(auth); p.Public.Get(...)`), where nothing can put one router
// in both fields (fieldsApart, issue #740).
//
// Everything the receivers cannot decide keeps the caller's middleware, as
// before: a Use or a child whose router cannot be named (a chain from a call,
// a field of a field, a local written twice, any call written in a closure), a
// variable against a field, fields of two variables or two fields that may
// hold one router, a call that is not a router call (`s.registerRoutes()`
// registers on whatever it reaches), and a router call handed the Use's router
// as an argument (`root.Mount("/admin", admin)`).
//
// A parameter's identity is its name, not what the call site binds to it:
// `register(x, x)` still reads as two routers inside register.
func (e *Extractor) routerSecurityFor(byCaller map[string][]routerUse, child TrackerNodeInterface) []MiddlewareRef {
	uses := byCaller[e.callerKey(child)]
	// A literal's call on a router of the function around it is under that
	// function's `Use` on the router too (issue #1061).
	if edge := child.GetEdge(); edge != nil && edge.Capture != nil {
		uses = slices.Concat(uses, byCaller[e.callKey(&edge.Capture.From)])
	}
	uses = append(uses, e.capturedUsesFor(byCaller, child)...)
	if len(uses) == 0 {
		return nil
	}
	if len(uses) == 1 && uses[0].recv.name == "" {
		return uses[0].refs
	}
	var refs []MiddlewareRef
	decided, recv := false, routerRecv{}
	for _, u := range uses {
		if u.recv.name != "" {
			if !decided {
				decided = true
				if e.isRouterCall(child) || e.isSecurityCall(child) {
					recv = e.receiverOf(child)
				}
			}
			if e.recvApart(child, recv, u.recv) && !e.passesRecv(child, u.recv) {
				continue
			}
		}
		refs = append(refs, u.refs...)
	}
	return refs
}

// capturedUsesFor are the `Use` calls that a function literal makes on the
// variable child's call is made on, when that is not child's own function: a
// guard written in one literal reaches the routes of the same variable in
// another, and in the function that declares it (issue #1061). The variable is
// the same one only if it is named alike and declared in the same function.
func (e *Extractor) capturedUsesFor(byCaller map[string][]routerUse, child TrackerNodeInterface) []routerUse {
	all := byCaller[capturedUses]
	edge := child.GetEdge()
	if len(all) == 0 || edge == nil {
		return nil
	}
	name := chainHead(edge).CalleeVarName
	if name == "" {
		return nil
	}
	from := e.callerKey(child)
	if edge.Capture != nil {
		from = e.callKey(&edge.Capture.From)
	}
	own := e.callerKey(child)
	var out []routerUse
	for _, u := range all {
		if u.from == from && u.name == name && u.caller != own && u.caller != from {
			out = append(out, u)
		}
	}
	return out
}

// chainHead is the first call of the chain edge ends.
func chainHead(edge *metadata.CallGraphEdge) *metadata.CallGraphEdge {
	for hops := 0; edge.ChainParent != nil && hops < maxChainHops; hops++ {
		edge = edge.ChainParent
	}
	return edge
}

// passesVar reports whether node's call may be handed the variable name as an
// argument: the variable itself, a copy of it, or a variable that cannot be
// pinned to another one.
func (e *Extractor) passesVar(node TrackerNodeInterface, name string) bool {
	edge := node.GetEdge()
	if edge == nil {
		return false
	}
	impl, _ := e.contextProvider.(*ContextProviderImpl)
	for _, arg := range edge.Args {
		if arg == nil || arg.GetKind() != metadata.KindIdent {
			continue
		}
		// A variable that cannot be pinned may hold the router: undecided.
		if v := impl.receiverIdent(edge, arg.GetName()); v == "" || v == name {
			return true
		}
	}
	return false
}

// isSecurityCall reports whether any security pattern matches node — a call
// such as chi's `With` that derives a router from the one it is made on.
func (e *Extractor) isSecurityCall(node TrackerNodeInterface) bool {
	_, _, ok := e.collectNodeSecurity(node)
	return ok
}

// mergeMW returns base + extra, deduped, without mutating base. Returns base
// unchanged when there is nothing to add.
func mergeMW(base, extra []MiddlewareRef) []MiddlewareRef {
	if len(extra) == 0 {
		return base
	}
	return dedupMiddlewareRefs(append(append([]MiddlewareRef{}, base...), extra...))
}

// settleAlternatives replaces each ref standing for a variable that holds
// several middleware (MiddlewareRef.Alts) with what is certain of it. When every
// candidate documents the same security — requirements, public flag and scheme
// shapes, after the same look-through — the variable is all of them, and any
// would do. When they differ, or one cannot be read, the route gets no security
// of its own: picking one is a guess, listing them as alternatives says login is
// optional, and `security: []` says public (golden rule #7).
//
// Silence would hide a guarded route, so a variable that may hold anything that
// maps to a scheme or shows an auth signal is reported with the unresolved
// auth middleware, which is also what the strict gate counts.
func (e *Extractor) settleAlternatives(refs []MiddlewareRef) []MiddlewareRef {
	if !slices.ContainsFunc(refs, func(r MiddlewareRef) bool { return r.Alts != nil }) {
		return refs
	}
	out := make([]MiddlewareRef, 0, len(refs))
	for _, r := range refs {
		r = e.mappedSources(r)
		switch {
		case r.Alts == nil:
			out = append(out, r)
		case r.Alts.Every && !r.Alts.Undecided:
			// A `Use` in a loop over a list written out applies every element, so
			// they need not agree.
			out = append(out, e.settledCopy(r)...)
		case !r.Alts.Undecided && e.alternativesAgree(r.Alts.Refs):
			out = append(out, e.settledCopy(r)...)
		case r.Alts.Unnamed:
			e.recordUndecided(r, false)
		default:
			// A mapping the user wrote for the variable's own name, or for one it
			// is only a copy of, is their answer. One that only names a package or receiver is not: it says
			// nothing about what the variable holds.
			if source, ok := e.mappedByName(r.Alts.through); ok {
				out = append(out, source)
				continue
			}
			if named := r.byName(); anyMappingMatches(named, e.cfg.SecurityMappings) {
				out = append(out, named)
				continue
			}
			e.recordUndecided(r, e.packageMapped(r))
		}
	}
	return out
}

// mappedSources replaces each value of a variable that no mapping knows, but
// that was copied through a variable a mapping names, with that variable. In
// `src := base; cp := src` a mapping on src guards `Use(src)`, and cp holds the
// same middleware.
func (e *Extractor) mappedSources(r MiddlewareRef) MiddlewareRef {
	if r.Alts == nil || !slices.ContainsFunc(r.Alts.Refs, func(v MiddlewareRef) bool { return v.through != nil }) {
		return r
	}
	alts := *r.Alts
	alts.Refs = slices.Clone(alts.Refs)
	for i, v := range alts.Refs {
		if v.through == nil || e.hasMapping(v) {
			continue
		}
		if source, ok := e.mappedByName(v.through); ok {
			alts.Refs[i] = source
		}
	}
	r.Alts = &alts
	return r
}

// mappedByName returns the first variable of a chain that a mapping names.
func (e *Extractor) mappedByName(chain *copiedThrough) (MiddlewareRef, bool) {
	if chain == nil {
		return MiddlewareRef{}, false
	}
	for _, v := range chain.names {
		if named := v.byName(); anyMappingMatches(named, e.cfg.SecurityMappings) {
			return named, true
		}
	}
	return MiddlewareRef{}, false
}

// packageMapped reports whether a mapping that names only a package or receiver
// matches the variable itself. Before a variable's value was read it was the
// ref a copy gave, so such a mapping documented the route with a scheme; now it
// decides nothing, and the route is reported instead of silently open.
func (e *Extractor) packageMapped(r MiddlewareRef) bool {
	plain := MiddlewareRef{FunctionName: r.FunctionName, Pkg: r.Pkg, Position: r.Position}
	return anyMappingMatches(plain, e.cfg.SecurityMappings)
}

// settledCopy is what a variable written from another (or taking every element
// of a list) gives when everything it may hold documents the same security. The value it holds wins. When that has
// no mapping, a mapping on the variable's own name still applies (the advice a
// report gives), `skip` and `public` included. A variable no mapping says
// anything of, but that a package-only mapping covers, was guarded before its
// value was read: it is reported unless the report of unmapped auth middleware
// already names the value.
func (e *Extractor) settledCopy(r MiddlewareRef) []MiddlewareRef {
	if (!r.Alts.Copy && !r.Alts.Every) || slices.ContainsFunc(r.Alts.Refs, e.hasMapping) {
		return r.Alts.Refs
	}
	if named := r.byName(); anyMappingMatches(named, e.cfg.SecurityMappings) {
		return []MiddlewareRef{named}
	}
	if e.packageMapped(r) {
		meta := e.tree.GetMetadata()
		if !slices.ContainsFunc(r.Alts.Refs, func(alt MiddlewareRef) bool { return e.signalsAuth(alt, meta) }) {
			e.recordVariable(&e.securityCovered, r)
		}
	}
	return r.Alts.Refs
}

// hasMapping reports whether a mapping decides the middleware, after the same
// look-through that resolves its security.
func (e *Extractor) hasMapping(ref MiddlewareRef) bool {
	return slices.ContainsFunc(e.expandMiddlewareRefs([]MiddlewareRef{ref}), func(x MiddlewareRef) bool {
		return anyMappingMatches(x, e.cfg.SecurityMappings)
	})
}

// securityOf is the security one middleware documents.
type securityOf struct {
	reqs   []SecurityRequirement
	public bool
	shapes map[string][]apiKeyShape
}

func (e *Extractor) securityOfRef(ref MiddlewareRef) securityOf {
	reqs, public, _, shapes := e.resolveOrInfer(e.expandMiddlewareRefs([]MiddlewareRef{ref}))
	return securityOf{dedupSecurityRequirements(reqs), public, shapes}
}

// normalized is the security as a set, for comparing two middleware: the
// alternatives of a requirement list, the scopes of a requirement and the
// credential shapes of a scheme mean the same in any order, so `A OR B` and
// `B OR A` agree. The copy leaves the original, whose order the output keeps.
func (s securityOf) normalized() securityOf {
	out := securityOf{public: s.public}
	for _, req := range s.reqs {
		cp := make(SecurityRequirement, len(req))
		for name, scopes := range req {
			cp[name] = slices.Sorted(slices.Values(scopes))
		}
		out.reqs = append(out.reqs, cp)
	}
	// Compared member by member, not through a joined key: names and scopes may
	// hold the separator, and two distinct requirements must not tie. Equal
	// ones are one alternative whatever order their scopes were written in.
	slices.SortFunc(out.reqs, compareRequirements)
	out.reqs = slices.CompactFunc(out.reqs, func(a, b SecurityRequirement) bool {
		return compareRequirements(a, b) == 0
	})
	if s.shapes != nil {
		out.shapes = make(map[string][]apiKeyShape, len(s.shapes))
		for name, list := range s.shapes {
			cp := slices.Clone(list)
			slices.SortFunc(cp, func(a, b apiKeyShape) int {
				if c := strings.Compare(a.In, b.In); c != 0 {
					return c
				}
				return strings.Compare(a.Name, b.Name)
			})
			out.shapes[name] = cp
		}
	}
	return out
}

// compareRequirements orders two requirements by their sorted scheme names,
// then by each scheme's scopes (already sorted by normalized).
func compareRequirements(a, b SecurityRequirement) int {
	an, bn := slices.Sorted(maps.Keys(a)), slices.Sorted(maps.Keys(b))
	if c := slices.Compare(an, bn); c != 0 {
		return c
	}
	for _, name := range an {
		if c := slices.Compare(a[name], b[name]); c != 0 {
			return c
		}
	}
	return 0
}

// alternativesAgree reports whether every candidate documents the same
// security.
func (e *Extractor) alternativesAgree(refs []MiddlewareRef) bool {
	if len(refs) == 0 {
		return false
	}
	first := e.securityOfRef(refs[0]).normalized()
	for _, r := range refs[1:] {
		if !reflect.DeepEqual(first, e.securityOfRef(r).normalized()) {
			return false
		}
	}
	return true
}

// recordUndecided reports a variable left undecided. One that may hold anything
// that maps to a scheme or looks like authentication goes with the unresolved
// auth middleware. One with a value that could not be read at all, which may be
// a guard whatever the others are, goes to the unread list, and one that only a
// package-only mapping covers (so the route was documented with its scheme
// before the value was read) to the covered list. Any other goes to the
// unclassified list, so it is never in no report: on main such a variable was
// in that list too.
func (e *Extractor) recordUndecided(r MiddlewareRef, covered bool) {
	meta := e.tree.GetMetadata()
	guards := slices.ContainsFunc(r.Alts.Refs, func(alt MiddlewareRef) bool {
		sec := e.securityOfRef(alt)
		return len(sec.reqs) > 0 || sec.public || e.signalsAuth(alt, meta)
	})
	list := &e.securityUnclassified
	switch {
	case guards:
		list = &e.securityUnresolved
	case r.Alts.Unreadable:
		list = &e.securityUnread
	case covered:
		list = &e.securityCovered
	}
	e.report(list, r.String()+"@"+r.Position, r)
}

// recordVariable adds a variable to one of the lists, once.
func (e *Extractor) recordVariable(list *[]MiddlewareRef, r MiddlewareRef) {
	e.report(list, "variable:"+r.String()+"@"+r.Position, r)
}

// recordUnresolved adds unmatched middleware to the diagnostics list, deduped
// by identity.
func (e *Extractor) recordUnresolved(refs []MiddlewareRef) {
	if len(refs) == 0 {
		return
	}
	meta := e.tree.GetMetadata()
	for _, r := range refs {
		key := r.String()
		if r.literal != "" && e.signalsAuth(r, meta) {
			key = "literal:" + key + "@" + r.literal
		}
		// Split by what the middleware's body does, not by what it is called.
		// Two signals, either sufficient: it reads a credential, or it refuses
		// with an auth status — see signalsAuth for why neither alone is enough.
		// Everything in a Use/group/per-route slot arrives here, and on a
		// normal service most of it is logging, recovery, CORS, rate limiting
		// and timeouts — announced as "auth middleware not mapped" alongside
		// the one that really was (issue #520).
		list := &e.securityUnclassified
		if e.signalsAuth(r, meta) {
			list = &e.securityUnresolved
		}
		e.report(list, key, r)
	}
}

// UnresolvedSecurity returns the middleware that matched no SecurityMapping AND
// looks like authentication (deduped) — the ones whose routes are therefore documented
// as public when they should not be. Empty when nothing was unresolved.
func (e *Extractor) UnresolvedSecurity() []MiddlewareRef {
	return e.securityUnresolved
}

// UnclassifiedMiddleware returns the middleware that matched no SecurityMapping
// and shows no auth signal. Reported at verbose level: a project whose auth
// middleware shows its signal somewhere this walk does not reach is still
// listed, so the strict rule above costs visibility rather than the answer.
func (e *Extractor) UnclassifiedMiddleware() []MiddlewareRef {
	return e.securityUnclassified
}

// UnreadMiddleware returns the middleware variables that may hold a value that
// could not be read, so the operations behind them may be guarded and are
// documented without security. Sorted by position, then name, so the report is
// the same on every run.
func (e *Extractor) UnreadMiddleware() []MiddlewareRef {
	return sortedVariables(e.securityUnread)
}

// PackageMappedMiddleware returns the middleware variables only a mapping on a
// package or receiver covers: it says nothing about what they hold, and a route
// they guard is documented without the scheme the mapping names.
func (e *Extractor) PackageMappedMiddleware() []MiddlewareRef {
	return sortedVariables(e.securityCovered)
}

func sortedVariables(refs []MiddlewareRef) []MiddlewareRef {
	out := slices.Clone(refs)
	slices.SortStableFunc(out, func(a, b MiddlewareRef) int {
		if c := strings.Compare(a.Position, b.Position); c != 0 {
			return c
		}
		return strings.Compare(a.String(), b.String())
	})
	return out
}

// dedupMiddlewareRefs removes duplicate refs, preserving order.
//
// Keyed by identity AND the site the middleware was constructed at, because the
// same constructor applied twice is two applications: two api-key middlewares
// on one scope can read two different places, and both credentials are required
// (issue #370). Collapsing them by identity alone documented the first and
// silently dropped the second — and, once the scheme carries a location, that
// is a confidently wrong answer rather than a vague one.
//
// The same argument seen through several tracker paths has one position, so it
// still collapses to one ref, which is what this exists for. The unresolved
// diagnostics list dedupes by identity separately (recordUnresolved), so a
// middleware applied at several sites is still reported once.
func dedupMiddlewareRefs(refs []MiddlewareRef) []MiddlewareRef {
	if len(refs) <= 1 {
		return refs
	}
	seen := make(map[string]struct{}, len(refs))
	out := refs[:0]
	for _, r := range refs {
		key := r.String()
		if r.Position != "" {
			key += "@" + r.Position
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, r)
	}
	return out
}

// applyRouteSecurity resolves and sets routeInfo.Security from the inherited
// (router/subtree) middleware plus any route-scope or handler-wrapper middleware
// on the route registration call itself. Unmatched middleware is recorded for
// diagnostics. When no security is configured/detected, routeInfo.Security is
// left nil so the operation inherits the document-level security and output is
// unchanged.
func (e *Extractor) applyRouteSecurity(node TrackerNodeInterface, routeInfo *RouteInfo, mountMW []MiddlewareRef) {
	if len(e.securityMatchers) == 0 {
		return
	}

	// Definite middleware: inherited router/subtree middleware plus route-scope
	// middleware on the call itself. These come from dedicated middleware slots,
	// so an unresolved one genuinely means "you forgot to map it" -> warn.
	definite := append([]MiddlewareRef{}, mountMW...)

	// Speculative middleware: the handler argument of a net/http-style Handle is
	// a wrapping call (auth(h)) that is syntactically indistinguishable from a
	// handler factory (newUserHandler()). We only treat it as auth when looking
	// through its body finds a known auth library; otherwise it is silently
	// ignored (no warning), since it is probably not middleware at all.
	var speculative []MiddlewareRef

	if refs, scope, ok := e.collectNodeSecurity(node); ok {
		switch scope {
		case SecurityScopeRoute:
			definite = append(definite, refs...)
		case SecurityScopeWrapper:
			speculative = append(speculative, refs...)
		}
	}

	// Chained-call middleware (e.g. chi r.With(mw).Get(...)): the middleware is
	// on the route's chain-parent edge, which guards only this route.
	definite = append(definite, e.collectChainSecurity(node)...)

	e.secure(routeInfo, definite, speculative)
}

// secure sets the security that middleware gives a route: definite is known to
// be middleware, speculative may be a function that makes a handler.
func (e *Extractor) secure(routeInfo *RouteInfo, definite, speculative []MiddlewareRef) {
	e.securingAt = registrationPosition(routeInfo)
	var reqs []SecurityRequirement
	public := false

	var shapes map[string][]apiKeyShape
	keepShapes := func(found map[string][]apiKeyShape) {
		for name, list := range found {
			if shapes == nil {
				shapes = map[string][]apiKeyShape{}
			}
			shapes[name] = appendUniqueShapes(shapes[name], list...)
		}
	}

	if d := dedupMiddlewareRefs(e.settleAlternatives(definite)); len(d) > 0 {
		// Look through custom wrappers (e.g. middleware.Protected() that calls
		// jwtware.New) to the underlying library scheme.
		d = e.expandMiddlewareRefs(d)
		r, pub, unresolved, found := e.resolveOrInfer(d)
		reqs = append(reqs, r...)
		public = public || pub
		keepShapes(found)
		e.recordUnresolved(unresolved)
	}
	if sp := dedupMiddlewareRefs(e.settleAlternatives(speculative)); len(sp) > 0 {
		sp = e.expandMiddlewareRefs(sp)
		r, pub, _, found := e.resolveOrInfer(sp) // ignore unresolved (ambiguous slot)
		// The wrapper stands behind the router's middleware: both are passed.
		reqs = bothRequired(reqs, r)
		public = public || pub
		keepShapes(found)
	}

	reqs = dedupSecurityRequirements(reqs)
	switch {
	case public:
		// Explicitly public: override any inherited/global security.
		routeInfo.Security = []SecurityRequirement{}
	case len(reqs) > 0:
		routeInfo.Security = reqs
		routeInfo.SecuritySchemeShapes = shapes
	}
}

// expandMiddlewareRefs replaces custom-wrapper middleware with the library
// middleware it transitively calls, so a project-defined wrapper resolves to the
// underlying scheme. Refs that already match a mapping, or that can't be looked
// through (external/no body, or nothing matching found), are kept unchanged so
// genuinely-unmapped middleware is still reported.
func (e *Extractor) expandMiddlewareRefs(refs []MiddlewareRef) []MiddlewareRef {
	if len(e.cfg.SecurityMappings) == 0 {
		return refs
	}
	meta := e.tree.GetMetadata()
	if meta == nil || meta.Callers == nil {
		return refs
	}
	e.ensureParentFnIndex(meta)
	var out []MiddlewareRef
	for _, ref := range refs {
		if anyMappingMatches(ref, e.cfg.SecurityMappings) {
			out = append(out, ref)
			continue
		}
		key := middlewareBaseID(ref)
		if key == "" {
			out = append(out, ref)
			continue
		}
		if resolved := e.middlewareMatchesThrough(key, "", meta); len(resolved) > 0 {
			out = append(out, resolved...)
			continue
		}
		out = append(out, ref) // nothing matched downstream; keep for diagnostics
	}
	return dedupMiddlewareRefs(out)
}

// ensureParentFnIndex builds parentFnIndex once from the call graph: edges made
// inside func literals, grouped by the BaseID of the lexically-enclosing
// function. Used so look-through can follow into the closure a wrapper returns.
func (e *Extractor) ensureParentFnIndex(meta *metadata.Metadata) {
	if e.parentFnIndex != nil {
		return
	}
	idx := make(map[string][]*metadata.CallGraphEdge)
	for i := range meta.CallGraph {
		meta.Guard().Check()
		edge := &meta.CallGraph[i]
		if edge.ParentFunction == nil {
			continue
		}
		key := edge.ParentFunction.BaseID()
		if key == "" {
			continue
		}
		idx[key] = append(idx[key], edge)
	}
	e.parentFnIndex = idx
}

// calleeMiddlewareRef builds a MiddlewareRef from a call edge's callee.
func (e *Extractor) calleeMiddlewareRef(edge *metadata.CallGraphEdge) MiddlewareRef {
	if edge == nil {
		return MiddlewareRef{}
	}
	return MiddlewareRef{
		FunctionName: e.contextProvider.GetString(edge.Callee.Name),
		Pkg:          e.contextProvider.GetString(edge.Callee.Pkg),
		RecvType:     strings.TrimPrefix(e.contextProvider.GetString(edge.Callee.RecvType), "*"),
	}
}

// stripBase is a prefix a strip wrapper removed, with the placeholder names it
// carries (see Extractor.stripBase).
type stripBase struct {
	path      string
	dynParams []string
}

// handleMountNode handles a mount node
func (e *Extractor) handleMountNode(node TrackerNodeInterface, frame fwdFrame, mountInfo MountInfo, mountPath string, mountTags []string, mountDynParams []string, mountMW []MiddlewareRef, routes *[]*RouteInfo, visited map[string]bool) {
	// A mount already joined on this walk is a cycle: two routers mounting
	// each other. Joining it again grows mountPath, and the visited key grows
	// with it, so the walk would not stop. The first visit is still walking
	// this node's children.
	if e.mountJoined(node) {
		return
	}
	outerPath, outerTags, outerDynParams, outerMW := mountPath, mountTags, mountDynParams, mountMW
	outerEdge, outerNode, outerBase, outerApplied := e.mountEdge, e.mountNode, e.stripBase, e.applied
	// A stripped mount's prefix is what the wrapper removes from the request
	// path the router received, and a router that never strips received the
	// whole path matched since the last strip: the prefix already spells out
	// that part, so it replaces it rather than joining it (issue #696). What a
	// strip wrapper further out removed is not part of it, and stays: the
	// prefix composes onto stripBase. The re-visit through the call's own
	// argument nodes already carries the result and must not compose again,
	// told apart by the call as the join below is.
	stripped := len(mountInfo.Pattern.StripWrappers) > 0
	if stripped && (node.GetEdge() == nil || !e.revisitOfJoinedMount(node)) {
		e.mountEdge = node.GetEdge()
		e.mountNode = node
		e.joinedMounts = append(e.joinedMounts, node)
		defer func() {
			e.joinedMounts = e.joinedMounts[:len(e.joinedMounts)-1]
			e.mountEdge, e.mountNode, e.stripBase, e.applied = outerEdge, outerNode, outerBase, outerApplied
		}()
		e.applied = &appliedMount{node.GetEdge(), e.applied}
		if len(mountInfo.DynamicParams) > 0 {
			mountInfo.Path, mountInfo.DynamicParams = disambiguateDynamicNames(
				mountInfo.Path, mountInfo.DynamicParams, templateParamNames(outerBase.path, outerBase.dynParams))
		}
		mountPath, mountDynParams = mountInfo.Path, outerBase.dynParams
		if outerBase.path != "" {
			mountPath = joinPaths(outerBase.path, mountInfo.Path)
		}
		e.stripBase = stripBase{path: mountPath, dynParams: appendUniqueStrings(mountDynParams, mountInfo.DynamicParams...)}
	}
	// The enclosing prefix's synthesized names yield to a real param this mount
	// declares (`/:path` under an unresolved group). Runs first: a re-visit of
	// the same synthesized mount (chi Route reaches here twice) has no real names,
	// so it is a no-op there.
	if !stripped && len(mountDynParams) > 0 && mountInfo.Path != "" {
		mountPath, mountDynParams = disambiguateDynamicNames(
			mountPath, mountDynParams, realParamNames(mountInfo.Path, mountInfo.DynamicParams))
	}
	// A mount whose pattern sets joinEmptyPath still joins when the path is
	// empty. fiber v3 `RouteChain("")` serves at the enclosing prefix, and at
	// `/` on the app. Other mounts with an empty path keep the earlier rule.
	if !stripped && (mountInfo.Path != "" || mountInfo.Pattern.JoinEmptyPath) {
		// A mount is reached again, with its own prefix already applied, through
		// the argument nodes of its own call (chi Route's FuncLit, a Group's
		// prefix argument, a Mount's sub-router): the tracker hangs them under the
		// same call edge. That re-visit must not join a second time. It is told
		// apart by the call itself, never by the rendered path: two nested
		// unresolved groups both render `{path}`, and `/v1` nested in `/v1` is
		// served at `/v1/v1` (issue #690).
		//
		// The edge alone is not the invocation. A helper that only calls
		// r.Mount writes that call once, so the inner mount(v, "/v", users)
		// reached under mount(r, "/a", v) carries the same edge and was taken
		// for a re-visit. Its prefix was dropped, and /a/v/users was documented
		// as /a/users (issue #1248). The node joined for this walk, and the
		// argument nodes under it, are the re-visit.
		join := mountPath == "" || node.GetEdge() == nil || !e.revisitOfJoinedMount(node)
		if join {
			savedEdge, savedNode := e.mountEdge, e.mountNode
			e.mountEdge = node.GetEdge()
			e.mountNode = node
			e.joinedMounts = append(e.joinedMounts, node)
			defer func() {
				e.joinedMounts = e.joinedMounts[:len(e.joinedMounts)-1]
				e.mountEdge, e.mountNode, e.applied = savedEdge, savedNode, outerApplied
			}()
			e.applied = &appliedMount{node.GetEdge(), e.applied}
			// A synthesized prefix name must not shadow one the enclosing prefix
			// already carries (issue #687). Only a mount that really joins is
			// renamed.
			if len(mountInfo.DynamicParams) > 0 {
				mountInfo.Path, mountInfo.DynamicParams = disambiguateDynamicNames(
					mountInfo.Path, mountInfo.DynamicParams, templateParamNames(mountPath, mountDynParams))
			}
			mountPath = joinPaths(mountPath, mountInfo.Path)
		}
	}

	// Carry dynamic placeholder names from this mount into nested routes
	// so each child operation $refs the shared component parameter.
	childDynParams := mountDynParams
	if len(mountInfo.DynamicParams) > 0 {
		childDynParams = appendUniqueStrings(mountDynParams, mountInfo.DynamicParams...)
	}

	// Subtree-scope middleware declared on the mount call itself
	// (e.g. echo/gin/fiber Group("/x", mw...)) guards the entire mounted
	// subtree, so fold it into the security carried to all children/assignment.
	subtreeMW := mountMW
	if refs, scope, ok := e.collectNodeSecurity(node); ok && scope == SecurityScopeSubtree {
		subtreeMW = mergeMW(mountMW, refs)
	}
	// Router-scope middleware among the mount's children (e.g. a `Use` inside a
	// chi Group(func(r){ r.Use(...); ... }) closure) is correlated per caller.
	routerByCaller := e.collectRouterSecurityByCaller(node.GetChildren())

	// Handle router assignment if present
	if mountInfo.Assignment != nil {
		e.handleRouterAssignment(mountInfo, mountPath, mountTags, childDynParams, subtreeMW, routes, visited)
	}

	// The mounted sub-router may have been built at the CALLER and passed in, with
	// the Mount written one function deeper (issue #275):
	//
	//	func MountServer(r *chi.Mux, server http.Handler) { r.Mount("/api", server) }
	//	MountServer(root, Server())
	//
	// The prefix reaches nested routes by tree containment, and here it cannot:
	// the sub-router's routes hang under the argument at the CALL SITE, while the
	// Mount node sits in the helper's body — siblings, not ancestor and
	// descendant. So the routes were documented, at the wrong paths, without
	// their prefix.
	//
	// Resolving the parameter back to the caller's argument gives the subtree the
	// prefix belongs to. The plain traversal still reaches that subtree with no
	// prefix, which is what makes the un-prefixed copy appear; it is dropped by
	// dropSubsumedMountPrefixes, whose whole job is that a route reached through
	// several contexts keeps only its most-mounted form.
	//
	// A field of the parameter (`r.Mount("/fv", e.ChiRouter)`, issue #631) is the
	// same link: the field is part of the value the caller passed, so the routes
	// registered on it hang under that value's producer too. See
	// mountedCallerArg for what it follows and where it stops.
	//
	// A field link takes only the routes registered on THAT field. One value
	// routinely carries several routers (`r.Mount("/public", rs.Public)`,
	// `r.Mount("/admin", rs.Admin)`), and walking the whole producer documented
	// every route at both prefixes, two of the four paths invented. Where the
	// field cannot be followed, nothing is linked (see producerFieldScope).
	if callerArg, field := e.mountedCallerArg(mountInfo.RouterArg, node); callerArg != nil {
		if target := e.findTargetNode(callerArg); target != nil {
			if len(field) == 0 {
				if scope, ok := e.resultScope(target); ok {
					e.mountScopedSubtree(target, scope, mountPath, mountTags, childDynParams, subtreeMW, routes, visited)
				}
			} else if scope := e.producerFieldScope(target, field); scope != nil {
				outer := e.fieldScope
				e.fieldScope = scope
				e.mountRouterSubtree(target, mountPath, mountTags, childDynParams, subtreeMW, routes, visited)
				e.fieldScope = outer
			}
		}
	} else if producer, nodes, scope := e.localFieldLink(mountInfo.RouterArg, node); scope != nil {
		// A field of the mounting function's own local (issue #716).
		outer := e.fieldScope
		e.fieldScope = scope
		e.mountRouterNodes(nodes, producer, mountPath, mountTags, childDynParams, subtreeMW, routes, visited)
		e.fieldScope = outer
	}

	// Continue traversing children
	for _, child := range node.GetChildren() {
		if mountInfo.Pattern.argsOnly && (child.GetArgument() == nil || child.GetArgument() != mountInfo.RouterArg) {
			// The mount method's own body, or an argument other than the router
			// it forwards: either keeps the context the call itself sits in (see
			// argsOnly). A second router argument the body mounts at a fixed
			// path of its own would otherwise also be documented under the
			// caller's prefix, a path nothing serves.
			innerEdge, innerNode, innerBase, innerApplied := e.mountEdge, e.mountNode, e.stripBase, e.applied
			e.mountEdge, e.mountNode, e.stripBase, e.applied = outerEdge, outerNode, outerBase, outerApplied
			e.traverseForRoutesWithVisited(child, frame, outerPath, outerTags, outerDynParams, outerMW, routes, visited)
			e.mountEdge, e.mountNode, e.stripBase, e.applied = innerEdge, innerNode, innerBase, innerApplied
			continue
		}
		var newTags []string
		if mountPath != "" {
			newTags = []string{mountPath}
		} else {
			newTags = mountTags
		}
		childMW := mergeMW(subtreeMW, e.routerSecurityFor(routerByCaller, child))
		// The mounted router taken from a call returning several values owns
		// only its own result's routes (see resultScope).
		if child.GetArgument() != nil && child.GetArgument() == mountInfo.RouterArg {
			if scope, ok := e.resultScope(child); !ok {
				continue
			} else if scope != nil {
				e.mountScopedSubtree(child, scope, mountPath, mountTags, childDynParams, childMW, routes, visited)
				continue
			}
		}
		e.traverseForRoutesWithVisited(child, frame, mountPath, newTags, childDynParams, childMW, routes, visited)
	}
}

// mountScopedSubtree is mountRouterSubtree narrowed to scope; a nil scope
// walks the whole subtree.
func (e *Extractor) mountScopedSubtree(target TrackerNodeInterface, scope *fieldScope, mountPath string, mountTags []string, mountDynParams []string, mountMW []MiddlewareRef, routes *[]*RouteInfo, visited map[string]bool) {
	if scope == nil {
		e.mountRouterSubtree(target, mountPath, mountTags, mountDynParams, mountMW, routes, visited)
		return
	}
	outer := e.fieldScope
	e.fieldScope = scope
	e.mountRouterSubtree(target, mountPath, mountTags, mountDynParams, mountMW, routes, visited)
	e.fieldScope = outer
}

// handleRouteNode handles a route node
//
// read is the forwarding frame the registration reads its forwarded values
// from (forwardingFrames), the zero frame when it forwards none.
func (e *Extractor) handleRouteNode(node TrackerNodeInterface, read fwdFrame, routeInfo *RouteInfo, mountPath string, mountTags []string, mountDynParams []string, mountMW []MiddlewareRef, routes *[]*RouteInfo) {
	e.routeVisits++
	if e.run != nil {
		e.run.At("route " + routeInfo.Method + " " + joinPaths(joinPaths(mountPath, routeInfo.MountPath), routeInfo.Path))
	}
	// Remember the matched node so consumers (e.g. the insight trace) can
	// traverse the interface-resolved handler subtree.
	routeInfo.Node = node
	if n, ok := node.(*LazyNode); ok && len(mountDynParams) > 0 && n.mountUnknown(mountDynParams) {
		routeInfo.VariableUnknown = true
	}
	// The prefix's synthesized names yield to the route's own params: handlers
	// read those by name, the placeholder is ours to rename (issue #687).
	if mountPath != "" && len(mountDynParams) > 0 {
		mountPath, mountDynParams = disambiguateDynamicNames(
			mountPath, mountDynParams, realParamNames(routeInfo.MountPath+routeInfo.Path, routeInfo.DynamicParams))
	}
	// And the route's own synthesized names (an unresolved route path) yield to
	// every name the prefix carries, real or synthesized.
	if mountPath != "" && len(routeInfo.DynamicParams) > 0 {
		taken := templateParamNames(mountPath, mountDynParams)
		renames := renameClashing(routeInfo.DynamicParams, taken, routeInfo.MountPath, routeInfo.Path)
		if len(renames) > 0 {
			dyn := make([]string, len(routeInfo.DynamicParams))
			for i, n := range routeInfo.DynamicParams {
				if r, ok := renames[n]; ok {
					routeInfo.MountPath = strings.ReplaceAll(routeInfo.MountPath, "{"+n+"}", "{"+r+"}")
					routeInfo.Path = strings.ReplaceAll(routeInfo.Path, "{"+n+"}", "{"+r+"}")
					n = r
				}
				dyn[i] = n
			}
			routeInfo.DynamicParams = dyn
		}
	}
	// Prepend mount path if present
	if mountPath != "" {
		routeInfo.MountPath = joinPaths(mountPath, routeInfo.MountPath)
	}
	// pathFromMount takes the path from the enclosing mount. Reached with no
	// mount, the call has no path and must not be documented at "/".
	if routeInfo.PathFromMount && routeInfo.MountPath == "" {
		return
	}

	// Set tags from mountTags if present
	if len(mountTags) > 0 {
		routeInfo.Tags = mountTags
	}

	// Merge inherited mount dynamic params with any produced by the route itself.
	if len(mountDynParams) > 0 {
		routeInfo.DynamicParams = appendUniqueStrings(mountDynParams, routeInfo.DynamicParams...)
	}

	// Resolve per-operation security: inherited (router/subtree) middleware plus
	// any route-scope or handler-wrapper middleware on the route call itself.
	e.applyRouteSecurity(node, routeInfo, mountMW)

	// The same route CALL SITE reached again through another traversal
	// context reproduces byte-identical extraction (fragments are pure and
	// children expansions are memoized), so the expensive subtree walk runs
	// once per site. Distinct mount contexts have distinct keys and still run —
	// their fragments merge below.
	//
	// The call site alone is NOT the identity, though, which is what #465 was.
	// A builder chain registers every one of its routes from one call site:
	//
	//	func (c *Combo) Get(h http.HandlerFunc) *Combo {
	//		c.r.mux.HandleFunc("GET "+c.pattern, h)
	//		return c
	//	}
	//
	// so `r.Combo("/alpha").Get(alpha)` and `r.Combo("/beta").Get(beta)` arrive
	// here with the same callee and the same empty mount path. The second was
	// dropped as already-extracted, and the document stated `/alpha`
	// confidently while saying nothing at all about `/beta`.
	//
	// The resolved path and method are therefore part of the key — but only as
	// an ADDITION to the call site, never instead of it. That distinction is the
	// whole reason this was keyed on the site in the first place: chain-style
	// routes (`Methods("GET").Path(...).HandlerFunc(...)`) arrive with Path
	// still empty and resolve it from chain children during extraction, so a
	// key made of fields alone would alias every such chain in the package onto
	// one identity. Empty fields contribute nothing and leave those exactly as
	// they were.
	//
	// Nor do the fields tell apart two invocations of one helper whose
	// registration reads the helper's parameters, since what differs is a value
	// the chain has not resolved yet: `r.Methods(m).Path(p)` arrives with the
	// verb and not the path, `r.HandleFunc("/x", h).Methods(m)` with the path
	// and not the verb. `reg(r, "PUT")` then `reg(r, "PATCH")` documented the
	// first verb only (issue #694). The registration hangs from the argument
	// its helper was handed, and those argument nodes name the invocation, so
	// they join the key — see invocationArgs. A helper registering on a router
	// it was not handed (a package-level one) has no argument above it; there
	// the frame its forwarded values are read from names the invocation, and
	// it is already carried down the walk, so it costs nothing to add.
	//
	// A registration naming several verbs keys on all of them, not only the
	// first: `Methods("GET,POST", p, h)` beside `Methods("GET,DELETE", p, h)`
	// share Method GET, and the second was skipped with its DELETE. Keyed apart,
	// it reaches the merge below, which folds its verbs into the first route.
	if edge := node.GetEdge(); edge != nil {
		routeID := routeInfo.MountPath + chainSep + edge.Callee.ID() +
			chainSep + routeInfo.Path + chainSep + routeInfo.Method +
			invocationArgs(node)
		if len(routeInfo.ExtraMethods) > 0 {
			routeID += chainSep + strings.Join(routeInfo.ExtraMethods, ",")
		}
		if read.at != nil {
			routeID += chainSep + "^" + read.identity()
		}
		if e.extractedRouteIDs[routeID] {
			return
		}
		if e.extractedRouteIDs == nil {
			e.extractedRouteIDs = map[string]bool{}
		}
		e.extractedRouteIDs[routeID] = true
	}

	// Extract route/request/response/params from children. Response
	// candidates are collected with their call-site CHAIN during the walk
	// and resolved afterwards by pairAndFillResponses — see there for the
	// order-insensitive pairing model.
	visitedEdges := make(map[candKey]bool)
	var respCandidates []responseCandidate
	chain := make([]string, 0, 32)
	handler := &handlerSelection{route: node}
	e.extractRouteChildren(node, handler, routeInfo, mountTags, routes, visitedEdges, &chain, &respCandidates)
	if groups := handler.alternatives(node, respCandidates); groups != nil {
		e.pairHandlerAlternatives(routeInfo, groups)
	} else {
		e.pairAndFillResponses(routeInfo, respCandidates)
	}
	e.addReturnedSentinels(routeInfo)
	e.addRequestIndexParams(routeInfo, routeInfo.Package+"."+handlerCallerName(routeInfo), nil)
	mergeRequestIndexParams(routeInfo)

	// Add map-key path params (mux.Vars) for placeholders the handler reads via
	// the accessor — including through helper wrappers the subtree walk misses.
	e.completeMapKeyPathParams(routeInfo)

	// Apply overrides
	e.overrideApplier.ApplyOverrides(routeInfo)

	// One whose prefix comes after the call the route starts at:
	// r.Methods("GET").PathPrefix("/files/").Handler(h).
	if routeInfo.Path == "" && !routeInfo.PathEmpty && !routeInfo.PathFromMount && routeInfo.Handler != "" && !routeInfo.mayServeRouter {
		if prefix, name := e.prefixLaterInChain(node); name != "" {
			outer := routeInfo.DynamicParams
			// Two synthesized names stay two: merged, one of them would read as a
			// parameter that the program declares.
			prefix.Path, prefix.DynamicParams = disambiguateDynamicNames(
				prefix.Path, prefix.DynamicParams, templateParamNames(routeInfo.MountPath, outer))
			routeInfo.PathUnresolved = pathIsAllPlaceholders(prefix.Path, prefix.DynamicParams)
			routeInfo.Path = appendCatchAll(prefix.Path, name)
			routeInfo.PathCatchAllAppended = true
			routeInfo.DynamicParams = appendUniqueStrings(outer, prefix.DynamicParams...)
			disambiguateLateResolvedPath(routeInfo, outer)
		}
	}

	// A handler registered on a mount that serves its whole prefix.
	if routeInfo.Path == "" && !routeInfo.PathEmpty && !routeInfo.PathFromMount && routeInfo.Handler != "" && !routeInfo.mayServeRouter && routeInfo.MountPath != "" {
		if name := e.mountCatchAll(node); name != "" {
			routeInfo.PathUnresolved = pathIsAllPlaceholders(routeInfo.MountPath, routeInfo.DynamicParams)
			routeInfo.Path = appendCatchAll(routeInfo.MountPath, name)
			routeInfo.MountPath = ""
			routeInfo.PathCatchAllAppended = true
		}
	}

	// The path of a pathFromMount registration is the mount prefix. Leaving
	// it only in MountPath makes two calls written on one line share an empty
	// path, and dropSubsumedMountPrefixes then drops the shorter prefix.
	if routeInfo.PathFromMount && routeInfo.Path == "" && routeInfo.MountPath != "" {
		routeInfo.Path = routeInfo.MountPath
		routeInfo.MountPath = ""
		routeInfo.PathEmpty = false
		// The path came from the mount. If that mount path is only a
		// placeholder, the route has no established URL (issue #428).
		if pathIsAllPlaceholders(routeInfo.Path, routeInfo.DynamicParams) {
			routeInfo.PathUnresolved = true
		}
	}

	if routeInfo.IsValid() && routes != nil {
		// Update existing route or add new one. Dedup key is the
		// effective OpenAPI identity (mount + path + method + handler)
		// rather than just the handler name, so the same sub-router
		// mounted at multiple prefixes yields one route per prefix
		// instead of the last-mount-wins behaviour from before.
		//
		// Two call sites are kept apart here: one of them may be an echo whose
		// prefix is not known yet. `a.GET("/x", h).DELETE("/y", d)` and the same
		// on a group b both pass through `DELETE /y`, and merging those would
		// carry b's middleware to a's route. mergeSameRoutes joins the sites
		// that still name one operation once the echoes are gone.
		*routes = addRoute(*routes, routeInfo, func(have *RouteInfo) bool {
			return registrationSite(have) == registrationSite(routeInfo)
		})
	}
}

// addRoute appends next, or folds it into the first route it repeats: the one
// with the same operation (mount, path, method and handler) that same accepts.
func addRoute(routes []*RouteInfo, next *RouteInfo, same func(have *RouteInfo) bool) []*RouteInfo {
	for _, have := range routes {
		if have.Function == next.Function &&
			have.MountPath == next.MountPath &&
			have.Path == next.Path &&
			have.Method == next.Method &&
			have.verbsUnread() == next.verbsUnread() &&
			have.GroupUnknown == next.GroupUnknown &&
			have.VariableUnknown == next.VariableUnknown &&
			have.Listed == next.Listed &&
			sameUpgradeProvenance(have, next) && same(have) {
			mergeRouteExtraction(have, next)
			have.PrefixUnknown = have.PrefixUnknown && next.PrefixUnknown
			return routes
		}
	}
	return append(routes, next)
}

// mergeSameRoutes folds registrations of one operation written at different
// call sites (`if v2 { r.GET("/x", h) } else { r.GET("/x", h) }`) into one route.
// It runs after dropSubsumedMountPrefixes, when every prefix is known.
func mergeSameRoutes(routes []*RouteInfo) []*RouteInfo {
	out := make([]*RouteInfo, 0, len(routes))
	for _, r := range routes {
		out = addRoute(out, r, func(*RouteInfo) bool { return true })
	}
	return out
}

// invocationArgs names the invocation a registration is reached through: the
// keys of the argument nodes it hangs from, nearest first, or "" when its
// parent is not an argument. A registration inside a helper hangs from the
// argument the helper was handed — `.r@main.go:57` under `reg(r, "PUT")` — and
// through a forwarding helper from each argument down the chain, so every
// invocation keys apart while a copy of one invocation, reached through
// another context (re-homed under the router's producer), keys the same. A
// registration written where its router is made has no argument above it and
// keys exactly as before. It runs once per route node, not per child, and is
// as long as the forwarding chain.
func invocationArgs(node TrackerNodeInterface) string {
	var key string
	for p := node.GetParent(); p != nil && p.GetArgument() != nil; p = p.GetParent() {
		key += chainSep + p.GetKey()
	}
	return key
}

// mergeRouteExtraction folds a re-extraction of the same route (reached
// through another traversal context) into the existing RouteInfo instead of
// replacing it wholesale. Different contexts can each resolve fragments the
// others miss — e.g. one context binds the success body to the default slot
// while another loses it to an error status — so the union with
// informative-wins slot competition keeps extraction order-independent.
func mergeRouteExtraction(existing, next *RouteInfo) {
	// UsedTypes is a union, not a preference: it is the record of which types
	// the extraction referenced, and component generation emits a schema for
	// exactly those. A slot lost here is a $ref with no component (issue #325),
	// which is why it merges even when the schema slots below prefer the
	// existing extraction.
	for name, schema := range next.UsedTypes {
		if existing.UsedTypes == nil {
			existing.UsedTypes = make(map[string]*Schema, len(next.UsedTypes))
		}
		if cur, ok := existing.UsedTypes[name]; !ok || cur == nil {
			existing.UsedTypes[name] = schema
		}
	}
	for slot, resp := range next.Response {
		existing.Response[slot] = preferResponseInfo(existing.Response[slot], resp)
	}
	existing.Request = preferRequestInfo(existing.Request, next.Request)
	for _, req := range next.requestReads {
		existing.addRequestRead(req)
	}
	if len(existing.Params) == 0 {
		existing.Params = next.Params
	}
	if len(existing.Tags) == 0 {
		existing.Tags = next.Tags
	}
	if len(existing.Security) == 0 {
		existing.Security = next.Security
	}
	// The match is on Method alone, so a re-extraction can name verbs the
	// existing route does not: `reg(r, "GET,POST")` then `reg(r, "GET,DELETE")`
	// both arrive as GET. Their union is what the handler serves.
	for _, verb := range next.ExtraMethods {
		existing.addVerb(verb)
	}
	existing.addVerb(next.Method)
}

// addRequestRead records one more body the handler reads. The walk meets the
// same decode once per path that reaches it, so a read already recorded through
// the same call sites is folded into it rather than kept again.
func (r *RouteInfo) addRequestRead(req *RequestInfo) {
	for i, have := range r.requestReads {
		if have.File == req.File && have.Line == req.Line && slices.Equal(have.EntrySites, req.EntrySites) {
			r.requestReads[i] = preferRequestInfo(have, req)
			return
		}
	}
	r.requestReads = append(r.requestReads, req)
}

func (r *RouteInfo) verbsUnread() bool {
	return r.VerbsUnknown && !r.MethodExplicit
}

// addVerb records verb as one more method the route is registered for, unless
// it already is. ExtraMethods is clipped first because it can be a tail of the
// slice the registration's verbs were split into.
func (r *RouteInfo) addVerb(verb string) {
	if verb == "" || verb == r.Method || slices.Contains(r.ExtraMethods, verb) {
		return
	}
	r.ExtraMethods = append(slices.Clip(r.ExtraMethods), verb)
}

// handleRouterAssignment handles router assignment for mounts
func (e *Extractor) handleRouterAssignment(mountInfo MountInfo, mountPath string, mountTags []string, mountDynParams []string, mountMW []MiddlewareRef, routes *[]*RouteInfo, visited map[string]bool) {
	// Find the target node for the assignment
	if targetNode := e.findTargetNode(mountInfo.Assignment); targetNode != nil {
		e.mountRouterSubtree(targetNode, mountPath, mountTags, mountDynParams, mountMW, routes, visited)
	}
}

// mountRouterSubtree walks a sub-router's subtree as if it were nested under the
// mount, so its routes inherit the prefix. Shared by the two ways a mounted
// router can live outside the mount node's own subtree: assigned to a variable
// (`api := r.Group(...)`) and passed in as a parameter (issue #275).
func (e *Extractor) mountRouterSubtree(target TrackerNodeInterface, mountPath string, mountTags []string, mountDynParams []string, mountMW []MiddlewareRef, routes *[]*RouteInfo, visited map[string]bool) {
	e.mountRouterNodes(target.GetChildren(), nil, mountPath, mountTags, mountDynParams, mountMW, routes, visited)
}

// mountRouterNodes walks nodes as the statements of a sub-router mounted at
// mountPath (see mountRouterSubtree).
//
// A node whose parent is producer starts in producer's frame, the one a plain
// walk would have entered it in. Without it a value a producer forwards one
// helper down (`Build("/a")` calling `setup(rs, p)`) named no invocation, so
// two locals from one constructor mounted at one prefix reached setup's
// registration under one key and the second route was dropped as already
// seen. Any other node is a statement of the mount's own frame, and starts a
// frame of its own as before.
func (e *Extractor) mountRouterNodes(nodes []TrackerNodeInterface, producer TrackerNodeInterface, mountPath string, mountTags []string, mountDynParams []string, mountMW []MiddlewareRef, routes *[]*RouteInfo, visited map[string]bool) {
	// Router-scope middleware among the sub-router's children (e.g. a `Use`
	// registered on it) guards its routes, correlated per caller.
	children := e.fieldScopedChildren(nodes)
	routerByCaller := e.collectRouterSecurityByCaller(children)
	for _, child := range children {
		newTags := mountTags
		if mountPath != "" {
			newTags = []string{mountPath}
		}
		childMW := mergeMW(mountMW, e.routerSecurityFor(routerByCaller, child))
		var from fwdFrame
		if producer != nil && child.GetParent() == producer {
			from.at = producer
		}
		e.traverseForRoutesWithVisited(child, from, mountPath, newTags, mountDynParams, childMW, routes, visited)
	}
}

var templateParamRe = regexp.MustCompile(`[:*]([A-Za-z_][A-Za-z0-9_]*)|\{([^}:]+)`)

// templateParamNames collects the parameter names a route template declares in
// any router's spelling (`:id`, `*rest`, `{id}`, `{id:re}`), plus extra names.
// A bare `*` is named "wildcard", as convertCatchAll renders it. The `[:*]name`
// alternative also matches inside a brace regex (`{id:abc}` reserves `abc`) and
// any `*` reserves `wildcard`; that only over-reserves, costing a harmless rename.
func templateParamNames(path string, extra []string) map[string]struct{} {
	names := make(map[string]struct{}, len(extra)+2)
	for _, m := range templateParamRe.FindAllStringSubmatch(path, -1) {
		if m[1] != "" {
			names[m[1]] = struct{}{}
		} else {
			names[m[2]] = struct{}{}
		}
	}
	if strings.Contains(path, "*") {
		names["wildcard"] = struct{}{}
	}
	for _, n := range extra {
		names[n] = struct{}{}
	}
	return names
}

// realParamNames is templateParamNames minus the synthesized placeholders: the
// names a template declares itself, which handlers read and so never move.
func realParamNames(path string, synthesized []string) map[string]struct{} {
	names := templateParamNames(path, nil)
	for _, n := range synthesized {
		delete(names, n)
	}
	return names
}

// renameClashing maps each synthesized name in dyn that is already in taken
// (and occurs as a `{name}` placeholder in one of paths) to its replacement:
// the first of name2, name3, ... not in taken, in paths, or in dyn, so the
// result is stable run to run. It adds the replacements to taken, so a caller
// must not reuse the map expecting it unchanged.
func renameClashing(dyn []string, taken map[string]struct{}, paths ...string) map[string]string {
	var renames map[string]string
	inPaths := func(name string) bool {
		for _, p := range paths {
			// Every spelling (`{x}`, `:x`, `*x`), not only the braced form.
			if _, ok := templateParamNames(p, nil)[name]; ok {
				return true
			}
		}
		return false
	}
	for _, name := range dyn {
		if _, clash := taken[name]; !clash || !inPaths(name) {
			continue
		}
		cand := name
		for n := 2; ; n++ {
			cand = name + strconv.Itoa(n)
			_, t := taken[cand]
			if !t && !inPaths(cand) && !slices.Contains(dyn, cand) {
				break
			}
		}
		if renames == nil {
			renames = map[string]string{}
		}
		renames[name] = cand
		taken[cand] = struct{}{}
	}
	return renames
}

// disambiguateDynamicNames renames each synthesized placeholder in path whose
// name is already in taken, in both the template and the name list. Only
// synthesized names move: a name the route declares is read by handlers and
// must never change (issue #687). It adds the new names to the caller's taken.
//
// avoid lists further templates whose names a replacement must not take, so a
// renamed placeholder cannot land on a name another part of the route declares.
func disambiguateDynamicNames(path string, dyn []string, taken map[string]struct{}, avoid ...string) (string, []string) {
	renames := renameClashing(dyn, taken, append([]string{path}, avoid...)...)
	if len(renames) == 0 {
		return path, dyn
	}
	out := make([]string, len(dyn))
	for i, name := range dyn {
		if r, ok := renames[name]; ok {
			path = strings.ReplaceAll(path, "{"+name+"}", "{"+r+"}")
			name = r
		}
		out[i] = name
	}
	return path, out
}

// disambiguateLateResolvedPath is handleRouteNode's entry rename for a route
// whose path resolves only from a chain child, after its prefix was joined
// (`Methods("GET").Path("/{path}").HandlerFunc(h)`, issue #687). That re-entry
// carries no mount path, so the entry rename never sees the clash. priorDyn is
// the route's dynamic names from before the pattern ran: the prefix's
// synthesized set. Names the pattern added are the route's own synthesized
// ones, so they are not "real" and do not displace the prefix's.
func disambiguateLateResolvedPath(route *RouteInfo, priorDyn []string) {
	if route.MountPath == "" {
		return
	}
	real := templateParamNames(route.Path, nil)
	var own []string
	for _, n := range route.DynamicParams {
		if !slices.Contains(priorDyn, n) {
			delete(real, n)
			own = append(own, n)
		}
	}
	// The replacement must not land on any name the route's own path carries,
	// synthesized or not.
	mountPath, renamed := disambiguateDynamicNames(route.MountPath, priorDyn, real, route.Path)
	dyn := make([]string, len(route.DynamicParams))
	for i, n := range route.DynamicParams {
		if j := slices.Index(priorDyn, n); j >= 0 && mountPath != route.MountPath {
			n = renamed[j]
		}
		dyn[i] = n
	}
	route.MountPath = mountPath
	route.DynamicParams = dyn
	// Then the route's own synthesized names yield to every name the joined
	// prefix carries, as handleRouteNode's entry rename does for a route whose
	// path was known up front.
	if len(own) == 0 {
		return
	}
	renames := renameClashing(own, templateParamNames(route.MountPath, nil), route.MountPath, route.Path)
	if len(renames) == 0 {
		return
	}
	for i, n := range route.DynamicParams {
		if r, ok := renames[n]; ok && slices.Contains(own, n) {
			route.Path = strings.ReplaceAll(route.Path, "{"+n+"}", "{"+r+"}")
			route.DynamicParams[i] = r
		}
	}
}

// appendUniqueStrings returns base + extras with duplicates removed,
// preserving first-seen order. Used to merge mount-inherited dynamic
// placeholder names into a route without ballooning the slice.
func appendUniqueStrings(base []string, extras ...string) []string {
	if len(extras) == 0 {
		return base
	}
	seen := make(map[string]struct{}, len(base)+len(extras))
	out := make([]string, 0, len(base)+len(extras))
	for _, s := range base {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	for _, s := range extras {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

// findTargetNode finds the target node for an assignment
func (e *Extractor) findTargetNode(assignment *metadata.CallArgument) TrackerNodeInterface {
	if assignment == nil {
		return nil
	}

	// Use breadth-first search to find the target node
	queue := e.tree.GetRoots()
	for len(queue) > 0 {
		e.run.Check()
		node := queue[0]
		queue = queue[1:] // dequeue

		if node.GetKey() == assignment.ID() {
			return node
		}

		queue = append(queue, node.GetChildren()...)
	}

	return nil
}

// responseCandidate is a node that matched a response pattern during the
// route walk, together with the chain of enclosing call-site instance IDs
// (the "frames" entered from the route down to the statement). The chain is
// what pairs a bodyless status write with the body write that follows it in
// the same helper invocation — and keeps two invocations of the same helper
// (respondWithError(w, 400) vs (w, 500)) apart.
type responseCandidate struct {
	node  TrackerNodeInterface
	chain string
	// at is the instance ID of the call that dispatched into the node's
	// function when that call, not the node, is the statement of the frame
	// (see dispatchedFrom); "" otherwise.
	at string
	// sites is the FULL chain of frames the walk entered to reach the node, kept
	// as call-site positions for method-dispatch attribution. Copied because the
	// walk reuses one chain buffer; only actual candidates pay for it.
	sites []codePos
}

// chainSep separates call-site instance IDs in chain keys.
const chainSep = "\x1f"

// candidateKey identifies a response candidate by the frames it was reached
// through plus the call itself, so the same statement reached again through the
// same frames is one candidate while the same statement in a different helper
// invocation is a separate one.
//
// It is a hash, of 128 bits, because it is only ever compared: written out, the
// frames were 15% of what a large project allocates. Each frame is hashed on its
// own and then the hashes, so where one ends is part of the key. The seeds differ
// from run to run, so a key must not reach the output.
func candidateKey(chain []string, callee string) (key candKey) {
	for i, seed := range candSeeds {
		var h maphash.Hash
		h.SetSeed(seed)
		var b [8]byte
		for _, frame := range chain {
			binary.LittleEndian.PutUint64(b[:], maphash.String(seed, frame))
			_, _ = h.Write(b[:])
		}
		binary.LittleEndian.PutUint64(b[:], maphash.String(seed, callee))
		_, _ = h.Write(b[:])
		key[i] = h.Sum64()
	}
	return key
}

type candKey [2]uint64

var candSeeds = [2]maphash.Seed{maphash.MakeSeed(), maphash.MakeSeed()}

// frameChainKey returns the frame a response candidate belongs to, as the
// chain prefix that ends at the call of its enclosing function, plus the
// instance ID of the call that stands for it inside that frame — "" when the
// candidate is a statement of the frame itself (see dispatchedFrom).
func frameChainKey(chain []string, node TrackerNodeInterface) (key, at string) {
	edge := node.GetEdge()
	if edge == nil {
		return strings.Join(chain, chainSep), ""
	}
	callerBase := edge.Caller.BaseID()
	for i := len(chain) - 1; i >= 0; i-- {
		if metadata.StripToBase(chain[i]) == callerBase {
			return strings.Join(chain[:i+1], chainSep), ""
		}
	}
	if sibling, i := madeBesideIn(chain, node, callerBase); sibling != nil {
		return frameChainKey(chain[:i], sibling)
	}
	if dispatch, i := dispatchedFrom(chain, node); dispatch != nil {
		key, at = frameChainKey(chain[:i], dispatch)
		if at == "" {
			at = chain[i]
		}
		return key, at
	}
	return "", "" // route/handler frame
}

// dispatchedFrom returns the call a node was reached through when its caller is
// no frame on the chain, with that call's index on the chain: an interface
// method fanned out to its implementers, or any other call whose body the tree
// hangs under a different key. That body runs as part of the call that
// dispatched it, so it belongs to the frame the call was made in, at the call's
// position.
//
// It used to fall through to the handler frame from any depth. A project's own
// ResponseWriter decorator (`b.Resp.Write(bs)` in a plain-text helper) then
// wrote its bytes in the HANDLER's frame, where they claimed whatever status the
// handler wrote last: a 409 from `ctx.HTTPError` documented them under
// application/json beside its own text/plain, and an HTML renderer reached the
// same way added text/html (issue #645). At the handler level the dispatching
// frame IS the handler frame, so what is found there is unchanged.
//
// The dispatching call is the nearest call above the node that the walk entered
// as a frame. Not necessarily the last one: a call the implementation makes on
// a value bound through a relation (`respWriter.Header().Set(…)` on the writer
// the dispatching call was handed) hangs under that value's argument node,
// while the walk reaches it through the receiver call it chains from.
func dispatchedFrom(chain []string, node TrackerNodeInterface) (TrackerNodeInterface, int) {
	if len(chain) == 0 {
		return nil, -1
	}
	for p := node.GetParent(); p != nil; p = p.GetParent() {
		pe := p.GetEdge()
		if p.GetArgument() != nil || pe == nil {
			continue
		}
		id := pe.Callee.ID()
		for i := len(chain) - 1; i >= 0; i-- {
			if chain[i] == id {
				return p, i
			}
		}
	}
	return nil, -1
}

// madeBesideIn returns the call above node, on the chain, that node's own
// function made, with that call's index on the chain. It finds a call the tree
// hung beneath a value its function produced rather than inside a body it
// entered. `json.NewEncoder(w).Encode(v)` hangs Encode beneath the producer of
// the encoder, which sits inside the helper's body (issue #639). But Encode is
// a statement of the function that called the helper, as the assigned form
// `enc := json.NewEncoder(w); enc.Encode(v)` shows. Read through dispatchedFrom,
// the helper's inner interface call looked like the call that dispatched it.
// Encode then paired in the helper's frame, apart from the handler's own
// Content-Type, and documented application/json beside the declared type.
//
// Only reached when node's function is no frame on the chain: the handler's,
// or a dispatched body's. A call that function made is in the same frame as
// node, so node takes that call's frame, whichever kind of frame it is.
func madeBesideIn(chain []string, node TrackerNodeInterface, callerBase string) (TrackerNodeInterface, int) {
	if len(chain) == 0 {
		return nil, -1
	}
	for p := node.GetParent(); p != nil; p = p.GetParent() {
		pe := p.GetEdge()
		if p.GetArgument() != nil || pe == nil || pe.Caller.BaseID() != callerBase {
			continue
		}
		id := pe.Callee.ID()
		for i := len(chain) - 1; i >= 0; i-- {
			if chain[i] == id {
				return p, i
			}
		}
	}
	return nil, -1
}

// chainSites renders the walk's current chain as call-site positions, outermost
// first. Built only for a node that actually carries a body — the chain buffer
// itself is reused across the walk, so it cannot be retained (see the push/pop
// in extractRouteChildrenScoped).
func chainSites(chain []string) []codePos {
	if len(chain) == 0 {
		return nil
	}
	sites := make([]codePos, 0, len(chain))
	for _, frame := range chain {
		file, line, col := positionOfInstanceID(frame)
		if file == "" || line <= 0 {
			continue
		}
		sites = append(sites, codePos{file: file, line: line, col: col})
	}
	return sites
}

// extractRouteChildren extracts request, response, and params from children nodes
func (e *Extractor) extractRouteChildren(routeNode TrackerNodeInterface, handler *handlerSelection, route *RouteInfo, mountTags []string, routes *[]*RouteInfo, visitedEdges map[candKey]bool, chain *[]string, respCandidates *[]responseCandidate) {
	e.extractRouteChildrenScoped(routeNode, handler, route, mountTags, routes, visitedEdges, chain, respCandidates, true, true, 0)
}

// extractRouteChildrenScoped is extractRouteChildren with the permission to
// COMPLETE the route from a child. It is withdrawn as soon as the walk leaves the
// registration — once inside a function the registration called, every deeper node
// is part of an implementation rather than of the registration, and letting one
// fill the route replaces resolved values with that function's parameters.
// Everything else about the walk (request, responses, parameters) continues
// unchanged, because those DO live in the handler's body.
//
// handler gathers what the handler values on the walk may hold: the body of an
// implementer they rule out is not walked at all.
func (e *Extractor) extractRouteChildrenScoped(routeNode TrackerNodeInterface, handler *handlerSelection, route *RouteInfo, mountTags []string, routes *[]*RouteInfo, visitedEdges map[candKey]bool, chain *[]string, respCandidates *[]responseCandidate, mayComplete, bodyScope bool, depth int) {
	children := routeNode.GetChildren()
	var value *selectedValue
	if len(children) > 0 {
		value = e.selectValue(handler, routeNode)
	}
	for _, child := range children {
		e.run.Check()
		opensHandler, ruledOut := value.judge(child)
		if ruledOut {
			continue
		}
		// The next route in the statement is not a part of this one. It is
		// noted here, where the walk has the node: looking for it afterwards
		// would expand this route's children a second time.
		if e.startsNextRegistration(route, routeNode, child) {
			if !slices.Contains(route.chained, child) {
				route.chained = append(route.chained, child)
			}
			continue
		}
		// Check for route patterns in children nodes — but only where a child can
		// legitimately COMPLETE this route (see completesSameRegistration). A
		// registration matched deeper, inside a function this route calls, is the
		// same registration seen one level down, and extracting it here would
		// overwrite the outer route's method, path and handler with the inner
		// call's still-unresolved parameters (issue #221).
		childMayComplete := mayComplete && e.completesSameRegistration(routeNode, child)
		if childMayComplete {
			priorDyn := route.DynamicParams
			if isRoute := e.executeRoutePattern(child, route); isRoute {
				disambiguateLateResolvedPath(route, priorDyn)
				e.handleRouteNode(child, fwdFrame{}, route, "", mountTags, route.DynamicParams, nil, routes)
			}
		}

		// Extract request. A route's body may be matched at several nodes
		// (e.g. the same handler reached through more than one tracker path);
		// keep the most specific result so a concrete type isn't clobbered by
		// a later generic `object` — which happens when one path resolves the
		// type through a binding wrapper and another doesn't.
		// Only where the walk got here by executing the route. A body reached
		// through a lateral relation link belongs to another route's handler,
		// and taking it documents a confidently wrong schema (issue #269).
		// The body of a handler the registration wraps (`logging(h)`) is the
		// route's own, however deep in the statement the handler is written.
		childBodyScope := bodyScope && (opensHandler || e.followsControlFlow(routeNode, child, depth))
		read := readsAsStatement(routeNode, child)
		if req := e.extractRequestFromNode(child, route); req != nil && childBodyScope && read {
			// Record the call site so a method-dispatch handler can attribute
			// this request body to the right verb branch by line range.
			if f, l, c := calleePosition(child); req.File == "" {
				req.File, req.Line = f, l
				req.EntrySites = append(chainSites(*chain), codePos{file: f, line: l, col: c})
			}
			route.Request = preferRequestInfo(route.Request, req)
			route.addRequestRead(req)
		}

		// Collect response candidates with their call-site chain; resolution
		// and pairing happen in pairAndFillResponses once the walk is done.
		// Deduped per (chain, call site): the same statement reached again
		// through the same frames is one candidate; the same statement in a
		// different helper invocation is a separate one.
		// Match first (memoized per edge — cheap), and only then build the
		// per-(chain, site) dedupe key; the chain string itself is
		// reconstructed from the interner only for actual candidates.
		if read && child.GetEdge() != nil && e.matchesResponsePattern(child) {
			key := candidateKey(*chain, child.GetEdge().Callee.ID())
			if !visitedEdges[key] {
				visitedEdges[key] = true
				frame, at := frameChainKey(*chain, child)
				*respCandidates = append(*respCandidates, responseCandidate{
					node:  child,
					chain: frame,
					at:    at,
					sites: chainSites(*chain),
				})
			}
		}

		// Extract parameters
		if read {
			params := e.extractParamsFromNode(child, route)
			if n, ok := child.(*LazyNode); ok && len(params) > 0 && n.reachedThroughVariable() {
				f, l, c := calleePosition(child)
				dead := deadVerbs(route.Metadata, append(chainSites(*chain), codePos{file: f, line: l, col: c}))
				for i := range params {
					params[i].deadFor = dead
				}
			}
			route.Params = appendDistinctParams(route.Params, params)
			if edge := child.GetEdge(); edge != nil && (child.GetArgument() == nil || child.GetArgument().Edge == edge) {
				e.addRequestIndexParams(route, edge.Callee.BaseID(), child)
			}
		}

		// An upgrade is a fact about the route, like its request body, and it
		// takes the same gate: a call reached only through a lateral relation
		// is another handler's, and a helper the handler never calls is not on
		// this walk at all. Every upgrade's sites are kept, not only the
		// first's: two arms of one r.Method switch may each upgrade.
		if read && childBodyScope {
			if kind := e.upgradeKind(child); kind != "" {
				if route.Connection == "" {
					route.Connection = kind
				}
				f, l, c := calleePosition(child)
				sites := append(chainSites(*chain), codePos{file: f, line: l, col: c})
				if !slices.ContainsFunc(route.ConnectionSites, func(s []codePos) bool { return slices.Equal(s, sites) }) {
					route.ConnectionSites = append(route.ConnectionSites, sites)
				}
			}
		}

		// Recursive extraction. The chain grows only through CALL nodes —
		// argument nodes reference values within the current frame.
		// The chain grows only through CALL nodes — argument nodes reference
		// values within the current frame. One buffer is pushed and popped
		// across the whole walk: the Go stack already holds the ancestry, so
		// nothing needs to be retained once a subtree is done. Nothing keeps
		// the slice either — frameChainKey and candidateKey both derive a
		// string immediately — so reusing the backing array is safe.
		pushed := child != nil && child.GetArgument() == nil && child.GetEdge() != nil
		if pushed {
			*chain = append(*chain, child.GetEdge().Callee.ID())
		}
		e.extractRouteChildrenScoped(child, handler, route, mountTags, routes, visitedEdges, chain, respCandidates, childMayComplete, childBodyScope, depth+1)
		if pushed {
			*chain = (*chain)[:len(*chain)-1]
		}
	}

	// Extract parameters from the route node itself. Only at the top: every
	// deeper routeNode is a child the loop above already read, under the
	// `read` gate. Reading it again here would let a frame — an argument
	// outside its own call — contribute its call's parameter after all.
	if depth == 0 {
		route.Params = appendDistinctParams(route.Params, e.extractParamsFromNode(routeNode, route))
	}
}

// readsAsStatement reports whether the route walk may read requests,
// responses and parameters off child, reached under parent.
//
// An argument is read as its call: its node carries the edge of the call it
// belongs to, so a matcher reading it re-reads that call. Under the call itself
// that is the same statement in the same place. But a helper's binding argument
// also hangs under the PRODUCER of the value it passes (LazyTree.bindingFrames),
// wherever that producer is reached, and there it stands for a call the route
// never made. Read as one, `ctx.APIError(err)` became a response of every route
// that reached the call producing `err` — a JSON body on pages that render HTML
// (issue #615). An argument outside its own call is a frame, not a statement,
// so nothing is read off it.
//
// An argument that is itself a call — `parse(req.Header.Get("X"))` — carries
// its OWN edge, not the enclosing call's: it is that statement wherever it sits.
// On a large service it is often the only copy of the read the walk reaches (a
// helper's calls on a bound parameter leave its body), so treating it as a frame
// lost a thousand header and query parameters.
func readsAsStatement(parent, child TrackerNodeInterface) bool {
	if child == nil {
		return false
	}
	arg := child.GetArgument()
	return arg == nil || child.GetEdge() == parent.GetEdge() || child.GetEdge() == arg.Edge
}

// completesSameRegistration reports whether a child node can finish the route its
// parent started, as opposed to being a different registration further in.
//
// A fluent chain is one registration written across several calls —
// `Methods("GET").Path("/users").HandlerFunc(h)` arrives with the method on the
// first call and the path and handler on later ones, so those later calls must be
// allowed to fill the same route.
//
// A house router is the opposite case. `r.Get("/users", listUsers)` is complete
// where it is written; the `chi.Mux.Method(...)` call inside the wrapper's body is
// the same registration re-expressed, with the path and handler now parameters. If
// that were allowed to fill the route it would replace `/users` with `{path}` and
// `listUsers` with whatever local variable the wrapper built — which is what a
// project with its own router type used to get out of the box (issue #221).
//
// The two are told apart by where the child is written: a chain continuation is a
// call in the SAME function as the call it continues, while a delegate is a call
// inside the callee's body. Comparing the caller identity says which, with no
// guess about names or shapes.
func (e *Extractor) completesSameRegistration(parent, child TrackerNodeInterface) bool {
	if parent == nil || child == nil {
		return false
	}
	// An argument is not a registration. An argument node carries the edge of the
	// call it belongs to, so matching route patterns on it re-extracts that same
	// call — and the second extraction reads the argument rather than the call,
	// which is how a route's path became the *type* of a parameter ("string") and
	// its handler "[]any" (issue #221).
	if child.GetArgument() != nil {
		return false
	}
	parentEdge, childEdge := parent.GetEdge(), child.GetEdge()
	if parentEdge == nil || childEdge == nil {
		return false
	}
	// An explicit chain link is decisive on its own.
	if childEdge.ChainParent != nil {
		return true
	}
	// BaseID, not ID: the question is whether both calls are written in the same
	// FUNCTION, and an instance id carries a position that would make two calls in
	// one function look like different callers.
	return parentEdge.Caller.BaseID() == childEdge.Caller.BaseID()
}

// matchesResponsePattern reports whether any response matcher accepts the node.
func (e *Extractor) matchesResponsePattern(node TrackerNodeInterface) bool {
	return e.responseMatcherIndex(node) >= 0
}

// responseMatcherIndex returns the first response matcher accepting the
// node's edge, memoized per edge (see the memo fields for why this is sound).
func (e *Extractor) responseMatcherIndex(node TrackerNodeInterface) int16 {
	if node == nil || node.GetEdge() == nil {
		return -1
	}
	edge := node.GetEdge()
	if idx, ok := e.respMatcherByEdge[edge]; ok {
		return idx
	}
	idx := int16(-1)
	for i, matcher := range e.responseMatchers {
		if matcher.MatchNode(node) {
			idx = int16(i)
			break
		}
	}
	if e.respMatcherByEdge == nil {
		e.respMatcherByEdge = map[*metadata.CallGraphEdge]int16{}
	}
	e.respMatcherByEdge[edge] = idx
	return idx
}

// abortPairing is apart from the poll that calls it, which is small enough to
// be inlined only without it.
func abortPairing(run *guard.Guard, route *RouteInfo) {
	run.Abort("the responses of " + route.Method + " " + joinPaths(route.MountPath, route.Path))
}

// pairAndFillResponses resolves the collected response candidates and fills
// route.Response, replacing the old "attach body to the lowest bodyless
// status seen so far" behavior — which depended on traversal order — with a
// deterministic model:
//
//  1. every candidate is extracted as a PURE function (against an empty
//     response map, so no slot peeking): statuses resolve only from the
//     pattern's own arguments (including parameter tracing) or its
//     configured default; unresolved statuses come out as -1;
//  2. fragments are deduped by (frame chain, call site, status, body) —
//     the same statement reached through shortcut relations within one
//     frame yields byte-identical fragments; the same statement executed
//     in DIFFERENT frames (a shared helper like respondWithError called
//     from two branches) must keep one fragment per frame so each frame's
//     pending status finds its body;
//  3. fragments are ordered by SOURCE POSITION and paired: a bodyless
//     status write leaves its status pending on its call-site chain, and
//     the next unknown-status body on the same chain adopts it — exactly
//     how `c.Status(400)` is followed by its `c.JSON(err)` in the code;
//  4. bodies that remain unpaired land in distinct negative slots (the
//     mapper's "default" collapse), numbered in source order;
//  5. a status write whose value could not be read, and that no such body
//     documents, lands in a negative slot of its own: the handler answers
//     there, though neither its status nor a body is known (issue #828).
//
// The model is independent of tree shape and traversal order: both tracker
// trees see the same call sites and chains.
func (e *Extractor) pairAndFillResponses(route *RouteInfo, candidates []responseCandidate) {
	type fragment struct {
		resp   *ResponseInfo
		chain  string
		caller string // fragment statement's enclosing function (BaseID)
		file   string
		line   int
		col    int
		// inner is the statement's own position when file/line/col is the call
		// that dispatched into it: it orders the statements one call runs.
		inner codePos
		// sites are the frames it was reached through and its own statement,
		// as extracted: store merges other fragments' sites into a kept
		// response's EntrySites.
		sites []codePos
		// detached is the response's own (see ResponseInfo.detached).
		detached func() bool
		// call numbers the candidate the response was extracted from. Only
		// statuses of one call are the values one write can send: the writes
		// of a dispatched body all sit at the call that dispatched it.
		call int
		// byName is set on a body that is known only by the helper's name.
		byName bool
		// depthCaller and depthChain say how deep the statement counts: where it
		// is, or for a write that replaces a by-name body, where that was.
		depthCaller, depthChain string
	}

	// Pairing compares fragments with each other, so it can run long without
	// reading anything new. It is polled where a fragment is looked at.
	poll := func() {
		if e.run.Stopped() {
			abortPairing(e.run, route)
		}
	}
	saved := route.Response
	var frags []fragment
	// A struct key, not one string: a key composed per fragment allocated
	// for every response a candidate yields, header writes included.
	type fragKey struct {
		chain, site         string
		status              int
		bodyType, mediaType string
	}
	seen := map[fragKey]bool{}
	for call, cand := range candidates {
		poll()
		route.Response = map[string]*ResponseInfo{} // pure extraction: no slot peeking
		resps := e.extractResponsesMatched(cand.node, route)
		file, line, col := calleePosition(cand.node)
		// The sites to attribute this candidate by: the frames it was reached
		// through, then its own statement. Built once per candidate and shared
		// by its fragments — nothing mutates it in place (see appendUniqueSites).
		sites := make([]codePos, 0, len(cand.sites)+1)
		sites = append(sites, cand.sites...)
		sites = append(sites, codePos{file: file, line: line, col: col})
		byName := e.matchedByName(cand.node)
		siteID := cand.node.GetEdge().Callee.ID()
		caller := cand.node.GetEdge().Caller.BaseID()
		// Pairing reads positions in the frame's own function: a dispatched
		// body runs at the call that dispatched it (see dispatchedFrom).
		inner := codePos{file: file, line: line, col: col}
		if cand.at != "" {
			file, line, col = positionOfInstanceID(cand.at)
		}
		for _, resp := range resps {
			var detached func() bool
			if resp != nil {
				detached, resp.detached = resp.detached, nil
			}
			// A stream write carries its body in Schema rather than as a Go
			// BodyType, and takes its status from ImplicitStatus further down —
			// so on both counts it looked like nothing resolved and was dropped
			// here, after ExtractResponse had already returned it (issue #517).
			if resp == nil || (resp.BodyType == "" && resp.Schema == nil &&
				resp.StatusCode < 100 && !resp.StatusUnresolved && resp.HeaderWrite == nil) {
				continue // nothing resolved
			}
			status := resp.StatusCode
			if status < 0 {
				status = -1 // normalize "unknown"
				resp.StatusCode = -1
			}
			// The media type is part of the identity: one handler encoding the
			// same value as XML and as JSON produces two fragments that agree on
			// everything else, and without it the second is dropped here before
			// the store below ever sees it (issue #470).
			dedupeKey := fragKey{cand.chain, siteID, status, resp.BodyType, resp.ContentType}
			if seen[dedupeKey] {
				continue
			}
			seen[dedupeKey] = true
			// Carry the call-site position, and the frames it was reached
			// through, so a method-dispatch handler can attribute this response
			// to the right verb branch.
			resp.File, resp.Line = file, line
			resp.EntrySites = sites
			frags = append(frags, fragment{resp: resp, chain: cand.chain, caller: caller, file: file, line: line, col: col, inner: inner, sites: sites, detached: detached, byName: byName, depthCaller: caller, depthChain: cand.chain, call: call})
		}
	}
	route.Response = saved
	// What the helper's own code sends wins over what its name says. Looked up by
	// call site: a helper used everywhere gives thousands of fragments.
	type siteKey struct {
		at    codePos
		depth int
	}
	named := map[siteKey][]int{}
	for i := range frags {
		if n := len(frags[i].sites); frags[i].byName && n > 0 {
			key := siteKey{frags[i].sites[n-1], n}
			named[key] = append(named[key], i)
		}
	}
	if len(named) > 0 {
		written := map[*ResponseInfo]bool{}
		for i := range frags {
			g := &frags[i]
			for n := len(g.sites) - 1; n > 0; n-- {
				for _, at := range named[siteKey{g.sites[n-1], n}] {
					if f := &frags[at]; writtenByCode(f.resp, f.sites, g.resp, g.sites) {
						written[f.resp] = true
						// Outer calls come later and win: the write stands
						// where the outermost name it replaces stood.
						g.depthCaller, g.depthChain = f.caller, f.chain
					}
				}
			}
		}
		frags = slices.DeleteFunc(frags, func(f fragment) bool { return written[f.resp] })
	}
	var readable [][]codePos
	for _, f := range frags {
		if f.resp.HeaderDeclaration && !f.resp.runtimeByName {
			readable = append(readable, f.sites)
		}
	}
	if len(readable) > 0 {
		frags = slices.DeleteFunc(frags, func(f fragment) bool {
			return f.resp.runtimeByName && slices.ContainsFunc(readable, func(d []codePos) bool {
				return !e.controlFlow().onReturningBranch(d, f.sites)
			})
		})
	}
	// The slots pairing did not fill: only those can turn out to hold nothing
	// but moved declarations (see the cleanup after pairing).
	preset := make(map[string]bool, len(saved))
	for slot := range saved {
		preset[slot] = true
	}

	sort.SliceStable(frags, func(i, j int) bool {
		if frags[i].file != frags[j].file {
			return frags[i].file < frags[j].file
		}
		if frags[i].line != frags[j].line {
			return frags[i].line < frags[j].line
		}
		if frags[i].col != frags[j].col {
			return frags[i].col < frags[j].col
		}
		a, b := frags[i].inner, frags[j].inner
		if a.file != b.file {
			return a.file < b.file
		}
		if a.line != b.line {
			return a.line < b.line
		}
		return a.col < b.col
	})

	// A slot holding a body whose status the handler STATED — written
	// explicitly, or claimed from a write that dominates the body. A body
	// composes with the slot only when it or the slot is stated: two bodies
	// that merely defaulted to the framework's implicit status are not evidence
	// that one status carries both, and alternating them advertises an error
	// type on a success response. A stated 200 is that evidence, so a body that
	// defaulted to 200 on another branch goes out beside it (issue #829).
	//
	// Order-independent because the implicit status is taken only after the
	// walk, by the bodies nothing claimed: every stated body is stored before
	// any implicit one, so a stated slot composes with each of them, however
	// the branches are laid out. Were that to change, two implicit bodies
	// stored first would keep only one survivor for the stated body to
	// compose with.
	//
	// A bare status write does not state the slot: it sends no body, so it says
	// nothing about the bodies that defaulted to its status elsewhere.
	stated := map[string]bool{}
	// slot -> how many fragments were stored there, so a header declaration
	// that moved to its body's status can tell whether its own default-status
	// slot holds anything but itself (see storeBody).
	storedAt := map[string]int{}
	// fragment -> the status it was stored under: the response it is sent as,
	// which is what a header write it follows is attached to (issue #363).
	sentAs := map[*fragment]int{}
	// Bytes under a name's media type that no declaration describes. Stored
	// last: beside raw bytes, what those are sent as is not known until then.
	type namedBytes struct {
		resp   *ResponseInfo
		stated bool
	}
	var byName []namedBytes
	store := func(resp *ResponseInfo, statusStated bool) {
		poll()
		slot := fmt.Sprintf("%d", resp.StatusCode)
		existing := route.Response[slot]
		storedAt[slot]++
		wasStated := stated[slot]
		// Whether the slot holds a stated body once resp is stored: the one it
		// had or resp, unless the switch drops whichever of them was stated
		// for a more informative body that was not (review of #829).
		statesSlot := statusStated && !bodyless(resp) && !resp.DeclarationOnly
		statedAfter := wasStated || statesSlot
		switch {
		case existing == nil:
			route.Response[slot] = resp
		case declaredOverRawBytes(existing, resp) != nil:
			kept := declaredOverRawBytes(existing, resp)
			// Beside raw bytes a tentative declaration IS the body's media
			// type, so it stands from here on.
			kept.DeclarationOnly = false
			// Under the default media type the bytes are a document of that
			// type whose shape nothing traced — not a binary blob, which would
			// stop a client parsing JSON, and not the byte slice's base64
			// rendering (issue #596).
			if kept.HeaderDeclaration && sameMediaType(kept.ContentType, e.cfg.Defaults.ResponseContentType) {
				raw := existing
				if raw == kept {
					raw = resp
				}
				kept.Schema = rawDocumentSchema(raw)
			}
			route.Response[slot] = kept
		case resp.DeclarationOnly:
			// A body is already here and is not raw bytes: it describes itself,
			// and the declaration adds nothing (issue #570).
		case existing.DeclarationOnly:
			route.Response[slot] = resp
		case bodyless(existing) && !bodyless(resp):
			// A status write and the body it was written for: `c.Status(201)`
			// then a file sent under it. The write said only the status; the
			// body says what is sent. Without this a body with no Go type lost
			// the slot to the bare status (review of #584).
			route.Response[slot] = resp
		case bodyless(resp) && !bodyless(existing):
			// The same pair seen the other way round: keep the body.
		case otherMediaType(existing, resp):
			// The same status in a DIFFERENT representation: a
			// content-negotiating handler sends one or the other, and both are
			// true of the endpoint. They compose into the response's `content`
			// rather than displacing each other (issue #470).
			//
			// Ahead of the body-type preference below, because a stated binary
			// body has no Go type: "keep the informative one" would drop
			// `c.Data(200, "application/pdf", b)` for any typed body on the same
			// status, however different its media type (review of #547).
			route.Response[slot] = addAlternateMediaType(existing, resp)
		case existing.BodyType == "" && resp.BodyType != "":
			route.Response[slot] = resp
			statedAfter = statesSlot
		case existing.BodyType != "" && resp.BodyType == "":
			// keep the informative one
			statedAfter = wasStated
		case (statusStated || wasStated) && alternativeBodies(existing, resp):
			// One status, two genuinely different bodies: the endpoint really
			// can send either, so the response alternates between them rather
			// than keeping whichever the walk saw last.
			route.Response[slot] = mergeResponseAlternatives(existing, resp)
		default:
			kept := preferResponseInfo(existing, resp)
			route.Response[slot] = kept
			// Two renderings of one body state the slot for each other. Bodies
			// that differ are not alternatives here only because one of them
			// is unresolved, and the preference may drop the stated one for
			// it: a generic stated map outranked by a resolved implicit
			// struct is no evidence for the next implicit body (review of
			// #829).
			if existing.BodyType != resp.BodyType && !sameRenderedBody(existing.Schema, resp.Schema) {
				if kept == existing {
					statedAfter = wasStated
				} else {
					statedAfter = statesSlot
				}
			}
		}
		stated[slot] = statedAfter
		// Whichever fragment the slot kept, the arms that produced BOTH are
		// still facts about it: two branches reaching one status is a response
		// both of them send, and dropping the loser's sites would attribute it
		// to only one (see ResponseInfo.EntrySites).
		//
		// Not when one side is a tentative declaration a body displaced or
		// outranked: the declaration documented nothing, so its arm sends no
		// part of this response. Merging its sites handed a body on one arm
		// the entry site of another, and a method-dispatch split then kept
		// GET's body on POST as a phantom 200 (issue #596).
		if kept := route.Response[slot]; kept != nil && existing != nil &&
			!existing.DeclarationOnly && !resp.DeclarationOnly {
			kept.EntrySites = appendUniqueSites(appendUniqueSites(nil, existing.EntrySites), resp.EntrySites)
		}
	}

	pending := map[string]bool{} // chain -> a bodyless status awaits its body
	pendingStatuses := map[string][]int{}
	// chain -> where that pending status was written. A body may only claim it
	// if the write DOMINATES the body: same file, written first, and inside no
	// region the body escaped. `if err != nil { WriteHeader(400); return }`
	// followed by the success body is the shape this rejects — source order
	// alone hands that body a 400 it can never carry (see control_flow.go).
	pendingAt := map[string]stmtPos{}
	// chain -> the bodies that have already claimed that pending status. A
	// second body claims it only when it cannot run alongside the first: arms
	// of one conditional are alternatives under a single status write, while
	// two bodies on the same path are two different responses and the later one
	// is not what that write was for (issue #391).
	claimedAt := map[string][]stmtPos{}
	// chain -> whether that pending status was resolved without leaving the
	// frame. A status traced in from a caller belongs to one invocation, and
	// the walk cannot tell invocations of a shared responder apart, so such a
	// status is claimed once as before.
	pendingInFrame := map[string]bool{}
	// chain -> its Content-Type header writes, in source order. The write
	// carries the header pattern's default status, but sends none: when the raw
	// bytes it describes go out under a status written after it
	// (`Header().Set(...)`, `WriteHeader(201)`, `Write(b)`), that 201 is the
	// declaration's status, and storing the declaration only at its default
	// left the bytes under the JSON default (review of #577).
	declared := map[string][]*fragment{}
	moved := map[*ResponseInfo]bool{}
	posOf := func(f *fragment) stmtPos {
		poll()
		return stmtPos{at: codePos{file: f.file, line: f.line, col: f.col}, inner: f.inner, caller: f.caller}
	}
	// chain -> its Content-Type declarations that take effect, in source
	// order, for the bodies of the frames it calls into (see
	// inheritedDeclaration). Built up front for the reason statusWrites is: a
	// helper written above its handler sends its body before the walk reaches
	// the handler's declaration.
	//
	// A declaration set after a status was WRITTEN on its chain takes no
	// effect. WriteHeader commits the response headers, so a Content-Type set
	// after one is never sent, and reading it would hand the pending status to
	// its default 200 (review of #577). Not a write that defers the headers —
	// gin's `c.Status` — where the declaration after it is still sent (review
	// of #652), and not one made on another writer, a recorder the handler
	// tries its answer on (issue #828). Same file only: dominance answers
	// permissively across files, and the fragments' file order is not execution
	// order.
	liveDecl := map[*fragment]bool{}
	liveDecls := map[string][]*fragment{}
	liveDeclAt := map[string][]codePos{}
	committedAt := map[string][]*fragment{} // chain -> its header-committing status writes
	isDetached := func(f *fragment) bool { return f.detached != nil && f.detached() }
	// function -> the Content-Type declarations its frames make, from every
	// copy of it the route reached (see frameFunc). Whether a function
	// declares ahead of a statement is a fact of its code, and one copy can
	// lose the declaration to the response-instance budget while keeping the
	// write after it: read off that copy's chain alone, gitea's plain-text
	// error helper inherited the atom feed type its caller set.
	//
	// Each position once: a shared helper is reached along thousands of paths
	// on a real service, and every one of them is a copy of the same few
	// statements.
	frameDecls := map[string][]stmtPos{}
	type frameDecl struct {
		fn string
		at stmtPos
	}
	frameDeclSeen := map[frameDecl]bool{}
	// The response header writes, and the status writes that put the headers
	// on the wire, in source order: a header set after one is never sent
	// (issue #363).
	var headerWrites, commits []*fragment
	for i := range frags {
		g := &frags[i]
		switch {
		case g.resp.HeaderWrite != nil:
			headerWrites = append(headerWrites, g)
		case g.resp.HeaderDeclaration:
			at := posOf(g)
			writes := committedAt[g.chain]
			for len(writes) > 0 && isDetached(writes[len(writes)-1]) {
				writes = writes[:len(writes)-1]
			}
			if len(writes) > 0 {
				if c := posOf(writes[len(writes)-1]); c.at.file == at.at.file && e.controlFlow().dominates(framePositions(c, at)) {
					continue // the headers are already on the wire
				}
			}
			liveDecl[g] = true
			fn := frameFunc(g.chain)
			if k := (frameDecl{fn, at}); !frameDeclSeen[k] {
				frameDeclSeen[k] = true
				frameDecls[fn] = append(frameDecls[fn], at)
			}
			liveDecls[g.chain] = append(liveDecls[g.chain], g)
			liveDeclAt[g.chain] = append(liveDeclAt[g.chain], at.at)
		case g.resp.DefersHeaders || informationalStatus(g.resp.StatusCode):
			// Neither puts the headers on the wire for good: a deferring
			// write leaves them to the first body, and a 103 sends the header
			// map as it stands and leaves it open for the final response.
		case g.resp.StatusCode >= 100 && g.resp.StatusCode < 600 && g.resp.BodyType == "":
			committedAt[g.chain] = append(committedAt[g.chain], g)
			commits = append(commits, g)
		case g.resp.StatusUnresolved && g.resp.BodyType == "":
			// A status we could not read still put the headers on the wire:
			// `WriteHeader(statusFor(r))` sends them as surely as
			// `WriteHeader(202)`, and a header set after it is never sent.
			commits = append(commits, g)
		case g.resp.BodyType != "" && !g.resp.DeclarationOnly:
			// A body write commits them too, under whatever status it goes out
			// with: after `w.Write(first)` a header set ahead of a second
			// Write is never sent, though that Write is a response it
			// precedes. Header commits only — the Content-Type gate above
			// reads declarations against status writes, and a body is
			// paired with the declaration it follows.
			commits = append(commits, g)
		}
	}
	// alwaysReaches reports whether a path that runs earlier always goes on to
	// run later, for the response on chain: later sits in no branch earlier's
	// path can skip, and every early exit written between them answers the
	// response itself. An exit that writes nothing a pattern sees — `if ok {
	// stream(w); return }` — sends what earlier declared under its own default
	// status, so a declaration overridden only past that exit is not
	// overridden, and its default slot is a real response (review of #645).
	// An exit holding a status or body on the chain, or reached through a
	// call from it — `if err != nil { http.Error(w, …); return }` — sends that
	// response, not the default one.
	//
	// Answers are memoized: header attachment (issue #363) asks it of the same
	// frame prefixes for every copy of a header write, and the exit scan walks
	// every write in the file.
	var exitWrites *writeIndex
	reaches := func(chain string, earlier, later codePos, post bool) bool {
		flow := e.controlFlow()
		if post {
			if !flow.postFollows(earlier, later) {
				return false
			}
		} else if !flow.alwaysFollows(earlier, later) {
			return false
		}
		exits := flow.exitsBetween(earlier, later)
		if len(exits) == 0 {
			return true
		}
		if exitWrites == nil {
			// Every point a response write runs through: its own statement,
			// the call that dispatched it, and the frames it was reached by.
			exitWrites = newWriteIndex()
			for i := range frags {
				g := &frags[i]
				// Setting a header answers nothing: an exit that only does
				// that still sends the response the path goes on to.
				if g.resp.HeaderDeclaration || g.resp.HeaderWrite != nil {
					continue
				}
				at := codePos{file: g.file, line: g.line, col: g.col}
				exitWrites.add(g.chain, at)
				exitWrites.add(g.chain, g.inner)
				for _, p := range g.sites {
					exitWrites.add(g.chain, p)
				}
			}
		}
		for _, exit := range exits {
			if !exitWrites.writesIn(earlier.file, chain, exit) {
				return false
			}
		}
		return true
	}
	type reachKey struct {
		chain          string
		earlier, later codePos
		post           bool
	}
	reached := map[reachKey]bool{}
	// post asks it of an earlier point that may sit in a branch later is past
	// (see blockIndex.postFollows).
	reachesVia := func(chain string, earlier, later codePos, post bool) bool {
		k := reachKey{chain, earlier, later, post}
		r, ok := reached[k]
		if !ok {
			r = reaches(chain, earlier, later, post)
			reached[k] = r
		}
		return r
	}
	alwaysReaches := func(chain string, earlier, later codePos) bool {
		return reachesVia(chain, earlier, later, false)
	}
	// inheritedDeclaration returns the Content-Type declaration the statement
	// f inherits from the frames that called into its own: the
	// handler sets the header, then calls the helper that writes the status or
	// body (issue #665). Read off the body's own chain only, the declaration
	// stayed at a 200 the handler never sends, and the helper's status went
	// out under the JSON default.
	//
	// Found as inheritedWrite finds a status — a declaration is a write of the
	// header — and only when the frame itself declares nothing that can run
	// before the statement: its own declaration, even one on a branch, is the
	// frame's say, and an outer one is not in effect past it. Read on every
	// copy of the frame's function (see frameDecls).
	//
	// always reports whether the statement runs whenever the declaration
	// does: the declaration always reaches the call in its frame, and every
	// frame below runs the call — or the statement — on every path in. Only
	// then does the declaration leave its own default-status slot.
	inheritedDeclaration := func(f *fragment) (d *fragment, always bool) {
		chain, at := f.chain, posOf(f)
		flow := e.controlFlow()
		for _, own := range frameDecls[frameFunc(chain)] {
			a, b := framePositions(own, at)
			if a.file == b.file && a.beforeOrAt(b) && !flow.exclusive(a, b) {
				return nil, false
			}
		}
		frame, i, callAt := inheritedWrite(flow, chain, liveDeclAt)
		if i < 0 {
			return nil, false
		}
		d = liveDecls[frame][i]
		if d.file != callAt.file || !alwaysReaches(frame, posOf(d).at, callAt) {
			return d, false
		}
		for _, step := range framesBelow(chain, frame, at.at) {
			entry := flow.declEntry(step.pos)
			if !entry.valid() || !alwaysReaches(step.chain, entry, step.pos) {
				return d, false
			}
		}
		return d, true
	}
	// inEffect returns the Content-Type declaration in effect where f writes
	// its body: the last one on its own chain that dominates it, else the one
	// it inherits from its callers. A declaration on one branch only, or on
	// another route's chain, is not what this body goes out under.
	//
	// always reports whether the body always follows the declaration, which
	// moves the declaration out of its own slot when the body adopts it.
	inEffect := func(f *fragment) (d *fragment, always bool) {
		bodyAt := posOf(f)
		decls := declared[f.chain]
		for i := len(decls) - 1; i >= 0; i-- {
			if d := decls[i]; e.controlFlow().dominates(framePositions(posOf(d), bodyAt)) {
				return d, d.file == f.file && alwaysReaches(f.chain, posOf(d).at, bodyAt.at)
			}
		}
		return inheritedDeclaration(f)
	}
	// declarationOf returns the Content-Type declaration that describes raw
	// bytes. nil when the bytes declare their own media type, when nothing
	// declares one, or when the declaration already sits in the bytes' slot,
	// where store pairs them. Bytes under a name's media type are the
	// exception: sharing a slot with a declaration does not show that it is in
	// effect where they are written.
	//
	// always reports, as inEffect does, whether the bytes always follow the
	// declaration.
	declarationOf := func(f *fragment) (d *fragment, always bool) {
		if !f.resp.RawBytes || f.resp.MediaTypeDeclared {
			return nil, false
		}
		d, always = inEffect(f)
		if d != nil && d.resp.StatusCode == f.resp.StatusCode && !d.resp.DeclarationOnly && !f.resp.mediaTypeByName {
			return nil, false
		}
		return d, always
	}
	// adoptedBy returns the declaration whose media type a serializer's body
	// goes out under (see ResponseInfo.MediaTypeFromHeader). json.Encoder
	// writes no Content-Type, so `Header().Set(…problem+json)`,
	// `WriteHeader(400)`, `Encode(p)` sends p as problem+json; filed under the
	// JSON default, the body sat beside the declaration's own binary
	// placeholder, or a 200 the handler never sends (issue #652).
	//
	// Not a tentative declaration: its media type is one a serializer
	// produces, and beside a body the body describes itself (issue #570). A
	// body with a fallback media type (DefaultIfUnset) is the exception: the
	// call keeps a header that is already set, so what the handler declared is
	// what it goes out under (issues #956, #968).
	adoptedBy := func(f *fragment) (d *fragment, always bool) {
		if !f.resp.MediaTypeFromHeader || f.resp.RawBytes || f.resp.HeaderDeclaration || bodyless(f.resp) {
			return nil, false
		}
		if d, always := inEffect(f); d != nil && (!d.resp.DeclarationOnly || f.resp.DefaultIfUnset) {
			return d, always
		}
		return nil, false
	}
	// writesBetween reports whether the chain commits the headers from a
	// position on, ahead of a later one.
	writesBetween := func(chain string, from, to codePos) bool {
		return slices.ContainsFunc(commits, func(c *fragment) bool {
			ca := posOf(c).at
			return c.chain == chain && c.file == from.file && !isDetached(c) &&
				from.beforeOrAt(ca) && ca != to && ca.beforeOrAt(to)
		})
	}
	// endsBetween reports whether the handler can end, by an exit or a write,
	// between from and the end of a conditional that lies ahead of to.
	endsBetween := func(chain string, from, to, end codePos) bool {
		return slices.ContainsFunc(e.controlFlow().exitsBetween(from, to), func(b metadata.Block) bool {
			return blockStart(from.file, b).beforeOrAt(end)
		}) || writesBetween(chain, from, end)
	}
	// leftBehind reports whether d goes out only by an end of the handler ahead
	// of a conditional that replaces it whichever way it goes: a status written
	// after that conditional is not one it is sent with.
	leftBehind := func(d *fragment, at codePos) bool {
		from := posOf(d).at
		var later []codePos
		for _, o := range liveDecls[d.chain] {
			if p := posOf(o).at; p != from && from.beforeOrAt(p) && p.beforeOrAt(at) && !e.controlFlow().dominates(p, at) {
				later = append(later, p)
			}
		}
		_, covered, required, exhaustive, broken, end, ok := e.controlFlow().branchArms(later, at)
		return ok && !broken && exhaustive && covered >= required && endsBetween(d.chain, from, at, end)
	}
	// branchDeclarations returns the declarations the arms of one conditional
	// leave in effect where f writes: `switch f { case "json": Set(…json) …
	// default: Set(…xml) }; w.Write(out)` sends one of them, and none of them
	// dominates the write (issue #1323). With them goes the declaration that
	// dominates the write, unless every way through the conditional replaces
	// it. sent are those that can go out nowhere but with this write, so their
	// own slot can be dropped. ok is false where the write has one declaration
	// or none, which is what inEffect answers.
	branchDeclarations := func(f *fragment) (out, sent []*fragment, ok bool) {
		flow := e.controlFlow()
		bodyAt := posOf(f)
		var reaching []*fragment
		var dominating *fragment
		decls := liveDecls[f.chain]
		seen := map[stmtPos]bool{}
		for i := len(decls) - 1; i >= 0; i-- {
			d := decls[i]
			at := posOf(d)
			a, b := framePositions(at, bodyAt)
			if d.file != f.file || seen[at] || !a.beforeOrAt(b) || flow.exclusive(a, b) {
				continue
			}
			seen[at] = true
			// A header set once something may have been sent is not sent.
			if slices.ContainsFunc(commits, func(c *fragment) bool {
				ca := posOf(c).at
				return c.chain == d.chain && c.file == d.file && !isDetached(c) && ca != at.at &&
					ca.beforeOrAt(at.at) && !flow.exclusive(ca, at.at)
			}) {
				return nil, nil, false
			}
			if flow.dominates(a, b) {
				dominating = d
				break
			}
			// Replaced by one that always follows it, or already sent by a
			// write in its own arm.
			if slices.ContainsFunc(decls[i+1:], func(o *fragment) bool {
				oa, ob := framePositions(posOf(o), bodyAt)
				// The earlier one may sit in an `if` the later one is past.
				return oa.beforeOrAt(ob) && !flow.exclusive(oa, ob) && reachesVia(f.chain, at.at, posOf(o).at, true)
			}) || slices.ContainsFunc(commits, func(c *fragment) bool {
				ca := posOf(c).at
				return c.chain == f.chain && c.file == d.file && !isDetached(c) && at.at.beforeOrAt(ca) &&
					ca != bodyAt.at && ca.beforeOrAt(bodyAt.at) &&
					flow.dominates(at.at, ca) && !flow.dominates(ca, bodyAt.at)
			}) {
				continue
			}
			reaching = append(reaching, d)
		}
		if len(reaching) == 0 {
			return nil, nil, false
		}
		// All of them must sit in arms of one conditional.
		at := make([]codePos, len(reaching))
		for i, d := range reaching {
			at[i] = posOf(d).at
		}
		arms, covered, required, exhaustive, broken, end, found := flow.branchArms(at, bodyAt.at)
		// Past a `break` nothing says whether an arm always replaces an
		// earlier type, so such a conditional is read as before.
		if !found || broken && dominating != nil || arms < 2 && dominating == nil {
			return nil, nil, false
		}
		slices.Reverse(reaching) // source order
		for _, d := range reaching {
			from := posOf(d).at
			if len(flow.exitsBetween(from, bodyAt.at)) == 0 {
				sent = append(sent, d)
			}
		}
		switch {
		case dominating == nil:
		case !exhaustive || covered < required:
			reaching = append([]*fragment{dominating}, reaching...)
		default:
			// Never sent, unless the handler can end with it still in place.
			from := posOf(dominating).at
			if !endsBetween(f.chain, from, bodyAt.at, end) {
				sent = append(sent, dominating)
			}
		}
		return reaching, sent, true
	}
	// adopted is the body f under the media type declaration d gives it.
	adopted := func(f, d *fragment) ResponseInfo {
		cp := *f.resp
		cp.ContentType = d.resp.ContentType
		switch {
		case d.resp.UnknownMediaType:
			// Sent under a media type nothing here can name: the status is
			// real and the body's shape under it is not claimed.
			cp.BodyType, cp.Schema = "", nil
		case cp.DefaultIfUnset && isJSONMediaType(cp.ContentType) && (cp.Schema == nil || cp.Schema.Ref == ""):
			// A text helper writing a JSON document: the string's Go type
			// is not the document's shape (see rawDocumentSchema). Keyed on
			// the declared type's syntax, not on the configured default: a
			// text/plain default must not turn a declared text/plain string
			// into an open schema.
			cp.Schema = rawDocumentSchema(f.resp)
		}
		return cp
	}
	// underDeclaration is the response that raw bytes make under declaration d.
	underDeclaration := func(f, d *fragment) ResponseInfo {
		cp := *d.resp
		cp.StatusCode = f.resp.StatusCode
		cp.EntrySites = f.resp.EntrySites
		if cp.UnknownMediaType {
			// Bytes sent under a media type nothing here can name: no
			// placeholder content under an empty key (see UnknownMediaType).
			cp.BodyType, cp.Schema = "", nil
		}
		// Beside raw bytes a tentative declaration IS the body's media type.
		cp.DeclarationOnly = false
		// Under the default media type the bytes are a document of that type
		// whose shape nothing traced (see store).
		if cp.HeaderDeclaration && sameMediaType(cp.ContentType, e.cfg.Defaults.ResponseContentType) {
			cp.Schema = rawDocumentSchema(f.resp)
		}
		return cp
	}
	// storeBody stores a body, with raw bytes already under the declaration that
	// describes them. Stored first and paired after, the bytes met whatever
	// other representation their status already held and composed with it as
	// an alternate under the JSON default, where the declaration could no
	// longer reach them: http.Error's text/plain and a helper's declared
	// text/plain bytes on one 404 documented application/json beside both
	// (issue #645).
	storeBody := func(f *fragment, statusStated bool) {
		sentAs[f] = f.resp.StatusCode
		// The arms of a conditional declared: the body goes out under each.
		adopts := f.resp.MediaTypeFromHeader && !f.resp.RawBytes && !f.resp.HeaderDeclaration && !bodyless(f.resp)
		if adopts || f.resp.RawBytes && !f.resp.MediaTypeDeclared {
			if decls, sent, ok := branchDeclarations(f); ok {
				var arms []*ResponseInfo
				for _, d := range decls {
					var cp ResponseInfo
					if adopts {
						cp = adopted(f, d)
					} else {
						cp = underDeclaration(f, d)
					}
					arms = append(arms, &cp)
				}
				// One response of several media types, stored once. A primary
				// that is a representation by itself, so that a later body of
				// another type composes with it.
				slices.SortStableFunc(arms, func(a, b *ResponseInfo) int {
					return cmp.Compare(btoi(!isRepresentation(a)), btoi(!isRepresentation(b)))
				})
				merged := arms[0]
				for _, next := range arms[1:] {
					merged = addAlternateMediaType(merged, next)
				}
				// A declaration parked in this status that the response names,
				// or that is never sent, is not kept beside it. One that goes
				// out with this write alone leaves the status it was parked at.
				var declared []string
				for _, d := range decls {
					declared = append(declared, d.resp.ContentType)
				}
				for _, d := range sent {
					declared = append(declared, d.resp.ContentType)
					if d.resp.StatusCode != f.resp.StatusCode {
						moved[d.resp] = true
					}
				}
				slot := strconv.Itoa(merged.StatusCode)
				// Only a slot that holds a declaration and nothing a body was
				// stored with: one with alternates may name what is sent.
				if cur := route.Response[slot]; cur != nil && cur.HeaderDeclaration && cur.BodyType == "" && len(cur.Alternates) == 0 &&
					slices.Contains(declared, cur.ContentType) {
					delete(route.Response, slot)
				}
				store(merged, statusStated)
				return
			}
		}
		if d, always := adoptedBy(f); d != nil {
			cp := adopted(f, d)
			store(&cp, statusStated)
			// The declaration leaves its own slot only when this body always
			// follows it. Adopted by an early exit — `c.Header(…text/csv…)`,
			// then `if err != nil { c.JSON(500, …); return }` ahead of the
			// stream — it still goes out under its default status on the path
			// that streams.
			if always {
				moved[d.resp] = true
			}
			return
		}
		d, always := declarationOf(f)
		if d == nil {
			if f.resp.mediaTypeByName {
				cp := *f.resp
				cp.RawBytes = false
				byName = append(byName, namedBytes{&cp, statusStated})
				return
			}
			store(f.resp, statusStated)
			return
		}
		cp := underDeclaration(f, d)
		store(&cp, statusStated)
		// Under the rule adoption follows: bytes written past an exit that
		// streams under the declaration's own status — `if ok { io.Copy(w,
		// src); return }` — still describe them, but leave that default-status
		// response as real as before.
		// A declaration of the bytes' own status stays where they are stored.
		if always && d.resp.StatusCode != f.resp.StatusCode {
			moved[d.resp] = true
		}
	}
	// retireOverridden takes out of their default slots the declarations on
	// chain ahead of decls[i] that it always overrides: a Content-Type set
	// twice is sent once, so the first is sent under no status at all. Not one
	// an exit between them sends first (see alwaysReaches).
	retireOverridden := func(chain string, decls []*fragment, i int) {
		d := decls[i]
		declAt := posOf(d).at
		for _, o := range decls[:i] {
			if !o.resp.DeclarationOnly && o.file == d.file &&
				alwaysReaches(chain, posOf(o).at, declAt) {
				moved[o.resp] = true
			}
		}
	}
	// A chain's Content-Type declarations are sent with the status written
	// after them. WriteHeader commits the headers, so a
	// declaration that this write always follows describes whatever goes out
	// under it — a template executed into the writer, a body no pattern sees —
	// and not the default status it was parked at. Raw bytes used to be the only
	// thing that moved a declaration, which left an HTML renderer's
	// `Header().Set(…text/html…)`, `WriteHeader(status)` documenting a 200 it
	// never sends once its bytes were attributed to its own frame (issue #645).
	//
	// Only a write that ALWAYS follows the declaration: one in a branch — `if
	// err != nil { WriteHeader(500); return }` before a streamed success body —
	// leaves the declaration's own status as reachable as before.
	//
	// Only the declaration IN EFFECT, found as declarationOf finds it: the last
	// one that dominates the write. A Content-Type set twice is sent once, and
	// moving every declaration on the chain documented the overridden media
	// type on a status that never carries it.
	//
	// The declarations it always overrides are sent under no status at all, so
	// they leave their default slots whether or not it moves: a tentative
	// text/plain over a text/html still means the page's media type never goes
	// out.
	//
	// Positions here are the frame's own, a dispatched call's statements all at
	// that call: the call declares and writes a status as one statement. A
	// renderer's `if Header().Get("Content-Type") == "" { Set(…) }` default
	// then goes with the status the call writes, as it does on every path that
	// set nothing before it; read statement by statement, a declaration under
	// a condition reaches no status at all.
	//
	// declarationSentWith finds that declaration, nil when none moves, and
	// retires the ones it overrides; commitDeclaration moves it.
	declarationSentWith := func(f *fragment) *fragment {
		statusAt := posOf(f).at
		decls := declared[f.chain]
		for i := len(decls) - 1; i >= 0; i-- {
			d := decls[i]
			declAt := posOf(d).at
			if !e.controlFlow().dominates(declAt, statusAt) {
				continue
			}
			retireOverridden(f.chain, decls, i)
			if d.resp.DeclarationOnly || d.resp.StatusCode == f.resp.StatusCode || d.file != f.file ||
				!alwaysReaches(f.chain, declAt, statusAt) || leftBehind(d, statusAt) {
				return nil
			}
			return d
		}
		// Nothing on the chain declares ahead of the write: a declaration a
		// caller set before calling in goes with it, under the same rule
		// (issue #665).
		//
		// Only a write that commits the headers. One that defers them —
		// chi's render.Status — leaves the Content-Type to the body that
		// follows: render.JSON sets its own, and a body that adopts the
		// declaration carries it there itself (see adoptedBy). Moved here, the
		// caller's text/csv sat beside render.JSON's application/json on a
		// status that only ever sends JSON.
		//
		// The declarations the inherited one overrides in its own frame retire
		// as they do on the write's own chain, whatever the write: they are
		// sent under no status either way.
		d, always := inheritedDeclaration(f)
		if d != nil {
			decls := liveDecls[d.chain]
			retireOverridden(d.chain, decls, slices.Index(decls, d))
		}
		if f.resp.DefersHeaders {
			return nil
		}
		if d != nil && always &&
			!d.resp.DeclarationOnly && d.resp.StatusCode != f.resp.StatusCode {
			return d
		}
		return nil
	}
	commitDeclaration := func(f, d *fragment) {
		if d == nil {
			return
		}
		cp := *d.resp
		cp.StatusCode = f.resp.StatusCode
		cp.StatusUnresolved = f.resp.StatusUnresolved
		cp.EntrySites = f.resp.EntrySites
		store(&cp, f.resp.StatusInFrame)
		moved[d.resp] = true
	}
	// chain -> its status writes in source order, resolved or not, for the
	// bodies of the frames it calls into (see inheritedWrite). Built up front:
	// fragments are visited in source order, and a helper written above its
	// handler sends its body before the walk reaches the handler's write.
	statusWrites := map[string][]*fragment{}
	statusWriteAt := map[string][]codePos{}
	for i := range frags {
		g := &frags[i]
		known := g.resp.StatusCode >= 100 && g.resp.StatusCode < 600
		isWrite := known && g.resp.BodyType == "" || !known && g.resp.StatusUnresolved
		if g.resp.HeaderDeclaration || !isWrite {
			continue
		}
		statusWrites[g.chain] = append(statusWrites[g.chain], g)
		statusWriteAt[g.chain] = append(statusWriteAt[g.chain], posOf(g).at)
	}
	// frame chain -> the bodies of that frame that claimed the status it
	// inherits, under the same rule as claimedAt: a second body of the frame
	// claims it only when it cannot run alongside the first. A status traced
	// in from a caller is claimed once across every frame inheriting it, as in
	// its own frame (inheritedOnce).
	inheritedClaims := map[string][]stmtPos{}
	inheritedOnce := map[*ResponseInfo]bool{}
	// status write -> the bodies of its own frame that claimed it, as claimedAt
	// records them. Kept per write rather than per chain because inheritance
	// runs after the walk, when claimedAt holds only the frame's last write: a
	// helper body that runs on the same path as one of these is a second
	// response, and does not claim the write again (#391).
	ownClaims := map[*ResponseInfo][]stmtPos{}
	// chain -> the status writes the walk has passed on it, resolved or not.
	// Any of them that can run before a body decides that body's status, so
	// none written above the frame is in effect for it.
	localWrites := map[string][]*fragment{}
	pendingWrites := map[string][]*ResponseInfo{}
	pendingCall := map[string]int{}
	// inherit pairs a body whose own frame wrote no status before it with the
	// status a caller wrote before calling in (issue #622). Unpaired, the body
	// took the implicit 200 — or, beside a second such body there, lost to it
	// — while the status it goes out under stayed bodyless.
	inherit := func(f *fragment) bool {
		frame, i, callAt := inheritedWrite(e.controlFlow(), f.chain, statusWriteAt)
		if i < 0 {
			return false
		}
		g := statusWrites[frame][i]
		if g.resp.StatusUnresolved {
			// A caller states a status we could not read: not the implicit
			// one either (see statusUnresolved).
			f.resp.ImplicitStatus = 0
			return false
		}
		bodyAt := posOf(f)
		inFrame := g.resp.StatusInFrame
		// The write's own frame claims first: the helper's body is weighed by
		// the call that opened its frame, as a statement of that frame.
		if own := ownClaims[g.resp]; len(own) > 0 &&
			(!inFrame || !e.exclusiveWithClaimants(own, stmtPos{at: callAt})) {
			return false
		}
		if inFrame {
			if claims := inheritedClaims[f.chain]; len(claims) > 0 && !e.exclusiveWithClaimants(claims, bodyAt) {
				return false
			}
			inheritedClaims[f.chain] = append(inheritedClaims[f.chain], bodyAt)
		} else {
			if inheritedOnce[g.resp] {
				return false
			}
			inheritedOnce[g.resp] = true
		}
		f.resp.StatusCode = g.resp.StatusCode
		storeBody(f, inFrame)
		for k := i - 1; k >= 0 && statusWrites[frame][k].call == g.call; k-- {
			peer := statusWrites[frame][k]
			if peer.resp.StatusUnresolved || peer.resp.StatusCode == g.resp.StatusCode {
				continue
			}
			cp := *f
			cpResp := *f.resp
			cpResp.StatusCode = peer.resp.StatusCode
			cp.resp = &cpResp
			storeBody(&cp, peer.resp.StatusInFrame)
		}
		return true
	}
	// localWriteReaches reports whether a status write on the body's own chain
	// can run before it. One that cannot — the arm of an early return, the
	// other branch — leaves the body to the status its callers wrote, as an
	// early-return arm's status does for a statement of the caller itself.
	localWriteReaches := func(f *fragment) bool {
		bodyAt := posOf(f)
		for _, w := range localWrites[f.chain] {
			if !e.controlFlow().exclusive(framePositions(posOf(w), bodyAt)) {
				return true
			}
		}
		return false
	}
	// unreadWriteReaches reports whether a status write on the body's own
	// chain whose value did not resolve can run before it. The handler states
	// a status there; we just could not read it. A body written after that is
	// emphatically NOT the framework's implicit status — the server sends
	// whatever that call set — so such a body keeps its undetermined status
	// rather than claiming 200 (issue #369, golden rule #7).
	//
	// Only a write that can run before the body: one on the arm of an early
	// return says nothing about the bodies past it. Read for the whole chain,
	// a cached branch's `WriteHeader(res.Status)` took the implicit 200 from
	// every other body of the handler, and the operation lost its success
	// response (issue #829).
	unreadWriteReaches := func(f *fragment) bool {
		bodyAt := posOf(f)
		for _, w := range localWrites[f.chain] {
			if w.resp.StatusUnresolved && !e.controlFlow().exclusive(framePositions(posOf(w), bodyAt)) {
				return true
			}
		}
		return false
	}
	// Unpaired and inheriting bodies by index into frags: inheritance runs
	// after the walk, so every claim of a write's own frame is in before any
	// helper body is weighed against it, however the two are laid out in the
	// file; the unpaired pass then sees them in source order as before.
	var unpairedAt, inheriting []int
	// The status writes whose value could not be read, each with the
	// declaration it sends.
	type unreadWrite struct {
		f, decl *fragment
	}
	var unreadWrites []unreadWrite
	for i := range frags {
		f := &frags[i]
		status, body := f.resp.StatusCode, f.resp.BodyType
		known := status >= 100 && status < 600
		// A body with no Go type — a file sender's bytes — is still a body when
		// its status is left for pairing to decide: it claims a status written
		// before it, or takes its implicit one. It used to match no case below
		// and vanish (review of #584). With a known status nothing changes: such
		// a fragment stays the status write it always was.
		hasBody := body != "" || (!known && f.resp.Schema != nil)
		if f.resp.HeaderDeclaration {
			if !liveDecl[f] {
				continue // the headers are already on the wire
			}
			declared[f.chain] = append(declared[f.chain], f)
		}
		switch {
		case f.resp.HeaderWrite != nil:
			// A header is sent with a response and is none: attached once the
			// responses are known, below.
		case f.resp.HeaderDeclaration && f.resp.DeclarationOnly:
			// A tentative declaration describes only raw bytes written on its
			// own chain, so it is recorded above and paired by storeBody
			// when they are stored. Parked in its default slot it paired with
			// whatever else landed there: a shared error responder's
			// `application/json; charset=utf-8` took over another arm's 200
			// (issue #596).
		case f.resp.HeaderDeclaration:
			// A declaration sends no status (see HeaderDeclaration), so it is
			// not one a later body can claim. Standing in as a pending 200, it
			// handed that 200 to the error body of a shared responder —
			// `Header().Set(...)`, `WriteHeader(err.Code)`, `Encode(err)` —
			// wherever the code did not resolve (issue #596).
			store(f.resp, false)
			sentAs[f] = f.resp.StatusCode
		case known && body == "":
			store(f.resp, f.resp.StatusInFrame)
			sentAs[f] = status
			sameCall := pending[f.chain] && pendingCall[f.chain] == f.call
			pending[f.chain] = true
			pendingCall[f.chain] = f.call
			if sameCall {
				pendingWrites[f.chain] = append(pendingWrites[f.chain], f.resp)
				pendingStatuses[f.chain] = append(pendingStatuses[f.chain], status)
			} else {
				pendingWrites[f.chain] = []*ResponseInfo{f.resp}
				pendingStatuses[f.chain] = []int{status}
				// A new status starts a fresh conversation: the bodies that claimed
				// the PREVIOUS one are not claimants of this one, and leaving them
				// here would make the next body prove itself exclusive with a
				// status it has nothing to do with.
				delete(claimedAt, f.chain)
			}
			localWrites[f.chain] = append(localWrites[f.chain], f)
			pendingAt[f.chain] = posOf(f)
			pendingInFrame[f.chain] = f.resp.StatusInFrame
			commitDeclaration(f, declarationSentWith(f))
		case known:
			storeBody(f, f.resp.StatusInFrame)
		case f.resp.StatusUnresolved:
			// A status write whose value did not resolve. It disqualifies the
			// bodies it can run before from the implicit status (see
			// unreadWriteReaches). Whether one of them documents it is known
			// only once every body is placed, so it is weighed after the walk
			// (see unreadWrites).
			localWrites[f.chain] = append(localWrites[f.chain], f)
			unreadWrites = append(unreadWrites, unreadWrite{f, declarationSentWith(f)})
		case hasBody:
			if unreadWriteReaches(f) {
				f.resp.ImplicitStatus = 0
			}
			bodyAt := posOf(f)
			claimable := len(claimedAt[f.chain]) == 0 ||
				(pendingInFrame[f.chain] && e.exclusiveWithClaimants(claimedAt[f.chain], bodyAt))
			if pending[f.chain] && claimable && e.controlFlow().dominates(framePositions(pendingAt[f.chain], bodyAt)) {
				// The status is NOT consumed by the body that claims it: a
				// write that dominates two bodies is carried by both, and
				// `WriteHeader(201)` above an if/else sends 201 down either
				// branch (issue #391). Only a later status write on this chain
				// supersedes it, by overwriting the pending entries above.
				//
				// Consuming it was load-bearing before dominance existed — it
				// was the only thing stopping a status from leaking onto every
				// later body in the function, including bodies in branches it
				// could never reach. The dominance test does that job now.
				statuses := pendingStatuses[f.chain]
				claimedAt[f.chain] = append(claimedAt[f.chain], bodyAt)
				for _, w := range pendingWrites[f.chain] {
					ownClaims[w] = append(ownClaims[w], bodyAt)
				}
				if len(statuses) == 1 {
					f.resp.StatusCode = statuses[0]
					storeBody(f, pendingInFrame[f.chain])
				} else {
					for _, st := range statuses {
						cp := *f
						cpResp := *f.resp
						cpResp.StatusCode = st
						cp.resp = &cpResp
						storeBody(&cp, pendingInFrame[f.chain])
					}
					sentAs[f] = statuses[len(statuses)-1]
				}
			} else if localWriteReaches(f) {
				// A status the frame wrote itself decides, even one this body
				// could not claim: an outer write is not in effect past it.
				unpairedAt = append(unpairedAt, i)
			} else {
				inheriting = append(inheriting, i)
			}
		}
	}
	for _, i := range inheriting {
		if !inherit(&frags[i]) {
			unpairedAt = append(unpairedAt, i)
		}
	}
	sort.Ints(unpairedAt)
	unpaired := make([]*fragment, 0, len(unpairedAt))
	for _, i := range unpairedAt {
		unpaired = append(unpaired, &frags[i])
	}

	// Unpaired bodies become undetermined-status ("default") candidates —
	// but only from the SHALLOWEST call depth present, measured as call-graph
	// distance from the route's handler to the statement's enclosing
	// function (tree-shape independent: both trackers share the metadata).
	// Response writes live in the handler or its immediate response helpers,
	// while deeper unknown bodies are almost always outbound payloads (an
	// Encode inside an HTTP client several calls down) that merely resemble
	// responses.
	unknown := 0
	if len(unpaired) > 0 {
		depths := e.handlerCallDepths(route)
		depthOf := func(f *fragment) int {
			if d, ok := depths[f.depthCaller]; ok {
				return d
			}
			return 1 << 20 // unreachable from the handler: deepest possible
		}
		minDepth := -1
		for _, f := range unpaired {
			if d := depthOf(f); minDepth < 0 || d < minDepth {
				minDepth = d
			}
		}
		for _, f := range unpaired {
			if depthOf(f) != minDepth {
				continue
			}
			// No status write claimed this body, so the framework's implicit
			// status is what the server actually sends (issue #369). Only a body
			// whose pattern named no status carries one; the rest stay
			// undetermined.
			if f.resp.ImplicitStatus > 0 {
				f.resp.StatusCode = f.resp.ImplicitStatus
				storeBody(f, false)
				continue
			}
			unknown++
			f.resp.StatusCode = -unknown
			storeBody(f, false)
		}
	}

	// The status writes whose value could not be read. The handler answers
	// there, and a write nothing else documents used to be forgotten: a proxy —
	// `WriteHeader(resp.StatusCode)`, `io.Copy(w, resp.Body)` — beside a 502
	// branch read as an operation that can only fail (issue #828).
	if len(unreadWrites) > 0 {
		// The shallowest response the handler documents, in frames entered from
		// it. A write deeper than it adds nothing: it is the inside of a
		// responder already documented where the handler calls it, or an error
		// path a whole service shares, and either would put an empty `default`
		// on operations that document their statuses.
		//
		// Unpaired bodies follow the same idea against each other; a write is
		// measured against every response, since what it would add is a claim
		// beside them. Frames rather than call-graph distance: that is unknown
		// for a handler registered through a wrapper, and reads every write as
		// equally deep.
		ownDepth := -1
		for i := range frags {
			g := &frags[i]
			if _, stored := sentAs[g]; !stored || g.resp.HeaderDeclaration {
				continue
			}
			// One sent to a recorder is no response of the handler's.
			if d := frameDepth(g.depthChain); (ownDepth < 0 || d < ownDepth) && !isDetached(g) {
				ownDepth = d
			}
		}
		commitsOn := map[string][]*fragment{}
		for _, c := range commits {
			commitsOn[c.chain] = append(commitsOn[c.chain], c)
		}
		for _, u := range unreadWrites {
			f, at := u.f, posOf(u.f)
			if f.resp.bodyUnread {
				continue
			}
			// A declaration this write sends goes with it at any depth: it adds
			// no response, it takes one off the 200 the handler never sends.
			if u.decl == nil && ownDepth >= 0 && frameDepth(f.chain) > ownDepth {
				continue
			}
			// The same statement, reached on this frame along another path
			// that did trace its status: a renderer behind an interface is
			// walked once per way in, and one copy's caller can be out of
			// sight. The status is known.
			if slices.ContainsFunc(statusWrites[f.chain], func(g *fragment) bool {
				return !g.resp.StatusUnresolved && posOf(g) == at
			}) {
				continue
			}
			if slices.ContainsFunc(commitsOn[f.chain], func(c *fragment) bool {
				x, y := framePositions(posOf(c), at)
				return x != y && x.file == y.file && e.controlFlow().dominates(x, y) &&
					!isDetached(c) // one sent to a recorder is no response
			}) {
				continue // a response already went out: the server ignores it
			}
			if isDetached(f) {
				continue
			}
			// What runs after the write, in its own frame or in one it calls
			// into, may already document it.
			documented, replaced := false, false
			for i := range frags {
				g := &frags[i]
				status, stored := sentAs[g]
				if !stored || g == f || g.resp.HeaderDeclaration || !isFrameOf(f.chain, g.chain) {
					continue
				}
				x, y := framePositions(at, posOf(g))
				if g.chain != f.chain {
					// A pattern matched on a helper's own call sits where the
					// frame below it was entered: that frame runs under it.
					x, y = at.at, pointIn(g.chain, f.chain, posOf(g).at)
				}
				if x.file != y.file {
					// Nothing orders the two: a middleware's response reaches
					// the route through the router, not through this frame.
					continue
				}
				if status < 0 {
					// An undetermined body it can run into. Not another such
					// write: each is stored here, and all are one `default`.
					documented = !bodyless(g.resp) && x.beforeOrAt(y) && !e.controlFlow().exclusive(x, y)
				} else {
					// A write that only records the status is replaced by a
					// later one it always goes on to: gin's `c.Status(code)`,
					// then `c.JSON(200, v)`, sends the 200.
					replaced = f.resp.DefersHeaders && x != y && alwaysReaches(f.chain, x, y)
				}
				// What a recorder is sent neither documents nor replaces it. Asked
				// last: it can walk the frames above.
				if (documented || replaced) && isDetached(g) {
					documented, replaced = false, false
				}
				if documented {
					// The slot's own response: storing can replace the fragment's.
					if body := route.Response[strconv.Itoa(status)]; body != nil {
						body.underUnread = true
					}
				}
				if documented || replaced {
					break
				}
			}
			if replaced {
				continue
			}
			if documented {
				// The body is stored under its own media type. The declaration
				// went out with it, and under no status of its own.
				if u.decl != nil {
					moved[u.decl.resp] = true
				}
				continue
			}
			unknown++
			for route.Response[strconv.Itoa(-unknown)] != nil {
				unknown++
			}
			f.resp.StatusCode = -unknown
			store(f.resp, false)
			sentAs[f] = f.resp.StatusCode
			commitDeclaration(f, u.decl)
		}
	}

	// A declaration that went with its bytes, or with the status written after
	// it, to another status leaves its default-status slot behind. When nothing
	// but such declarations landed there, the handler never sends that status.
	// Counted rather than required to be alone: one renderer reached from two
	// call sites parks two copies of its declaration in the same slot (issue
	// #645). Counted rather than read off the slot's survivor, too: two
	// different declarations parked there — one overriding the other —
	// compose into a fresh response that is itself no declaration.
	movedStored := map[string]int{}
	for decl := range moved {
		if !decl.DeclarationOnly {
			movedStored[fmt.Sprintf("%d", decl.StatusCode)]++
		}
	}
	for slot, n := range movedStored {
		if !preset[slot] && storedAt[slot] == n {
			delete(route.Response, slot)
		}
	}

	// A tentative declaration nothing paired with documents nothing: the body
	// it announced is a serializer's that did not resolve, and unresolved is
	// the honest answer (see ResponseInfo.DeclarationOnly).
	for slot, resp := range route.Response {
		if resp != nil && resp.DeclarationOnly {
			delete(route.Response, slot)
		}
	}

	// Raw bytes nothing declared a media type for. Only now is that known:
	// a declaration anywhere on the chain displaces them during pairing.
	for _, resp := range route.Response {
		if resp != nil && resp.RawBytes && !resp.MediaTypeDeclared {
			documentUndeclaredRawBytes(resp)
		}
	}
	for _, n := range byName {
		cur := route.Response[strconv.Itoa(n.resp.StatusCode)]
		if cur == nil || bodyless(cur) || cur.ContentType == n.resp.ContentType && len(cur.Alternates) == 0 {
			store(n.resp, n.stated)
			continue
		}
		merged := addAlternateMediaType(cur, n.resp)
		merged.EntrySites = appendUniqueSites(appendUniqueSites(nil, cur.EntrySites), n.resp.EntrySites)
		route.Response[strconv.Itoa(n.resp.StatusCode)] = merged
	}

	if len(headerWrites) == 0 {
		return
	}
	// The responses a header can go with, each with the slot it was stored in,
	// and the writes that put the headers on the wire. Copies that share a chain
	// and a position are one point (see headerOrder).
	order := newHeaderOrder(e.controlFlow(), reachesVia)
	type pointKey struct {
		chain string
		at    stmtPos
	}
	type target struct {
		pointKey
		status int
	}
	seenTarget := map[target]bool{}
	var slots []string
	for i := range frags {
		g := &frags[i]
		status, ok := sentAs[g]
		if !ok || (g.resp.HeaderDeclaration && moved[g.resp]) {
			continue
		}
		t := target{pointKey{g.chain, posOf(g)}, status}
		if seenTarget[t] {
			continue
		}
		seenTarget[t] = true
		slot := strconv.Itoa(status)
		if !slices.Contains(slots, slot) {
			slots = append(slots, slot)
		}
		order.addResponse(order.point(g.chain, t.at), slot, g.resp.DefersHeaders)
	}
	// One that went to another writer closes nothing. One copy that cannot tell
	// is enough to take it for the response's.
	commitCopies := map[pointKey][]*fragment{}
	for _, c := range commits {
		k := pointKey{c.chain, posOf(c)}
		if len(commitCopies[k]) == 0 {
			order.addCommit(order.point(c.chain, k.at), func() bool {
				return !slices.ContainsFunc(commitCopies[k], func(f *fragment) bool { return !isDetached(f) })
			})
		}
		commitCopies[k] = append(commitCopies[k], c)
	}
	// A header goes with every response it always precedes: set ahead of an
	// if/else that writes 400 or 201 it is sent with both, and set on the arm
	// that writes 429 it is sent with that one only. It never makes a response
	// of its own — a handler that only sets a header sends whatever it sends
	// without it — and one set after the status went out is never sent.
	//
	// A response that defers the headers (fiber's, sent when the handler
	// returns) also takes a header that always follows it: `c.JSON(v);
	// c.Set("X-After", "1"); return nil` sends X-After.
	//
	// The cheap question goes first: a write that changes no slot (the
	// header is already there with its value) asks nothing of control flow,
	// and only one that would change a slot is asked whether it is sent at
	// all — after a commit, or to a header map that is not the response's.
	owned := map[string]bool{}
	type headerAt struct {
		pointKey
		name, example string
	}
	seenHeader := map[headerAt]bool{}
	for _, hf := range headerWrites {
		write := *hf.resp.HeaderWrite
		k := headerAt{pointKey{hf.chain, posOf(hf)}, write.Name, write.Example}
		if seenHeader[k] {
			continue // another copy of the same write
		}
		seenHeader[k] = true
		detached := write.detached
		write.detached = nil
		write.origins = []headerSetAt{{pointIn(hf.chain, "", k.at.at), write.Example}}
		key := textproto.CanonicalMIMEHeaderKey(write.Name)
		// The slots this write would change.
		open := slices.DeleteFunc(slices.Clone(slots), func(slot string) bool {
			resp := route.Response[slot]
			return resp == nil || slices.Contains(resp.Headers[key].origins, write.origins[0])
		})
		if len(open) == 0 {
			continue
		}
		h := order.point(hf.chain, k.at)
		goesWith := map[string]bool{}
		order.slotsOf(h, goesWith)
		open = slices.DeleteFunc(open, func(slot string) bool { return !goesWith[slot] })
		if len(open) == 0 || order.dead(h) || detached != nil && detached() {
			continue
		}
		for _, slot := range open {
			// The slot's response may be shared with another route's
			// (preset slots), so it is copied before it is changed.
			resp := route.Response[slot]
			if !owned[slot] {
				cp := *resp
				cp.Headers = maps.Clone(resp.Headers)
				resp = &cp
				route.Response[slot] = resp
				owned[slot] = true
			}
			addResponseHeader(resp, key, write)
		}
	}
}

// addResponseHeader records a header write on the response it is sent with.
// Writes that agree keep their example; writes that set different values keep
// none, since no one value is what the client sees. Every write is kept with
// its handler statement and value either way (see originsExample).
func addResponseHeader(resp *ResponseInfo, key string, write ResponseHeaderWrite) {
	if resp.Headers == nil {
		resp.Headers = map[string]ResponseHeaderWrite{}
	}
	have, ok := resp.Headers[key]
	if !ok {
		resp.Headers[key] = write
		return
	}
	for _, o := range write.origins {
		if !slices.Contains(have.origins, o) {
			// Full slice expression: a cloned Headers map shares the
			// backing array, and appending in place would write into the
			// other copy's.
			have.origins = append(have.origins[:len(have.origins):len(have.origins)], o)
		}
	}
	have.Example = originsExample(have.origins)
	resp.Headers[key] = have
}

// mergeHeaders gives resp every header the sides set, in place of its own: an
// example survives only where the writes agree. Into a fresh map, since a
// response's may be shared with the side it was copied from.
func mergeHeaders(resp *ResponseInfo, sides ...*ResponseInfo) {
	resp.Headers = nil
	for _, side := range sides {
		for _, key := range sortedKeys(side.Headers) {
			addResponseHeader(resp, key, side.Headers[key])
		}
	}
}

// informationalStatus reports whether a status write is an interim 1xx
// response. net/http sends one with the header map as it stands and leaves
// the map open for the final response; 101 is the exception, since the
// connection then speaks another protocol.
func informationalStatus(code int) bool {
	return code >= 100 && code < 200 && code != http.StatusSwitchingProtocols
}

// isFrameOf reports whether frame is chain itself or a frame it was entered
// through. The handler's own frame, "", is a frame of every chain.
//
// It is asked per fragment pair during pairing, so it compares in place: a
// `frame+chainSep` prefix built per call was most of the allocation on a real
// service.
func isFrameOf(frame, chain string) bool {
	if frame == "" || chain == frame {
		return true
	}
	return len(chain) > len(frame) && strings.HasPrefix(chain, frame) &&
		strings.HasPrefix(chain[len(frame):], chainSep)
}

// frameDepth returns how many calls deep a frame is, from the handler's own
// frame at 0.
func frameDepth(chain string) int {
	if chain == "" {
		return 0
	}
	return strings.Count(chain, chainSep) + 1
}

// commonFrame returns the innermost frame both chains were entered through.
func commonFrame(a, b string) string {
	if isFrameOf(a, b) {
		return a
	}
	if isFrameOf(b, a) {
		return b
	}
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	if cut := strings.LastIndex(a[:n], chainSep); cut >= 0 {
		return a[:cut]
	}
	return ""
}

// pointIn returns where, in frame, a statement at at on chain runs: at itself
// when chain is that frame, else the call frame makes to enter the rest of
// chain. frame must be a frame of chain (see isFrameOf).
func pointIn(chain, frame string, at codePos) codePos {
	if chain == frame {
		return at
	}
	rest := chain[len(frame):]
	if frame != "" {
		rest = strings.TrimPrefix(rest, chainSep)
	}
	call, _, _ := strings.Cut(rest, chainSep)
	file, line, col := positionOfInstanceID(call)
	return codePos{file: file, line: line, col: col}
}

// documentUndeclaredRawBytes documents bytes written verbatim under no declared
// media type as what the server actually sends.
//
// They used to keep the byte slice's own schema — `type: string, format: byte`
// under the default media type. That is how a SERIALIZER renders a []byte
// value (json.Marshal base64-encodes it), and it never describes bytes written
// as-is: a generated client base64-decoded `w.Write([]byte("OK"))`, which
// net/http sends as text/plain (issue #596).
//
// When the server's media type is known the bytes are documented under it. When
// it is not — net/http sniffing bytes the analysis cannot see — the default
// media type stays, because untraced bytes are often a JSON document a
// serializer produced out of sight (cached, pre-marshaled), and calling those
// binary would stop a client parsing them. But their shape is unknown, so the
// schema says so rather than claiming a base64 string (golden rule #7).
func documentUndeclaredRawBytes(resp *ResponseInfo) {
	resp.RawBytes = false
	resp.BodyType = ""
	if len(resp.Alternates) == 0 {
		// Alternates record every representation's type for component
		// collection; a lone raw write has none to keep.
		resp.OneOfTypes = nil
	}
	if resp.RawMediaType != "" {
		resp.ContentType = resp.RawMediaType
		resp.Schema = &Schema{Type: "string", Format: "binary"}
		return
	}
	resp.Schema = rawDocumentSchema(resp)
}

// rawDocumentSchema is the schema of raw bytes documented as a document of the
// default media type: the bytes' own schema when their type says something —
// json.RawMessage is "arbitrary JSON" — and the empty schema for a bare string
// or byte slice. Either can hold a whole document (issues #596 and #904).
// A $ref is not kept: the response carrying it no longer names the type, so
// nothing would register the component it points at.
func rawDocumentSchema(raw *ResponseInfo) *Schema {
	s := raw.Schema
	if s == nil || s.Ref != "" {
		return &Schema{}
	}
	// DeepEqual matches only a bare string so metadata such as a description survives.
	if s.Type == "string" && (s.Format == "byte" || reflect.DeepEqual(s, &Schema{Type: "string"})) {
		return &Schema{}
	}
	return s
}

// appendUniqueSites appends the sites not already present, so a slot's site set
// stays a set however many fragments merged into it.
func appendUniqueSites(dst []codePos, src []codePos) []codePos {
	for _, s := range src {
		found := false
		for _, d := range dst {
			if d == s {
				found = true
				break
			}
		}
		if !found {
			dst = append(dst, s)
		}
	}
	return dst
}

// handlerCallDepths returns the call-graph distance (in hops) from the
// route's handler function to every function reachable from it, via a BFS
// over meta.Callers. Used to rank undetermined-status response fragments by
// how close to the handler they were written.
func (e *Extractor) handlerCallDepths(route *RouteInfo) map[string]int {
	if route.HandlerVariable {
		return map[string]int{}
	}
	if cached, ok := e.callDepthsByFn[route.Function]; ok {
		return cached
	}
	meta := route.Metadata
	if meta == nil {
		meta = e.tree.GetMetadata()
	}
	depths := map[string]int{}
	if meta == nil || route.Function == "" {
		return depths
	}
	start := route.Function
	depths[start] = 0
	queue := []string{start}
	for len(queue) > 0 {
		e.run.Check()
		cur := queue[0]
		queue = queue[1:]
		next := depths[cur] + 1
		for _, edge := range meta.Callers[cur] {
			callee := edge.Callee.BaseID()
			if _, ok := depths[callee]; ok {
				continue
			}
			depths[callee] = next
			queue = append(queue, callee)
		}
	}
	if e.callDepthsByFn == nil {
		e.callDepthsByFn = map[string]map[string]int{}
	}
	e.callDepthsByFn[route.Function] = depths
	return depths
}

// extractResponsesMatched runs the first matching response matcher on a
// previously-collected candidate node.
func (e *Extractor) extractResponsesMatched(node TrackerNodeInterface, route *RouteInfo) []*ResponseInfo {
	if idx := e.responseMatcherIndex(node); idx >= 0 {
		// The match is memoized per edge; whether the call that entered this
		// one is the write already is this node's own.
		if p, ok := e.responseMatchers[idx].GetPattern().(ResponsePattern); ok && (writtenByCaller(e.contextProvider, &p, node) ||
			p.DestFromAnyArg && e.namedByStatus(idx, node.GetEdge())) {
			return nil
		}
		return e.responseMatchers[idx].ExtractResponse(node, route)
	}
	return nil
}

// stmtPos is where a response statement runs in the frame pairing reads it in:
// at, in the frame's own function, and — for a statement a dispatched call runs
// (see dispatchedFrom) — inner, its own position in the function it is written
// in, caller. For any other statement inner is at.
type stmtPos struct {
	at, inner codePos
	caller    string
}

// framePositions returns the positions two statements of one frame are
// compared by. Every statement one dispatched call runs sits at that call, so
// at alone made them one point: a status written in one branch of the
// implementation dominated a Content-Type set, or bytes written, past it,
// and the bytes claimed the branch's 204 (review of #645). Those statements
// are ordered by where they are written. Against any other statement — the
// frame's own, or another implementer's of the same call — the call's
// position is still the one that answers.
func framePositions(a, b stmtPos) (codePos, codePos) {
	if a.at == b.at && a.caller == b.caller {
		return a.inner, b.inner
	}
	return a.at, b.at
}

// inheritedWrite returns the write a frame inherits from the frames that called
// into it: a status the handler writes before calling the helper that sends the
// body (issue #622). writes holds each frame's writes in source order, keyed by
// frame chain as pairing keys them. It answers the frame holding the write in
// effect and its index there, or -1 when none reaches chain, with the call in
// that frame the chain goes on through: a body of the frame below is weighed
// against the frame's own bodies at that call.
//
// A write in frame P is in effect for everything the call opening P's child
// frame runs when it dominates that call — the same rule as for a statement of
// P itself, with the call standing for its callee's whole body. Walking outward,
// the nearest frame with a write ahead of its call decides: a write the call
// cannot have passed (the arm of an early return, the other branch) is skipped,
// and one it may or may not have passed — `if bad { WriteHeader(400) }` — leaves
// the status undetermined rather than letting an outer write through (golden
// rule #7). So does a write the index cannot place in the call's declaration:
// dominance answers permissively across functions.
//
// Derived per fragment at pairing time from the chain itself; nothing is
// carried through the walk.
func inheritedWrite(flow *blockIndex, chain string, writes map[string][]codePos) (string, int, codePos) {
	for end := len(chain); end > 0; {
		frame, call := "", chain[:end]
		cut := strings.LastIndex(call, chainSep)
		if cut >= 0 {
			frame, call = chain[:cut], chain[cut+len(chainSep):end]
		}
		file, line, col := positionOfInstanceID(call)
		callAt := codePos{file: file, line: line, col: col}
		ws := writes[frame]
		for i := len(ws) - 1; i >= 0; i-- {
			w := ws[i]
			if !flow.sameDecl(w, callAt) {
				return frame, -1, callAt
			}
			if callAt.beforeOrAt(w) || flow.exclusive(w, callAt) {
				continue // written after the call, or on a path that never reaches it
			}
			if flow.dominates(w, callAt) {
				return frame, i, callAt
			}
			return frame, -1, callAt
		}
		if cut < 0 {
			break
		}
		end = cut
	}
	return "", -1, codePos{}
}

// chainPos is a point a response write on chain runs through.
type chainPos struct {
	chain string
	pos   codePos
}

// frameFunc returns the function whose body a frame chain's statements run
// in: the callee of its last call, "" for the handler's own frame. Every copy
// of one function's frame, whichever path reached it, answers the same.
func frameFunc(chain string) string {
	if i := strings.LastIndex(chain, chainSep); i >= 0 {
		chain = chain[i+len(chainSep):]
	}
	return metadata.StripToBase(chain)
}

// framesBelow returns the frames chain enters below frame, outermost first,
// each with the point it goes on through: the call opening the next frame, and
// at — a statement of chain's own frame — for the last. frame must be chain
// itself or a frame it was entered through; nil when it is chain.
//
// It is how a fact inherited from an outer frame (see inheritedWrite) is
// followed back down: whether the statement that inherits it runs on every
// path into each of those frames.
func framesBelow(chain, frame string, at codePos) []chainPos {
	if len(frame) >= len(chain) {
		return nil
	}
	// Every frame is a prefix of chain, so each is sliced off it in place: a
	// frame composed call by call reallocated the whole prefix per step.
	start := len(frame)
	if frame != "" {
		start += len(chainSep)
	}
	steps := make([]chainPos, 0, strings.Count(chain[start:], chainSep)+1)
	for {
		end := strings.Index(chain[start:], chainSep)
		if end < 0 {
			return append(steps, chainPos{chain: chain, pos: at})
		}
		end += start
		start = end + len(chainSep)
		call := chain[start:]
		if i := strings.Index(call, chainSep); i >= 0 {
			call = call[:i]
		}
		file, line, col := positionOfInstanceID(call)
		steps = append(steps, chainPos{chain: chain[:end], pos: codePos{file: file, line: line, col: col}})
	}
}

// writeIndex holds the points response writes run through, by file and position,
// each with the chains it is reached on. A shared responder is reached on
// thousands of chains, and scanning every one of them for each early exit is
// quadratic (issue #1079).
type writeIndex struct {
	byFile map[string][]*writePoint
	at     map[codePos]*writePoint
}

type writePoint struct {
	pos    codePos
	chains []string
	sorted bool
}

func newWriteIndex() *writeIndex {
	return &writeIndex{byFile: map[string][]*writePoint{}, at: map[codePos]*writePoint{}}
}

func (x *writeIndex) add(chain string, pos codePos) {
	p := x.at[pos]
	if p == nil {
		p = &writePoint{pos: pos}
		x.at[pos] = p
		x.byFile[pos.file] = append(x.byFile[pos.file], p)
	}
	p.chains = append(p.chains, chain)
	p.sorted = false
}

// writesIn reports whether a response on chain, or in a frame entered from it,
// runs through the region: an exit that answers the response itself.
func (x *writeIndex) writesIn(file, chain string, region metadata.Block) bool {
	for _, p := range x.byFile[file] {
		if !blockContains(region, p.pos) {
			continue
		}
		if !p.sorted {
			slices.Sort(p.chains)
			p.chains = slices.Compact(p.chains)
			p.sorted = true
		}
		// chainSep sorts below every byte of a call, so the chains entered from
		// chain come right after it, ahead of any that only share its text.
		i, _ := slices.BinarySearch(p.chains, chain)
		if i < len(p.chains) && isFrameOf(chain, p.chains[i]) {
			return true
		}
	}
	return false
}

// calleePosition parses "file:line:col" out of the node's callee position,
// for source-order sorting of response fragments.
func calleePosition(n TrackerNodeInterface) (string, int, int) {
	edge := n.GetEdge()
	if edge == nil {
		return "", 0, 0
	}
	return positionOfInstanceID(edge.Callee.ID())
}

// positionOfInstanceID parses the "file:line:col" call-site position out of a
// call's instance ID ("pkg.Func@file:line:col"). Instance IDs are what the
// extraction chain is made of, so this is also how a frame the walk passed
// through is located.
func positionOfInstanceID(id string) (string, int, int) {
	pos := id
	at := strings.LastIndexByte(pos, '@')
	if at < 0 {
		return pos, 0, 0
	}
	pos = pos[at+1:]
	lastColon := strings.LastIndexByte(pos, ':')
	if lastColon < 0 {
		return pos, 0, 0
	}
	col, _ := strconv.Atoi(pos[lastColon+1:])
	rest := pos[:lastColon]
	midColon := strings.LastIndexByte(rest, ':')
	if midColon < 0 {
		return rest, 0, col
	}
	line, _ := strconv.Atoi(rest[midColon+1:])
	return rest[:midColon], line, col
}

// preferRequestInfo keeps every distinct media type. Within one media type
// a concrete schema beats a generic one and the last equally specific bind wins.
func preferRequestInfo(cur, next *RequestInfo) *RequestInfo {
	if cur == nil {
		return next
	}
	if next == nil {
		return cur
	}
	if cur.ContentType == "" || next.ContentType == "" {
		if requestIsConcrete(cur) && !requestIsConcrete(next) {
			return cur
		}
		return next
	}
	binds := slices.Concat(cur.requestBinds(), next.requestBinds())
	// Preserve first-seen media order while selecting each schema independently.
	var order []string
	winners := make(map[string]*RequestInfo)
	for _, b := range binds {
		if prev := winners[b.ContentType]; prev == nil {
			order = append(order, b.ContentType)
		} else if requestIsConcrete(prev) && !requestIsConcrete(b) {
			continue
		}
		winners[b.ContentType] = b
	}
	merged := *winners[order[0]]
	merged.binds = binds
	if len(order) == 1 {
		return &merged
	}
	merged.Alternates = make(map[string]*Schema, len(order)-1)
	merged.OneOfTypes = nil
	for _, ct := range order {
		b := winners[ct]
		if ct != merged.ContentType {
			merged.Alternates[ct] = b.Schema
		}
		if len(b.OneOfTypes) > 0 {
			merged.OneOfTypes = appendUniqueStrings(merged.OneOfTypes, b.OneOfTypes...)
		} else if b.BodyType != "" {
			merged.OneOfTypes = appendUniqueStrings(merged.OneOfTypes, b.BodyType)
		}
	}
	return &merged
}

func (r *RequestInfo) requestBinds() []*RequestInfo {
	if r == nil {
		return nil
	}
	if len(r.binds) > 0 {
		return r.binds
	}
	return []*RequestInfo{r}
}

// requestIsConcrete reports whether a request body carries a resolved type
// rather than a generic `object` fallback.
func requestIsConcrete(r *RequestInfo) bool {
	if r == nil || r.Schema == nil {
		return false
	}
	s := r.Schema
	// A composed body (anyOf/oneOf) is as resolved as its members. Without
	// these two, a composition is judged unresolved and the next store for that
	// status discards it for whichever single body arrived last.
	return s.Ref != "" || len(s.Properties) > 0 || len(s.AllOf) > 0 ||
		len(s.AnyOf) > 0 || len(s.OneOf) > 0 || s.Items != nil
}

// declaredOverRawBytes returns the response a status keeps when one fragment
// DECLARES the media type and the other writes raw bytes: the declaration, in
// place of the byte slice. nil when the pair is not that shape.
//
// A raw write carries a Go type — `[]byte` — and nothing else, so it used to be
// the "informative" fragment and win the slot outright, with the JSON default
// for a media type. `w.Header().Set("Content-Type", "application/pdf")`
// followed by `w.Write(pdf)` was documented as `application/json` with
// `format: byte` — a base64 string a generated client decodes as JSON, for a
// body that is a PDF (issue #544). The bytes add nothing the declaration does
// not already say: that a body exists, and that it is bytes.
func declaredOverRawBytes(a, b *ResponseInfo) *ResponseInfo {
	switch {
	case a.MediaTypeDeclared && b.RawBytes:
		return a
	case b.MediaTypeDeclared && a.RawBytes:
		return b
	}
	return nil
}

// exclusiveWithClaimants reports whether a body may claim a status that earlier
// bodies already claimed: only when it cannot run alongside any of them.
//
// The first claimant always may. After that, a body on the same path is a
// different response — and letting it in is how a 200 ended up documenting an
// error type on a large real project, because such a body would otherwise be
// weighed by call depth in the unpaired pass.
//
// Both orders are asked: exclusive finds an early-return arm only around its
// first position, and a claimant need not be the earlier of the two. A helper
// body inherits after the walk, weighed at its call, so `if bad { writeErr(w);
// return }` sits ABOVE the frame's own body that claimed first.
func (e *Extractor) exclusiveWithClaimants(claimed []stmtPos, bodyAt stmtPos) bool {
	flow := e.controlFlow()
	for _, prior := range claimed {
		a, b := framePositions(prior, bodyAt)
		if !flow.exclusive(a, b) && !flow.exclusive(b, a) {
			return false
		}
	}
	return true
}

// alternativeBodies reports whether two responses for one status describe
// genuinely different payloads, which is the only case worth composing.
//
// Both must be CONCRETE and must RENDER differently. Measured on a large real
// project, composing every collision instead produced 261 alternations of which
// the overwhelming majority said nothing — `anyOf: [string, string]` (two Go
// types that render identically), or `anyOf: [integer, string]` from writes
// whose type resolution differs by path rather than by branch. An alternation
// of noise is worse than picking one: it claims the endpoint can answer in
// shapes it never does (golden rule #7).
func alternativeBodies(cur, next *ResponseInfo) bool {
	if cur == nil || next == nil {
		return false
	}
	if cur.BodyType == next.BodyType {
		return false
	}
	if !responseIsConcrete(cur) || !responseIsConcrete(next) {
		return false
	}
	return !sameRenderedBody(cur.Schema, next.Schema)
}

// mergeResponseAlternatives composes the bodies a single status can carry into
// one `anyOf`, accumulating as later fragments arrive.
//
// anyOf rather than oneOf: the alternatives are not claimed to be mutually
// exclusive, only to be what this status may carry. A payload that happens to
// validate against two of them is still a valid response, which oneOf would
// call invalid.
//
// A member that constrains nothing is not added — an `anyOf` containing the
// empty schema matches anything, which says LESS than its other members
// (issue #395's rule, same reasoning as oneOfSchemaFor).
func mergeResponseAlternatives(cur, next *ResponseInfo) *ResponseInfo {
	if cur == nil {
		return next
	}
	if next == nil || next.Schema == nil || isEmptySchema(next.Schema) {
		return cur
	}
	if cur.Schema == nil || isEmptySchema(cur.Schema) {
		return next
	}

	members, types := alternativesOf(cur)
	for _, known := range types {
		if known == next.BodyType {
			// Already represented; nothing to add.
			return cur
		}
	}
	nextMembers, nextTypes := alternativesOf(next)
	members = append(members, nextMembers...)
	types = append(types, nextTypes...)

	merged := *cur
	merged.Schema = &Schema{AnyOf: members}
	// OneOfTypes is what component collection reads to register every type a
	// composed body can resolve to; it is not tied to the oneOf keyword.
	merged.OneOfTypes = types
	return &merged
}

// alternativesOf unpacks a response into the schemas and type names it already
// represents, so merging is accumulative rather than nested.
func alternativesOf(r *ResponseInfo) ([]*Schema, []string) {
	if len(r.Schema.AnyOf) > 0 && len(r.OneOfTypes) == len(r.Schema.AnyOf) {
		return append([]*Schema{}, r.Schema.AnyOf...), append([]string{}, r.OneOfTypes...)
	}
	return []*Schema{r.Schema}, []string{r.BodyType}
}

// preferResponseInfo deterministically picks between two responses competing
// for the same status slot — used for the "default" collapse, where several
// unresolved-status bodies land together. A concrete schema (named-type $ref,
// object with properties, allOf, or array) beats a generic {type: object};
// beyond that a stable BodyType comparison keeps runs in agreement regardless
// of visitation order.
//
// There is deliberately NO error-vs-success preference. It used to be decided by
// looking for the letters "error" in the type name, which is wrong in both
// directions: it misses the error DTOs that do not spell it (RFC 7807
// ProblemDetails, Failure, Fault, Rejection) and claims ordinary domain types
// that do (ErrorBudgetReport, ErrorRateReport — and, as a substring, MirrorConfig
// and TerrorAlert). Losing here means being dropped from the spec entirely, so
// that guess silently replaced a handler's real response with another (issue
// #287, golden rule #9).
//
// Nothing honest was available to replace it with. Every competitor at this point
// has an unresolved status by construction — the mapper collapses onto "default"
// only when StatusCode < 0 — so the status a body was written with, which is the
// fact that would actually answer the question, is precisely what is missing.
// Measured before removing it: this line is reached 10,347 times across three
// large real projects and the two competitors have the SAME BodyType every single
// time, so the name test decided nothing on any measured code. It was a trap
// waiting for the first project whose handler writes two differently-named
// bodies, not a working heuristic.
//
// Two fragments of one Go type differ in one way the pick must not lose: one
// may be written from a variable that can be nil (nullableBody) and the other
// not, and the status then sends either. The one kept admits null if either
// did.
func preferResponseInfo(cur, next *ResponseInfo) *ResponseInfo {
	kept := pickResponseInfo(cur, next)
	if cur == nil || next == nil || cur.BodyType != next.BodyType || kept.Schema == nil {
		return kept
	}
	dropped := next
	if kept == next {
		dropped = cur
	}
	if !schemaAdmitsNull(dropped.Schema) || schemaAdmitsNull(kept.Schema) {
		return kept
	}
	// The null is one representation's: a JSON body's says nothing about the XML
	// one, whose encoder never writes it (issue #947).
	if baseMediaType(kept.ContentType) != baseMediaType(dropped.ContentType) {
		return kept
	}
	widened := *kept
	widened.Schema = admitNull(kept.Schema)
	return &widened
}

// schemaAdmitsNull reports whether a top-level schema is a union with null,
// as admitNull builds one.
func schemaAdmitsNull(s *Schema) bool {
	if s == nil {
		return false
	}
	for _, alt := range s.AnyOf {
		if alt != nil && alt.Type == "null" {
			return true
		}
	}
	return false
}

// pickResponseInfo is preferResponseInfo's choice of one fragment.
func pickResponseInfo(cur, next *ResponseInfo) *ResponseInfo {
	if cur == nil {
		return next
	}
	if next == nil {
		return cur
	}
	// An unread status write with no body says nothing a body does not.
	if cur.StatusUnresolved && bodyless(cur) {
		return next
	}
	if next.StatusUnresolved && bodyless(next) {
		return cur
	}
	curConcrete, nextConcrete := responseIsConcrete(cur), responseIsConcrete(next)
	if nextConcrete != curConcrete {
		if nextConcrete {
			return next
		}
		return cur
	}
	if next.BodyType < cur.BodyType {
		return next
	}
	return cur
}

// responseIsConcrete reports whether a response carries a resolved type rather
// than a generic `object` fallback.
func responseIsConcrete(r *ResponseInfo) bool {
	if r == nil || r.Schema == nil {
		return false
	}
	s := r.Schema
	// A composed body (anyOf/oneOf) is as resolved as its members. Without
	// these two, a composition is judged unresolved and the next store for that
	// status discards it for whichever single body arrived last.
	return s.Ref != "" || len(s.Properties) > 0 || len(s.AllOf) > 0 ||
		len(s.AnyOf) > 0 || len(s.OneOf) > 0 || s.Items != nil
}

// extractRequestFromNode extracts request information from a node
func (e *Extractor) extractRequestFromNode(node TrackerNodeInterface, route *RouteInfo) *RequestInfo {
	if node == nil || node.GetEdge() == nil {
		return nil
	}
	edge := node.GetEdge()
	idx, ok := e.reqMatcherByEdge[edge]
	if !ok {
		idx = -1
		for i, matcher := range e.requestMatchers {
			if matcher.MatchNode(node) {
				idx = int16(i)
				break
			}
		}
		if e.reqMatcherByEdge == nil {
			e.reqMatcherByEdge = map[*metadata.CallGraphEdge]int16{}
		}
		e.reqMatcherByEdge[edge] = idx
	}
	if idx < 0 {
		return nil
	}
	return e.requestMatchers[idx].ExtractRequest(node, route)
}

// appendDistinctParams appends each parameter of add that have does not
// already hold in identical form.
//
// The route walk meets the same accessor read once per path that reaches it —
// every copy of a helper the tree materialises reads `ctx.FormString("q")`
// again — and each read builds its own Parameter with its own Schema, so a
// route on a large service accumulated dozens of identical copies of every
// parameter. They were held until the mapper dropped them (deduplicateParameters
// keeps the first of a name and location), which on a real service was tens of
// megabytes of live heap at the run's peak (issue #742).
//
// Only an IDENTICAL copy is dropped, never merely a same-named one: the first
// occurrence already stands for it in every later step — deduplication keeps
// the first, and a later copy can displace it only by being declared where the
// first is not, which an identical copy is not — while two reads that differ
// (a typed and an untyped one, a required and an optional one) are both still
// handed on for the mapper to decide between.
func appendDistinctParams(have, add []Parameter) []Parameter {
	for _, p := range add {
		if !containsParam(have, p) {
			have = append(have, p)
		}
	}
	return have
}

// containsParam reports whether params holds a parameter identical to p. The
// name and location are compared first, so the deep comparison runs only on a
// real candidate.
func containsParam(params []Parameter, p Parameter) bool {
	for i := range params {
		if params[i].Name == p.Name && params[i].In == p.In && reflect.DeepEqual(params[i], p) {
			return true
		}
	}
	return false
}

// extractParamsFromNode extracts parameter information from a node. Most
// patterns yield at most one parameter (returned as a single-element slice),
// but map-key patterns (gorilla/mux's `Vars(r)["id"]`) can yield several,
// one per indexed key that matches a path placeholder.
func (e *Extractor) extractParamsFromNode(node TrackerNodeInterface, route *RouteInfo) []Parameter {
	if node == nil || node.GetEdge() == nil {
		return nil
	}
	edge := node.GetEdge()
	idx, ok := e.paramMatcherByEdge[edge]
	if !ok {
		idx = -1
		for i, matcher := range e.paramMatchers {
			if matcher.MatchNode(node) {
				idx = int16(i)
				break
			}
		}
		if e.paramMatcherByEdge == nil {
			e.paramMatcherByEdge = map[*metadata.CallGraphEdge]int16{}
		}
		e.paramMatcherByEdge[edge] = idx
	}
	if idx < 0 {
		return nil
	}
	{
		matcher := e.paramMatchers[idx]
		// Map-key accessors (mux.Vars) carry the parameter name as a map key,
		// not a call argument, so nothing is extracted from the node itself.
		// Their path params are added once per route in completeMapKeyPathParams,
		// which handles direct, inline, and helper-wrapped access uniformly via
		// call-graph reachability.
		if impl, ok := matcher.(*ParamPatternMatcherImpl); ok && impl.pattern.NameFromMapKey {
			return nil
		}
		// A whole-struct binding names its parameters by field tags, so one
		// call yields as many as the struct declares (issue #355).
		if impl, ok := matcher.(*ParamPatternMatcherImpl); ok && len(impl.pattern.StructBindings) > 0 {
			return impl.ExtractStructParams(node, route)
		}
		if param := matcher.ExtractParam(node, route); param != nil {
			return []Parameter{*param}
		}
		return nil
	}
}

// completeMapKeyPathParams adds path parameters for frameworks whose path-var
// accessor returns a map indexed by name — the gorilla/mux idiom
// `mux.Vars(r)["id"]`. The name is a map key, not a call argument, so it can't
// be pulled from the accessor call; instead, if the route's handler reaches the
// accessor anywhere in its call graph (directly, inline, or through a helper
// like `id := readParam(r, "id")`), the handler reads request path variables,
// and every `{placeholder}` in the route path is a genuine path parameter.
//
// Names come from the path template (authoritative for path params), which is
// robust to every access form — assignment, blank `_ =`, inline call arg, or a
// dynamic key inside a helper — none of which are uniformly recoverable from the
// metadata. Routes whose handler never reaches the accessor are left untouched,
// so their placeholders still fall through to ensureAllPathParams and keep the
// "present in path but not found in the code" warning, matching the other
// frameworks.
func (e *Extractor) completeMapKeyPathParams(route *RouteInfo) {
	if route == nil || route.Metadata == nil {
		return
	}
	var accessor *ParamPattern
	for i := range e.cfg.Framework.ParamPatterns {
		if e.cfg.Framework.ParamPatterns[i].NameFromMapKey {
			accessor = &e.cfg.Framework.ParamPatterns[i]
			break
		}
	}
	if accessor == nil {
		return
	}

	placeholders := pathPlaceholders(route.Path)
	if len(placeholders) == 0 {
		return
	}
	covered := make(map[string]bool)
	for _, p := range route.Params {
		if p.In == "path" {
			covered[p.Name] = true
		}
	}
	missing := false
	for _, name := range placeholders {
		if !covered[name] {
			missing = true
			break
		}
	}
	if !missing {
		return
	}

	if !e.handlerReachesAccessor(route, *accessor) {
		return
	}

	constraints := pathParamConstraints(route.Path)
	parsedKeys := e.parsedAccessorKeys(route, *accessor)
	for _, name := range placeholders {
		if covered[name] {
			continue
		}
		param := Parameter{
			Name:     name,
			In:       accessor.ParamIn,
			Required: accessor.ParamIn == "path",
			Schema:   constraints[name].clone(),
		}
		applyParsedType(&param, parsedKeys[name])
		route.Params = append(route.Params, param)
	}
}

// PathParamMismatch records a handler reading a map-key path variable whose key
// has no matching `{placeholder}` in the route path — surfaced as a diagnostic.
type PathParamMismatch struct {
	Method  string // HTTP method
	Path    string // OpenAPI path (regex constraints stripped)
	Handler string // handler function (package-qualified)
	Key     string // key read in code, e.g. mux.Vars(r)["userId"]
}

// PathParamMismatches returns the map-key path-variable diagnostics gathered
// during extraction (keys read in code that no route placeholder declares).
func (e *Extractor) PathParamMismatches() []PathParamMismatch {
	return e.pathParamMismatches
}

// recordPathVarKeyMismatches recovers the literal keys the handler reads through
// the map-key accessor (mux.Vars) and records a diagnostic for any key that is
// not a `{placeholder}` in the route path. The recovery uses the assignment
// tracker: a variable assigned from the accessor (`vars := mux.Vars(r)`, tagged
// with CalleeFunc/CalleePkg on the assignment) is "accessor-derived", and any
// `accessorVar["key"]` or inline `mux.Vars(r)["key"]` index yields that key.
func (e *Extractor) recordPathVarKeyMismatches(route *RouteInfo) {
	if route == nil || route.Metadata == nil || route.Function == "" || route.HandlerVariable {
		return
	}
	accessor := e.mapKeyAccessor()
	if accessor == nil {
		return
	}
	keys := e.recoverAccessorKeys(route, *accessor)
	if len(keys) == 0 {
		return
	}
	placeholders := make(map[string]bool)
	for _, n := range pathPlaceholders(route.Path) {
		placeholders[n] = true
	}
	// Sorted iteration keeps the diagnostics list deterministic.
	names := make([]string, 0, len(keys))
	for k := range keys {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, key := range names {
		if placeholders[key] {
			continue
		}
		openAPIPath, _ := convertPathToOpenAPI(joinPaths(route.MountPath, route.Path))
		dedup := route.Method + " " + openAPIPath + " " + key
		if e.pathParamMismatchSet == nil {
			e.pathParamMismatchSet = make(map[string]struct{})
		}
		if _, ok := e.pathParamMismatchSet[dedup]; ok {
			continue
		}
		e.pathParamMismatchSet[dedup] = struct{}{}
		e.pathParamMismatches = append(e.pathParamMismatches, PathParamMismatch{
			Method:  route.Method,
			Path:    openAPIPath,
			Handler: route.Function,
			Key:     key,
		})
	}
}

// mapKeyAccessor returns the first configured NameFromMapKey param pattern, or
// nil when the framework has none (only gorilla/mux does by default).
func (e *Extractor) mapKeyAccessor() *ParamPattern {
	for i := range e.cfg.Framework.ParamPatterns {
		if e.cfg.Framework.ParamPatterns[i].NameFromMapKey {
			return &e.cfg.Framework.ParamPatterns[i]
		}
	}
	return nil
}

// recoverAccessorKeys returns the set of literal keys the route's handler reads
// through the map-key accessor (direct `vars["id"]` on an accessor-derived
// variable, or inline `mux.Vars(r)["id"]`). Dynamic keys and keys passed into
// helpers are not recovered — the diagnostic errs toward no false positives.
func (e *Extractor) recoverAccessorKeys(route *RouteInfo, accessor ParamPattern) map[string]struct{} {
	meta := route.Metadata
	bareFunc := route.Function
	if route.Package != "" {
		bareFunc = strings.TrimPrefix(route.Function, route.Package+".")
	}
	fn := findFunctionByName(meta, route.Package, bareFunc)
	if fn == nil {
		return nil
	}

	callRe, err1 := cachedRegex(accessor.CallRegex)
	recvRe, err2 := cachedRegex(accessor.RecvTypeRegex)
	if (accessor.CallRegex != "" && err1 != nil) || (accessor.RecvTypeRegex != "" && err2 != nil) {
		return nil
	}

	// Variables assigned directly from the accessor call (vars := mux.Vars(r)).
	accessorVars := make(map[string]bool)
	for name, asgns := range fn.AssignmentMap {
		for i := range asgns {
			a := &asgns[i]
			if (callRe == nil || callRe.MatchString(a.CalleeFunc)) &&
				(recvRe == nil || recvRe.MatchString(a.CalleePkg)) &&
				a.CalleeFunc != "" {
				accessorVars[name] = true
			}
		}
	}

	keys := make(map[string]struct{})
	for _, asgns := range fn.AssignmentMap {
		for i := range asgns {
			collectAccessorKeys(&asgns[i].Value, accessorVars, callRe, recvRe, keys)
		}
	}
	return keys
}

// collectAccessorKeys walks an expression tree, recording the literal key of any
// `X["key"]` index where X is an accessor-derived variable or an inline accessor
// call. Recurses so nested expressions (`"John " + vars["id"]`) are covered.
func collectAccessorKeys(arg *metadata.CallArgument, accessorVars map[string]bool, callRe, recvRe *regexp.Regexp, out map[string]struct{}) {
	if arg == nil {
		return
	}
	if arg.GetKind() == metadata.KindIndex && arg.Fun != nil && arg.Fun.GetKind() == metadata.KindLiteral && arg.X != nil {
		derived := false
		switch {
		case arg.X.GetKind() == metadata.KindIdent && accessorVars[arg.X.GetName()]:
			derived = true
		case isAccessorCall(arg.X, callRe, recvRe):
			derived = true
		}
		if derived {
			if key := strings.Trim(arg.Fun.GetValue(), "\"`"); key != "" {
				out[key] = struct{}{}
			}
		}
	}
	collectAccessorKeys(arg.X, accessorVars, callRe, recvRe, out)
	collectAccessorKeys(arg.Fun, accessorVars, callRe, recvRe, out)
	collectAccessorKeys(arg.Sel, accessorVars, callRe, recvRe, out)
	for i := range arg.Args {
		collectAccessorKeys(arg.Args[i], accessorVars, callRe, recvRe, out)
	}
}

// isAccessorCall reports whether a call-argument is a call to the accessor
// (e.g. `mux.Vars(r)`), matching the call name and receiver/package regexes.
func isAccessorCall(x *metadata.CallArgument, callRe, recvRe *regexp.Regexp) bool {
	if x == nil || x.GetKind() != metadata.KindCall || x.Fun == nil {
		return false
	}
	fun := x.Fun
	name := fun.GetName()
	pkg := fun.GetPkg()
	if fun.GetKind() == metadata.KindSelector && fun.Sel != nil {
		name = fun.Sel.GetName()
		if pkg == "" {
			pkg = fun.Sel.GetPkg()
		}
	}
	if callRe != nil && !callRe.MatchString(name) {
		return false
	}
	if recvRe != nil && !recvRe.MatchString(pkg) {
		return false
	}
	return true
}

// findFunctionByName locates a function by package and (bare) name, preferring
// the named package and falling back to any package declaring the name.
func findFunctionByName(meta *metadata.Metadata, pkg, name string) *metadata.Function {
	if meta == nil || name == "" {
		return nil
	}
	if fn := meta.FunctionInPackage(pkg, name); fn != nil {
		return fn
	}
	// Fallback: any package declaring the name, the first in sorted package
	// order so that a bare name declared by several packages resolves the same
	// way across runs. Both lookups are indexed (issue #322): this is a hot
	// path — one response-destination resolution asks it per candidate per
	// path — and scanning every file of every package per miss made it 15% of
	// a run on a 100-package service.
	return meta.FunctionAnywhere(name)
}

// callerAssignmentMap returns the variable→assignments map of the function or
// method that lexically contains a call edge's call site, preferring the map
// that actually records varName. A plain call resolves via its caller function.
// A call inside a returned closure (the handler-factory shape — a method
// returning func(w, r){…}) flattens into the tree with a FuncLit caller, but
// ast.Inspect records the closure's `err := NewX(…, status)` assignment on the
// *enclosing* declared function or method (via the edge's ParentFunction).
// Enclosing methods live in Type.Methods keyed by receiver, not in
// file.Functions, so functionAssignmentMap alone would miss them.
func callerAssignmentMap(impl *ContextProviderImpl, edge *metadata.CallGraphEdge, varName string) map[string][]metadata.Assignment {
	if am := functionAssignmentMap(impl, edge.Caller.Pkg, edge.Caller.RecvType, edge.Caller.Name, varName); am != nil {
		return am
	}
	// The caller may itself be a METHOD, which functionAssignmentMap leaves out:
	// methods are stored per-Type rather than in the file's function table. The
	// method scope was reached only through ParentFunction, i.e. only for a
	// closure declared inside one — so for a call written directly in a method
	// body, every variable assigned in that body was invisible, and each
	// resolver reading this lookup fell back to its "cannot tell" answer.
	//
	// `body, _ := io.ReadAll(r.Body)` followed by `json.Unmarshal(body, &v)` in
	// the same method is the shape that shows it (#513).
	if recv := impl.GetString(edge.Caller.RecvType); recv != "" {
		if am := methodAssignmentMap(impl.meta, impl.GetString(edge.Caller.Pkg), recv,
			impl.GetString(edge.Caller.Name), varName); am != nil {
			return am
		}
	}
	pf := edge.ParentFunction
	if pf == nil {
		return nil
	}
	if am := functionAssignmentMap(impl, pf.Pkg, pf.RecvType, pf.Name, varName); am != nil {
		return am
	}
	return methodAssignmentMap(impl.meta, impl.GetString(pf.Pkg), impl.GetString(pf.RecvType), impl.GetString(pf.Name), varName)
}

func functionAssignmentMap(impl *ContextProviderImpl, pkg, recv, name int, varName string) map[string][]metadata.Assignment {
	if impl.GetString(recv) != "" {
		return nil
	}
	fn := impl.meta.FunctionInPackage(impl.GetString(pkg), impl.GetString(name))
	if fn == nil || len(fn.AssignmentMap[varName]) == 0 {
		return nil
	}
	return fn.AssignmentMap
}

// assignmentsAt returns the assignments to the variable `name` visible at the
// given call site: the call edge's own AssignmentMap first, then the enclosing
// function's scope (via callerAssignmentMap) for a variable assigned in the
// handler body rather than at the edge.
//
// The two scopes agree on the assignment IN EFFECT at the call, which is what
// every caller here wants — but not on how many there are: for a variable
// reassigned in a branch, the edge map carries the effective one alone while the
// function scope carries them all. A consumer that needs to know a value is
// AMBIGUOUS therefore cannot use this (see pathVarAssignments, issue #431).
//
// This is the one canonical call-site assignment lookup (issue #182): the
// request-body / response-destination resolvers reach it via latestAssignment
// (latest RHS), and the constructor-field status resolvers consume the full
// Assignment (CalleeFunc / position) directly. Returns nil when there is none.
func assignmentsAt(cp ContextProvider, edge *metadata.CallGraphEdge, name string) []metadata.Assignment {
	if name == "" || edge == nil {
		return nil
	}
	if assigns := edge.AssignmentMap[name]; len(assigns) > 0 {
		return assigns
	}
	if impl, ok := cp.(*ContextProviderImpl); ok {
		if am := callerAssignmentMap(impl, edge, name); am != nil {
			return am[name]
		}
	}
	return nil
}

// latestAssignment returns the right-hand side of the most recent assignment to
// the variable `name` visible at the given call site (see assignmentsAt for the
// scope). Returns nil when there is no such assignment. Used by the request-body
// source resolver (src := r.Body) and the response-destination resolver
// (dst := w, lw := &loggingWriter{w}).
func latestAssignment(cp ContextProvider, edge *metadata.CallGraphEdge, name string) *metadata.CallArgument {
	assigns := assignmentsAt(cp, edge, name)
	if len(assigns) == 0 {
		return nil
	}
	rhs := assigns[len(assigns)-1].Value
	return &rhs
}

// methodAssignmentMap finds the AssignmentMap of the method (pkg, receiver,
// name) whose map records varName. Methods are stored per-Type; receiver and
// name are matched exactly (the same receiver string findParentFunction records
// on ParentFunction), so an enclosing method's closure assignments resolve.
func methodAssignmentMap(meta *metadata.Metadata, pkg, recv, name, varName string) map[string][]metadata.Assignment {
	if meta == nil || name == "" {
		return nil
	}
	for _, m := range meta.MethodsNamed(pkg, name) {
		if recv != "" && meta.StringPool.GetString(m.Receiver) != recv {
			continue
		}
		if len(m.AssignmentMap[varName]) > 0 {
			return m.AssignmentMap
		}
	}
	return nil
}

// findMethodByName resolves the method (pkg, receiver, name) in the per-Type
// methods table. Methods never appear in file.Functions (processFunctions skips
// any decl with a receiver), so findFunctionByName cannot see them — anything
// resolving a handler that may be a method needs this fallback. An empty recv
// matches on the method name alone; receivers are compared with a leading `*`
// trimmed so a pointer-receiver handler matches its value-typed record.
func findMethodByName(meta *metadata.Metadata, pkg, recv, name string) *metadata.Method {
	if meta == nil || name == "" {
		return nil
	}
	// The first in order: a receiver-less lookup can match in several files, and
	// in several types within one file.
	for _, m := range meta.MethodsNamed(pkg, name) {
		if recv == "" || strings.TrimPrefix(meta.StringPool.GetString(m.Receiver), "*") == strings.TrimPrefix(recv, "*") {
			return m
		}
	}
	return nil
}

// handlerReachesAccessor reports whether the route's handler transitively calls
// the map-key accessor described by pattern. Reachability is a precomputed
// summary (reachSet, one bottom-up pass over the SCC condensation) rather
// than a per-route bounded walk, so helper indirection resolves at any depth.
// Seeds are the handler function's call-graph base IDs (matched by name +
// package), so it works regardless of the exact key format.
func (e *Extractor) handlerReachesAccessor(route *RouteInfo, pattern ParamPattern) bool {
	meta := route.Metadata
	if meta == nil || route.Function == "" || route.HandlerVariable {
		return false
	}
	reach := e.accessorReach(meta, pattern)
	handler := handlerCallerName(route)
	for i := range meta.CallGraph {
		meta.Guard().Check()
		edge := &meta.CallGraph[i]
		if !callerIs(meta, edge, handler) {
			continue
		}
		if route.Package != "" && getString(meta, edge.Caller.Pkg) != route.Package {
			continue
		}
		if reach[edge.Caller.BaseID()] {
			return true
		}
	}
	return false
}

// accessorReach is the set of functions that transitively call the accessor.
func (e *Extractor) accessorReach(meta *metadata.Metadata, pattern ParamPattern) map[string]bool {
	return e.reachSet(meta, "accessor:"+pattern.CallRegex+"\x00"+pattern.RecvTypeRegex,
		func(edge *metadata.CallGraphEdge) bool {
			return edgeMatchesAccessor(meta, edge, pattern)
		})
}

// edgeMatchesAccessor reports whether a call edge's callee matches a param
// pattern's accessor identity (call-name regex + fully-qualified receiver/pkg
// regex), mirroring ParamPatternMatcherImpl.MatchNode.
func edgeMatchesAccessor(meta *metadata.Metadata, edge *metadata.CallGraphEdge, pattern ParamPattern) bool {
	callName := getString(meta, edge.Callee.Name)
	fq := qualifyOwner(getString(meta, edge.Callee.Pkg), getString(meta, edge.Callee.RecvType))
	if pattern.CallRegex != "" {
		if re, err := cachedRegex(pattern.CallRegex); err != nil || !re.MatchString(callName) {
			return false
		}
	}
	if pattern.RecvTypeRegex != "" {
		if re, err := cachedRegex(pattern.RecvTypeRegex); err != nil || !re.MatchString(fq) {
			return false
		}
	}
	return true
}

// pathPlaceholders returns the placeholder names in a route path, in order of
// appearance. It handles both plain `{name}` and constrained `{name:pattern}`
// (mux/chi) placeholders.
func pathPlaceholders(path string) []string {
	var names []string
	forEachPathParam(path, func(name, _ string) {
		if name != "" {
			names = append(names, name)
		}
	})
	return names
}

// joinPaths joins two URL paths cleanly.
//
// An empty b means "the prefix itself" and returns a untouched: gin, echo and
// fiber all serve `g := r.Group("/users"); g.GET("", h)` at `/users`, and a
// route that carries no mount path of its own is joined through here with an
// empty b too. That is not the same as an explicit "/" — chi's
// `Route("/x", …){ r.Get("/", h) }` and gin's `g.GET("/", h)` really register
// `/x/` — so the empty case must be decided before b's slashes are trimmed
// (issue #609).
func joinPaths(a, b string) string {
	if b == "" {
		if a == "" {
			return "/"
		}
		return a
	}
	a = strings.TrimRight(a, "/")
	b = strings.TrimLeft(b, "/")
	if a == "" {
		return "/" + b
	}
	return a + "/" + b
}

// appendCatchAll ends a registration path in the named catch-all segment
// (RoutePattern.PathCatchAll), written the way gin writes one, `*name`, so
// convertCatchAll turns it into the `{name}` template parameter a literal
// catch-all becomes. The prefix's trailing slashes are dropped first: gin joins
// `Static("/assets/", dir)` to `/assets/*filepath`, not `/assets//*filepath`,
// and a root prefix ("" or "/") serves `/*name`.
func appendCatchAll(path, name string) string {
	return strings.TrimRight(path, "/") + "/*" + name
}

// resolveArgType turns a response-body argument into the Go type to map, and
// reports the concrete types behind it when it is an interface with more than
// one (the `oneOf` case, issue #201).
//
// Extracted so a value inside a map envelope resolves the SAME way as a value
// written on its own (issue #295). The steps are not interchangeable and each
// exists for a recorded reason — a literal has no type, a const ident renders as
// its value, a call carries its return type, an interface needs its origin
// traced — so a second copy of the sequence for envelope values would drift from
// this one the first time any of them is corrected.
//
// typeNode is the node whose scope the argument was resolved in, which is not
// necessarily the node being extracted: after a multi-hop parameter trace the
// scope-dependent lookups have to read the function the value actually came
// from.
func (r *ResponsePatternMatcherImpl) resolveArgType(arg *metadata.CallArgument, typeNode TrackerNodeInterface, route *RouteInfo) (string, []string) {
	var bodyType string
	var oneOfTypes []string
	// A parenthesised value is the value: `("bad path "+r.URL.Path)` carries
	// no type or rendering of its own, so every step below would see an empty
	// argument and document the status with no content (issue #661). Only the
	// argument's own parentheses go; a conversion keeps its shape.
	for arg.GetKind() == metadata.KindParen && arg.X != nil {
		arg = arg.X
	}
	if arg.GetKind() == metadata.KindTypeConversion && arg.Fun != nil {
		bodyType = r.contextProvider.GetArgumentInfo(arg.Fun)
	} else {
		bodyType = r.contextProvider.GetArgumentInfo(arg)
	}

	// Check if this is a literal value - if so, determine appropriate type
	if arg.GetKind() == metadata.KindLiteral {
		bodyType = literalArgType(arg)
	} else {
		// For ident arguments referring to a `const` declaration, the
		// context-provider rendering above returns the constant's
		// *value* (its literal contents — e.g. an embedded HTML
		// string), which then leaks into the schema as a $ref. Replace
		// it with the const's declared Go type when we can find it.
		if arg.GetKind() == metadata.KindIdent {
			if t := constIdentDeclaredType(arg, r.contextProvider); t != "" {
				bodyType = t
			}
		}

		// Call-expression body args (e.g. err.Error() in
		// http.Error(w, err.Error(), 400), or any helper(x) used
		// directly as a response payload) carry their *return* type on
		// the CallArgument — see metadata.handleCallExpr. Prefer it
		// over the stringified call, which would otherwise produce
		// an unresolvable name like "error.Error" or "pkg.Helper".
		resolvedConcrete := false
		if arg.GetKind() == metadata.KindBinary {
			// A binary expression's result type is recorded the same way
			// (metadata.handleBinaryExpr, issue #661): `"bad path "+r.URL.Path`
			// is a string, `a == b` a bool. Its rendering is source text, which
			// names no type at all.
			if t := arg.GetType(); t != "" {
				bodyType = t
			}
		}
		if arg.GetKind() == metadata.KindCall {
			if t := arg.GetType(); t != "" {
				bodyType = t
				// When the call's return type is an interface, trace the
				// callee's return value to the concrete type it actually
				// returns (`Encode(makeAnimal())` where
				// makeAnimal() Animal { return Dog{} } → Dog). Mark it
				// resolved so resolveTypeOrigin's GetResolvedType fast-path
				// (which would restore the interface) is skipped.
				if concrete := r.concreteFromCalleeReturn(arg, typeNode.GetEdge(), t); concrete != "" {
					bodyType = concrete
					resolvedConcrete = true
				}
			}
		}

		// Trace type origin for non-literal arguments
		if !resolvedConcrete {
			resolved := r.resolveTypeOrigin(arg, typeNode, bodyType)
			if resolved == bodyType {
				// Unchanged means the type did not narrow — when that is
				// because several concrete types are assigned, the body is
				// polymorphic and `oneOf` says so (issue #201).
				oneOfTypes = r.ambiguousConcreteSet(arg, typeNode, bodyType)
			}
			bodyType = resolved
		}

		// Apply dereferencing if needed
		if r.pattern.Deref && strings.HasPrefix(bodyType, "*") {
			bodyType = strings.TrimPrefix(bodyType, "*")
		}
	}

	// A TYPE PARAMETER is resolved from the instantiation this route registered
	// (issue #367). Last, because everything above may narrow the type first —
	// and applied even when nothing did, since the value written by a generic
	// adapter is a plain ident whose declared type is the parameter itself.
	if resolved, isParam := resolveTypeParam(bodyType, typeNode, r.metadata()); isParam {
		bodyType = resolved
		oneOfTypes = nil // the instantiation is the answer; there is no ambiguity to report
	}

	if instance, ok := receiverInstance(arg, typeNode, route); ok {
		bodyType, oneOfTypes = instance, nil
		if r.pattern.Deref {
			bodyType = strings.TrimPrefix(bodyType, "*")
		}
	}

	// Inferred generic instantiations arrive as the go/types string
	// (pkg.Envelope[pkg.Product]); fold them into the internal form so they
	// key to the same clean component as a written Envelope[Product].
	return normalizeGenericInstanceName(bodyType), oneOfTypes
}

// literalArgType is the Go type of a literal response body, read from its
// source token. The token has to be read before any rendering: rendering strips
// a string's quotes, after which `"123"` is indistinguishable from `123` and a
// JSON string would be documented as an integer. A rune literal is an int32,
// which JSON writes as a number. A numeric token is classified by Go's own
// literal syntax (base 0): `0x10`, `0o17`, `0b1` and `1_000` are integers,
// where decimal-only parsing would call the first a string and the last a
// float.
func literalArgType(arg *metadata.CallArgument) string {
	raw := arg.GetValue()
	switch {
	case strings.HasPrefix(raw, "\""), strings.HasPrefix(raw, "`"):
		return "string"
	case strings.HasPrefix(raw, "'"):
		return "int32"
	}
	if _, err := strconv.ParseInt(raw, 0, 64); err == nil {
		return "int"
	}
	if _, err := strconv.ParseUint(raw, 0, 64); err == nil {
		return "uint"
	}
	return determineLiteralType(raw)
}

// determineLiteralType determines the appropriate Go type for a literal value
func determineLiteralType(literalValue string) string {
	// Remove quotes if present
	cleanValue := strings.Trim(literalValue, "\"`")

	// Check for numeric literals
	if _, err := strconv.ParseInt(cleanValue, 10, 64); err == nil {
		return "int"
	}
	if _, err := strconv.ParseUint(cleanValue, 10, 64); err == nil {
		return "uint"
	}
	if _, err := strconv.ParseFloat(cleanValue, 64); err == nil {
		return "float64"
	}

	// Check for boolean literals
	if cleanValue == "true" || cleanValue == "false" {
		return "bool"
	}

	// Check for nil
	if cleanValue == "nil" {
		return "interface{}"
	}

	// Default to string for everything else
	return "string"
}

func preprocessingBodyType(bodyType string) string {
	if after, ok := strings.CutPrefix(bodyType, "[]"); ok && after != "" {
		bodyType = after
	}
	if after, ok := strings.CutPrefix(bodyType, "*"); ok && after != "" {
		bodyType = after
	}
	if after, ok := strings.CutPrefix(bodyType, "&"); ok && after != "" {
		bodyType = after
	}
	return bodyType
}

// ResponsePatternMatcherImpl implements ResponsePatternMatcher
type ResponsePatternMatcherImpl struct {
	*BasePatternMatcher
	pattern      ResponsePattern
	destResolver *responseDestResolver
}

// NewResponsePatternMatcher creates a new response pattern matcher
func NewResponsePatternMatcher(pattern ResponsePattern, cfg *APISpecConfig, contextProvider ContextProvider) *ResponsePatternMatcherImpl {
	return &ResponsePatternMatcherImpl{
		BasePatternMatcher: NewBasePatternMatcher(cfg, contextProvider),
		pattern:            pattern,
		destResolver:       newResponseDestResolver(cfg, contextProvider),
	}
}

// destination returns the encoder's write destination for the given node,
// resolved per-route through the call graph to its concrete value, plus the
// tracker edge in whose scope that value's provenance is read. For
// json.NewEncoder(x).Encode(v) the raw destination is the factory's first
// argument x; when x is a wrapper parameter (`func encodeTo(dst io.Writer, v)`)
// it is followed to the caller's actual argument at this route's call site, so
// the same helper resolves to the writer for `encodeTo(w, v)` and to a buffer
// for `encodeTo(&buf, v)`. Returns (nil, nil) when the pattern carries no
// receiver-based destination.
func (r *ResponsePatternMatcherImpl) destination(node TrackerNodeInterface) (*metadata.CallArgument, *metadata.CallGraphEdge) {
	if node == nil {
		return nil, nil
	}
	edge := node.GetEdge()
	if edge == nil || !r.pattern.DestFromReceiver {
		return nil, nil
	}
	dst := resolveReceiverSource(edge, r.destResolver.metadata())
	if dst == nil {
		return nil, edge
	}
	resolved, resolvedNode := resolveArgThroughParams(dst, node)
	dstEdge := edge
	if resolvedNode != nil && resolvedNode.GetEdge() != nil {
		dstEdge = resolvedNode.GetEdge()
	}
	return resolved, dstEdge
}

// MatchNode checks if a node matches the response pattern
func (r *ResponsePatternMatcherImpl) MatchNode(node TrackerNodeInterface) bool {
	if node == nil || node.GetEdge() == nil {
		return false
	}

	edge := node.GetEdge()

	// Where the call is MADE can be as decisive as what is called: an identical
	// registration in another package may not belong in this spec (issue #238).
	if !r.matchCallScope(edge, r.pattern.scope()) {
		return false
	}

	callName := r.contextProvider.GetString(edge.Callee.Name)

	// Check call regex
	if r.pattern.CallRegex != "" && !r.matchPattern(r.pattern.CallRegex, callName) {
		return false
	}

	// Check function name regex
	if r.pattern.FunctionNameRegex != "" {
		funcName := r.contextProvider.GetString(edge.Caller.Name)
		if !r.matchPattern(r.pattern.FunctionNameRegex, funcName) {
			return false
		}
	}

	// Check receiver type. Both the recorded receiver and the one the call
	// was written against are accepted — see recvForms (issue #260).
	if !matchesRecvType(r.contextProvider, &edge.Callee, r.pattern.RecvType, r.pattern.RecvTypeRegex) {
		// A project's own writer that forwards the status is the write itself;
		// the call it forwards to is left out in extractResponsesMatched (#657).
		return forwardsStatus(r.contextProvider, &r.pattern, &edge.Callee, 0)
	}
	return true
}

// GetPattern returns the response pattern
func (r *ResponsePatternMatcherImpl) GetPattern() interface{} {
	return r.pattern
}

// GetPriority returns the priority of this pattern
func (r *ResponsePatternMatcherImpl) GetPriority() int {
	priority := 0
	if r.pattern.CallRegex != "" {
		priority += 10
	}
	if r.pattern.FunctionNameRegex != "" {
		priority += 5
	}
	if r.pattern.RecvTypeRegex != "" || r.pattern.RecvType != "" {
		priority += 3
	}
	return priority
}

// takesHeaderMediaType reports whether a pattern's body goes out under the
// media type the response's Content-Type header holds when it is written: the
// call fixes no media type of its own — not by name, not from an argument —
// and does not write the header itself (see ResponseInfo.MediaTypeFromHeader).
func takesHeaderMediaType(p *ResponsePattern) bool {
	return !p.ContentTypeFromHeaderWrite && !p.ContentTypeFromArg &&
		(p.DefaultContentType == "" || p.DefaultContentTypeIfUnset) &&
		!p.SetsContentType && p.DeclaredContentType == ""
}

// headerDeclaration reads the media type a Content-Type header write declares
// on the response. ok is false when the call is not one: a header write that
// names another header, or a header that is not the response's. tentative marks
// a media type a serializer can produce, or one not readable from the source,
// for which declared is empty.
func (r *ResponsePatternMatcherImpl) headerDeclaration(node TrackerNodeInterface) (declared string, tentative, byName, ok bool) {
	// No writer provenance configured means RequireResponseDestination
	// could not run, and a header write is a shape that genuinely
	// occurs on an OUTBOUND request — the same confusion issues #513 and
	// #519 are about, pointed a third way. Unverifiable, so not claimed: a
	// framework whose ResponseContext declares no writer types documents no
	// streamed body until it does, rather than documenting one that might
	// be a client call (golden rule #7).
	if r.destResolver == nil || !r.destResolver.Enabled() {
		return "", false, false, false
	}
	declared, ok = r.contentTypeHeaderWrite(node.GetEdge())
	unknown := false
	if !ok {
		if unknown, byName = r.unknownContentTypeWrite(node.GetEdge()); !unknown {
			return "", false, false, false
		}
		// A declaration whose media type is not readable: tentative, so it
		// documents nothing on its own, and a body that adopts it says no media
		// type either (see ResponseInfo.UnknownMediaType).
	}
	// A header set on an outbound request, or on a map nothing sends, is
	// not this operation's response — and the generic destination gate cannot
	// place a header write at all (issue #543).
	if r.destResolver.HeaderWriteDetached(node) {
		return "", false, false, false
	}
	// A media type a serializer already describes is not necessarily a
	// stream. If a serializer wrote the body, that pattern documents it
	// properly; if its body did not resolve, unresolved is the honest
	// answer — calling a document a binary blob stops a generated client
	// parsing it, which is worse than saying nothing (golden rule #7).
	//
	// But nothing here knows whether a serializer ran. A handler serving
	// its embedded openapi.yaml declares application/yaml and writes the
	// bytes itself, and dropping the declaration left those bytes under
	// the JSON default (issue #570). So the declaration is kept as
	// tentative and pairing decides (see ResponseInfo.DeclarationOnly).
	//
	// The default media type is no exception. Undeclared raw bytes no
	// longer fall back to it — the server sniffs them (issue #596) — so a
	// declared `application/json` is what stops `w.Write([]byte("{…}"))`
	// being documented as the text/plain it would otherwise be sent as.
	return declared, unknown || r.serializerCovers(declared), byName, true
}

// ExtractResponse extracts response information from a matched node.
//
// Returns a slice to support conditional status codes (issue #39): when the
// status arg is a local variable reassigned across branches with different
// status codes, we emit one ResponseInfo per distinct status (all sharing
// the same body/schema). For the typical "one status per call" case, the
// slice has exactly one element — byte-identical to the previous
// single-response behaviour.
func (r *ResponsePatternMatcherImpl) ExtractResponse(node TrackerNodeInterface, route *RouteInfo) []*ResponseInfo {
	var (
		statusResolved bool
	)

	// Write-destination gating (issue #170), done here — NOT in MatchNode, which
	// is memoized per edge — because a generic encoder's destination is
	// per-route: the same helper node writes to the response in one route and a
	// buffer in another. Resolve the destination through the call graph to its
	// concrete value at THIS route's call site and drop the encode only when
	// that value provably does not trace to the response writer.
	if r.pattern.RequireResponseDestination && r.destResolver != nil && r.destResolver.Enabled() {
		if r.pattern.DestFromAnyArg {
			// A catch-all matches helpers with no agreed signature, so there is no
			// destination position to name; what anchors it is that a helper writing
			// the response must have been handed the writer somewhere (issue #302).
			if !r.destResolver.AnyArgReachesWriter(node.GetEdge()) {
				return nil
			}
			if i := r.namedBodyArg(node.GetEdge()); i != r.pattern.TypeArgIndex {
				if i >= len(node.GetEdge().Args) {
					return nil
				}
				shifted := *r
				shifted.pattern.TypeArgIndex = i
				r = &shifted
			}
		} else if dst, dstEdge := r.destination(node); dst != nil {
			if r.destResolver.ShouldDrop(dst, dstEdge) {
				return nil
			}
		} else if r.pattern.DropUnresolvedDestination {
			// Nothing to vet: this pattern asked to be dropped rather than
			// guessed at (see DropUnresolvedDestination).
			return nil
		}
	}

	// A serializer is handed no destination to vet, so the check above cannot
	// reach it however it is configured. Its claim is still about where bytes
	// go, so it is answered forwards: the result has to reach the writer.
	// Without this, a user-written `^Marshal$` pattern documents the body of
	// every outbound request in the handler's call graph (issue #519).
	if r.isSerializerCall(node.GetEdge()) && !r.resultReachesWriter(node.GetEdge()) {
		return nil
	}

	// Get least status code from response map
	leastStatusCode := 0
	for _, resp := range route.Response {
		if resp.StatusCode < leastStatusCode {
			leastStatusCode = resp.StatusCode
		}
	}

	contentType := r.cfg.Defaults.ResponseContentType
	if r.pattern.DefaultContentType != "" {
		contentType = r.pattern.DefaultContentType
	}
	tentative := false
	unknownMedia := false
	runtimeByName := false
	// A pattern whose media type comes from a header write reads it off the
	// call, and is ONLY that call: `w.Header().Set("X-Request-Id", …)` matches
	// the same coarse CallRegex and declares nothing about the body, so a call
	// that does not name Content-Type — or names it with a value decided at
	// runtime — is not a response at all (issue #517).
	//
	// What it does name is a response HEADER (issue #363). That comes back as
	// a fragment of its own, which pairing attaches to the responses the write
	// is sent with and never stores: setting a header sends no status.
	if r.pattern.ContentTypeFromHeaderWrite {
		declared, isTentative, byName, ok := r.headerDeclaration(node)
		if !ok {
			if h, ok := r.responseHeaderWrite(node); ok {
				return []*ResponseInfo{h}
			}
			return nil
		}
		tentative = isTentative
		contentType = declared
		unknownMedia = declared == ""
		runtimeByName = byName
	}
	if r.pattern.DeclaredContentType != "" {
		contentType = r.pattern.DeclaredContentType
	}

	// A call that states its own media type (`c.Data(200, "application/pdf",
	// b)`) says what it writes. A runtime value states nothing readable, and
	// the default stands.
	// A raw-bytes call whose NAME fixes the media type (`c.XMLBlob(200, b)`)
	// states it as surely as one handed it as an argument (issue #578).
	statedMediaType := r.pattern.RawBody && !r.pattern.ContentTypeFromArg && r.pattern.DefaultContentType != ""
	if r.pattern.ContentTypeFromArg {
		if args := node.GetEdge().Args; r.pattern.ContentTypeArgIndex >= 0 && r.pattern.ContentTypeArgIndex < len(args) {
			if v, ok := r.contextProvider.ConstantValue(args[r.pattern.ContentTypeArgIndex]); ok && v != "" {
				contentType = v
				statedMediaType = true
			}
		}
	}

	respInfo := &ResponseInfo{
		StatusCode:          leastStatusCode - 1,
		ContentType:         contentType,
		MediaTypeDeclared:   r.pattern.ContentTypeFromHeaderWrite || statedMediaType,
		DeclarationOnly:     tentative,
		HeaderDeclaration:   r.pattern.ContentTypeFromHeaderWrite,
		MediaTypeFromHeader: takesHeaderMediaType(&r.pattern),
		DefaultIfUnset:      r.pattern.DefaultContentTypeIfUnset,
		UnknownMediaType:    unknownMedia,
		runtimeByName:       runtimeByName,
		DefersHeaders:       r.pattern.DefersHeaders,
		detached:            func() bool { return r.destResolver.WriterDetached(node) },
	}

	edge := node.GetEdge()

	// A forwarded byte slice the caller did not serialize is not this call's
	// body to document (see ResponsePattern.SerializedBodyOnly). What is left of
	// the call is then only a status it passes: one the method fixes itself, or
	// a default it inherited from an inner call, is already documented by the
	// walk inside the method, and repeating it here invented a 200 for
	// `func (b *Base) Fail500(t string) { b.PlainText(500, t) }`.
	var serialized *metadata.CallArgument
	bodyFromArg := r.pattern.TypeFromArg && len(edge.Args) > r.pattern.TypeArgIndex
	if bodyFromArg {
		serialized = r.unwrapWriteSink(edge.Args[r.pattern.TypeArgIndex], edge)
		if r.pattern.SerializedBodyOnly && serialized == nil {
			if !r.pattern.StatusFromArg {
				return nil
			}
			bodyFromArg = false
		}
	}

	if r.pattern.StatusFromArg && len(edge.Args) > r.pattern.StatusArgIndex {
		// `WriteHeader(int(code))` sends what code holds.
		written := edge.Args[r.pattern.StatusArgIndex]
		statusArg := statusOperand(written, edge)
		statusStr := r.contextProvider.GetArgumentInfo(statusArg)
		// Text is looked up among the constants by name, and a variable
		// that a conversion was opened for can have the name of one.
		if statusArg != written && isVariable(statusArg) {
			statusStr = ""
		}
		if status, ok := r.schemaMapper.MapStatusCode(statusStr); ok {
			statusResolved = true
			respInfo.StatusInFrame = true
			respInfo.StatusCode = status
		} else if switched, inFrame := statusesFromSwitch(statusArg, node); len(switched) > 0 {
			// The switch the call sits in tests this very value, so its case
			// says more than any write to it does (issue #933). Several values
			// fan out below.
			if len(switched) == 1 {
				statusResolved = true
				respInfo.StatusInFrame = inFrame
				respInfo.StatusCode = switched[0]
			}
		} else if codes, residue, defaulted := r.defaultedStatuses(statusArg, node); defaulted {
			// A parameter its function replaces in a branch only: several
			// values fan out below.
			if len(codes) == 1 && !residue {
				statusResolved = true
				respInfo.StatusCode = codes[0]
			}
		} else if status, ok := r.statusFromLocalVar(statusArg, node); ok {
			// `code := http.StatusConflict; c.JSON(code, v)` — a local the call
			// reads, with one value reaching it (issue #579). Several values
			// fan out below (expandStatusesFromIdent).
			statusResolved = true
			respInfo.StatusInFrame = true
			respInfo.StatusCode = status
		} else if callerArg := statusSource(statusArg, node, statusArg != written); callerArg != statusArg {
			// The status arg is a parameter threaded through one or more
			// response helpers — e.g. WriteHeader(status) inside
			// respondJSON(w, status, v), itself called from
			// respondError(w, status, code, msg). Walk up EACH wrapper hop to
			// the handler's actual literal; a single hop (the common
			// writeJSON(w, status, v) shape) is just the one-iteration case.
			// statusSource stops at the first non-parameter, so this
			// is a strict superset of the single-hop lookup and never changes an
			// already-resolved status. Per-route tracker isolation pairs each
			// WriteHeader path with its handler's specific status.
			callerStr := r.contextProvider.GetArgumentInfo(callerArg)
			if status, ok := r.schemaMapper.MapStatusCode(callerStr); ok {
				statusResolved = true
				respInfo.StatusCode = status
			}
		} else if status, ok := r.statusFromConstructorField(statusArg, node); ok {
			// The status arg is a struct field (err.Code) whose value was
			// stored by a constructor call — the error-helper pattern
			// RespondWithError(w, NewAPIError(msg, 401)) → w.WriteHeader(err.Code).
			statusResolved = true
			respInfo.StatusCode = status
		}
	}

	// A default stands for a status argument the call OMITS (`c.Redirect(url)`
	// sends 302). One that is passed and does not resolve is unresolved, and
	// the default would be a guess at it (review of #584).
	statusArgPassed := r.pattern.StatusFromArg && r.pattern.StatusArgIndex >= 0 && len(edge.Args) > r.pattern.StatusArgIndex
	if !statusResolved && r.pattern.DefaultStatus > 0 && !statusArgPassed {
		respInfo.StatusCode = r.pattern.DefaultStatus
		statusResolved = true
		// A pattern's own default is a property of the call, not of who called
		// it, so it is as frame-local as a literal.
		respInfo.StatusInFrame = true
	}

	// A body write that names no status at all takes the framework's implicit
	// one — net/http's first Write sends 200 (issue #369). Stamped, not applied:
	// pairing runs first, so `w.WriteHeader(201)` before the encode still claims
	// the body (pairAndFillResponses). Patterns that DO carry a status argument
	// are excluded even when it fails to resolve — that is a status which could
	// not be determined, and saying 200 there would be a guess.
	if !statusResolved && !r.pattern.StatusFromArg {
		// A pattern may carry its own, for a body whose status the framework's
		// renderers do not speak for (issue #517).
		if r.pattern.ImplicitStatus > 0 {
			respInfo.ImplicitStatus = r.pattern.ImplicitStatus
		} else {
			respInfo.ImplicitStatus = r.cfg.Framework.ResponseContext.ImplicitStatus
		}
	}

	if bodyFromArg {
		// If status code is not from argument, attach this body to an existing
		// response that has no body yet. route.Response is a map, so iterating it
		// and taking the "first" match is nondeterministic (Go randomizes map
		// order) — that flips the chosen status between runs. Pick the
		// lowest-numbered matching status instead, which is order-independent.
		if !r.pattern.StatusFromArg {
			best := -1
			for _, resp := range route.Response {
				if resp.BodyType == "" && resp.StatusCode >= 100 && resp.StatusCode < 600 {
					if best == -1 || resp.StatusCode < best {
						best = resp.StatusCode
					}
				}
			}
			if best != -1 {
				respInfo.StatusCode = best
			}
		}

		arg := edge.Args[r.pattern.TypeArgIndex]

		// Write-sink transform unwrap (issue #195): when the written value is the
		// result of a serialization transform (b := json.Marshal(v); w.Write(b)),
		// resolve the body from the transform's payload (v) rather than the []byte
		// the sink literally receives. No-op when the arg isn't a transform result
		// (a raw w.Write([]byte("ok"))), so raw writes are kept as-is.
		if serialized != nil {
			arg = serialized
		} else if r.pattern.RawBody {
			respInfo.RawBytes = true
			respInfo.RawMediaType = r.undeclaredRawMediaType(arg)
		}

		// Parameter tracing: if the body arg is a parameter of the
		// enclosing function (e.g. Encode(v) inside writeJSON(w, status,
		// v)), follow it to the caller's actual argument so we get the
		// concrete type — otherwise `v any` would resolve to a generic
		// object. Per-route isolation in the tracker tree means each
		// handler's response gets the type from its own call site.
		//
		// typeNode follows arg to the scope where it was resolved, so the
		// scope-dependent lookups below (concreteFromCalleeReturn,
		// resolveTypeOrigin, collectWrapperOverrides) read the right function
		// after a multi-hop trace, not the deepest helper's scope.
		typeNode := node
		if callerArg, callerNode := r.traceArgViaParent(arg, node); callerArg != nil {
			arg = callerArg
			if callerNode != nil {
				typeNode = callerNode
			}
		}

		// Type conversion like `[]byte(swaggerUIHTML)`: the *target* type of
		// the conversion (e.g. []byte) is what the function actually
		// receives, not the type of the inner value. Use the conversion's
		// Fun directly rather than peeling to the inner ident — otherwise a
		// const ident's literal value can leak into the schema as a $ref.
		// Concrete types assigned to an interface-typed body, when there is more
		// than one — see oneOfSchemaFor (issue #201).
		bodyType, oneOfTypes := r.resolveArgType(arg, typeNode, route)

		respInfo.BodyType = preprocessingBodyType(bodyType)

		// Build the polymorphic schema FIRST and skip the single-type mapping
		// when it applies: mapping the bare interface would register it as a
		// component that nothing then references, leaving an orphan
		// `{type: object}` in the output.
		schema := oneOfSchemaFor(route.UsedTypes, oneOfTypes, route.Metadata, r.cfg)
		if schema != nil {
			respInfo.OneOfTypes = oneOfTypes
		} else if lit := mapLiteralSchema(arg, func(v *metadata.CallArgument) string {
			t, _ := r.resolveArgType(v, typeNode, route)
			return t
		}, route.UsedTypes, route.Metadata, r.cfg); lit != nil {
			// A string-keyed map literal knows its own keys and each value's
			// type; mapping `map[string]any` from the type alone can only say
			// `additionalProperties: {type: object}` (issue #295).
			schema = lit
		} else {
			schema = mapGoTypeForRoute(route.UsedTypes, bodyType, route.Metadata, r.cfg)
		}

		// Wrapper specialisation: when the body resolves to a struct
		// whose fields are bound to constructor parameters at the
		// helper boundary (e.g. `response := NewEnvelope(msg, data,
		// code)` inside RespondWithSuccess), recover the caller-site
		// concrete type for each bound field and compose an `allOf`
		// override so per-route schemas reflect the actual payload
		// type instead of the wrapper's declared `interface{}`.
		if overrides := r.collectWrapperOverrides(arg, typeNode); len(overrides) > 0 {
			schema = specialiseWrapperSchema(schema, overrides, bodyType, route.UsedTypes, route.Metadata, r.cfg)
		}

		if r.pattern.writesNilAsNull() {
			schema = r.nullableBody(schema, arg, typeNode)
		}
		respInfo.Schema = schema
	}

	// The body is the value the call RETURNS, which the framework's error
	// handler serializes when the handler returns it (issue #556). Read off
	// the call's recorded result type — the constructor is a dependency's,
	// whose declaration is not loaded.
	if r.pattern.TypeFromResult && edge.ResultType != "" {
		bodyType := edge.ResultType
		if ref := typemodel.Parse(bodyType); r.pattern.Deref && ref != nil && ref.Kind == typemodel.KindPointer && ref.Elem != nil {
			bodyType = ref.Elem.String()
		}
		respInfo.BodyType = preprocessingBodyType(bodyType)
		respInfo.Schema = mapGoTypeForRoute(route.UsedTypes, bodyType, route.Metadata, r.cfg)
	}

	// A call that streams bytes has no body TYPE and no status of its own, so
	// it reaches the guard below looking like nothing to document. It is not:
	// the operation returns a body, and its schema says bytes rather than
	// naming a Go value that was never encoded (issue #517).
	if r.pattern.OpaqueBody && respInfo.Schema == nil && respInfo.BodyType == "" {
		respInfo.Schema = &Schema{Type: "string", Format: "binary"}
	}
	if r.pattern.TextBody && respInfo.Schema == nil && respInfo.BodyType == "" {
		respInfo.Schema = &Schema{Type: "string"}
	}
	// Raw bytes under a media type the call itself states are bytes: not the
	// byte slice's base64 JSON rendering. That holds under a serializer's media
	// type too — `c.Data(200, "application/yaml", doc)` names YAML and writes
	// the bytes itself, so no serializer ran whose document could describe them
	// (issue #570). Only the default media type keeps them typed: calling a
	// JSON document binary would stop a client parsing it.
	//
	// Both run before the status fan-out below, which copies the body into one
	// response per branch-assigned status: converted after it, every copy kept
	// the byte slice's rendering (review of #577).
	if respInfo.RawBytes && statedMediaType && !sameMediaType(respInfo.ContentType, r.cfg.Defaults.ResponseContentType) {
		respInfo.BodyType = ""
		respInfo.OneOfTypes = nil
		respInfo.Schema = &Schema{Type: "string", Format: "binary"}
		respInfo.RawBytes = false
	}

	// Conditional status codes (issue #39): if the status arg is a local
	// variable with multiple branched assignments mapping to *distinct*
	// status codes, emit one response per status, sharing the body/schema.
	// This runs before the "no status, no body — return nil" guard so that
	// patterns whose status arg is an opaque ident (e.g. RespondWithError(w,
	// err)) still produce responses when the branches encode the codes.
	if r.pattern.StatusFromArg && len(edge.Args) > r.pattern.StatusArgIndex {
		statusArg := statusOperand(edge.Args[r.pattern.StatusArgIndex], edge)
		expanded, switchedInFrame := statusesFromSwitch(statusArg, node)
		if len(expanded) > 0 {
			respInfo.StatusInFrame = switchedInFrame
		}
		residue := false
		if len(expanded) == 0 {
			var defaulted bool
			if expanded, residue, defaulted = r.defaultedStatuses(statusArg, node); !defaulted {
				expanded, residue = r.expandStatusesFromIdent(statusArg, edge)
			}
		}
		if len(expanded) == 0 && !residue {
			// The status arg wasn't a directly branch-assigned local. It may be
			// a constructor field (err.Code) whose value was set across branches
			// then handed to the error constructor — issue #155.
			expanded, residue = r.statusesFromConstructorField(statusArg, node)
		}
		if len(expanded) == 0 && !residue {
			// Or a mapper field (api.Status) whose value is set across the return
			// branches of an error mapper (api := MapError(err)) — issue #187.
			expanded, residue = r.statusesFromMapperField(statusArg, node)
		}
		if len(expanded) > 1 || (len(expanded) >= 1 && residue) {
			// Every copy is the same write, so each goes out under whatever
			// Content-Type the handler declared ahead of it: without the
			// mark, `c.Header(…problem+json…)` then `c.JSON(code, p)` left
			// every branch's body under the JSON default and the declaration
			// at a 200 the handler never sends (review of #652).
			fanned := func(status int) *ResponseInfo {
				return &ResponseInfo{
					StatusCode:          status,
					ContentType:         respInfo.ContentType,
					BodyType:            respInfo.BodyType,
					Schema:              respInfo.Schema,
					MediaTypeFromHeader: respInfo.MediaTypeFromHeader,
					DefaultIfUnset:      respInfo.DefaultIfUnset,
					DefersHeaders:       respInfo.DefersHeaders,
					StatusInFrame:       respInfo.StatusInFrame,
					detached:            respInfo.detached,
				}
			}
			out := make([]*ResponseInfo, 0, len(expanded)+1)
			for _, st := range expanded {
				out = append(out, fanned(st))
			}
			// A non-constant branch keeps an honest `default`: a fresh
			// unresolved status (below every real code), never a copy of an
			// already-resolved concrete status.
			if residue {
				out = append(out, fanned(unresolvedStatus))
			}
			return out
		}
	}

	if !statusResolved && respInfo.BodyType == "" && respInfo.Schema == nil {
		// Nothing to document. But a pattern that READS a status argument and
		// failed is evidence that the handler states one — pass that on so a
		// later body does not take the implicit status (issue #369).
		if r.pattern.StatusFromArg {
			respInfo.StatusUnresolved = true
			respInfo.bodyUnread = r.pattern.TypeFromArg || r.pattern.TypeFromResult
			return []*ResponseInfo{respInfo}
		}
		return nil
	}

	return []*ResponseInfo{respInfo}
}

// traceArgViaParent walks up the tracker tree to recover the caller-site value
// of a parameter ident. When a response pattern matches inside a helper
// (writeJSON-style) — e.g. Encode(v) where v is a parameter of writeJSON — the
// matched call's args reference parameters, not literals. Each parent tracker
// node represents a call, and that edge's ParamArgMap maps callee parameter
// names back to the caller's actual arguments.
//
// It follows the parameter across MULTIPLE hops (writeJSON -> render -> Encode),
// stopping at the first non-parameter — the concrete value — via
// resolveArgThroughParams. A single hop resolved only the outermost helper's
// parameter, leaving `v any` at a generic object for two-hop helper chains
// (issue #180). Returns nil when nothing resolves (the arg is unchanged).
//
// Per-route isolation in the tracker tree is what makes this sound: each
// handler's path through the helpers is a distinct tracker subtree, so two
// routes that call the same helper with different values each resolve to their
// own value independently.
func (r *ResponsePatternMatcherImpl) traceArgViaParent(arg *metadata.CallArgument, node TrackerNodeInterface) (*metadata.CallArgument, TrackerNodeInterface) {
	resolved, resolvedNode := resolveValueThroughParams(arg, node)
	if resolved == arg {
		return nil, nil
	}
	return resolved, resolvedNode
}

// enclosingFrameLimit bounds how far up the ancestor chain a resolver may look
// for the frame that called the function a statement is written in.
//
// The three scans that look for it are identical and were unbounded, so a scan
// that found nothing walked to the root. Measured, the frame is always near:
//
//	                       deepest successful scan   scans that found nothing
//	gitea (374 packages)          10 ancestors        57,818 of 118,178 (49%)
//	a 163-route service            2 ancestors        47,147 of 197,678 (24%)
//
// 95% of gitea's successful scans finish within 8 and every one within 10, while
// the fruitless ones ran 24 to 128 ancestors before giving up. The bound is set
// above the deepest observed hit with room to spare; past it the answer is the
// same "not resolved" a scan that reaches the root already gives, so the failure
// mode is unchanged and only its cost is.
//
// It also makes the ancestry a resolver reads FINITE, which is what any attempt
// to memoize the walk needs and has never had (issue #389).
const enclosingFrameLimit = 16

// enclosingFrame returns the nearest ancestor whose callee is the named
// function — the call that entered the frame a statement is written in — or nil
// when there is none within enclosingFrameLimit ancestors.
//
// requireParams skips a frame that carries no parameter bindings instead of
// stopping at it. The two behaviours differ and both are load-bearing: a
// resolver that stops treats the first matching frame as the answer, and one
// that skips keeps looking for a frame that can actually bind the parameter.
func enclosingFrame(node TrackerNodeInterface, enclosing string, requireParams bool) TrackerNodeInterface {
	if node == nil || enclosing == "" {
		return nil
	}
	for p, steps := node.GetParent(), 0; p != nil && steps < enclosingFrameLimit; p, steps = p.GetParent(), steps+1 {
		pe := p.GetEdge()
		if pe == nil || pe.Callee.BaseID() != enclosing {
			continue
		}
		if requireParams && pe.ParamArgMap == nil {
			continue
		}
		return p
	}
	return nil
}

// argViaParent recovers the caller-site value of a parameter ident by finding
// the call into the function the matched call lives in and reading that edge's
// ParamArgMap (callee parameter name → caller argument). Returns nil when the
// arg isn't an ident or no such binding exists. Shared by the response and
// request matchers.
// argViaParent recovers the caller-site value of a parameter ident and the
// tracker node where it was resolved — the parent call node whose ParamArgMap
// carried the argument. The returned node is the scope in which the resolved
// argument lives, so downstream type resolution reads the right function
// (issue #180 / CodeRabbit review on PR #183). Returns (nil, nil) when the arg
// isn't a parameter reachable from the parent chain.
func argViaParent(arg *metadata.CallArgument, node TrackerNodeInterface) (*metadata.CallArgument, TrackerNodeInterface) {
	return paramViaParent(arg, node, false)
}

// argViaParentCaptured is argViaParent that also reads a parameter a function
// literal captures from the function that defines it (capturedParamViaParent).
// It is for the ROUTER a call mounts: which router a Group callback mounts, and
// where, is what finds the routes of a server whose mount helper registers its
// sub-routers in a callback. The values a literal's call reads through a captured
// parameter (a status, a body, a query or header name) are not read this way.
func argViaParentCaptured(arg *metadata.CallArgument, node TrackerNodeInterface) (*metadata.CallArgument, TrackerNodeInterface) {
	return paramViaParentFrom(arg, node, false, true)
}

// paramViaParent is argViaParent for either kind of role. A VALUE role — a
// body the call writes or decodes into — is whatever the parameter holds when
// the call runs, so value refuses the hop when the function overwrites the
// parameter first (overwritesParam). The other roles keep following the
// parameter through a reassignment, because for them the caller's value is
// still the answer: `h = withLogging(h); mux.HandleFunc(p, h)` registers the
// caller's handler, wrapped, and a router reassigned to a group of itself is
// still where the caller's prefix applies. It is the same split the derived
// wrapper patterns make between valueIndexOf and indexOf.
//
// A value role also refuses an identifier that names a local (Local): the
// bindings are keyed by parameter name, and `{ v := map[string]any{"data": v};
// Encode(v) }` encodes the map, not the caller's argument for the parameter v.
func paramViaParent(arg *metadata.CallArgument, node TrackerNodeInterface, value bool) (*metadata.CallArgument, TrackerNodeInterface) {
	return paramViaParentFrom(arg, node, value, false)
}

// paramViaParentFrom is paramViaParent that, when captured is set, also reads a
// parameter a function literal captures (see argViaParentCaptured).
func paramViaParentFrom(arg *metadata.CallArgument, node TrackerNodeInterface, value, captured bool) (*metadata.CallArgument, TrackerNodeInterface) {
	if arg == nil || arg.GetKind() != metadata.KindIdent || node == nil || (value && arg.Local) {
		return nil, nil
	}
	// Fast path: the immediate parent is normally the call into the enclosing
	// function — but not when it was made FROM that function. A node re-homed
	// under a receiver producer sits below whatever call the producer hangs
	// under, and reading that call's bindings by NAME rebinds a local that
	// merely shares a name with its parameter: `h := func…;
	// mux.HandleFunc("GET /geo", h)` in main, attached under
	// `register(mux, "GET /wrapped", wrapped)`, resolved its `h` to `wrapped`
	// (issue #610). See madeFromSameFrame for why that is the test. A node
	// re-homed under a producer written in ANOTHER function is the same trap
	// one frame removed (enteredAbove).
	if parent := node.GetParent(); parent != nil {
		if pe := parent.GetEdge(); pe != nil && pe.ParamArgMap != nil {
			if callerArg, ok := pe.ParamArgMap[arg.GetName()]; ok && !madeFromSameFrame(pe, node.GetEdge()) &&
				!enteredAbove(parent, node.GetEdge()) && !shadowedInLiteral(arg, pe, node.GetEdge()) {
				if e := node.GetEdge(); value && e != nil && overwritesParam(e.Caller, arg.GetName(), callPoint(e).pos) {
					return nil, nil
				}
				if !framesOther(parent, node.GetEdge()) {
					return &callerArg, parent
				}
				if fwd, ok := forwardedInto(pe, node.GetEdge(), arg.GetName(), value); ok {
					return fwd, parent
				}
			}
		}
	}
	// Fallback: the node may be re-homed under a receiver-variable producer
	// rather than under its call site — e.g. `dec := json.NewDecoder(r.Body);
	// dec.Decode(dst)` parents Decode under NewDecoder, so the immediate parent
	// is not the call into the enclosing wrapper and the wrapper's param (dst)
	// never resolves. Walk ancestors for the edge whose callee IS the enclosing
	// function and read its ParamArgMap. Mirrors concreteFromParamBinding.
	edge := node.GetEdge()
	if edge == nil {
		return nil, nil
	}
	enclosing := edge.Caller.BaseID()
	if enclosing == "" {
		return nil, nil
	}
	p := enclosingFrame(node, enclosing, false)
	if p == nil {
		if !captured {
			return nil, nil
		}
		return capturedParamViaParent(arg, node, edge)
	}
	pe := p.GetEdge()
	if pe.ParamArgMap == nil {
		return nil, nil
	}
	if callerArg, ok := pe.ParamArgMap[arg.GetName()]; ok && (!value || !overwritesParam(edge.Caller, arg.GetName(), callPoint(edge).pos)) {
		return &callerArg, p
	}
	return nil, nil
}

// shadowedParam reports whether name, read by a call written in a function
// literal, is a PROVEN shadow of the defining function's parameter: the literal
// (or one between) declares a parameter or a local of that name. Binding it to
// the defining function's argument of the same name would be an invented fact:
// a wrong status, schema or mount path. A name the call does not read but its
// callers do (`path := "/loc"+p` written outside the literal) is not shadowed,
// and a call outside a literal has nothing to shadow it.
func shadowedParam(edge *metadata.CallGraphEdge, name string) bool {
	return edge != nil && edge.ParentFunction != nil && slices.Contains(edge.ShadowedParams, name)
}

// shadowedInLiteral reports whether arg, read in the frame of the function that
// defines the literal the call is written in, is not that function's parameter
// (see shadowedParam). A frame for the literal itself, called directly, binds
// its own parameters and is not restricted.
func shadowedInLiteral(arg *metadata.CallArgument, pe, edge *metadata.CallGraphEdge) bool {
	if edge == nil || edge.ParentFunction == nil || pe.Callee.BaseID() != edge.ParentFunction.BaseID() {
		return false
	}
	return shadowedParam(edge, arg.GetName())
}

// capturedParamViaParent reads a parameter a function literal captures from the
// function that defines it. No edge calls the literal by name — the router
// calls it — so the frame for the call written inside it does not exist, and
// the parameter is bound by the call into the DEFINING function instead
// (`s.router.Group(func(r chi.Router) { r.Mount(prefix, sub) })` inside
// `MountRouter(prefix, sub)`, issue #1086). Only a parameter of that function
// qualifies (CapturedParams): a variable the literal declares for itself, or
// a parameter of its own that shares the name, is never bound by that call.
func capturedParamViaParent(arg *metadata.CallArgument, node TrackerNodeInterface, edge *metadata.CallGraphEdge) (*metadata.CallArgument, TrackerNodeInterface) {
	if edge.ParentFunction == nil || !slices.Contains(edge.CapturedParams, arg.GetName()) {
		return nil, nil
	}
	outer := edge.ParentFunction.BaseID()
	if outer == "" || outer == edge.Caller.BaseID() {
		return nil, nil
	}
	p := enclosingFrame(node, outer, true)
	if p == nil {
		return nil, nil
	}
	if callerArg, ok := p.GetEdge().ParamArgMap[arg.GetName()]; ok {
		return &callerArg, p
	}
	return nil, nil
}

// overwritesParam reports whether the function frame may hold something other
// than its caller's argument for parameter name by the time it uses it: some
// assignment in its body gives the parameter a value that is not the parameter
// itself.
//
//	func (rt *R) sendWrapped(w http.ResponseWriter, v any) {
//		v = map[string]any{"data": v}
//		_ = json.NewEncoder(w).Encode(v)
//	}
//
// Read through the call's binding, Encode's v was the caller's Receipt, and
// the map the method actually sends was never seen (issue #662). Declining the
// hop leaves v to be resolved in the method's own scope, where the assignment
// is. What counts as handing the parameter on is paramIdentity's rule, the one
// the derived wrapper patterns hold a reassigned parameter to: `v = v`, a
// detour through a local, its address or a type assertion still qualify, while
// a conditional default (`if v == nil { v = []T{} }`) does not — the caller's
// value is then one of two candidates, and claiming it alone is a guess.
//
// The assignments read are the frame's own (frameAssignments), so a caller's
// local that shares the parameter's name says nothing here, and the common
// case — a parameter never assigned — costs an indexed lookup and a map miss.
// Of those, only a write that can reach a use counts (writeReachesUse), and
// only a write to the parameter itself: a local declared in an inner block
// under the parameter's name is another variable (Assignment.Shadow). That is
// sound because a use reaching here reads the parameter: one that reads such
// a local is refused before (CallArgument.Local).
//
// uses are the call sites in frame that read the parameter; a write that
// reaches any of them is an overwrite.
func overwritesParam(frame metadata.Call, name string, uses ...codePos) bool {
	am, blocks := frameAssignments(frame)
	assigns := am[name]
	if len(assigns) == 0 {
		return false
	}
	lookup := aliasWrites(frame.Meta, am, blocks)
	params := []string{name}
	onPath := map[string]bool{name: true}
	for i := range assigns {
		if assigns[i].Shadow || !writeReachesUse(frame.Meta, &assigns[i], uses, blocks) {
			continue
		}
		value := assigns[i].Value
		if _, ok := paramIdentity(lookup, params, &value, &assigns[i], wrapperAssignHops-1, onPath); !ok {
			return true
		}
	}
	return false
}

// aliasWrites returns paramIdentity's lookup over one frame's assignments,
// keeping of a local's writes only those that can be the value the reader —
// the assignment that reads the local — sees. A write that cannot run before
// the reader says nothing about it:
//
//	out := v; v = out; Encode(v); out = 0   // still the caller's value
//
// and neither does a declaration in a block that does not hold the reader,
// which is another variable of the same name:
//
//	out := v; { out := 0 }; v = out         // still the caller's value
//
// A write the block facts cannot place is kept, which declines the identity:
// the conservative direction for a value role.
func aliasWrites(meta *metadata.Metadata, am map[string][]metadata.Assignment, blocks []metadata.Block) func(string, *metadata.Assignment) []metadata.Assignment {
	return func(n string, reader *metadata.Assignment) []metadata.Assignment {
		writes := am[n]
		if reader == nil {
			return writes
		}
		readAt := assignmentPos(meta, reader)
		at := []codePos{readAt}
		var live []metadata.Assignment
		for i := range writes {
			if writeReachesUse(meta, &writes[i], at, blocks) && !declaredOutOfReach(meta, &writes[i], readAt, blocks) {
				live = append(live, writes[i])
			}
		}
		return live
	}
}

// declaredOutOfReach reports whether a declares the variable it writes inside
// a region that does not hold reader, so reader names another variable.
func declaredOutOfReach(meta *metadata.Metadata, a *metadata.Assignment, reader codePos, blocks []metadata.Block) bool {
	if !a.Decl {
		return false
	}
	at := assignmentPos(meta, a)
	if !at.valid() || !reader.valid() || at.file != reader.file {
		return false
	}
	for _, b := range blocks {
		if blockContains(b, at) && !blockContains(b, reader) {
			return true
		}
	}
	return false
}

// writeReachesUse reports whether an assignment may run before one of the
// uses: it is written above the use, or below it inside a loop or a function
// literal that also holds the use, so a later pass runs it first —
//
//	_ = json.NewEncoder(w).Encode(v)
//	v = map[string]any{"data": v}   // never reaches the Encode above
//
//	for … { Encode(v); v = wrap(v) } // reaches it on every pass but the first
//
// blocks are the frame's own regions. Missing facts — no use, an unplaceable
// write, another file — answer true, which declines the hop as an overwrite
// does: the conservative direction for a value role. A goto that jumps back
// over the use is not modelled.
func writeReachesUse(meta *metadata.Metadata, a *metadata.Assignment, uses []codePos, blocks []metadata.Block) bool {
	at := assignmentPos(meta, a)
	if !at.valid() || len(uses) == 0 {
		return true
	}
	for _, use := range uses {
		if !use.valid() || use.file != at.file || at.beforeOrAt(use) {
			return true
		}
		for _, b := range blocks {
			if (b.Kind == metadata.BlockLoop || b.Kind == metadata.BlockFuncLit) && blockContains(b, at) && blockContains(b, use) {
				return true
			}
		}
	}
	return false
}

// frameAssignments returns the assignments and the control-flow regions
// recorded for the declared function or method c names, or nil when it has no
// record.
//
// It is deliberately narrower than callerAssignmentMap. That lookup answers
// "where might this variable have been assigned" and so falls back to a
// same-named function in ANY package and to the enclosing function of a
// closure; here the question is what one frame does to its own parameter, and
// a fallback scope would decline a hop on another function's local. It also
// stays indexed: a function through FunctionInPackage, a method through its
// receiver's Type, never a scan of the package's methods. A frame with no
// record (a closure, a receiver the type index does not key, such as a
// generic instantiation) yields nil, which keeps the hop as it was.
func frameAssignments(c metadata.Call) (map[string][]metadata.Assignment, []metadata.Block) {
	fn, m := frameDecl(c)
	switch {
	case fn != nil:
		return fn.AssignmentMap, fn.Blocks
	case m != nil:
		return m.AssignmentMap, m.Blocks
	}
	return nil, nil
}

// frameDecl returns the record of the function or of the method c names, by
// the lookup frameAssignments describes, and nil for both when there is none.
func frameDecl(c metadata.Call) (*metadata.Function, *metadata.Method) {
	meta := c.Meta
	if meta == nil {
		return nil, nil
	}
	pkg, name := getString(meta, c.Pkg), getString(meta, c.Name)
	if name == "" {
		return nil, nil
	}
	recv := strings.TrimPrefix(getString(meta, c.RecvType), "*")
	if recv == "" {
		return meta.FunctionInPackage(pkg, name), nil
	}
	t := meta.TypeInPackage(pkg, recv)
	if t == nil {
		return nil, nil
	}
	for i := range t.Methods {
		m := &t.Methods[i]
		if getString(meta, m.Name) == name && strings.TrimPrefix(getString(meta, m.Receiver), "*") == recv {
			return nil, m
		}
	}
	return nil, nil
}

// madeFromSameFrame reports whether `into` — the call a node hangs under — was
// made by the very function the node's own call is written in. Such a call
// cannot be the one that entered that function, so its parameter bindings say
// nothing about the node's identifiers; they only share names.
//
// It is the FRAME that is compared, not the callee, and that is deliberate.
// The call entering a body is routinely named differently from the body it
// runs: a call to an interface method executes the implementer
// (`Render.HTML` → `pageRenderer.HTML`, which is how gitea's 404/500 statuses
// reach their WriteHeader), a promoted method runs on the embedded type
// (`Context.FormString` → `Base.FormString`), a closure runs inside its
// factory, a func-valued parameter runs whatever was bound to it. A
// callee-equals-caller test rejected all of those and cost 448 gitea
// operations their error statuses. Each of them is entered from an OUTER
// frame, which is what this test leaves alone.
//
// Recursion — a function calling itself — is the one same-frame call that does
// enter the frame, so it is kept. So is a node's own call (an argument node's
// parent is the call it is an argument of), which keeps that path as it was.
func madeFromSameFrame(into, edge *metadata.CallGraphEdge) bool {
	if edge == nil || into == edge {
		return false
	}
	frame := edge.Caller.BaseID()
	return into.Caller.BaseID() == frame && into.Callee.BaseID() != frame
}

// framesOther reports whether parent is an argument node whose call does not
// enter the function edge is written in. An argument node is a frame only to
// the calls of the function its call enters — the helper's calls a binding
// hangs beneath it (see LazyTree.bindingFrames). It also stands for the value
// it passes, and lists every call a parameter binding moved under that value's
// producer, from any call site: `SubAt(r, "/a")` and `SubBaseAt(r, "/b")` both
// move their `parent.Mount(prefix, s)` under r, and each argument r lists
// both. Read through SubAt's call, SubBaseAt's Mount bound its `prefix` to
// "/a" and documented /a/own beside /b/own (issue #697).
//
// Two cross-name entries reach a body beneath an argument: a closure runs in
// the frame of the factory that defines it (`GET("/x", respond(200, Geo{}))`),
// and an interface call dispatches into its implementer.
func framesOther(parent TrackerNodeInterface, edge *metadata.CallGraphEdge) bool {
	if edge == nil || parent.GetArgument() == nil {
		return false
	}
	pe := parent.GetEdge()
	frame, callee := edge.Caller.BaseID(), pe.Callee.BaseID()
	if frame == "" || callee == frame {
		return false
	}
	if edge.ParentFunction != nil && edge.ParentFunction.BaseID() == callee {
		return false
	}
	return !dispatchesInto(pe, frame)
}

// forwardedInto reads parameter name of the function edge is written in
// through the call that actually enters it from the function pe enters, when
// an argument node of pe frames a call one level further down (framesOther).
// A forwarding binding moves a helper's call under the router its caller's
// caller passed, beneath that outer call's argument:
//
//	func viaFwd(p *gin.RouterGroup, at string) { g := apiAt(p, at); ... }
//	func apiAt(parent *gin.RouterGroup, at string) *gin.RouterGroup { g := parent.Group(at); ... }
//
// apiAt's `at` is whatever viaFwd passed for it, here viaFwd's own `at`. That
// call — the only one viaFwd makes to apiAt — is what binds it; a name shared
// with one of viaFwd's parameters binds nothing. Two calls that pass different
// values leave no single answer, and neither does a value that is not one of
// pe's parameters.
//
// For a value role (paramViaParent) neither function may overwrite the name it
// forwards on (overwritesParam): edge's function its `name`, nor the function
// pe enters its `via`, and the value forwarded must be that parameter, not a
// local sharing its name (CallArgument.Local).
func forwardedInto(pe, edge *metadata.CallGraphEdge, name string, value bool) (*metadata.CallArgument, bool) {
	meta := edge.Caller.Meta
	if meta == nil {
		return nil, false
	}
	from := pe.Callee.BaseID()
	var via string
	var forwards []codePos
	for _, c := range meta.Callees[edge.Caller.BaseID()] {
		if c.Caller.BaseID() != from {
			continue
		}
		a, ok := c.ParamArgMap[name]
		if !ok || a.GetKind() != metadata.KindIdent || (value && a.Local) {
			return nil, false
		}
		if via != "" && via != a.GetName() {
			return nil, false
		}
		via = a.GetName()
		forwards = append(forwards, callPoint(c).pos)
	}
	if via == "" || (value && overwritesParam(edge.Caller, name, callPoint(edge).pos)) {
		return nil, false
	}
	callerArg, ok := pe.ParamArgMap[via]
	if !ok || (value && overwritesParam(pe.Callee, via, forwards...)) {
		return nil, false
	}
	return &callerArg, true
}

// enteredAbove reports whether the frame edge is written in was entered by an
// ancestor ABOVE parent, so parent — a call into some other function — is not
// that frame's entry and its bindings only share names with the frame's
// parameters. That is how a node re-homed under the producer of the value it
// is called on sits: `g := api(p); g.GET(path, h)` hangs the GET beneath the
// `Group` call api makes, and Group's own `path` parameter is not the
// enclosing function's (CodeRabbit review on PR #749). Every documented
// cross-name entry (madeFromSameFrame) has no ancestor entering the node's
// frame further up, so it still binds; a parent that IS a call to the frame
// (recursion) is the entry by definition.
//
// So is a parent that reaches the frame by interface dispatch, recursion or
// not: LazyTree hangs an implementer's body directly beneath the interface
// call, so a method re-entering itself through an interface it implements
// (`T.F` → helper → `I.F`, run as `T.F`) has the OUTER direct `T.F` above, and
// that older invocation must not stand in for the nearer one (CodeRabbit
// review on PR #749). The dispatch check runs only on the rejecting path.
func enteredAbove(parent TrackerNodeInterface, edge *metadata.CallGraphEdge) bool {
	if edge == nil {
		return false
	}
	frame := edge.Caller.BaseID()
	pe := parent.GetEdge()
	if frame == "" || pe.Callee.BaseID() == frame {
		return false
	}
	return enclosingFrame(parent, frame, false) != nil && !dispatchesInto(pe, frame)
}

// dispatchesInto reports whether into is a call to an interface method that
// frame implements — the call LazyTree expands into frame's body.
func dispatchesInto(into *metadata.CallGraphEdge, frame string) bool {
	meta := into.Callee.Meta
	if meta == nil {
		return false
	}
	recv := strings.TrimPrefix(getString(meta, into.Callee.RecvType), "*")
	if recv == "" {
		return false
	}
	for _, key := range implementerKeysOf(meta, getString(meta, into.Callee.Pkg), recv, getString(meta, into.Callee.Name)) {
		if key == frame {
			return true
		}
	}
	return false
}

// mountedCallerArg returns the caller's argument a mount's router is part of,
// when the router is a parameter of the function the mount is written in or a
// field reached from one, and nil when there is nothing to link. The field
// chain the mount selects below the parameter (`ChiRouter` for
// `e.ChiRouter`) is returned with it, nil for the bare parameter.
//
// What a parameter binding names is the selector chain's ROOT, so that is what
// is followed. A router computed from the parameter (`e.Build()`) has no root:
// it is a new value no caller produced. Neither is a mount of the function's
// own local linked: its root is no parameter, so it resolves to itself; a
// field of one is linked to the local's producer instead (localFieldLink).
//
// The walk stops, linking nothing, at a call that is itself a mount of the very
// argument it binds — a project router's forwarding Mount method (#611):
//
//	func (r *Router) Mount(pattern string, sub *Router) {
//		r.chiRouter.Mount(r.getPattern(pattern), sub.chiRouter)
//	}
//
// That call already places the argument under the prefix its caller wrote, by
// containment, and the framework mount in its body knows only the path the
// method made of its parameter (`/{path}` here). Linking from the body too
// documented every such route a second time, under that placeholder.
func (e *Extractor) mountedCallerArg(routerArg *metadata.CallArgument, node TrackerNodeInterface) (*metadata.CallArgument, []string) {
	root, field := selectorPath(routerArg)
	if root == nil {
		return nil, nil
	}
	arg, cur := root, node
	var found *metadata.CallArgument
	var foundField []string
	for i := 0; i < paramHopLimit; i++ {
		next, at := argViaParentCaptured(e.copiedFrom(arg, cur), cur)
		if next == nil || at == nil {
			break
		}
		if outer, ok := e.executeMountPattern(at); ok && outer.RouterArg != nil && outer.RouterArg.ID() == next.ID() {
			return nil, nil
		}
		found, foundField, cur = next, field, at
		// A caller that passes a field of its own variable (`inner(r, c.Rs)`)
		// selects part of that variable's value: the fields it selects go in
		// front of the chain, and the variable is what is followed further.
		// Where the variable resolves no further, the argument as written is
		// the link, with the chain below it.
		if vr, p := selectorPath(next); vr != nil && len(p) > 0 {
			arg, field = vr, append(slices.Clip(p), field...)
		} else {
			arg = next
		}
	}
	if found == nil {
		return nil, nil
	}
	return found, foundField
}

// copiedFrom returns the parameter a local copy stands for at node's call, and
// arg itself for anything else. The copy is one variable, but every call of its
// function passes another value for the parameter: `c := child; parent.Mount(at,
// c)` mounts, for each caller, the router that caller passed (issue #1060).
func (e *Extractor) copiedFrom(arg *metadata.CallArgument, node TrackerNodeInterface) *metadata.CallArgument {
	impl, ok := e.contextProvider.(*ContextProviderImpl)
	if !ok || arg.GetKind() != metadata.KindIdent || node.GetEdge() == nil {
		return arg
	}
	name := impl.identAlias(node.GetEdge(), arg.GetName())
	if name == arg.GetName() {
		return arg
	}
	source := *arg
	source.SetName(name)
	source.Local = false
	return &source
}

// paramHopLimit caps how many wrapper calls a parameter is followed up through
// to the caller's concrete argument.
const paramHopLimit = 8

// resolveArgThroughParams follows a parameter ident up through one or more
// wrapper calls to the caller's concrete argument. It is the request/response
// dual of inlining a binding helper: e.g. for `c.Bind(v)` inside a custom
// `ReadRequest(c, v)` wrapper, it returns the `&User{}` actually passed at the
// route's call site. Each hop maps a callee parameter to its caller argument
// via the parent edge's ParamArgMap; it stops at the first non-parameter (a
// local, literal, composite, …) or after a small hop cap. Returns the original
// arg unchanged when nothing resolves.
func resolveArgThroughParams(arg *metadata.CallArgument, node TrackerNodeInterface) (*metadata.CallArgument, TrackerNodeInterface) {
	return followParams(arg, node, false)
}

// resolveValueThroughParams is resolveArgThroughParams for a value role: the
// body a call writes or decodes into. It stops below any function that
// overwrites the parameter before the call uses it, leaving the argument to be
// resolved in that function's own scope (see paramViaParent).
func resolveValueThroughParams(arg *metadata.CallArgument, node TrackerNodeInterface) (*metadata.CallArgument, TrackerNodeInterface) {
	return followParams(arg, node, true)
}

func followParams(arg *metadata.CallArgument, node TrackerNodeInterface, value bool) (*metadata.CallArgument, TrackerNodeInterface) {
	cur := node
	for i := 0; i < paramHopLimit; i++ {
		next, nextNode := paramViaParent(arg, cur, value)
		if next == nil {
			break
		}
		arg = next
		// Advance to the node where the argument actually resolved, not blindly
		// cur.GetParent(): on the re-homed fallback path argViaParent resolves at
		// an ancestor several levels up, and cur.GetParent() would desync the
		// scope from the resolved argument (CodeRabbit review on PR #183). On the
		// fast path nextNode == cur.GetParent(), so this is unchanged there.
		if nextNode == nil {
			break
		}
		cur = nextNode
	}
	return arg, cur
}

// keptInteger is the value below the conversions that cannot change a number. One
// that a switch arm says something of stays as it is.
func keptInteger(arg *metadata.CallArgument) *metadata.CallArgument {
	for arg != nil && arg.GetKind() == metadata.KindTypeConversion && arg.Conversion == metadata.ConversionKeepsInteger && arg.Known == nil &&
		len(arg.Args) == 1 && arg.Args[0] != nil {
		arg = arg.Args[0]
	}
	return arg
}

// isVariable reports whether arg names a parameter or a local.
func isVariable(arg *metadata.CallArgument) bool {
	return arg.GetKind() == metadata.KindIdent && (arg.Param || arg.Local)
}

// statusOperand is keptInteger for the status of the call at edge. A parameter
// that its function writes again does not hold what the caller passed, so the
// conversion of it is left as it is.
func statusOperand(written *metadata.CallArgument, edge *metadata.CallGraphEdge) *metadata.CallArgument {
	kept := keptInteger(written)
	if kept != written && kept.GetKind() == metadata.KindIdent && kept.Param &&
		overwritesParam(edge.Caller, kept.GetName(), callPoint(edge).pos) {
		return written
	}
	return kept
}

// statusSource is resolveArgThroughParams for a status: a conversion that a
// helper makes on the way, `write(w, int(code))`, does not end the trace. Once
// there is one, converted included, no function on the way may write the
// parameter again, and a trace that ends at a variable has found nothing.
func statusSource(arg *metadata.CallArgument, node TrackerNodeInterface, converted bool) *metadata.CallArgument {
	follow := func(value bool) (*metadata.CallArgument, bool) {
		arg, node, passed := arg, node, false
		for range paramHopLimit {
			next, at := paramViaParent(arg, node, value)
			if next == nil {
				break
			}
			arg = keptInteger(next)
			passed = passed || arg != next
			if at == nil {
				break
			}
			node = at
		}
		return arg, passed
	}
	source, passed := follow(false)
	if converted || passed {
		if source, _ = follow(true); isVariable(source) {
			return arg
		}
	}
	return source
}

// statusFromConstructorField resolves a status argument shaped like `x.Field`
// (a selector on a variable) whose value was stored into that field by a
// constructor call — the common error-helper pattern:
//
//	e := NewAPIError("...", http.StatusUnauthorized) // struct field Code: code
//	RespondWithError(w, e)                            // w.WriteHeader(err.Code)
//
// It follows the provenance precisely, hop by hop: the selector's base
// variable up through any wrapper parameters to the local it aliases; that
// local's assignment from the constructor call; the constructor's return
// composite-literal field whose key matches the selector (`Code` ← the
// parameter `code`); and finally that parameter's actual argument at the
// constructor call site. Returns (status, true) only when every hop resolves
// to a single known HTTP status — any missing or ambiguous hop returns false
// (honest over wrong).
func (r *ResponsePatternMatcherImpl) statusFromConstructorField(arg *metadata.CallArgument, node TrackerNodeInterface) (int, bool) {
	if arg == nil || arg.GetKind() != metadata.KindSelector || arg.X == nil || arg.Sel == nil {
		return 0, false
	}
	fieldName := arg.Sel.GetName()
	if fieldName == "" || arg.X.GetKind() != metadata.KindIdent {
		return 0, false
	}
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok || impl.meta == nil {
		return 0, false
	}

	// 1. The selector's base variable, up through wrapper parameters to the
	//    local it aliases (err -> e), and the tracker node where it lives.
	baseVar, callerNode := resolveArgThroughParams(arg.X, node)
	if baseVar == nil || baseVar.GetKind() != metadata.KindIdent || callerNode == nil {
		return 0, false
	}
	callerEdge := callerNode.GetEdge()
	if callerEdge == nil {
		return 0, false
	}

	// 2. That local's latest assignment, which must come from a constructor call.
	//    Edge-first (assignmentsAt): the error variable may be assigned inside a
	//    returned handler closure, where its assignment is recorded on the call
	//    edge rather than a name-resolvable declared function's scope (#189).
	assigns := assignmentsAt(impl, callerEdge, baseVar.GetName())
	if len(assigns) == 0 {
		return 0, false
	}
	assign := assigns[len(assigns)-1]
	if assign.Value.GetKind() != metadata.KindCall || assign.CalleeFunc == "" {
		return 0, false
	}

	// 3. The constructor's return field matching the selector, and the actual
	//    argument bound to the parameter it assigns from, at the call site.
	statusArg, ok := constructorFieldArg(impl, callerEdge.Caller.ID(), assign.CalleeFunc,
		assign.CalleePkg, impl.GetString(assign.Value.Position), fieldName)
	if !ok {
		return 0, false
	}
	return r.schemaMapper.MapStatusCode(impl.GetArgumentInfo(statusArg))
}

// constructorFieldParam returns the parameter name a constructor's return
// composite-literal assigns into fieldName (e.g. for
// `return &APIError{Message: message, Code: code}` and fieldName "Code" it
// returns "code"). Empty when no return value is a composite literal keying
// that field to a bare parameter ident.
func constructorFieldParam(ctor *metadata.Function, fieldName string) string {
	for i := range ctor.ReturnVars {
		lit := compositeLitOf(&ctor.ReturnVars[i])
		if lit == nil {
			continue
		}
		for _, elt := range lit.Args {
			if elt == nil || elt.GetKind() != metadata.KindKeyValue {
				continue
			}
			key, val := elt.X, elt.Fun
			if key == nil || val == nil {
				continue
			}
			if key.GetKind() == metadata.KindIdent && key.GetName() == fieldName &&
				val.GetKind() == metadata.KindIdent {
				return val.GetName()
			}
		}
	}
	return ""
}

// statusesFromConstructorField is the one→many counterpart of
// statusFromConstructorField (issue #155): when the WriteHeader status argument
// (`err.Code`) resolves through the error constructor to a local variable whose
// value is set across switch/if branches, it fans that variable out to the set
// of concrete status codes the branches assign. residue is true when a branch
// is non-constant, so the caller keeps an honest `default` alongside the codes.
// Returns nil codes when the status is a single value (handled by the existing
// single-status path) or cannot be resolved to a branch variable.
func (r *ResponsePatternMatcherImpl) statusesFromConstructorField(arg *metadata.CallArgument, node TrackerNodeInterface) (codes []int, residue bool) {
	if arg == nil || arg.GetKind() != metadata.KindSelector || arg.X == nil || arg.Sel == nil {
		return nil, false
	}
	fieldName := arg.Sel.GetName()
	if fieldName == "" {
		return nil, false
	}
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok || impl.meta == nil {
		return nil, false
	}

	// The selector base up to its concrete producer (through wrapper params):
	// either the constructor call itself (inline `Respond(w, NewErr(...))`) or a
	// local variable assigned from it (`e := NewErr(...); Respond(w, e)`). The
	// tracker node's caller is the scope where the branch variable lives.
	base, baseNode := resolveArgThroughParams(arg.X, node)
	if base == nil || baseNode == nil || baseNode.GetEdge() == nil {
		return nil, false
	}
	scope := findFunction(impl.meta, impl.GetString(baseNode.GetEdge().Caller.Pkg), impl.GetString(baseNode.GetEdge().Caller.Name))
	if scope == nil {
		return nil, false
	}

	var calleeFunc, valPos string
	switch base.GetKind() {
	case metadata.KindCall:
		calleeFunc = calleeNameOf(base.Fun)
		valPos = impl.GetString(base.Position)
	case metadata.KindIdent:
		// Edge-first (assignmentsAt): the error variable may be assigned inside a
		// returned handler closure, where the assignment is recorded on the call
		// edge rather than a name-resolvable declared function's scope (#189).
		as := assignmentsAt(impl, baseNode.GetEdge(), base.GetName())
		if len(as) == 0 || as[len(as)-1].Value.GetKind() != metadata.KindCall {
			return nil, false
		}
		calleeFunc = as[len(as)-1].CalleeFunc
		valPos = impl.GetString(as[len(as)-1].Value.Position)
	default:
		return nil, false
	}
	if calleeFunc == "" {
		return nil, false
	}

	// The constructor's return field's parameter and the argument bound to it —
	// the branch variable (`statusCode`). Package-agnostic (calleeFunc came from
	// the resolved call, not a known package).
	statusArg, ok := constructorFieldArg(impl, baseNode.GetEdge().Caller.ID(), calleeFunc, "", valPos, fieldName)
	if !ok || statusArg.GetKind() != metadata.KindIdent {
		return nil, false
	}
	return r.expandVarStatuses(statusArg.GetName(), scope, impl)
}

// calleeNameOf returns the bare name of the function a call invokes, from the
// call's Fun. A same-package call (`NewErr(...)`) has a plain ident Fun whose
// name is the function; a cross-package call (`pkg.NewErr(...)`) has a selector
// Fun whose name lives in .Sel. Returns "" when neither yields a name.
func calleeNameOf(fun *metadata.CallArgument) string {
	if fun == nil {
		return ""
	}
	if name := fun.GetName(); name != "" {
		return name
	}
	if fun.GetKind() == metadata.KindSelector && fun.Sel != nil {
		return fun.Sel.GetName()
	}
	return ""
}

// calleePkgOf is calleeNameOf's package: the package a call's function is
// declared in, read from the selector's .Sel for a cross-package call
// (`http.StripPrefix`) and from the ident for a same-package one.
func calleePkgOf(fun *metadata.CallArgument) string {
	if fun == nil {
		return ""
	}
	if fun.GetKind() == metadata.KindSelector && fun.Sel != nil {
		if pkg := fun.Sel.GetPkg(); pkg != "" {
			return pkg
		}
	}
	return fun.GetPkg()
}

// findCallEdge returns the call-graph edge from callerID to a callee named
// calleeFunc, preferring the one at valPos (disambiguating repeated calls to the
// same function in one caller) and falling back to the first match. When
// calleePkg is non-empty the callee package must match too (disambiguating
// same-named constructors across packages); "" skips the package check.
func findCallEdge(impl *ContextProviderImpl, callerID, calleeFunc, calleePkg, valPos string) *metadata.CallGraphEdge {
	var first *metadata.CallGraphEdge
	// The caller's own bucket rather than the whole call graph. Measured on a
	// 163-route service, scanning every edge here — and building each one's
	// instance ID to compare it — was 13.4% of the run: 660ms of 4.9s, of which
	// 340ms was Call.ID assembling strings for edges that could not match.
	//
	// Buckets are appended in CallGraph order (see BuildCallGraphMaps), so the
	// first match is the same edge the scan returned. The lookup key is the
	// BASE id while callerID is the instance id — identical for a caller, whose
	// position is never recorded, except that a generic caller's instance id
	// carries its type arguments. Strip to the base to find the bucket, and
	// keep comparing the full id inside it so that distinction still decides.
	for _, e := range impl.meta.Callers[metadata.StripToBase(callerID)] {
		if e.Caller.ID() != callerID || impl.GetString(e.Callee.Name) != calleeFunc {
			continue
		}
		if calleePkg != "" && impl.GetString(e.Callee.Pkg) != calleePkg {
			continue
		}
		if valPos != "" && impl.GetString(e.Position) == valPos {
			return e
		}
		if first == nil {
			first = e
		}
	}
	return first
}

// compositeLitOf peels an optional address-of (`&T{...}`) and returns the
// composite literal, or nil when arg is not (a pointer to) one.
func compositeLitOf(arg *metadata.CallArgument) *metadata.CallArgument {
	if arg == nil {
		return nil
	}
	if arg.GetKind() == metadata.KindUnary && arg.X != nil {
		arg = arg.X
	}
	if arg.GetKind() == metadata.KindCompositeLit {
		return arg
	}
	return nil
}

// constructorFieldArg resolves a selector field on a value produced by a
// constructor call: given the constructor reachable from callerID as
// (calleeFunc, calleePkg) at valPos, it locates that call edge, maps fieldName
// to the constructor parameter its return composite assigns it from
// (constructorFieldParam), and returns the argument bound to that parameter at
// the call site. calleePkg disambiguates same-named constructors across packages
// ("" skips the check); valPos disambiguates repeated calls in one caller. This
// is the shared "constructor return field -> bound argument" tail of both the
// single-status (statusFromConstructorField) and one->many
// (statusesFromConstructorField) resolvers (issue #182).
func constructorFieldArg(impl *ContextProviderImpl, callerID, calleeFunc, calleePkg, valPos, fieldName string) (*metadata.CallArgument, bool) {
	ctorEdge := findCallEdge(impl, callerID, calleeFunc, calleePkg, valPos)
	if ctorEdge == nil || ctorEdge.ParamArgMap == nil {
		return nil, false
	}
	ctor := findFunctionByName(impl.meta, impl.GetString(ctorEdge.Callee.Pkg), calleeFunc)
	if ctor == nil {
		return nil, false
	}
	paramName := constructorFieldParam(ctor, fieldName)
	if paramName == "" {
		return nil, false
	}
	a, ok := ctorEdge.ParamArgMap[paramName]
	if !ok {
		return nil, false
	}
	return &a, true
}

// expandStatusesFromIdent walks the caller's function-level AssignmentMap
// for the given ident and returns the distinct status codes implied by the
// RHS calls of each assignment. For each assignment whose value is a call,
// the first argument that parses as a known HTTP status (via
// schemaMapper.MapStatusCode) is taken as that branch's status.
//
// Returns nil when:
//   - the arg is not a KindIdent,
//   - the caller function or its AssignmentMap can't be located, or
//   - fewer than two assignments exist (single-branch flows are left
//     untouched so existing latest-wins behaviour is preserved).
func (r *ResponsePatternMatcherImpl) expandStatusesFromIdent(arg *metadata.CallArgument, edge *metadata.CallGraphEdge) ([]int, bool) {
	assigns, impl := r.statusVarAssignments(arg, edge)
	if impl == nil {
		return nil, false
	}
	return r.statusesOfAssignments(assigns, impl)
}

// statusVarAssignments returns the assignments to a status variable that reach
// the call reading it: the enclosing function's (a closure's parent's
// included, see callerAssignmentMap), less the writes that cannot be its value
// there (assignmentsReaching). nil impl means there is nothing to read.
//
// Only reaching writes count, so `code := 200; code = 201; c.JSON(code, v)`
// is one status, not two alternatives (issue #579).
func (r *ResponsePatternMatcherImpl) statusVarAssignments(arg *metadata.CallArgument, edge *metadata.CallGraphEdge) ([]metadata.Assignment, *ContextProviderImpl) {
	if arg == nil || arg.GetKind() != metadata.KindIdent || edge == nil {
		return nil, nil
	}
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok || impl.meta == nil {
		return nil, nil
	}
	name := arg.GetName()
	am := callerAssignmentMap(impl, edge, name)
	if len(am[name]) == 0 {
		return nil, nil
	}
	file, line, col := positionOfInstanceID(edge.Callee.ID())
	assigns := am[name]
	// A parameter is not written by what writes a local of its name.
	if arg.Param {
		assigns = slices.DeleteFunc(slices.Clone(assigns), func(a metadata.Assignment) bool { return a.Shadow })
		if len(assigns) == 0 {
			return nil, nil
		}
	}
	return r.assignmentsReachingAt(assigns, codePos{file: file, line: line, col: col}), impl
}

// statusesFromSwitch lists the statuses a status argument can hold because the
// call sits in an arm of a switch over it: `case 401, 403:` around
// `c.JSON(code, v)`, or around a helper the code is passed to (issue #933).
// inFrame is false for the helper's caller. A case value that is no HTTP status
// (`case 0:`) is not one sent, so the arm then says nothing. Nor does it about a
// helper that overwrites the code it is given.
func statusesFromSwitch(arg *metadata.CallArgument, node TrackerNodeInterface) (codes []int, inFrame bool) {
	if arg == nil {
		return nil, false
	}
	known, inFrame := arg.Known, true
	// The nearest caller whose arm says so: what it was passed itself, further
	// up, is the value before its switch narrowed it.
	for hop := 0; known == nil && hop < paramHopLimit; hop++ {
		caller, at := paramViaParent(arg, node, true)
		if caller == nil {
			break
		}
		known, inFrame = caller.Known, false
		if at == nil {
			break
		}
		arg, node = keptInteger(caller), at
	}
	if known == nil {
		return nil, false
	}
	for _, code := range *known {
		if !isHTTPStatus(code) {
			return nil, false
		}
	}
	return *known, inFrame
}

// statusFromLocalVar resolves a status argument that is a local variable with
// exactly one value reaching the call (issue #579). A literal or constant
// argument resolved before this; a branch-assigned one with several values is
// expandStatusesFromIdent's, and anything not constant stays unresolved
// (golden rule #7).
//
// Only a CONSTANT value counts. statusCodeOfValue also reads a call, taking the
// one argument that parses as a status — right for an error constructor, whose
// own resolvers bind the field to it (statusFromConstructorField), and a guess
// anywhere else: `code := util.OptionalArg(status, http.StatusSeeOther)` holds
// the CALLER's status when one is passed, and reading it as 303 documented
// redirects that send 302 (measured on a large real project).
func (r *ResponsePatternMatcherImpl) statusFromLocalVar(arg *metadata.CallArgument, node TrackerNodeInterface) (int, bool) {
	if node == nil {
		return 0, false
	}
	assigns, impl := r.statusVarAssignments(arg, node.GetEdge())
	if impl == nil || len(assigns) == 0 {
		return 0, false
	}
	status, have := 0, false
	for i := range assigns {
		if assigns[i].Value.GetKind() == metadata.KindCall {
			return 0, false
		}
		// A value outside the status range is not a status: `code := 0`
		// above `if … { code = 201 }` is a sentinel, and its arm sends
		// something other than 201 (review of #586).
		s, ok := r.statusCodeOfValue(&assigns[i].Value, impl)
		if !ok || !isHTTPStatus(s) || (have && s != status) {
			return 0, false
		}
		status, have = s, true
	}
	return status, have
}

// isHTTPStatus reports whether a value read as a status is one: MapStatusCode
// parses any integer, so the zero value, or any count or sentinel a variable
// holds, would otherwise be documented as a response code. Out of range, it is
// a value that could not be read as a status, which is how callers treat it.
func isHTTPStatus(code int) bool {
	return code >= 100 && code < 600
}

// expandVarStatuses fans a variable's branch assignments in function fn out to
// the set of HTTP status codes it can hold: `statusCode = http.StatusNotFound`
// (a constant, in any branch of a switch/if) and `err = NewError(msg, 404)` (a
// constructor call carrying a status literal) both count. residue is true when
// at least one assignment is non-constant (its concrete code can't be pinned),
// so the caller can keep an honest `default` for it. Returns nil codes when the
// variable has fewer than two assignments — single-branch flows resolve through
// the normal latest-wins path and must not be split. Issues #39 and #155.
func (r *ResponsePatternMatcherImpl) expandVarStatuses(name string, fn *metadata.Function, impl *ContextProviderImpl) (codes []int, residue bool) {
	return r.statusesOfAssignments(fn.AssignmentMap[name], impl)
}

// statusesOfAssignments is expandVarStatuses over an assignment list already
// gathered (and, for a call site, narrowed to the writes reaching it).
func (r *ResponsePatternMatcherImpl) statusesOfAssignments(assigns []metadata.Assignment, impl *ContextProviderImpl) (codes []int, residue bool) {
	if len(assigns) < 2 {
		return nil, false
	}
	seen := make(map[int]struct{}, len(assigns))
	for i := range assigns {
		if s, ok := r.statusCodeOfValue(&assigns[i].Value, impl); ok && isHTTPStatus(s) {
			if _, dup := seen[s]; !dup {
				seen[s] = struct{}{}
				codes = append(codes, s)
			}
			continue
		}
		residue = true
	}
	return codes, residue
}

// statusCodeOfValue resolves a single assignment right-hand side to an HTTP
// status code: a constant / const-selector (`http.StatusNotFound`, `404`)
// directly, or a constructor call by taking the first argument that parses as a
// status literal (`NewError(msg, 404)`). Returns false for a non-constant value
// (a computed status that can't be pinned).
func (r *ResponsePatternMatcherImpl) statusCodeOfValue(value *metadata.CallArgument, impl *ContextProviderImpl) (int, bool) {
	if value == nil {
		return 0, false
	}
	// Not into a call: what it returns is not what it is given.
	// Nor to a variable, whose name can be that of a constant.
	if kept := keptInteger(value); kept.GetKind() != metadata.KindCall && !isVariable(kept) {
		value = kept
	}
	if value.GetKind() == metadata.KindCall {
		// Accept a constructor's status only when EXACTLY ONE argument parses as
		// a status — otherwise which numeric field is the HTTP status is a guess
		// (e.g. NewErr(retryAfter, code)), so keep it as an unresolved residue
		// rather than pick the first. Precise field→parameter resolution for the
		// multi-status case is handled by statusesFromConstructorField.
		found, count := 0, 0
		for _, a := range value.Args {
			if a == nil {
				continue
			}
			if s, ok := r.schemaMapper.MapStatusCode(impl.GetArgumentInfo(a)); ok {
				found = s
				count++
			}
		}
		if count == 1 {
			return found, true
		}
		return 0, false
	}
	return r.schemaMapper.MapStatusCode(impl.GetArgumentInfo(value))
}

// paramWireName resolves the name a client actually sends for this parameter.
//
// Only two things state it: a string literal (`c.QueryParam("page")`) or a
// constant this project declares (`Header.Get(csrf.CSRFHeader)`, resolved to
// "X-CSRF-Token" — what a client must actually send, not the Go identifier).
//
// Anything else leaves the name unknown: a constant from a package outside the
// analysed set, a field selector, a variable, a computed string. GetArgumentInfo
// renders those as the Go expression, which produced parameters like
// `in: header, name: github.com/labstack/echo.HeaderXRequestID` — a name no
// request can ever carry. Unknown means no parameter (golden rule #7), not a
// guess dressed up as one.
func (p *ParamPatternMatcherImpl) paramWireName(arg *metadata.CallArgument, node TrackerNodeInterface) (string, bool) {
	if arg == nil {
		return "", false
	}
	// A conversion changes the TYPE and never the string inside it, so
	// `Get(string(headerKind("X-Converted")))` is the name inside it — the same
	// rung the registration path walks (issue #433).
	if inner, ok := conversionOperand(arg); ok {
		return p.paramWireName(inner, node)
	}
	if value, ok := p.contextProvider.ConstantValue(arg); ok {
		return value, true
	}
	// A wrapper passes the name down as a parameter — `ReadImage(ctx, field)`
	// called as `ReadImage(c, "file")`. The literal is at the call site, so trace
	// the parameter to the argument bound there, the same way request bodies are
	// resolved through wrappers. Without this the name reads as the parameter's
	// TYPE ("string"), which is how a file part came out named `string`.
	if resolved, _ := resolveArgThroughParams(arg, node); resolved != nil && resolved != arg {
		if value, ok := p.contextProvider.ConstantValue(resolved); ok {
			return value, true
		}
	}
	// A field of a struct value: `Get(hdr.Config.Key)`.
	if value, ok := p.structFieldValue(arg, node); ok && value != "" {
		return value, true
	}
	// A local variable holding the name: `key := "X-Local"; r.Header.Get(key)`.
	//
	// This is the same value-resolution ladder a registration path walks
	// (issues #431 and #436), so it inherits the property that matters here:
	// every assignment the call can actually reach has to agree. A name
	// assigned once resolves; one the code rewrites on a branch stays
	// unresolved and the parameter is left out (issue #453).
	if value, ok := p.variableValue(arg, node, codePos{}, 0); ok && value != "" {
		return value, true
	}
	// An empty resolution is NOT a name. For a path the empty string is a
	// legitimate contribution (a zero-value URL prefix contributes nothing),
	// but a parameter needs something a client can send: emitting one with an
	// empty name produces a document that is invalid rather than approximate
	// (issue #452), so it stays unresolved and is dropped.
	return "", false
}

// resolveTypeOrigin traces the origin of a type through assignments and type parameters
func (r *ResponsePatternMatcherImpl) resolveTypeOrigin(arg *metadata.CallArgument, node TrackerNodeInterface, originalType string) string {
	// NEW: If the argument has resolved type information, use it
	if resolvedType := arg.GetResolvedType(); resolvedType != "" {
		return resolvedType
	}

	// If it's a generic type with a concrete resolution, use it
	if arg.IsGenericType && arg.GenericTypeName != -1 {
		if concreteType, exists := node.GetTypeParamMap()[arg.GetGenericTypeName()]; exists {
			return concreteType
		}
	}

	// Selector expression like `api.Message` — resolve the field's declared
	// type via metadata so the schema mapper doesn't $ref a nonexistent
	// "APIError.Message" pseudo-type.
	if arg.GetKind() == metadata.KindSelector {
		if t := resolveSelectorFieldType(arg, r.contextProvider); t != "" {
			return t
		}
	}

	// Original logic for type resolution
	if arg.GetKind() == metadata.KindIdent {
		// Check if this variable has assignments that might give us more type information
		edge := node.GetEdge()
		if assignments, exists := edge.AssignmentMap[arg.GetName()]; exists {
			for _, assignment := range assignments {
				if assignment.ConcreteType != 0 {
					concreteType := r.contextProvider.GetString(assignment.ConcreteType)
					if concreteType != "" {
						return concreteType
					}
				}
			}
		}
		// Interface-typed body: the concrete value is usually assigned in the
		// enclosing handler (`var a Animal = Dog{}; Encode(a)`), not on this
		// call's edge. Resolve it to the concrete type so the schema documents
		// Dog rather than the empty Animal interface.
		if concrete := r.concreteFromEnclosingFunc(arg, edge, originalType); concrete != "" {
			return concrete
		}
		// Interface-typed function parameter: the concrete value is bound at the
		// call site that entered the enclosing function (`writeAnimal(w, Dog{})`
		// with the response `Encode(v)` inside writeAnimal). Resolve the param to
		// that argument.
		if concrete := r.concreteFromParamBinding(arg, node, originalType); concrete != "" {
			return concrete
		}
	}

	return originalType
}

// concreteFromEnclosingFunc resolves an interface-typed body argument to the
// concrete type assigned to it in the enclosing handler. It only fires when the
// original type is a known interface and the enclosing function assigns exactly
// one concrete (non-interface) type to the variable — an ambiguous set of
// concrete assignments keeps the interface (honest over wrong).
func (r *BasePatternMatcher) concreteFromEnclosingFunc(arg *metadata.CallArgument, edge *metadata.CallGraphEdge, originalType string) string {
	if edge == nil {
		return ""
	}
	meta := edge.Callee.Meta
	if meta == nil || !isInterfaceTypeName(originalType, meta) {
		return ""
	}
	callerName := r.contextProvider.GetString(edge.Caller.Name)
	if callerName == "" {
		return ""
	}
	set := r.concreteSetFromEnclosingFunc(arg, edge, originalType)
	if len(set) == 1 {
		return set[0]
	}
	// Zero (nothing resolvable) or more than one (ambiguous) keeps the
	// interface. The ambiguous set is not discarded, though — callers that can
	// express polymorphism read it via concreteSetFromEnclosingFunc and emit
	// `oneOf` instead (issue #201).
	return ""
}

// concreteSetFromEnclosingFunc returns every distinct concrete type assigned to
// the variable in the enclosing handler, sorted.
//
// One element means the type is unambiguous and callers can narrow to it;
// several mean the payload is genuinely one of them, which `oneOf` expresses
// exactly where a bare interface schema (`{type: object}`) expresses nothing.
// The result is sorted because it reaches the output (golden rule #1).
func (r *BasePatternMatcher) concreteSetFromEnclosingFunc(arg *metadata.CallArgument, edge *metadata.CallGraphEdge, originalType string) []string {
	if edge == nil {
		return nil
	}
	meta := edge.Callee.Meta
	if meta == nil || !isInterfaceTypeName(originalType, meta) {
		return nil
	}
	callerName := r.contextProvider.GetString(edge.Caller.Name)
	if callerName == "" {
		return nil
	}
	fn := findFunctionByName(meta, r.contextProvider.GetString(edge.Caller.Pkg), callerName)
	if fn == nil {
		return nil
	}
	var set []string
	for _, a := range fn.AssignmentMap[arg.GetName()] {
		if a.ConcreteType == 0 {
			continue
		}
		ct := r.contextProvider.GetString(a.ConcreteType)
		if ct == "" || isInterfaceTypeName(ct, meta) {
			continue
		}
		if !slices.Contains(set, ct) {
			set = append(set, ct)
		}
	}
	if len(set) > 0 && !arg.Local && incomingReaches(meta, fn, arg.GetName(), callPoint(edge).pos) {
		return nil
	}
	slices.Sort(set)
	return set
}

// incomingReaches reports whether name is a parameter of fn that may still
// hold its caller's argument at use: no write to it that hands on something
// else runs on every path to the use.
//
//	func maybeWrap(w http.ResponseWriter, v Payload, wrap bool) {
//		if wrap {
//			v = Wrapper{Data: v}
//		}
//		_ = json.NewEncoder(w).Encode(v)
//	}
//
// The assignments list only the Wrapper, but the false branch encodes the
// caller's value, so the Wrapper is one of two candidates and narrowing to it
// is a guess. An unconditional `v = Wrapper{Data: v}` above the use leaves the
// Wrapper as the only value, and the narrowing stands — unless a write that
// hands the incoming value back runs after it and can reach the use:
//
//	out := v
//	v = Wrapper{Data: v}
//	if restore {
//		v = out
//	}
//
// A write the block facts cannot place counts as reaching every use, which
// keeps the narrowing as it was: missing facts must not change a spec.
func incomingReaches(meta *metadata.Metadata, fn *metadata.Function, name string, use codePos) bool {
	isParam := false
	for i := range fn.Signature.Args {
		if fn.Signature.Args[i].GetName() == name {
			isParam = true
			break
		}
	}
	if !isParam {
		return false
	}
	am := fn.AssignmentMap
	lookup := aliasWrites(meta, am, fn.Blocks)
	assigns := am[name]
	// last is the latest write that replaces the incoming value on every path
	// to the use; restores are the writes that hand it back and can reach it.
	var last codePos
	killed := false
	var restores []codePos
	for i := range assigns {
		if assigns[i].Shadow {
			continue
		}
		at := assignmentPos(meta, &assigns[i])
		value := assigns[i].Value
		if _, identity := paramIdentity(lookup, []string{name}, &value, &assigns[i], wrapperAssignHops-1, map[string]bool{name: true}); identity {
			if writeReachesUse(meta, &assigns[i], []codePos{use}, fn.Blocks) {
				restores = append(restores, at)
			}
			continue
		}
		if writeDominates(at, use, fn.Blocks) {
			if !at.valid() {
				return false
			}
			if !killed || last.beforeOrAt(at) {
				last, killed = at, true
			}
		}
	}
	if !killed {
		return true
	}
	for _, r := range restores {
		if r.valid() && r != last && last.beforeOrAt(r) {
			return true
		}
	}
	return false
}

// writeDominates reports whether a write at `at` runs on every path through
// the frame that reaches use: it is written above the use, and no region of
// the frame (an if arm, a case, a loop, a function literal) holds the write
// without also holding the use. Unplaceable positions answer true.
func writeDominates(at, use codePos, blocks []metadata.Block) bool {
	if !at.valid() || !use.valid() || at.file != use.file {
		return true
	}
	if !at.beforeOrAt(use) {
		return false
	}
	for _, b := range blocks {
		if b.Kind != metadata.BlockScope && blockContains(b, at) && !blockContains(b, use) {
			return false
		}
	}
	return true
}

// concreteFromParamBinding resolves an interface-typed parameter used as a
// response body to the concrete argument bound to it at the call site that
// entered the enclosing function. It walks up the tracker tree to the edge
// whose callee IS the enclosing function (the response edge's caller) — not the
// immediate parent, whose own parameters can shadow the name — and reads that
// edge's ParamArgMap. Non-interface / unresolvable arguments are ignored so the
// interface is kept.
func (r *BasePatternMatcher) concreteFromParamBinding(arg *metadata.CallArgument, node TrackerNodeInterface, originalType string) string {
	edge := node.GetEdge()
	if edge == nil {
		return ""
	}
	meta := edge.Callee.Meta
	if meta == nil || !isInterfaceTypeName(originalType, meta) {
		return ""
	}
	enclosing := edge.Caller.BaseID() // the function whose param `arg` is
	if enclosing == "" {
		return ""
	}
	p := enclosingFrame(node, enclosing, false)
	if p == nil {
		return ""
	}
	callerArg, ok := p.GetEdge().ParamArgMap[arg.GetName()]
	if !ok {
		return ""
	}
	// The binding is the parameter's value only while the function has not
	// overwritten it before the use, and only for an identifier that reads the
	// parameter — the rule the walk to the caller's argument already holds a
	// value role to (paramViaParent).
	if arg.Local || overwritesParam(edge.Caller, arg.GetName(), callPoint(edge).pos) {
		return ""
	}
	ct := r.contextProvider.GetArgumentInfo(&callerArg)
	if ct == "" || isInterfaceTypeName(ct, meta) {
		return ""
	}
	return ct
}

// concreteFromCalleeReturn resolves an interface-typed call result used as a
// response body to the concrete type the called function actually returns
// (`Encode(makeAnimal())` where makeAnimal() Animal { return Dog{} } → Dog). If
// the callee's captured return values name more than one concrete type it is
// ambiguous, so the interface is kept.
func (r *BasePatternMatcher) concreteFromCalleeReturn(arg *metadata.CallArgument, edge *metadata.CallGraphEdge, originalType string) string {
	if edge == nil || arg.Fun == nil {
		return ""
	}
	meta := edge.Callee.Meta
	if meta == nil || !isInterfaceTypeName(originalType, meta) {
		return ""
	}
	name := arg.Fun.GetName()
	if name == "" && arg.Fun.Sel != nil {
		name = arg.Fun.Sel.GetName()
	}
	fn := findFunctionByName(meta, arg.Fun.GetPkg(), name)
	if fn == nil {
		return ""
	}
	concrete := ""
	for i := range fn.ReturnVars {
		ct := r.contextProvider.GetArgumentInfo(&fn.ReturnVars[i])
		if ct == "" || isInterfaceTypeName(ct, meta) {
			continue
		}
		if concrete != "" && concrete != ct {
			return "" // more than one concrete type returned — ambiguous
		}
		concrete = ct
	}
	return concrete
}

// isInterfaceTypeName reports whether a type name resolves, in metadata, to an
// interface type.
func isInterfaceTypeName(typeName string, meta *metadata.Metadata) bool {
	if typeName == "" || meta == nil {
		return false
	}
	core := typemodel.Parse(typeName).Core()
	if core == nil {
		return false
	}
	t := typeByName(core.Pkg, core.Name, meta)
	return t != nil && getStringFromPool(meta, t.Kind) == "interface"
}

// ParamPatternMatcherImpl implements ParamPatternMatcher
type ParamPatternMatcherImpl struct {
	*BasePatternMatcher
	pattern ParamPattern
}

// NewParamPatternMatcher creates a new param pattern matcher
func NewParamPatternMatcher(pattern ParamPattern, cfg *APISpecConfig, contextProvider ContextProvider) *ParamPatternMatcherImpl {
	return &ParamPatternMatcherImpl{
		BasePatternMatcher: NewBasePatternMatcher(cfg, contextProvider),
		pattern:            pattern,
	}
}

// MatchNode checks if a node matches the param pattern
func (p *ParamPatternMatcherImpl) MatchNode(node TrackerNodeInterface) bool {
	if node == nil || node.GetEdge() == nil {
		return false
	}

	edge := node.GetEdge()

	// Where the call is MADE can be as decisive as what is called: an identical
	// registration in another package may not belong in this spec (issue #238).
	if !p.matchCallScope(edge, p.pattern.scope()) {
		return false
	}

	callName := p.contextProvider.GetString(edge.Callee.Name)

	// Check call regex
	if p.pattern.CallRegex != "" && !p.matchPattern(p.pattern.CallRegex, callName) {
		return false
	}

	// Check function name regex
	if p.pattern.FunctionNameRegex != "" {
		funcName := p.contextProvider.GetString(edge.Caller.Name)
		if !p.matchPattern(p.pattern.FunctionNameRegex, funcName) {
			return false
		}
	}

	// Check receiver type. Both the recorded receiver and the one the call
	// was written against are accepted — see recvForms (issue #260).
	if !matchesRecvType(p.contextProvider, &edge.Callee, p.pattern.RecvType, p.pattern.RecvTypeRegex) {
		return false
	}

	// The receiver type can be shared by both sides of an exchange
	// (net/http.Header), so where the receiver came from decides whether this
	// reads a request parameter at all.
	if p.pattern.ExcludeRecvOriginRegex != "" {
		re, err := cachedRegex(p.pattern.ExcludeRecvOriginRegex)
		if err == nil {
			for _, origin := range receiverOriginTypes(p.contextProvider, edge) {
				if re.MatchString(origin) {
					return false
				}
			}
		}
	}

	return true
}

// GetPattern returns the param pattern
func (p *ParamPatternMatcherImpl) GetPattern() interface{} {
	return p.pattern
}

// GetPriority returns the priority of this pattern
func (p *ParamPatternMatcherImpl) GetPriority() int {
	priority := 0
	if p.pattern.CallRegex != "" {
		priority += 10
	}
	if p.pattern.FunctionNameRegex != "" {
		priority += 5
	}
	if p.pattern.RecvTypeRegex != "" || p.pattern.RecvType != "" {
		priority += 3
	}
	return priority
}

// ExtractParam extracts parameter information from a matched node
func (p *ParamPatternMatcherImpl) ExtractParam(node TrackerNodeInterface, route *RouteInfo) *Parameter {
	// A marker call (ParseMultipartForm, MultipartForm) names no field: all it
	// establishes is that the body is multipart, which is a fact about the route
	// rather than a parameter. A handler that only calls ParseMultipartForm and
	// then reads r.FormValue must still document multipart/form-data, so this
	// records the fact and emits nothing (issue #207).
	if p.pattern.ParamIn == paramInMultipart {
		if route != nil {
			route.Multipart = true
		}
		return nil
	}

	// Per route, not in MatchNode: whether the receiver is the request can
	// depend on the binding of a parameter along THIS path (issue #552).
	if p.pattern.RequireRequestOrigin && p.readsOutsideRequest(node) {
		return nil
	}

	param := &Parameter{
		In: p.pattern.ParamIn,
	}

	edge := node.GetEdge()
	if len(edge.Args) > p.pattern.ParamArgIndex {
		name, known := p.paramWireName(edge.Args[p.pattern.ParamArgIndex], node)
		if !known {
			// The wire name is what the client sends; when the argument does not
			// state it — a constant from a package outside the analysed set, a
			// variable, a computed string — there is no honest parameter to
			// document. Emitting the Go expression instead produced parameters
			// like `in: header, name: github.com/labstack/echo.HeaderXRequestID`,
			// which no request can ever match (golden rule #7).
			return nil
		}
		param.Name = name
	}

	// A file part implies the media type as well as the property: no framework
	// exposes FormFile for anything but a multipart body.
	if p.pattern.ParamIn == paramInFormFile {
		if route != nil {
			route.Multipart = true
		}
		// OpenAPI describes an uploaded file as a binary string, whatever the Go
		// side hands back (multipart.File, *multipart.FileHeader, fiber's
		// *multipart.FileHeader), so the argument type is not consulted.
		param.Schema = &Schema{Type: "string", Format: "binary"}
		return param
	}

	if p.pattern.TypeFromArg && len(edge.Args) > p.pattern.TypeArgIndex {
		arg := edge.Args[p.pattern.TypeArgIndex]
		paramType := p.contextProvider.GetArgumentInfo(arg)

		// Check if this is a literal value - if so, determine appropriate type
		if arg.GetKind() == metadata.KindLiteral {
			// For literal values, determine the appropriate type based on the value
			paramType = determineLiteralType(paramType)
		} else {
			// Trace type origin for non-literal arguments
			paramType = p.resolveTypeOrigin(arg, node, paramType)

			// Apply dereferencing if needed
			if p.pattern.Deref && strings.HasPrefix(paramType, "*") {
				paramType = strings.TrimPrefix(paramType, "*")
			}
		}

		schema := mapGoTypeForRoute(route.UsedTypes, paramType, route.Metadata, p.cfg)
		param.Schema = schema
	}

	// Ensure all parameters have a schema - default to string if none specified
	if param.Schema == nil {
		param.Schema = &Schema{Type: "string"}
	}

	// A multi-value accessor documents the same parameter, repeated. The schema
	// becomes an array of what one occurrence holds; OpenAPI's default style for
	// query and header already describes the repeated-key form (issue #365).
	if p.pattern.Multi {
		param.Schema = &Schema{Type: "array", Items: param.Schema}
	}

	// A fallback the handler supplies is both a `default` and the reason the
	// parameter is not required: the code has said what it does when the client
	// omits it (issue #365). One value is no default for a list of them.
	if idx := p.pattern.DefaultArgIndex; idx > 0 && idx < len(edge.Args) && !p.pattern.Multi {
		if value, ok := p.contextProvider.ConstantValue(edge.Args[idx]); ok {
			param.Schema.Default = strings.Trim(value, "\"`")
		}
	}

	// Ensure path parameters are always required
	if p.pattern.ParamIn == "path" {
		param.Required = true
		// What the ROUTER enforces beats what the accessor returns. Every
		// framework's path accessor hands back a string — `c.Params("id")` is
		// string even when the route is `:id<int>` — so the accessor's type is a
		// fact about the API surface, not about the value, and the constraint is
		// the only statement of what the value may be (issue #357).
		if route != nil {
			applyPathConstraint(param, route.Path)
		}
	}
	if parse := edge.ParsedBy; parse != nil &&
		(!parse.ReturnsError || route != nil && handlerMakes(route, edge)) {
		applyParsedType(param, parse)
	}
	if p.pattern.TypeParam != "" {
		applyTypeArgument(param, node.GetTypeParamMap()[p.pattern.TypeParam])
	}

	return param
}

// applyPathConstraint refines a path parameter with what the route pattern
// states about it. Fields the constraint does not mention are left alone.
func applyPathConstraint(param *Parameter, rawPath string) {
	c, ok := pathParamConstraints(rawPath)[param.Name]
	if !ok || !c.described {
		return
	}
	if param.Schema == nil {
		param.Schema = c.clone()
		return
	}
	// The mapped schema may be shared: a typeMapping entry hands the same
	// *Schema to every use of its type, so refining it in place would rewrite
	// that type for every other route and field. Only scalar fields change
	// below, so a shallow copy is enough.
	own := *param.Schema
	param.Schema = &own
	from := c.schema
	if from.Type != "" {
		// A format belongs to the type it was mapped with: an accessor typed
		// int64 carries `format: int64`, which a constraint retyping the value
		// to string must not keep (issue #915).
		if from.Type != param.Schema.Type {
			param.Schema.Format = ""
		}
		param.Schema.Type = from.Type
	}
	if from.Format != "" {
		param.Schema.Format = from.Format
	}
	if from.Pattern != "" {
		param.Schema.Pattern = from.Pattern
	}
	if from.MinLength != nil {
		param.Schema.MinLength = intBound(*from.MinLength)
	}
	if from.MaxLength != nil {
		param.Schema.MaxLength = intBound(*from.MaxLength)
	}
	if from.Minimum != nil {
		param.Schema.Minimum = floatBound(*from.Minimum)
	}
	if from.Maximum != nil {
		param.Schema.Maximum = floatBound(*from.Maximum)
	}
}

// resolveTypeOrigin traces the origin of a type through assignments and type parameters
func (p *ParamPatternMatcherImpl) resolveTypeOrigin(arg *metadata.CallArgument, node TrackerNodeInterface, originalType string) string {
	// NEW: If the argument has resolved type information, use it
	if resolvedType := arg.GetResolvedType(); resolvedType != "" {
		return resolvedType
	}

	// If it's a generic type with a concrete resolution, use it
	if arg.IsGenericType && arg.GenericTypeName != -1 {
		if concreteType, exists := node.GetTypeParamMap()[arg.GetGenericTypeName()]; exists {
			return concreteType
		}
	}

	// Selector expression — resolve via metadata field lookup.
	if arg.GetKind() == metadata.KindSelector {
		if t := resolveSelectorFieldType(arg, p.contextProvider); t != "" {
			return t
		}
	}

	// Original logic for type resolution
	if arg.GetKind() == metadata.KindIdent {
		// Check if this variable has assignments that might give us more type information
		edge := node.GetEdge()
		if assignments, exists := edge.AssignmentMap[arg.GetName()]; exists {
			for _, assignment := range assignments {
				if assignment.ConcreteType != 0 {
					concreteType := p.contextProvider.GetString(assignment.ConcreteType)
					if concreteType != "" {
						return concreteType
					}
				}
			}
		}
	}

	return originalType
}

// OverrideApplierImpl implements OverrideApplier
type OverrideApplierImpl struct {
	cfg *APISpecConfig
}

// NewOverrideApplier creates a new override applier
func NewOverrideApplier(cfg *APISpecConfig) *OverrideApplierImpl {
	return &OverrideApplierImpl{
		cfg: cfg,
	}
}

// ApplyOverrides applies manual overrides to route info.
func (o *OverrideApplierImpl) ApplyOverrides(routeInfo *RouteInfo) {
	if o == nil || o.cfg == nil || routeInfo == nil {
		return
	}
	short := *routeInfo
	short.Function = simpleReceiverArgs(routeInfo.Function)
	for _, override := range o.cfg.Overrides {
		if !overrideMatchesRoute(override.FunctionName, routeInfo) && !overrideMatchesRoute(override.FunctionName, &short) {
			continue
		}
		if override.Summary != "" {
			routeInfo.Summary = override.Summary
		}
		if override.Description != "" {
			routeInfo.Description = override.Description
		}
		if len(override.Tags) > 0 {
			routeInfo.Tags = override.Tags
		}
		switch {
		case override.ResponseStatus > 0:
			if routeInfo.Response == nil {
				routeInfo.Response = map[string]*ResponseInfo{}
			}
			key := strconv.Itoa(override.ResponseStatus)
			res := routeInfo.Response[key]
			if res == nil {
				res = &ResponseInfo{StatusCode: override.ResponseStatus}
				routeInfo.Response[key] = res
			} else {
				res.StatusCode = override.ResponseStatus
			}
			if override.ResponseType != "" {
				o.applyResponseType(routeInfo, res, override.ResponseType)
			}
		case override.ResponseType != "":
			for _, res := range o.responseTypeTargets(routeInfo) {
				o.applyResponseType(routeInfo, res, override.ResponseType)
			}
		}
	}
}

// HasOverride checks if there's an override for a function.
func (o *OverrideApplierImpl) HasOverride(functionName string) bool {
	if o == nil || o.cfg == nil || functionName == "" {
		return false
	}
	norm := strings.ReplaceAll(functionName, TypeSep, ".")
	short := strings.ReplaceAll(simpleReceiverArgs(functionName), TypeSep, ".")
	for _, override := range o.cfg.Overrides {
		if matchQualifiedName(norm, override.FunctionName) || matchQualifiedName(short, override.FunctionName) {
			return true
		}
	}
	return false
}

// responseTypeTargets selects the response(s) a status-less responseType
// override updates: the 2xx success response(s) when any exist (leaving 4xx/5xx
// error bodies untouched), otherwise the existing responses, or a fresh
// response at the configured default status when the route has none.
func (o *OverrideApplierImpl) responseTypeTargets(routeInfo *RouteInfo) []*ResponseInfo {
	var twoXX, all []*ResponseInfo
	for _, k := range slices.Sorted(maps.Keys(routeInfo.Response)) {
		res := routeInfo.Response[k]
		if res == nil {
			continue
		}
		all = append(all, res)
		code := res.StatusCode
		if code <= 0 {
			code, _ = strconv.Atoi(k)
		}
		if code >= 200 && code < 300 {
			twoXX = append(twoXX, res)
		}
	}
	if len(twoXX) > 0 {
		return twoXX
	}
	if len(all) > 0 {
		return all
	}
	status := o.defaultResponseStatus()
	res := &ResponseInfo{StatusCode: status}
	if routeInfo.Response == nil {
		routeInfo.Response = map[string]*ResponseInfo{}
	}
	routeInfo.Response[strconv.Itoa(status)] = res
	return []*ResponseInfo{res}
}

func (o *OverrideApplierImpl) applyResponseType(routeInfo *RouteInfo, res *ResponseInfo, rawType string) {
	bodyType := qualifyOverrideType(rawType, routeInfo)
	prevBody := res.BodyType
	prevOneOf := res.OneOfTypes
	if routeInfo.UsedTypes == nil {
		routeInfo.UsedTypes = map[string]*Schema{}
	}
	res.BodyType = preprocessingBodyType(bodyType)
	res.OneOfTypes = nil
	res.Alternates = nil
	if res.ContentType == "" {
		res.ContentType = o.defaultResponseContentType()
	}
	res.Schema = mapGoTypeForRoute(routeInfo.UsedTypes, bodyType, routeInfo.Metadata, o.cfg)
	pruneReplacedUsedTypes(routeInfo, prevBody, prevOneOf)
}

func (o *OverrideApplierImpl) defaultResponseContentType() string {
	if o != nil && o.cfg != nil && o.cfg.Defaults.ResponseContentType != "" {
		return o.cfg.Defaults.ResponseContentType
	}
	return defaultResponseContentType
}

func (o *OverrideApplierImpl) defaultResponseStatus() int {
	if o != nil && o.cfg != nil && o.cfg.Defaults.ResponseStatus > 0 {
		return o.cfg.Defaults.ResponseStatus
	}
	return http.StatusOK
}

// overrideMatchesRoute reports whether overrideName names route's handler, in
// full import-path form, package-qualified form (`pkg.GetUser`, either by path
// suffix or declared Go package name), receiver-qualified form (`Handler.Login`),
// or as a bare function or method name (`GetUser`). A local variable or
// anonymous literal never matches a declared handler's override (issue #874).
func overrideMatchesRoute(overrideName string, route *RouteInfo) bool {
	if overrideName == "" || route == nil || route.Function == "" {
		return false
	}
	if route.HandlerVariable || route.HandlerUnbound || route.HandlerNone {
		return false
	}
	if overrideName == route.Function {
		return true
	}
	decl := handlerDeclName(route)
	if decl == "" || strings.HasPrefix(decl, "FuncLit:") {
		return false
	}
	// A handler read from a struct field renders as its field path
	// (`Deps.Handler.List`, `Deps` a type in the route's package). A suffix
	// starting inside that path would read the field name as a receiver type, so
	// the path matches only names covering all of it; the declared receiver is
	// matched below.
	i := strings.LastIndexByte(decl, '.')
	fieldPath := false
	if i >= 0 && route.Metadata != nil {
		if j := strings.LastIndexByte(decl[:i], '.'); j >= 0 {
			fieldPath = findType(route.Metadata, route.Package, decl[:j]) != nil
		}
	}
	matchDecl := func(qualified string) bool {
		return matchQualifiedName(qualified, overrideName) && (!fieldPath || len(overrideName) >= len(decl))
	}
	canonical := decl
	if route.Package != "" && !strings.HasPrefix(decl, route.Package+".") {
		canonical = route.Package + "." + decl
	}
	if matchDecl(canonical) {
		return true
	}
	var declaredPkg string
	if route.Metadata != nil && route.Package != "" {
		declaredPkg = route.Metadata.PackageDeclaredName(route.Package)
		if declaredPkg != "" && matchDecl(declaredPkg+"."+decl) {
			return true
		}
	}
	if i >= 0 && route.Metadata != nil {
		if recv := receiverTypeName(route.Metadata, route.Package, decl[:i]); recv != "" && recv != decl[:i] {
			methodDecl := recv + decl[i:]
			full := methodDecl
			if route.Package != "" {
				full = route.Package + "." + methodDecl
			}
			if matchQualifiedName(full, overrideName) {
				return true
			}
			if declaredPkg != "" && matchQualifiedName(declaredPkg+"."+methodDecl, overrideName) {
				return true
			}
		}
	}
	return false
}

// matchQualifiedName matches target against full either identically or as a
// suffix preceded by '.' or '/'.
func matchQualifiedName(full, target string) bool {
	if target == "" {
		return false
	}
	if full == target {
		return true
	}
	if len(full) <= len(target) || !strings.HasSuffix(full, target) {
		return false
	}
	sep := full[len(full)-len(target)-1]
	return sep == '.' || sep == '/'
}

// qualifyOverrideType resolves a bare or short-qualified Go type written in an
// override against the route's package and metadata when unambiguous, so a bare
// `User` or `gin.User` reuses the package's declared component rather than
// registering a second short-named schema.
func qualifyOverrideType(goType string, route *RouteInfo) string {
	if route == nil || route.Metadata == nil || goType == "" {
		return goType
	}
	canon := canonicalPackageQualifier(goType, route.Metadata)
	if canon != goType {
		return canon
	}
	if route.Package == "" {
		return goType
	}
	// Clone before mutating: TypeRefs are shared (golden rule #2).
	c := typemodel.Parse(goType).Clone()
	if !qualifyOverrideRef(c, route) {
		return goType
	}
	return c.String()
}

// qualifyOverrideRef sets route's package on each named type in ref, through
// pointer, slice, array, chan and map constructors (key and value), that is
// bare or qualified by the package's base name and declared there. It reports
// whether anything changed.
func qualifyOverrideRef(ref *typemodel.TypeRef, route *RouteInfo) bool {
	core := ref.Core()
	if core == nil {
		return false
	}
	if core.Kind == typemodel.KindMap {
		key := qualifyOverrideRef(core.Key, route)
		elem := qualifyOverrideRef(core.Elem, route)
		return key || elem
	}
	if !core.IsNamed() || metadata.IsPrimitiveType(core.Name) || core.Name == "any" {
		return false
	}
	if core.Pkg == "" || (!strings.Contains(core.Pkg, "/") && packageBaseName(route.Package) == core.Pkg) {
		if route.Metadata.TypeInPackage(route.Package, core.Name) != nil {
			core.Pkg = route.Package
			return true
		}
	}
	return false
}

// pruneReplacedUsedTypes drops component keys from route.UsedTypes that belonged
// only to the response body an override just replaced. A key the route's
// remaining schemas still reach through a $ref (an Envelope whose field is the
// replaced User) stays: component generation reuses a cached schema without
// re-registering what it references.
func pruneReplacedUsedTypes(route *RouteInfo, prevBody string, prevOneOf []string) {
	if route == nil || len(route.UsedTypes) == 0 {
		return
	}
	referenced := referencedComponents(route)
	stillUsed := func(name string) bool {
		if referenced[schemaComponentNameReplacer.Replace(strings.TrimPrefix(name, "*"))] {
			return true
		}
		if name == "" {
			return true
		}
		if route.Request != nil {
			if route.Request.BodyType == name || slices.Contains(route.Request.OneOfTypes, name) {
				return true
			}
		}
		for _, r := range route.Response {
			if r != nil && (r.BodyType == name || slices.Contains(r.OneOfTypes, name)) {
				return true
			}
		}
		return false
	}
	if prevBody != "" && !stillUsed(prevBody) {
		delete(route.UsedTypes, prevBody)
	}
	for _, t := range prevOneOf {
		if !stillUsed(t) {
			delete(route.UsedTypes, t)
		}
	}
}

// referencedComponents returns the component names reachable through $refs
// from route's request, response and parameter schemas, following each ref
// into the schemas cached under route.UsedTypes.
func referencedComponents(route *RouteInfo) map[string]bool {
	cached := map[string][]*Schema{}
	for key, s := range route.UsedTypes {
		if s != nil {
			name := schemaComponentNameReplacer.Replace(strings.TrimPrefix(key, "*"))
			cached[name] = append(cached[name], s)
		}
	}
	refs := map[string]bool{}
	seen := map[*Schema]bool{}
	var walk func(s *Schema)
	walk = func(s *Schema) {
		if s == nil || seen[s] {
			return
		}
		seen[s] = true
		if name, ok := componentSchemaName(s.Ref); ok && !refs[name] {
			refs[name] = true
			for _, c := range cached[name] {
				walk(c)
			}
		}
		for _, p := range s.Properties {
			walk(p)
		}
		walk(s.Items)
		walk(s.AdditionalProperties)
		walk(s.Not)
		for _, list := range [][]*Schema{s.AllOf, s.OneOf, s.AnyOf} {
			for _, member := range list {
				walk(member)
			}
		}
	}
	if route.Request != nil {
		walk(route.Request.Schema)
	}
	for _, r := range route.Response {
		if r != nil {
			walk(r.Schema)
		}
	}
	for i := range route.Params {
		walk(route.Params[i].Schema)
	}
	return refs
}

// otherMediaType reports whether two fragments of one status describe DIFFERENT
// representations rather than competing descriptions of the same one.
//
// Both must actually be resolved: a fragment with no body is not a
// representation, and letting one in would advertise a media type the handler
// never writes. A body of BYTES under a media type the handler states is one —
// it has no Go type, but it is exactly what goes on the wire, so
// `c.Data(200, "application/pdf", b)` beside `c.JSON(200, invoice)` is the
// negotiated endpoint's two representations, not a JSON body and noise.
func otherMediaType(cur, next *ResponseInfo) bool {
	if cur == nil || next == nil {
		return false
	}
	if cur.ContentType == "" || next.ContentType == "" || cur.ContentType == next.ContentType {
		return false
	}
	return isRepresentation(cur) && isRepresentation(next)
}

// bodyless reports whether a fragment describes no body at all: neither a Go
// type nor a schema — a status write.
func bodyless(r *ResponseInfo) bool {
	return r.BodyType == "" && r.Schema == nil
}

// isRepresentation reports whether a fragment describes a body that is
// written: a resolved Go type, or bytes under a stated media type.
func isRepresentation(r *ResponseInfo) bool {
	return r.BodyType != "" || (r.MediaTypeDeclared && isBinarySchema(r.Schema))
}

// isBinarySchema reports whether a schema says "bytes".
func isBinarySchema(s *Schema) bool {
	return s != nil && s.Type == "string" && s.Format == "binary"
}

// addAlternateMediaType records next's representation on cur.
//
// cur keeps the primary pair, so which fragment is "first" decides only the
// order the media types are written in, never whether one survives. Sorted
// iteration in the mapper makes the emitted document independent of that
// anyway (golden rule #1).
func addAlternateMediaType(cur, next *ResponseInfo) *ResponseInfo {
	merged := *cur
	merged.Alternates = make(map[string]*Schema, len(cur.Alternates)+1)
	for ct, s := range cur.Alternates {
		merged.Alternates[ct] = s
	}
	// next may itself have collected alternates already — three representations
	// arrive as two merges.
	for ct, s := range next.Alternates {
		if ct != merged.ContentType {
			addAlternateSchema(merged.Alternates, ct, s)
		}
	}
	if next.ContentType != merged.ContentType {
		addAlternateSchema(merged.Alternates, next.ContentType, next.Schema)
	}
	// Every alternate's type is recorded, because component collection reads
	// OneOfTypes (or BodyType), never the alternate schemas — so a `$ref` that
	// only ever appears under a second media type would name a component
	// nothing registered, and dangle.
	merged.OneOfTypes = appendUniqueStrings(merged.OneOfTypes, alternateBodyTypes(cur, next)...)
	return &merged
}

// addAlternateSchema records one representation, COMPOSING with whatever that
// media type already holds rather than replacing it.
//
// One media type can carry more than one body — `application/xml` for the item
// on success and for the error on failure — and the two arrive as separate
// fragments. Overwriting kept whichever came last, so a third fragment silently
// deleted the second: JSON Item, XML Item, XML Error documented the XML error
// alone (CodeRabbit on #470). anyOf, for the same reason
// mergeResponseAlternatives uses it — these are what the status MAY carry, not
// a claim that they are mutually exclusive.
func addAlternateSchema(into map[string]*Schema, ct string, add *Schema) {
	// Only nil means no schema. An explicit {} is a real alternative:
	// an any payload can be a value the other bodies exclude (#913).
	if add == nil {
		return
	}
	existing, ok := into[ct]
	if !ok || existing == nil {
		into[ct] = add
		return
	}
	// Compare against the MEMBERS of a composition already stored, not the
	// composition as a whole. Handing the stored anyOf to
	// mergeResponseAlternatives lost its member types, so a body already in it
	// never looked represented and was wrapped once per repeat — a gitea
	// handler writing HTML with JSON fallbacks nested one error body 2,585
	// levels deep, and Swagger UI refused the document (maxDepth 100).
	members := []*Schema{existing}
	if isPureAnyOf(existing) {
		members = existing.AnyOf
	}
	for _, m := range members {
		if sameRenderedBody(m, add) {
			return // the same representation again
		}
	}
	into[ct] = &Schema{AnyOf: append(append([]*Schema{}, members...), add)}
}

// isPureAnyOf reports whether a schema is nothing but an anyOf, so its members
// can be extended in place of wrapping it. A composition carrying anything
// else — a description, a nullable wrapper's siblings — is kept whole.
func isPureAnyOf(s *Schema) bool {
	return s != nil && len(s.AnyOf) > 0 && reflect.DeepEqual(*s, Schema{AnyOf: s.AnyOf})
}

// alternateBodyTypes lists the Go types two merging fragments describe, so none
// is lost to component collection.
func alternateBodyTypes(cur, next *ResponseInfo) []string {
	var out []string
	for _, r := range []*ResponseInfo{cur, next} {
		if r == nil {
			continue
		}
		if r.BodyType != "" {
			out = append(out, r.BodyType)
		}
		out = append(out, r.OneOfTypes...)
	}
	return out
}

// fwdFrame is a forwarding frame: the call, or chain of calls, whose arguments
// decide the values a forwarding call passes on. at is the call that opened or
// last extended it; id is 0 when at alone is the frame and names an interned
// chain otherwise (composeFrame), links calls long. bind says which of the
// frame's arguments the current function's parameters hold: 0 when they are
// the frame call's own parameters, an interned binding (rebind) below a
// forward-only call. The zero value is no frame.
type fwdFrame struct {
	at    TrackerNodeInterface
	id    int32
	links int32
	bind  int32
}

// maxFrameLinks bounds how many calls a frame chain names: the newest ones,
// since a forwarded value is resolved upward through at most that many hops
// (resolveArgThroughParams) and a call further up decides nothing a route
// could show. A cap is what lets a walk over a cycle of calls that each
// forward and add still repeat a key and stop.
const maxFrameLinks = 8

// identity names the frame in a visit key: at's own key for a single call, the
// interned chain's number otherwise, and the binding it is read through. Either
// way it is O(1) in the chain length.
func (f fwdFrame) identity() string {
	id := f.at.GetKey()
	if f.id != 0 {
		id = "#" + strconv.Itoa(int(f.id))
	}
	if f.bind != 0 {
		id += "/" + strconv.Itoa(int(f.bind))
	}
	return id
}

// fwdLink is one step of an interned frame chain: the frame below which a
// call extended it, the binding it was read through, and that call's key.
// upKey names a single-call frame and up an interned one, so composing never
// renders the chain.
type fwdLink struct {
	up     int32
	upKey  string
	upBind int32
	at     string
}

// forwardingFrames returns the frame node's own values are read from (read,
// the zero frame when node forwards nothing) and the frame node hands its
// children (own). parentFrame is the frame node's parent handed down; the
// zero frame (a walk root, or a subtree entered out of containment) restarts
// at node.
//
// A forwarded argument's value is bound one call up, and if that call forwards
// it too, one more, until a call passes something of its own — a literal, a
// local, a field. That call is the frame: two nodes reached through different
// ones may register different routes even when everything below the frame is
// the same code. A call that forwards nothing opens a frame of its own; one
// that only forwards stays in its parent's.
//
// A call that forwards some arguments and passes others of its own belongs to
// both: its forwarded values come from the frame above, and the values it
// adds are its own. Its children read from the chain of the two. Taking
// either alone drops a route —
//
//	func UFwd(g *gin.RouterGroup, p string) { UInner(g, p) }
//	func Top(g *gin.RouterGroup)            { UFwd(g, "/a"); UFwd(g, "/b") }
//
// — the frame above alone makes both UFwd calls one invocation and /b is never
// walked; the UFwd call alone makes Top(ga) and Top(gb) one invocation when
// Top's own values decide a route too.
//
// A call that only forwards stays in its parent's frame but may still choose
// among its values —
//
//	func BFwd(g *gin.RouterGroup, p string)    { BInner(g, p) }
//	func BTop(g *gin.RouterGroup, a, b string) { BFwd(g, a); BFwd(g, b) }
//
// — and the two BFwd calls read the same frame through different bindings, so
// own carries the binding along (rebind). Two calls that bind alike, the
// common case of helpers each passing the same router on, keep one identity
// and the walk still deduplicates their shared subtrees.
//
// A route registration also forwards when the value is read by its chain
// rather than by the call itself — `router.HandleFunc("/x", h).Methods(m)`
// inside `reg(m string)`. The tracker lists `.Methods(m)` under the head, and
// the head's walk reads the verb from it, so it is the head that must tell
// `reg("PUT")` from `reg("PATCH")`: read alone, its literal arguments made
// every invocation one, and the second verb was never documented (#694).
// Only route registrations are asked, so no other node's children are
// materialised for it.
//
// So does a call whose result is kept in a variable the function registers
// through: `q := r.With(mw); q.Get(p, h)` lists the Get under the With, which
// passes no parameter itself but stands between the Get and the call that
// bound p (heldForwardsParam, #1247).
//
// A call that already forwards can still be that producer. `newRegistrar(r)`
// passes only r, but `q.Register(a, h)` on the value it returns reads a.
// Treated as forward-only, its binding keeps r and drops a, and the second
// path is never documented. When a held call reads a parameter the producer
// did not pass on, the producer forwards and adds.
func (e *Extractor) forwardingFrames(node TrackerNodeInterface, parentFrame fwdFrame) (read, own fwdFrame) {
	if parentFrame.at == nil {
		return fwdFrame{}, fwdFrame{at: node}
	}
	forwards, adds := forwardsParam(node)
	if !forwards && (len(e.routeMatchersFor(node)) > 0 && chainForwardsParam(node) || heldForwardsParam(node)) {
		forwards, adds = true, true
	} else if forwards && !adds && heldForwardsParam(node) {
		// The call forwards, and a call on the value it produced reads another
		// parameter. Its forward-only binding would drop that parameter.
		adds = true
	}
	switch {
	case !forwards:
		return fwdFrame{}, fwdFrame{at: node}
	case !adds:
		own := parentFrame
		own.bind = e.rebind(node, parentFrame.bind)
		return parentFrame, own
	default:
		return parentFrame, e.composeFrame(parentFrame, node)
	}
}

// composeFrame extends frame by node, interning the chain so it is named in
// O(1) however many calls contributed to it. A chain at maxFrameLinks drops
// its oldest call to make room: node is the call nearest the registration, so
// it is the one that tells two invocations apart, and keeping it is what
// documents FwdN(g, "/a") and FwdN(g, "/b") nine forwarding calls deep.
func (e *Extractor) composeFrame(frame fwdFrame, node TrackerNodeInterface) fwdFrame {
	link := fwdLink{up: frame.id, upBind: frame.bind, at: node.GetKey()}
	links := frame.links + 1
	if frame.links >= maxFrameLinks {
		link.up = e.trimOldest(frame.id)
		links = frame.links
	}
	if link.up == 0 {
		link.upKey = frame.at.GetKey()
	}
	return fwdFrame{at: node, id: e.internFrame(link), links: links}
}

// internFrame names a frame chain by the link that last extended it.
func (e *Extractor) internFrame(link fwdLink) int32 {
	if id, ok := e.fwdFrames[link]; ok {
		return id
	}
	if e.fwdFrames == nil {
		e.fwdFrames = make(map[fwdLink]int32)
	}
	e.fwdChains = append(e.fwdChains, link)
	id := int32(len(e.fwdChains))
	e.fwdFrames[link] = id
	return id
}

// trimOldest returns the chain id names without its oldest call: 0 when only
// the newest call is left, which is then a single-call frame. It rebuilds the
// chain link by link, at most maxFrameLinks deep, and memoizes the result, so
// a walk that keeps a chain at the cap pays it once per chain.
func (e *Extractor) trimOldest(id int32) int32 {
	if t, ok := e.fwdTrimmed[id]; ok {
		return t
	}
	l := e.fwdChains[id-1]
	var t int32
	if l.up != 0 {
		below := fwdLink{up: e.trimOldest(l.up), upBind: l.upBind, at: l.at}
		if below.up == 0 {
			below.upKey = e.fwdChains[l.up-1].at
		}
		t = e.internFrame(below)
	}
	if e.fwdTrimmed == nil {
		e.fwdTrimmed = make(map[int32]int32)
	}
	e.fwdTrimmed[id] = t
	return t
}

// rebind returns the binding of node's parameters to frame arguments, given
// the binding up of the function node is called from. node only forwards, so
// each of its arguments is a parameter of that function and holds the frame
// argument up binds it to. Bindings are interned by their canonical form, so
// one frame reached through calls that pass the same values on has one
// binding however many calls it took.
func (e *Extractor) rebind(node TrackerNodeInterface, up int32) int32 {
	bound := node.GetEdge().ParamArgMap
	pe := frameEntry(node).GetEdge()
	m := make(map[string]string, len(bound))
	for name, arg := range bound {
		if arg.GetKind() != metadata.KindIdent {
			continue
		}
		from := arg.GetName()
		if _, ok := pe.ParamArgMap[from]; !ok {
			continue
		}
		if up != 0 {
			var ok bool
			if from, ok = e.fwdBindings[up-1][from]; !ok {
				continue
			}
		}
		m[name] = from
	}
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(m)) {
		b.WriteString(name)
		b.WriteByte('=')
		b.WriteString(m[name])
		b.WriteByte(';')
	}
	canon := b.String()
	if id, ok := e.fwdBindingIDs[canon]; ok {
		return id
	}
	if e.fwdBindingIDs == nil {
		e.fwdBindingIDs = make(map[string]int32)
	}
	e.fwdBindings = append(e.fwdBindings, m)
	id := int32(len(e.fwdBindings))
	e.fwdBindingIDs[canon] = id
	return id
}

// forwardsParam reports whether one of node's call arguments is a parameter
// of the function the call is written in, bound by the parent call — the hop
// argViaParent takes, with the same guard against a parent that only shares a
// parameter's name — and, if so, whether node also passes an argument of its
// own. Arguments only: a receiver forwarded the same way carries the router,
// whose prefix reaches the route through the argument frames of a forwarded
// binding (issue #636), not through this walk's own ancestry.
func forwardsParam(node TrackerNodeInterface) (forwards, adds bool) {
	edge, bound := forwardingBinding(node)
	if bound == nil || len(edge.Args) == 0 {
		return false, false
	}
	for _, arg := range edge.Args {
		if arg == nil {
			continue
		}
		if arg.GetKind() == metadata.KindIdent {
			if _, ok := bound[arg.GetName()]; ok {
				forwards = true
				continue
			}
		} else if readsParam(arg, bound) {
			forwards = true
		}
		adds = true
	}
	return forwards, adds
}

// forwardingBinding returns node's call and the parameter bindings its
// arguments may read — those of the call that entered the function node is
// written in (frameEntry) — or a nil binding when node cannot forward: it is
// an argument, hangs from one, or the call it hangs from only shares a
// parameter's name (madeFromSameFrame, enteredAbove).
func forwardingBinding(node TrackerNodeInterface) (*metadata.CallGraphEdge, map[string]metadata.CallArgument) {
	if node.GetArgument() != nil {
		return nil, nil
	}
	edge := node.GetEdge()
	parent := frameEntry(node)
	if edge == nil || parent == nil || parent.GetArgument() != nil {
		return nil, nil
	}
	pe := parent.GetEdge()
	if pe == nil || len(pe.ParamArgMap) == 0 || madeFromSameFrame(pe, edge) || enteredAbove(parent, edge) {
		return nil, nil
	}
	return edge, pe.ParamArgMap
}

// frameEntry returns the node a call node's function was entered through: its
// parent, or, for a call made on a value the same function keeps in a variable,
// the first ancestor past the calls that produced the value. `q := r.With(mw);
// q.Get(p, h)` hangs the Get under the With, and the With under the call of the
// helper both are written in. An argument node ends the climb: it is a frame,
// or stands for the value it passes.
func frameEntry(node TrackerNodeInterface) TrackerNodeInterface {
	p := node.GetParent()
	if node.GetArgument() != nil {
		return p
	}
	for p != nil && p.GetArgument() == nil && p.GetEdge() != nil && madeFromSameFrame(p.GetEdge(), node.GetEdge()) {
		p = p.GetParent()
	}
	return p
}

// heldForwardsParam reports whether a call the same function makes on the value
// node's call produced reads a parameter node's own call could forward. It is
// asked of every call, so it reads the tree's relations and materialises no
// child.
func heldForwardsParam(node TrackerNodeInterface) bool {
	n, ok := node.(*LazyNode)
	if !ok || len(n.tree.receiverChildren[n.GetKey()]) == 0 {
		return false
	}
	edge, bound := forwardingBinding(node)
	if bound == nil {
		return false
	}
	// A variable written from itself (`g = g.Group("/x")`) can list a producer
	// beneath itself.
	seen := map[string]bool{}
	var reads func(key string) bool
	reads = func(key string) bool {
		if seen[key] {
			return false
		}
		seen[key] = true
		for _, calls := range [][]*metadata.CallGraphEdge{n.tree.receiverChildren[key], n.tree.chainChildren[key]} {
			for _, call := range calls {
				if !madeFromSameFrame(edge, call) {
					continue
				}
				for _, arg := range call.Args {
					if readsParam(arg, bound) {
						return true
					}
				}
				if reads(strings.TrimPrefix(call.Callee.ID(), "*")) {
					return true
				}
			}
		}
		return false
	}
	return reads(n.GetKey())
}

// chainForwardsParam reports whether a call chained onto node's call reads a
// parameter node's own call could forward — `.Methods(m)` on
// `router.HandleFunc("/x", h)`. Chained calls are written in the head's
// frame, so the head's binding is theirs. The chain is listed under its head
// one link at a time, so the walk is as long as the chain.
func chainForwardsParam(node TrackerNodeInterface) bool {
	edge, bound := forwardingBinding(node)
	if bound == nil {
		return false
	}
	return chainReads(node, edge, bound)
}

// chainReads walks the calls chained onto edge, listed under node. The link is
// matched by identity, not by pointer: ChainParent is taken while the call
// graph is still being appended to (see lazytree_returns.go).
func chainReads(node TrackerNodeInterface, edge *metadata.CallGraphEdge, bound map[string]metadata.CallArgument) bool {
	id := edge.Callee.ID()
	for _, child := range node.GetChildren() {
		ce := child.GetEdge()
		if ce == nil || ce.ChainParent == nil || ce.ChainParent.Callee.ID() != id {
			continue
		}
		for _, arg := range ce.Args {
			if readsParam(arg, bound) {
				return true
			}
		}
		if chainReads(child, ce, bound) {
			return true
		}
	}
	return false
}

// readsParam reports whether an argument expression reads a parameter in
// bound: a forwarded value can reach a call inside an expression of its own —
// `g.GET(p+q, h)`, `New(d.g)`, `strings.ToLower(p)` — and such a call both
// forwards and adds. Selector fields are names, not reads, so Sel is skipped.
func readsParam(arg *metadata.CallArgument, bound map[string]metadata.CallArgument) bool {
	if arg == nil {
		return false
	}
	if arg.GetKind() == metadata.KindIdent {
		_, ok := bound[arg.GetName()]
		return ok
	}
	if readsParam(arg.X, bound) || readsParam(arg.Fun, bound) {
		return true
	}
	for _, a := range arg.Args {
		if readsParam(a, bound) {
			return true
		}
	}
	return false
}

// visitKey identifies a node FOR THE ROUTE WALK: its own identity, the mount
// context it is being walked under, and the call it was reached through.
//
// The caller is the part that was missing. A builder chain registers from one
// call site —
//
//	func (c *Combo) Get(h http.HandlerFunc) *Combo {
//		c.r.mux.HandleFunc("GET "+c.pattern, h)
//		return c
//	}
//
// — so `r.Combo("/alpha").Get(alpha)` and `r.Combo("/beta").Get(beta)` reach the
// SAME HandleFunc node, with the same key and the same (empty) mount path. The
// walk visited it twice and the second visit was dropped as already-seen, so
// `/beta` never reached handleRouteNode at all: the document stated `/alpha`
// confidently and said nothing about the other chain, with no warning (#465).
//
// Two chains differ in the call that reached them, which is exactly what the
// parent node is. Adding it is the same move mountPath already made for
// sub-routers mounted at several prefixes — one more axis along which the same
// node is genuinely a different route.
//
// Only the immediate parent, not the whole ancestry: it separates the chains
// that matter while keeping the key O(1) to build, and the walk still cannot
// revisit a (node, caller, mount) triple it has finished.
//
// An argument parent is the exception. A forwarded binding hangs a helper's
// registration beneath a chain of argument frames, one per forwarding call
// (issue #636), and the frame nearest the registration is shared by every
// invocation: `WrapReg(a, "/x"); WrapReg(a, "/y")` reach g.GET through the
// same IdReg(parent) frame under the same group, and differ only in the frame
// above it. So the key goes on up through argument parents to the first call;
// each step is one forwarding hop.
//
// Whatever sits beneath an argument goes one step further still, to that
// call's own parent: the invocation the call runs in. A Mount's router
// argument lists the routes bound to the router a helper returns, in that
// helper's invocation only (issue #639), and the Mount is reached in other
// contexts too — beneath every helper call that passes the same router, and,
// when one helper mounts at one prefix from two calls, beneath each call's own
// argument. Those copies differ in nothing below the Mount but what hangs from
// its argument; keyed by the Mount alone, whichever copy the walk met first
// stood for all of them. A call whose parent is a call pays nothing.
//
// A parent written in the node's own function is no invocation either: it made
// the value the node is called on. `q := r.With(mw); q.Get(path, h)` in a
// helper hangs the Get under the With, and both calls of the helper reach that
// one With, so the second was dropped as already seen (#1247). The call that
// entered the function (frameEntry) is named as well, for the node and for the
// call an argument belongs to.
//
// The last component is the frame the node reads its forwarded values from
// (forwardingFrames), and only when it lies above the parent: the call, or
// chain of calls, whose arguments a forwarding chain reads its values from. A
// chain counts even when its last call is the parent, because the rest of it
// does not. A helper invoked twice through a forwarding helper —
//
//	func PartInner(g *gin.RouterGroup, p string) { g.GET(p, h) }
//	func PartFwd(g *gin.RouterGroup, p string)   { PartInner(g, p) }
//	PartFwd(pa, "/p1"); PartFwd(d.g, "/p2")
//
// — reaches two distinct g.GET nodes, but they share their own key, their
// parent's (the one PartInner call site in PartFwd) and the mount, and the
// second was dropped as already seen: /p2 was never documented (issue #675).
// What tells them apart is which PartFwd call supplied p, which is the frame.
// It is carried down the walk, so naming it costs nothing per child, and it
// sits above the parent only inside a chain of forwarding calls, so a walk
// over ordinary helpers keys exactly as before.
//
// An argument of a call that may run one of several functions names the
// function too (argOneOf): each has its own copy of the argument, with the same
// key and the same parent, and other routes beneath it.
func visitKey(node TrackerNodeInterface, frame fwdFrame, mountPath string) string {
	key := node.GetKey() + argOneOf(node) + "@" + mountPath
	parent := node.GetParent()
	if parent == nil {
		return key
	}
	key += "|" + parent.GetKey() + argOneOf(parent)
	if frame.at != nil && frame.at != node && (frame.at != parent || frame.id != 0) {
		key += "|^" + frame.identity()
	}
	entry := frameEntry(node)
	if entry == nil {
		return key
	}
	if entry != parent {
		key += "|" + entry.GetKey()
	}
	p := entry
	for p.GetArgument() != nil {
		if p = p.GetParent(); p == nil {
			return key
		}
		key += "|" + p.GetKey() + argOneOf(p)
	}
	if node.GetArgument() != nil || p != entry {
		gp := p.GetParent()
		if gp != nil {
			key += "|" + gp.GetKey()
		}
		if in := frameEntry(p); in != nil && in != gp {
			key += "|" + in.GetKey()
		}
	}
	return key
}

// argOneOf names the function an argument node's call runs, when the variable
// the call goes through may hold one of several (metadata.CallGraphEdge.OneOf).
// With `reg(g)` running regA or regB, both hang a frame of g beneath the router
// g holds, and the routes of the second were dropped as already seen once the
// router was mounted (issue #1250). Empty for every other node.
func argOneOf(node TrackerNodeInterface) string {
	if node.GetArgument() == nil {
		return ""
	}
	if edge := node.GetEdge(); edge != nil && edge.OneOf {
		if edge.OneOfKey != "" {
			return "=" + edge.OneOfKey
		}
		return "=" + edge.Callee.ID()
	}
	return ""
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
