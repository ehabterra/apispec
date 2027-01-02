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
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// splitMethodDispatchRoutes expands each route whose handler dispatches on
// r.Method (a `switch r.Method` or `if r.Method == …` chain — recorded as
// metadata.Function.MethodDispatch for a declared function, metadata.LitDispatch
// for a closure, or Method.Dispatch for a method) into one route per HTTP method,
// attributing each verb branch's request and responses to its own operation.
// Routes whose handler does not dispatch pass through unchanged.
//
// Attribution is by source position, over the call sites the walk passed
// through to reach a body (ResponseInfo.EntrySites) and not only the body's own
// statement: the statement is usually written in a callee, and it is the call in
// the arm that says which verb reached it. A body with a site inside the handler
// belongs to the arms containing such a site; one whose sites are all outside
// the handler (a shared helper with no recoverable chain) is attached to every
// method; one written inside the handler but in no verb's arm (the `default:` case's
// 405) is dropped. A request body is also every method's when it is read ahead of
// the arms (see requestBelongs). Two branches that return the *same* status with different
// bodies are a known limitation — the earlier status-slot pairing keeps one, so
// they don't split.
//
// A route registered with a concrete verb is not split — the router sends it
// that verb only — but it IS scoped to the matching arm: the other arms are dead
// for this route, and their bodies documented a `router.GET` operation with the
// POST arm's 201.
func splitMethodDispatchRoutes(routes []*RouteInfo) []*RouteInfo {
	out := make([]*RouteInfo, 0, len(routes))
	for _, route := range routes {
		branches, scope := methodDispatchFor(route)
		if len(branches) == 0 {
			out = append(out, route)
			continue
		}
		if route.MethodExplicit {
			out = append(out, scopeRouteToDispatchArm(route, branches, scope))
			continue
		}
		out = append(out, splitRouteByMethodBranches(route, branches, scope)...)
	}
	return out
}

// scopeRouteToDispatchArm keeps only the bodies the route's own verb produces,
// for a registration that named its verb.
//
// The route is not split and not renamed: it is one operation either way. What
// changes is that `mux.HandleFunc("GET /x", h)` with an `r.Method` switch in h
// stops documenting the POST arm's request body and 201 — arms the router never
// sends this route. When the verb has no arm at all (a handler shared across
// registrations, or a switch that does not name it) nothing is scoped away:
// the arms say nothing about this verb, so removing bodies on their say-so
// would be a guess (golden rule #7).
//
// The upgrade is the exception. A request this verb sends never enters
// another verb's arm, so an upgrade made only there is not this route's:
// `if r.Method == http.MethodGet { upgrade; return }` registered for GET and
// POST leaves the POST operation no WebSocket, though no arm names POST.
func scopeRouteToDispatchArm(route *RouteInfo, branches []metadata.MethodBranch, scope handlerScope) *RouteInfo {
	ranges, _, open := dispatchRanges(branches)
	arms := armScope{method: route.Method, ranges: ranges, open: open, scope: scope}
	if _, ok := ranges[route.Method]; !ok {
		if route.Connection == "" || arms.connectionBelongs(route.ConnectionSites) {
			return route
		}
		nr := *route
		nr.Connection = ""
		nr.ConnectionSites = nil
		return &nr
	}
	return routeScopedToArm(route, arms, "")
}

// handlerScope is where a route's handler is written: the file, and the range
// within it the handler body occupies.
//
// The range is what tells a call site written in the handler from one written
// elsewhere in the same file — which is the whole question as soon as a function
// registers two closures, since both share the file and every arm of both is
// recorded against the enclosing declaration.
type handlerScope struct {
	file  string
	start codePos
	end   codePos
}

// contains reports whether a call site sits inside the handler's body.
func (h handlerScope) contains(p codePos) bool {
	if h.file == "" || !p.valid() || p.file != h.file {
		return false
	}
	if h.start.valid() && !h.start.beforeOrAt(p) {
		return false
	}
	return h.end.line <= 0 || p.line < h.end.line ||
		(p.line == h.end.line && (h.end.col <= 0 || p.col <= h.end.col))
}

// methodDispatchFor returns the handler's r.Method dispatch branches and where
// the handler is written, or nil when the route's handler doesn't dispatch on
// the method.
func methodDispatchFor(route *RouteInfo) ([]metadata.MethodBranch, handlerScope) {
	meta := route.Metadata
	if meta == nil || route.Function == "" || route.HandlerVariable {
		return nil, handlerScope{}
	}
	bare := handlerDeclName(route)
	// A closure handler is identified by where it is written, and its dispatch is
	// recorded under that identity: it has no Function record to carry it, and
	// the enclosing declaration's MethodDispatch mixes in every other literal's
	// arms (issue #382).
	if strings.HasPrefix(bare, metadata.FuncLitPrefix) {
		lit, ok := meta.LitDispatch[route.Function]
		if !ok {
			return nil, handlerScope{}
		}
		return dispatchScopeOf(meta, lit)
	}
	// A method handler's dispatch is recorded on its own declaration: methods are
	// not in file.Functions, so findFunctionByName cannot see them, and Method
	// carries no EndLine for the arms to be scoped against — hence the same
	// DispatchScope a literal gets (issue #427).
	if m := handlerMethodDecl(route, bare); m != nil {
		if m.Dispatch == nil {
			return nil, handlerScope{}
		}
		return dispatchScopeOf(meta, *m.Dispatch)
	}
	fn := findFunctionByName(meta, route.Package, bare)
	if fn == nil || len(fn.MethodDispatch) == 0 {
		return nil, handlerScope{}
	}
	pos := meta.StringPool.GetString(fn.Position)
	file, line, col := parsePosition(pos)
	return fn.MethodDispatch, handlerScope{
		file:  file,
		start: codePos{file: file, line: line, col: col},
		// EndCol 0: the declaration's last line is recorded, its column is not,
		// so the whole closing line counts as inside.
		end: codePos{file: file, line: fn.EndLine},
	}
}

// dispatchScopeOf reads a recorded dispatch into the arms and the scope the
// split works with. Empty arms answer as "no dispatch", so a body that was
// recorded but names no verb never splits a route.
func dispatchScopeOf(meta *metadata.Metadata, ds metadata.DispatchScope) ([]metadata.MethodBranch, handlerScope) {
	if len(ds.Branches) == 0 {
		return nil, handlerScope{}
	}
	file := meta.StringPool.GetString(ds.File)
	return ds.Branches, handlerScope{
		file:  file,
		start: codePos{file: file, line: ds.Body.StartLine, col: ds.Body.StartCol},
		end:   codePos{file: file, line: ds.Body.EndLine, col: ds.Body.EndCol},
	}
}

// splitRouteByMethodBranches builds one RouteInfo per HTTP method named across
// the dispatch branches, with request/response scoped to that method.
func splitRouteByMethodBranches(route *RouteInfo, branches []metadata.MethodBranch, scope handlerScope) []*RouteInfo {
	ranges, order, open := dispatchRanges(branches)
	if len(order) == 0 {
		return []*RouteInfo{route}
	}

	result := make([]*RouteInfo, 0, len(order))
	for _, m := range order {
		// The method is the operationId suffix too: neither verb of a split is
		// the primary one, and two operations differing only in method would
		// otherwise collide.
		result = append(result, routeScopedToArm(route, armScope{method: m, ranges: ranges, open: open, scope: scope}, m))
	}
	return result
}

// verblessArms is the dispatchRanges key of the arms that name no verb. No
// HTTP method is spelled "", so it cannot collide with one.
const verblessArms = ""

// lineRange is one dispatch arm's source range. The columns, zero when not
// known, are read on the first and last line only: an `if`'s init statement and
// condition stand on the line of the arm's brace and are not in the arm.
type lineRange struct{ start, end, startCol, endCol int }

// holds reports whether a position is inside the range.
func (r lineRange) holds(p codePos) bool {
	ahead := p.line < r.start || (p.line == r.start && p.col > 0 && p.col < r.startCol)
	return !ahead && !r.before(p)
}

// before reports whether the range ends ahead of a position.
func (r lineRange) before(p codePos) bool {
	return p.line > r.end || (p.line == r.end && r.endCol > 0 && p.col > r.endCol)
}

// rangeOf is a branch's range.
func rangeOf(b metadata.MethodBranch) lineRange {
	return lineRange{start: b.StartLine, end: b.EndLine, startCol: b.StartCol, endCol: b.EndCol}
}

// verblessArm is a verb-less arm with the verbs that never reach it. The verbs
// outside excludes can: a header written in it is not provably another
// method's alone.
type verblessArm struct {
	lineRange
	excludes []string
}

// dispatchRanges groups the arms by the HTTP method they name, keeping the
// methods in source order so a split is deterministic (golden rule #1). One
// method may have several arms, and one arm several methods
// (`case http.MethodGet, http.MethodHead:`).
//
// The verb-less arms (`default:`, a trailing `else`) are grouped under
// verblessArms and never appear in order: no operation is split for them, but
// a line inside one is still inside the dispatch.
func dispatchRanges(branches []metadata.MethodBranch) (map[string][]lineRange, []string, []verblessArm) {
	ranges := map[string][]lineRange{}
	var order []string
	var open []verblessArm
	for _, b := range branches {
		if len(b.Methods) == 0 {
			ranges[verblessArms] = append(ranges[verblessArms], rangeOf(b))
			open = append(open, verblessArm{rangeOf(b), b.Excludes})
			continue
		}
		for _, m := range b.Methods {
			if _, seen := ranges[m]; !seen {
				order = append(order, m)
			}
			ranges[m] = append(ranges[m], rangeOf(b))
		}
	}
	return ranges, order, open
}

// armScope answers, for one verb, where a call site in its handler sits
// relative to the r.Method dispatch arms. ranges holds every verb's arms,
// method's among them.
type armScope struct {
	method string
	ranges map[string][]lineRange
	open   []verblessArm
	scope  handlerScope
}

func rangesHold(rs []lineRange, p codePos) bool {
	return slices.ContainsFunc(rs, func(r lineRange) bool { return r.holds(p) })
}

// inArm reports whether a position is in one of method's own arms.
func (a armScope) inArm(p codePos) bool { return rangesHold(a.ranges[a.method], p) }

// inAnyArm is asked of a position outside method's arms, so whichever arm holds
// it, another verb's or a verb-less one, that arm is not this method's.
func (a armScope) inAnyArm(p codePos) bool {
	for _, rs := range a.ranges {
		if rangesHold(rs, p) {
			return true
		}
	}
	return false
}

// othersArm reports whether a region is an arm method's requests pass by: one
// for other verbs, or a verb-less one that keeps method out. An arm on
// something else (`if debug {…}`) may be theirs.
func (a armScope) othersArm(r lineRange) bool {
	if slices.Contains(a.ranges[a.method], r) {
		return false
	}
	for verb, rs := range a.ranges {
		if verb != "" && slices.Contains(rs, r) {
			return true
		}
	}
	return slices.ContainsFunc(a.open, func(o verblessArm) bool {
		return o.lineRange == r && slices.Contains(o.excludes, a.method)
	})
}

// inOpenArm reports whether a line is in a verb-less arm method can reach:
// an arm whose condition names no verb runs for the verbs no arm above it
// took, so a header written there may well be method's. Arms nest
// (`if r.Method != GET { switch … default: }`), and one that keeps method out
// decides, whatever the ones around it allow.
func (a armScope) inOpenArm(p codePos) bool {
	inside := false
	for _, o := range a.open {
		if !o.holds(p) {
			continue
		}
		if slices.Contains(o.excludes, a.method) {
			return false
		}
		inside = true
	}
	return inside
}

// belongsTo reports whether a body reached through these call sites belongs
// to method. A site inside one of method's arms is decisive; a site inside the
// handler but in no verb's arm (the `default:` case, or code before the switch)
// belongs to no method; and a body with no site inside the handler at all —
// a shared helper whose chain was not recovered — is attached to every
// method rather than dropped, since it is genuinely part of this route.
//
// The test is over the whole set rather than the innermost site, because a
// slot's sites can come from several fragments: one status reached from two
// arms is a response both arms send (see the merge in pairAndFillResponses).
func (a armScope) belongsTo(sites []codePos) bool {
	insideHandler := false
	for _, s := range sites {
		if !a.scope.contains(s) {
			continue
		}
		insideHandler = true
		if a.inArm(s) {
			return true
		}
	}
	return !insideHandler
}

// requestBelongs reports whether method's requests have the body read through
// these call sites. It is belongsTo, plus a body read ahead of every arm: that
// one is read whatever the verb, unless the block it is in keeps method out
// (`if r.Method != http.MethodGet { … }`). Code after an arm is not the same
// case. It often runs only for the verbs that arm did not return for, so a body
// read there is still given to no verb.
func (a armScope) requestBelongs(sites []codePos) bool {
	if a.belongsTo(sites) {
		return true
	}
	for _, s := range sites {
		if a.scope.contains(s) && !a.aheadOfArms(s) {
			return false
		}
	}
	return true
}

// aheadOfArms reports whether a position comes before the first arm that names a
// verb, in code method reaches.
func (a armScope) aheadOfArms(p codePos) bool {
	for verb, rs := range a.ranges {
		if verb == verblessArms {
			continue
		}
		for _, r := range rs {
			if p.line > r.start || (p.line == r.start && (p.col == 0 || p.col >= r.startCol)) {
				return false
			}
		}
	}
	for _, o := range a.open {
		if o.holds(p) && slices.Contains(o.excludes, a.method) {
			return false
		}
	}
	return true
}

// chainBelongs reports whether one upgrade call's chain is made for method.
// Like a header, an upgrade ahead of the switch — inside the handler, in no
// arm — happens whatever the verb, and one in a shared helper with no site in
// the handler is kept rather than dropped. Unlike a header, a chain is not
// one handler statement but every site on the way to the call, so a site in
// another verb's arm is decisive against method even when a deeper site (a
// closure declared above the switch) lies in no arm.
func (a armScope) chainBelongs(sites []codePos) bool {
	insideHandler, inOther := false, false
	for _, s := range sites {
		if !a.scope.contains(s) {
			continue
		}
		insideHandler = true
		if a.inArm(s) || a.inOpenArm(s) {
			return true
		}
		if a.inAnyArm(s) {
			inOther = true
		}
	}
	return !insideHandler || !inOther
}

// connectionBelongs reports whether the route's upgrade is made for method.
// Each chain is judged on its own, and one that belongs is enough: method
// upgrades if any of the handler's upgrades is its.
func (a armScope) connectionBelongs(chains [][]codePos) bool {
	return len(chains) == 0 || slices.ContainsFunc(chains, a.chainBelongs)
}

// headerBelongs reports whether a response header is sent for method.
// Unlike a body, a header set ahead of the switch — inside the handler, in
// no arm — goes out with every method's response, so only a header whose
// every write is on other arms (other verbs', or the `default:` one) leaves
// this method's copy — unless one is in a verb-less arm this method can reach
// (see inOpenArm). One response slot holds what several arms send (see
// belongsTo), and its headers are each arm's own.
func (a armScope) headerBelongs(top codePos) bool {
	if !a.scope.contains(top) {
		return true
	}
	return a.inArm(top) || !a.inAnyArm(top) || a.inOpenArm(top)
}

// routeScopedToArm copies the route with only the request, responses,
// response headers and connection upgrade that belong to arms.method.
func routeScopedToArm(route *RouteInfo, arms armScope, idSuffix string) *RouteInfo {
	nr := *route // shallow copy; Method/Request/Response are per-arm below
	nr.Method = arms.method
	nr.MethodGuessed = false
	nr.VerbsUnknown = false
	nr.OperationIDSuffix = idSuffix
	nr.Response = map[string]*ResponseInfo{}
	nr.Request = nil

	for slot, resp := range route.Response {
		if resp == nil || !arms.belongsTo(sitesOf(resp.EntrySites, resp.File, resp.Line)) {
			continue
		}
		// Each write is kept or dropped on its own, so a header written by
		// several arms ends with only this method's values: its example is
		// what these writes agree on, not what every method's did.
		var scoped map[string]ResponseHeaderWrite
		for key, h := range resp.Headers {
			kept := h.origins[:0:0]
			for _, o := range h.origins {
				if arms.headerBelongs(o.top) {
					kept = append(kept, o)
				}
			}
			if len(kept) == len(h.origins) {
				continue
			}
			if scoped == nil {
				scoped = maps.Clone(resp.Headers)
			}
			if len(kept) == 0 {
				delete(scoped, key)
				continue
			}
			h.origins = kept
			h.Example = originsExample(kept)
			scoped[key] = h
		}
		if scoped != nil {
			// The response is shared with the other methods' copies.
			cp := *resp
			cp.Headers = scoped
			resp = &cp
		}
		nr.Response[slot] = resp
	}
	nr.requestReads = nil
	for _, req := range route.requestReads {
		if arms.requestBelongs(sitesOf(req.EntrySites, req.File, req.Line)) {
			nr.Request = preferRequestInfo(nr.Request, req)
			nr.requestReads = append(nr.requestReads, req)
		}
	}
	if route.Connection != "" && !arms.connectionBelongs(route.ConnectionSites) {
		nr.Connection = ""
		nr.ConnectionSites = nil
	}
	return &nr
}

// sitesOf returns the call sites to attribute a body by, falling back to its own
// statement position when no chain was recorded (a body matched outside the
// route walk, or one carried over from a route that predates EntrySites).
func sitesOf(sites []codePos, file string, line int) []codePos {
	if len(sites) > 0 {
		return sites
	}
	if file == "" || line <= 0 {
		return nil
	}
	return []codePos{{file: file, line: line}}
}

// parsePosition splits a "file:line:col" position string, tolerating a Windows
// drive-letter colon the same way fileOfPosition does.
func parsePosition(pos string) (string, int, int) {
	file := fileOfPosition(pos)
	if len(pos) <= len(file) {
		return file, 0, 0
	}
	rest := strings.Split(pos[len(file)+1:], ":")
	line, _ := strconv.Atoi(rest[0])
	col := 0
	if len(rest) > 1 {
		col, _ = strconv.Atoi(rest[1])
	}
	return file, line, col
}

// fileOfPosition returns the file portion of a "file:line:col" position string,
// tolerating a Windows drive-letter colon (only the trailing :line:col is
// stripped).
func fileOfPosition(pos string) string {
	lastColon := strings.LastIndexByte(pos, ':')
	if lastColon < 0 {
		return pos
	}
	rest := pos[:lastColon]
	midColon := strings.LastIndexByte(rest, ':')
	if midColon < 0 {
		return rest
	}
	return rest[:midColon]
}

// expandMultiVerbRoutes turns a registration that named several verbs into one
// route per verb — a house router's `Methods("GET,POST", path, h)` registers both
// (issue #221).
//
// The copy is shallow on purpose: every verb of one registration shares the same
// handler, so it shares the handler's request, responses and parameters. What must
// NOT be shared is the operationId, so each verb carries it as a suffix the way a
// dispatch split does — neither verb is the primary one, and two operations
// differing only in method would otherwise collide.
func expandMultiVerbRoutes(routes []*RouteInfo) []*RouteInfo {
	out := make([]*RouteInfo, 0, len(routes))
	for _, route := range routes {
		if len(route.ExtraMethods) == 0 {
			out = append(out, route)
			continue
		}
		methods := append([]string{route.Method}, route.ExtraMethods...)
		for _, method := range methods {
			nr := *route
			nr.Method = method
			nr.ExtraMethods = nil
			nr.OperationIDSuffix = method
			nr.Params = paramsOnVerb(route.Params, method)
			out = append(out, &nr)
		}
	}
	return out
}

// paramsOnVerb is params without those another verb of the registration reads.
func paramsOnVerb(params []Parameter, method string) []Parameter {
	other := func(p Parameter) bool { return len(p.verbs) > 0 && !readsOnVerb(p.verbs, []string{method}) }
	if !slices.ContainsFunc(params, other) {
		return params
	}
	return slices.DeleteFunc(slices.Clone(params), other)
}

// dropNoBodyForGet removes from each GET operation the reads that take no body
// on a GET (gin's `c.Bind`), keeping any other body the handler reads. A route
// whose GET is a guess (gin's `Any`) stands for the other verbs too, which do
// read the body, so it keeps it.
func dropNoBodyForGet(routes []*RouteInfo) {
	noBody := func(r *RequestInfo) bool { return r.noBodyOnGet }
	for _, route := range routes {
		guessed := route.MethodGuessed && !route.MethodExplicit
		if route.Method != http.MethodGet || guessed || !slices.ContainsFunc(route.requestReads, noBody) {
			continue
		}
		route.Request = nil
		for _, req := range route.requestReads {
			if !req.noBodyOnGet {
				route.Request = preferRequestInfo(route.Request, req)
			}
		}
	}
}

// dropUnboundParams removes from each operation of a dispatching handler the
// bound parameters its requests never get: those of a binding that reads them
// on other verbs only (gin's ShouldBind outside a GET), and those bound in code
// the verb does not run. A POST arm's `c.ShouldBind(&in)` says nothing about
// the GET, and neither does one written after `if r.Method == GET { return }`.
// A binding ahead of the dispatch runs for every verb, and stays.
func dropUnboundParams(routes []*RouteInfo, flow func() *blockIndex) {
	bound := func(p Parameter) bool { return len(p.sites) > 0 }
	for _, route := range routes {
		// A program that rewrites a request's method runs arms its verb does not
		// name (see deadVerbs).
		if !slices.ContainsFunc(route.Params, bound) || route.Metadata != nil && route.Metadata.RequestMethodWritten {
			continue
		}
		branches, scope := methodDispatchFor(route)
		if len(branches) == 0 {
			continue
		}
		ranges, _, open := dispatchRanges(branches)
		arms := armScope{method: route.Method, ranges: ranges, open: open, scope: scope}
		// The parameters are shared with the other verbs' copies.
		route.Params = slices.DeleteFunc(slices.Clone(route.Params), func(p Parameter) bool {
			return bound(p) && (!readsOnVerb(p.verbs, []string{route.Method}) || arms.neverReaches(p.sites, flow()))
		})
	}
}

// neverReaches reports whether method's requests cannot get to the call made
// through these call sites. One site in the handler that method does not get to
// is enough, as the sites are one chain. Missing facts answer false.
func (a armScope) neverReaches(sites []codePos, flow *blockIndex) bool {
	for _, s := range sites {
		// One of method's own cases may fall through to the site.
		if !a.scope.contains(s) || slices.ContainsFunc(a.ranges[a.method], func(r lineRange) bool { return flow.runsInto(r, s) }) {
			continue
		}
		for _, o := range a.open {
			if o.holds(s) && slices.Contains(o.excludes, a.method) {
				return true
			}
		}
		if a.inArm(s) {
			continue
		}
		if a.inAnyArm(s) && !a.inOpenArm(s) {
			return true
		}
		// Every arm of method's above the site that ends in a return takes
		// its requests with it.
		for _, r := range a.ranges[a.method] {
			if flow.exitsAhead(r, s, a.othersArm) {
				return true
			}
		}
	}
	return false
}
