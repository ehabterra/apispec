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

// inferredSecurity is the security a middleware shows in its own code.
type inferredSecurity struct {
	// anyOf are the ways to get past it. Each needs all of its credentials.
	anyOf ways
}

// credential is one thing a client sends to identify itself. An apiKey one has
// a place and a name; the others are an HTTP scheme.
type credential struct {
	scheme string // "basic" or "bearer"; empty for an apiKey
	apiKeyShape
}

// inferDepth bounds how many functions that only return another one's result
// are followed.
const inferDepth = 4

// inferredPrefix marks a requirement that names an inferred credential and not
// a scheme yet: which name it gets depends on the whole project.
const inferredPrefix = "inferred:"

// key is the credential as a requirement names it until nameInferredSchemes.
func (c credential) key() string {
	return inferredPrefix + c.scheme + ":" + c.In + ":" + c.Name
}

// definition is the scheme that documents the credential.
func (c credential) definition() SecurityScheme {
	if c.scheme != "" {
		return SecurityScheme{Type: "http", Scheme: c.scheme}
	}
	return SecurityScheme{Type: "apiKey", In: c.In, Name: c.Name}
}

// documentedBy reports whether a scheme says the same as the credential does.
func (c credential) documentedBy(scheme SecurityScheme) bool {
	if c.scheme != "" {
		return scheme.Type == "http" && strings.EqualFold(scheme.Scheme, c.scheme)
	}
	same := scheme.Name == c.Name || c.In == "header" && strings.EqualFold(scheme.Name, c.Name)
	return scheme.Type == "apiKey" && scheme.In == c.In && same
}

// baseName is the scheme's name while the project has one of its kind.
func (c credential) baseName() string {
	switch {
	case c.scheme != "":
		return c.scheme + "Auth"
	case c.In == "cookie":
		return "cookieAuth"
	}
	return "apiKeyAuth"
}

// resolveOrInfer is resolveSecurityWithShapes, with the middleware no mapping
// knows judged by its own code.
func (e *Extractor) resolveOrInfer(refs []MiddlewareRef) (reqs []SecurityRequirement, public bool, unresolved []MiddlewareRef, shapes map[string][]apiKeyShape) {
	reqs, public, unmapped, shapes := resolveSecurityWithShapes(refs, e.cfg.SecurityMappings)
	meta := e.tree.GetMetadata()
	for _, ref := range unmapped {
		security, ok := e.inferSecurity(ref, meta)
		if !ok {
			unresolved = append(unresolved, ref)
			continue
		}
		// Every middleware has to be passed, so each way so far is combined
		// with each way past this one.
		if len(reqs) == 0 {
			reqs = []SecurityRequirement{{}}
		}
		var both []SecurityRequirement
		for _, req := range reqs {
			for _, way := range security.anyOf {
				merged := maps.Clone(req)
				for _, c := range way {
					if e.inferred == nil {
						e.inferred = map[string]credential{}
					}
					e.inferred[c.key()] = c
					merged[c.key()] = []string{}
				}
				both = append(both, merged)
			}
		}
		reqs = both
	}
	return reqs, public, unresolved, shapes
}

// bothRequired combines two lists of alternatives that both have to be passed.
func bothRequired(a, b []SecurityRequirement) []SecurityRequirement {
	if len(a) == 0 || len(b) == 0 {
		return append(a, b...)
	}
	var out []SecurityRequirement
	for _, x := range a {
		for _, y := range b {
			both := maps.Clone(x)
			for name, scopes := range y {
				if both[name] = appendUniqueStrings(both[name], scopes...); both[name] == nil {
					both[name] = []string{} // null is not a list of scopes
				}
			}
			out = append(out, both)
		}
	}
	return out
}

// nameInferredSchemes gives every inferred credential its scheme name, and
// returns the definitions of the names it made. A scheme that is already there
// for the same credential is used, so that a project's own names stay. Two of
// one kind (two header keys) are both named after what they read, as for
// configured lookups (specializeAPIKeySchemes).
//
// made are the definitions other passes gave names to already: a name stands for
// one credential.
func nameInferredSchemes(routes []*RouteInfo, cfg *APISpecConfig, inferred map[string]credential, made map[string]SecurityScheme) map[string]SecurityScheme {
	used := map[string]credential{}
	taken := map[string]bool{}
	for _, route := range routes {
		for _, req := range route.Security {
			for name := range req {
				if c, ok := inferred[name]; ok {
					used[name] = c
				} else {
					taken[name] = true
				}
			}
		}
	}
	if len(used) == 0 {
		return nil
	}
	kinds := map[string]int{}
	for _, c := range used {
		kinds[c.baseName()]++
	}
	names, defs := map[string]string{}, map[string]SecurityScheme{}
	for _, key := range slices.Sorted(maps.Keys(used)) {
		c := used[key]
		if name := existingScheme(c, cfg, made); name != "" {
			names[key] = name
			continue
		}
		base := c.baseName()
		free := func(name string) bool {
			_, own := cfg.SecuritySchemes[name]
			_, preset := cfg.presetSchemes[name]
			_, other := made[name]
			_, mine := defs[name]
			return !own && !preset && !other && !mine && !taken[name]
		}
		name := base
		if kinds[base] > 1 || !free(base) {
			if c.scheme == "" {
				base = apiKeySchemeKey(base, c.In, c.Name)
				if c.In == "cookie" {
					base = c.baseName() + camelSegment(c.Name)
				}
			}
			name = base
			for n := 2; !free(name); n++ {
				name = base + strconv.Itoa(n)
			}
		}
		names[key], defs[name] = name, c.definition()
	}
	for _, route := range routes {
		for i, req := range route.Security {
			if !slices.ContainsFunc(slices.Collect(maps.Keys(req)), func(name string) bool { return names[name] != "" }) {
				continue
			}
			named := make(SecurityRequirement, len(req))
			// An inferred credential may get the name of a scheme that is required
			// already, with its scopes.
			for _, name := range slices.Sorted(maps.Keys(req)) {
				scopes := req[name]
				if known := names[name]; known != "" {
					name = known
				}
				if named[name] = appendUniqueStrings(named[name], scopes...); named[name] == nil {
					named[name] = []string{} // null is not a list of scopes
				}
			}
			route.Security[i] = named
		}
	}
	return defs
}

// existingScheme is the first scheme, by name, that the project or a library
// preset already defines for a credential. made are the definitions that take
// the place of a preset's.
func existingScheme(c credential, cfg *APISpecConfig, made map[string]SecurityScheme) string {
	for _, schemes := range []map[string]SecurityScheme{cfg.SecuritySchemes, cfg.presetSchemes} {
		for _, name := range slices.Sorted(maps.Keys(schemes)) {
			// The project's own definition of a name counts, not the preset's.
			scheme := schemes[name]
			if other, ok := made[name]; ok {
				scheme = other
			}
			if c.documentedBy(effective(name, scheme, cfg)) {
				return name
			}
		}
	}
	return ""
}

// inferSecurity reads the security of a middleware that no mapping knows out of
// its own code (issue #373): it reads a credential, and answers 401 to every
// request that does not have it.
//
// ok is false unless every way past the middleware is known to need a
// credential that is known. A middleware that lets some requests through (a
// skipped path, a switch in the configuration, an optional token) or that looks
// for a credential in a place that is not followed stays in the report of
// unmapped middleware, as before: documenting a login that is not always
// required, or half of one, would be a guess (golden rule #7).
func (e *Extractor) inferSecurity(ref MiddlewareRef, meta *metadata.Metadata) (inferredSecurity, bool) {
	key := middlewareBaseID(ref)
	if key == "" || meta == nil || ref.Alts != nil {
		return inferredSecurity{}, false
	}
	if position, ok := strings.CutPrefix(key, literalKeyPrefix); ok {
		key = position
	}
	if known, done := e.mwInferred[key]; done {
		return known, len(known.anyOf) > 0
	}
	found, asked := inferredSecurity{}, key
	for range inferDepth {
		gates := meta.GatesOf(key)
		if gates == nil {
			break
		}
		if gates.Via == nil {
			found.anyOf = e.waysPast(gates, meta)
			break
		}
		edge := e.callAt(*gates.Via, meta)
		if edge == nil {
			break
		}
		key = middlewareBaseID(e.calleeMiddlewareRef(edge))
	}
	if e.mwInferred == nil {
		e.mwInferred = map[string]inferredSecurity{}
	}
	e.mwInferred[asked] = found
	return found, len(found.anyOf) > 0
}

// ways are alternatives, each needing all of its credentials. No alternative
// at all means it is not known what is needed; an empty one, that nothing is.
type ways [][]credential

// maxWays bounds the alternatives of one middleware. Past it the middleware is
// left to a mapping.
const maxWays = 8

// and is what is needed to satisfy both.
func (w ways) and(other ways) ways {
	var out ways
	for _, a := range w {
		for _, b := range other {
			both := slices.Clone(a)
			for _, c := range b {
				if !slices.Contains(both, c) {
					both = append(both, c)
				}
			}
			out = append(out, both)
		}
	}
	return out
}

// waysPast lists what each way through a middleware needs, nil when one of them
// needs nothing or something that is not known.
func (e *Extractor) waysPast(gates *metadata.Gates, meta *metadata.Metadata) ways {
	refused := false
	found := e.waysOut(gates, meta, 0, func(exit *metadata.GateExit) (stops, forWant bool) {
		status, stops := e.refusalOf(exit, meta)
		unauthorized := e.cfg.Framework.CredentialReads.refuses(status)
		refused = refused || unauthorized
		return stops, unauthorized
	})
	if !refused {
		return nil
	}
	return found
}

// waysOut lists what is needed to leave a function by an exit that does not
// stop the request. judge says of an exit whether it stops, and whether that is
// for want of a credential.
func (e *Extractor) waysOut(gates *metadata.Gates, meta *metadata.Metadata, depth int, judge func(*metadata.GateExit) (stops, forWant bool)) ways {
	required := ways{{}}
	var out ways
	exits := make([]*metadata.GateExit, 0, len(gates.Exits)+1)
	for i := range gates.Exits {
		exits = append(exits, &gates.Exits[i])
	}
	if gates.Tail != nil {
		exits = append(exits, gates.Tail)
	}
	for _, exit := range exits {
		stops, forWant := judge(exit)
		groups := exit.Unless
		if depth > 0 && len(exit.Returns) > 0 {
			groups = append(slices.Clone(groups), exit.Returns)
		}
		if stops {
			groups = exit.Reads
			if !forWant {
				continue
			}
		}
		needs := ways{{}}
		for _, group := range groups {
			one := e.waysOfGroup(group, meta, depth)
			if one == nil {
				return nil
			}
			needs = needs.and(one)
		}
		if stops {
			required = required.and(needs)
		} else {
			out = append(out, required.and(needs)...)
		}
		if len(out) > maxWays || len(required) > maxWays {
			return nil
		}
	}
	if slices.ContainsFunc(out, func(way []credential) bool { return len(way) == 0 }) {
		return nil
	}
	return withoutWider(out)
}

// waysOfGroup lists the credentials any one of which is enough for a group of
// reads. Nil when one of them is not known.
func (e *Extractor) waysOfGroup(group metadata.GateGroup, meta *metadata.Metadata, depth int) ways {
	var out ways
	for _, read := range group {
		if c, ok := e.credentialOf(read, meta); ok {
			out = append(out, []credential{c})
			continue
		}
		inner := e.waysOfHelper(read, meta, depth)
		if inner == nil {
			return nil
		}
		out = append(out, inner...)
	}
	return out
}

// waysOfHelper reads what a function of the project needs to find for it to
// return something: `token, err := tokenFrom(r)`.
func (e *Extractor) waysOfHelper(read metadata.GateRead, meta *metadata.Metadata, depth int) ways {
	edge := e.callAt(read.CallRef, meta)
	if edge == nil || depth >= inferDepth || !meta.DeclaredInProject(edge) {
		return nil
	}
	gates := meta.GatesOf(middlewareBaseID(e.calleeMiddlewareRef(edge)))
	if gates == nil || gates.Via != nil {
		return nil
	}
	return e.waysOut(gates, meta, depth+1, func(exit *metadata.GateExit) (stops, forWant bool) {
		return exit.Fails, exit.Fails
	})
}

// withoutWider drops the ways that need everything another way needs and more,
// and those listed twice.
func withoutWider(all ways) ways {
	var out ways
	for i, way := range all {
		wider := false
		for j, other := range all {
			covers := !slices.ContainsFunc(other, func(c credential) bool { return !slices.Contains(way, c) })
			if i != j && covers && (len(other) < len(way) || j < i) {
				wider = true
				break
			}
		}
		if !wider {
			out = append(out, way)
		}
	}
	return out
}

// refusalOf reports whether a way out of a middleware stops the request, and
// with which status when that is known (0 when it is not).
func (e *Extractor) refusalOf(exit *metadata.GateExit, meta *metadata.Metadata) (status int, stops bool) {
	if exit.Ran {
		return 0, false // the handler has run
	}
	for _, call := range exit.Before {
		if edge := e.callAt(call, meta); edge != nil && e.statusWritten(edge, meta, nil, 0) >= http.StatusOK {
			return 0, false // it is answered already
		}
	}
	if v := exit.ReturnedVar; v != nil {
		for _, s := range e.cfg.Framework.ErrorSentinels {
			if code, ok := sentinelStatus(s, v.Name, v.Pkg, v.Type); ok {
				return code, true
			}
		}
	}
	for _, call := range exit.Calls {
		edge := e.callAt(call, meta)
		if edge == nil {
			continue
		}
		// The first status is the one that is sent.
		if code := e.statusWritten(edge, meta, nil, 0); code >= http.StatusMultipleChoices {
			return code, true
		} else if code >= http.StatusOK {
			return 0, false
		}
	}
	return 0, exit.ReturnsError
}

// statusWritten is the constant status a call answers with, 0 when it writes
// none, or not always. A function of the project is looked into:
// `unauthorized(w)`, `respondError(w, http.StatusUnauthorized, "no")`. given are
// the statuses the function around the call was handed, by parameter.
func (e *Extractor) statusWritten(edge *metadata.CallGraphEdge, meta *metadata.Metadata, given map[string]int, depth int) int {
	if e.answersOther(edge) {
		return 0
	}
	if code := e.constantStatus(edge, given); code != 0 {
		return code
	}
	passed, statuses, writer := 0, 0, false
	if edge.ArgParams != nil {
		for _, param := range *edge.ArgParams {
			if param.Status != 0 && param.Integer {
				passed = param.Status
				statuses++
			}
			writer = writer || e.paramIsResponseWriter(e.contextProvider.GetString(param.Type))
		}
	}
	key := middlewareBaseID(e.calleeMiddlewareRef(edge))
	if key == "" || !meta.DeclaredInProject(edge) {
		// Its code is not read. A status that goes to an integer parameter, next
		// to what the response is written to, is taken to be written.
		if writer && statuses == 1 {
			return passed
		}
		return 0
	}
	if depth >= inferDepth {
		return 0
	}
	handed := e.statusesHanded(edge, key, given)
	// Only a helper that has one status to give says which one it is.
	found := 0
	writes := map[metadata.CallRef]bool{}
	for _, inner := range meta.Callers[key] {
		code := e.statusWritten(inner, meta, handed, depth+1)
		if code == 0 {
			continue
		}
		if found != 0 && code != found {
			return 0
		}
		found = code
		writes[metadata.CallRef{Position: e.contextProvider.GetString(inner.Position), Name: e.contextProvider.GetString(inner.Callee.Name)}] = true
	}
	// And only one that writes it whatever happens: `if enabled { deny(w) }`
	// lets the request end with a 200.
	if through, branches := meta.WaysThrough(key); branches {
		if through == nil || slices.ContainsFunc(through, func(calls []metadata.CallRef) bool {
			return !slices.ContainsFunc(calls, func(call metadata.CallRef) bool { return writes[call] })
		}) {
			return 0
		}
	}
	return found
}

// answersOther reports whether a call is given a response writer that has nothing
// to do with the response: http.Error(httptest.NewRecorder(), "no", 401).
func (e *Extractor) answersOther(edge *metadata.CallGraphEdge) bool {
	if edge.ArgParams == nil {
		return false
	}
	for i, param := range *edge.ArgParams {
		if i < len(edge.Args) && e.paramIsResponseWriter(e.contextProvider.GetString(param.Type)) && e.madeAlone(edge.Args[i], edge, 0) {
			return true
		}
	}
	return false
}

// madeAlone reports whether a value is made in the function around edge, out of
// nothing it was given.
func (e *Extractor) madeAlone(arg *metadata.CallArgument, edge *metadata.CallGraphEdge, depth int) bool {
	for arg != nil && (arg.GetKind() == metadata.KindUnary || arg.GetKind() == metadata.KindStar || arg.GetKind() == metadata.KindParen) {
		arg = arg.X
	}
	if arg != nil && arg.GetKind() == metadata.KindKeyValue {
		arg = arg.Fun
	}
	if arg == nil || depth > maxBuiltLocallyHops {
		return false
	}
	alone := func(args []*metadata.CallArgument) bool {
		return !slices.ContainsFunc(args, func(a *metadata.CallArgument) bool { return !e.madeAlone(a, edge, depth+1) })
	}
	switch arg.GetKind() {
	case metadata.KindLiteral:
		return true
	case metadata.KindIdent:
		if isParameter(arg) {
			return false
		}
		rhs := latestAssignment(e.contextProvider, edge, arg.GetName())
		return rhs != nil && e.madeAlone(rhs, edge, depth+1)
	case metadata.KindCompositeLit:
		return alone(arg.Args)
	case metadata.KindCall:
		if fun := arg.Fun; fun != nil && fun.GetKind() == metadata.KindSelector && fun.ReceiverType != nil {
			return false
		}
		return alone(arg.Args)
	}
	return false
}

// statusesHanded are the statuses a call gives its function, by the name of the
// parameter. One the function, key, gives another value is not known any more.
func (e *Extractor) statusesHanded(edge *metadata.CallGraphEdge, key string, given map[string]int) map[string]int {
	meta := e.tree.GetMetadata()
	out := map[string]int{}
	if edge.ArgParams != nil {
		for _, param := range *edge.ArgParams {
			if param.Integer && param.Status != 0 {
				out[param.Name] = param.Status
			}
		}
	}
	for name, arg := range edge.ParamArgMap {
		if code := given[arg.GetName()]; code != 0 && isParameter(&arg) {
			out[name] = code
		}
	}
	maps.DeleteFunc(out, func(name string, _ int) bool {
		return meta.ChangesInPlace(key, name) || slices.ContainsFunc(meta.Callers[key], func(call *metadata.CallGraphEdge) bool { return len(assignmentsAt(e.contextProvider, call, name)) > 0 })
	})
	return out
}

// isParameter reports whether an argument is a parameter of the function the
// call is in.
func isParameter(arg *metadata.CallArgument) bool {
	return arg.GetKind() == metadata.KindIdent && arg.Param
}

// constantStatus is the status a call writes by the framework's own response
// patterns. given are the statuses that are parameters.
func (e *Extractor) constantStatus(edge *metadata.CallGraphEdge, given map[string]int) int {
	name := e.contextProvider.GetString(edge.Callee.Name)
	pkg := e.contextProvider.GetString(edge.Callee.Pkg)
	scope := []string{pkg}
	if e.contextProvider.GetString(edge.Callee.RecvType) != "" {
		scope = e.calleeRecvForms(edge)
	}
	for _, p := range e.cfg.Framework.ResponsePatterns {
		if !p.StatusFromArg || p.StatusArgIndex < 0 || p.StatusArgIndex >= len(edge.Args) {
			continue
		}
		if !matchesCall(CredentialAccessor{CallRegex: p.CallRegex, RecvTypeRegex: p.RecvTypeRegex}, name, pkg, scope...) {
			continue
		}
		if code, ok := statusArgValue(edge.Args[p.StatusArgIndex]); ok {
			return code
		}
		if arg := edge.Args[p.StatusArgIndex]; isParameter(arg) {
			return given[arg.GetName()]
		}
	}
	return 0
}

// credentialOf is the credential a read of the request takes, when the
// framework's patterns say what it reads.
func (e *Extractor) credentialOf(read metadata.GateRead, meta *metadata.Metadata) (credential, bool) {
	edge := e.callAt(read.CallRef, meta)
	if edge == nil {
		return credential{}, false
	}
	name := e.contextProvider.GetString(edge.Callee.Name)
	pkg := e.contextProvider.GetString(edge.Callee.Pkg)
	recv := e.calleeRecvForms(edge)
	for _, acc := range e.cfg.Framework.CredentialReads.Accessors {
		if acc.Scheme != "" && matchesCall(acc, name, pkg, recv...) {
			return credential{scheme: strings.ToLower(acc.Scheme)}, true
		}
	}
	for _, p := range e.cfg.Framework.ParamPatterns {
		if _, ok := apiKeyLookupSources[p.ParamIn]; !ok || p.ParamArgIndex < 0 || p.ParamArgIndex >= len(read.Args) {
			continue
		}
		if !matchesCall(CredentialAccessor{CallRegex: p.CallRegex, RecvTypeRegex: p.RecvTypeRegex}, name, pkg, recv...) ||
			p.RecvType != "" && !slices.ContainsFunc(recv, func(r string) bool { return sameRecvType(p.RecvType, r) }) {
			continue
		}
		key := read.Args[p.ParamArgIndex]
		if key == "" {
			return credential{}, false
		}
		if p.ParamIn == "header" && strings.EqualFold(key, "Authorization") {
			return authorizationScheme(read.Words)
		}
		return credential{apiKeyShape: apiKeyShape{In: p.ParamIn, Name: key}}, true
	}
	return credential{}, false
}

// authorizationScheme is the HTTP scheme of an Authorization header, by the
// word the code looks for in front of the credentials. Without one there is
// nothing to say what the client has to write.
func authorizationScheme(words []string) (credential, bool) {
	found := ""
	for _, word := range words {
		first, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(word)), " ")
		if first != "bearer" && first != "basic" {
			continue
		}
		if found != "" && found != first {
			return credential{}, false
		}
		found = first
	}
	return credential{scheme: found}, found != ""
}

// sameRecvType compares a pattern's plain receiver type with one spelling of a
// callee's.
func sameRecvType(want, got string) bool {
	bare := func(s string) string { return strings.ReplaceAll(s, "*", "") }
	return bare(want) == bare(got)
}

// callAt finds the call graph edge of a call.
func (e *Extractor) callAt(ref metadata.CallRef, meta *metadata.Metadata) *metadata.CallGraphEdge {
	file, _, _ := parsePosition(ref.Position)
	for _, edge := range e.fileEdges(meta)[file] {
		if e.contextProvider.GetString(edge.Position) == ref.Position && e.contextProvider.GetString(edge.Callee.Name) == ref.Name {
			return edge
		}
	}
	return nil
}

func effective(name string, scheme SecurityScheme, cfg *APISpecConfig) SecurityScheme {
	if own, ok := cfg.SecuritySchemes[name]; ok {
		return own
	}
	return scheme
}
