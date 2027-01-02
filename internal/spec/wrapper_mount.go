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
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// detectForwardingMounts derives mount patterns for a project router's own
// Mount-style methods: an in-module method whose call to a framework mount
// forwards its own path parameter and its own sub-router parameter (issue #611).
//
//	func (r *Router) Mount(pattern string, sub *Router) {
//		r.chiRouter.Mount(r.getPattern(pattern), sub.chiRouter)
//	}
//	r.Mount("/api/v1", apiv1.Routes())
//
// The framework mount inside the wrapper can never be documented correctly on
// its own. Its path is whatever the wrapper made of the parameter — here a
// method call on the receiver, which renders as `/{path}` — and the router it
// mounts is a field of a parameter, which has no producer in the wrapper's body.
// Both are only known at the CALL SITE, and there the sub-router's routes hang
// under the router argument, so the prefix reaches them by tree containment the
// way it does for a framework mount written in place. This is the mount half of
// what DetectRouterWrappers does for registrations (#235).
//
// The router role is accepted only when the argument IS the parameter or a field
// reached from it (`sub`, `sub.chiRouter`, `&sub`): then the mounted router is
// part of the value the caller passed, and lives in that value's producer
// subtree. A router BUILT from a parameter (`buildRouter(cfg)`) is a new value
// the caller never produced, and mounting the caller's argument would prefix the
// wrong routes, so such a method is reported incomplete and left unapplied.
//
// Derivation is transitive, like the route half: a wrapper may forward into
// another wrapper's Mount before reaching the framework.
func detectForwardingMounts(meta *metadata.Metadata, cp ContextProvider, params *paramIndex, cfg *APISpecConfig) []DetectedWrapper {
	seeds := make([]MountPattern, 0, len(cfg.Framework.MountPatterns))
	for _, p := range cfg.Framework.MountPatterns {
		// Only a pattern that names a router argument mounts a sub-router;
		// a prefix-only grouping call has nothing to forward.
		if p.IsMount && p.RouterArgIndex >= 0 && (p.RouterFromArg || p.RouterArgIndex > 0) {
			seeds = append(seeds, p)
		}
	}

	found := map[string]DetectedWrapper{}
	for round := 0; round < wrapperDetectRounds && len(seeds) > 0; round++ {
		matchers := make([]*MountPatternMatcherImpl, 0, len(seeds))
		for _, p := range seeds {
			matchers = append(matchers, NewMountPatternMatcher(p, &APISpecConfig{}, cp))
		}
		var derived []MountPattern
		for i := range meta.CallGraph {
			meta.Guard().Check()
			edge := &meta.CallGraph[i]
			caller := wrapperMethodOf(meta, cp, edge)
			if caller == nil {
				continue
			}
			node := newEdgeNode(edge)
			for j, matcher := range matchers {
				if !matcher.MatchNode(node) {
					continue
				}
				w := deriveForwardingMount(cp, params, caller, seeds[j], edge)
				// A method may mount more than once — a fixed health router
				// beside the forwarded one — and the edges arrive in no useful
				// order, so a complete derivation replaces an incomplete one,
				// even from an earlier round. Between two complete ones the
				// first still wins.
				key := w.RecvType + "." + w.Methods[0]
				if prev, seen := found[key]; !seen || (!prev.Complete && w.Complete) {
					found[key] = w
					if w.Complete {
						derived = append(derived, *w.Mount)
					}
				}
				break // one pattern per edge: the first match is the framework's own
			}
		}
		seeds = derived
	}

	out := make([]DetectedWrapper, 0, len(found))
	for _, w := range found {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].RecvType != out[j].RecvType {
			return out[i].RecvType < out[j].RecvType
		}
		return out[i].Methods[0] < out[j].Methods[0]
	})
	return out
}

// deriveForwardingMount expresses one framework mount call's path and router
// roles in terms of the enclosing method's own parameters.
func deriveForwardingMount(cp ContextProvider, params *paramIndex, w *wrapperMethod, inner MountPattern, edge *metadata.CallGraphEdge) DetectedWrapper {
	mount := &MountPattern{
		CallRegex:      "^" + regexp.QuoteMeta(w.name) + "$",
		RecvTypeRegex:  recvTypeRegexFor(w),
		IsMount:        true,
		RouterFromArg:  true,
		RouterArgIndex: -1,
		argsOnly:       true,
	}
	out := DetectedWrapper{
		RecvType: w.fqRecv(),
		Methods:  []string{w.name},
		Via:      cp.GetString(edge.Callee.Pkg) + "." + cp.GetString(edge.Callee.Name),
		Mount:    mount,
	}
	arg := func(idx int) *metadata.CallArgument {
		if idx < 0 || idx >= len(edge.Args) {
			return nil
		}
		return edge.Args[idx]
	}

	pathOK := !inner.PathFromArg
	if inner.PathFromArg && !addsLiteralText(params, w, arg(inner.PathArgIndex), false) {
		if i, ok := params.indexOf(w, arg(inner.PathArgIndex)); ok {
			mount.PathFromArg, mount.PathArgIndex = true, i
			pathOK = true
		}
	}
	routerOK := false
	if name := valueRootIdent(arg(inner.RouterArgIndex)); name != "" {
		for i, param := range params.paramsOf(w) {
			if param == name {
				mount.RouterArgIndex = i
				routerOK = true
				break
			}
		}
	}
	// A path-only wrapper is a group, which detectGroupMounts owns; without the
	// router there is no sub-router to place under the prefix.
	out.Complete = pathOK && routerOK
	return out
}

// addsLiteralText reports whether a mount's path expression writes fixed text of
// its own — a string literal in the expression, or in the assignments of the
// locals it mentions (the hops indexOf follows to reach the parameter).
//
// The derived pattern records only WHICH parameter the path comes from, and the
// call site substitutes its own argument there, so text the wrapper adds around
// the parameter — `path.Join("/fixed", pattern)`, `pattern + "/"` — would be
// silently dropped from every route below the mount. Such a wrapper stays
// incomplete. Text added by a helper on the receiver (`r.getPattern(pattern)`,
// which prepends the receiver's current group prefix) is not visible here and is
// the containment case: the group the receiver sits in prefixes the mount call.
// A literal that removes rather than adds text (`strings.TrimSuffix(pattern,
// "/")`) is rejected too; leaving such a wrapper unapplied loses its prefix, the
// behavior before the derivation existed, rather than inventing one.
func addsLiteralText(params *paramIndex, w *wrapperMethod, arg *metadata.CallArgument, verbPrefixOK bool) bool {
	return slices.ContainsFunc(pathExprs(params, w, arg), func(e *metadata.CallArgument) bool {
		return hasStringLiteral(e, wrapperExprDepth, verbPrefixOK)
	})
}

// pathExprs returns an expression and the values assigned to the locals it
// mentions, through the same hops indexOf follows to reach a parameter.
func pathExprs(params *paramIndex, w *wrapperMethod, arg *metadata.CallArgument) []*metadata.CallArgument {
	var out []*metadata.CallArgument
	exprs := []*metadata.CallArgument{arg}
	seen := map[string]bool{}
	for hop := 0; hop < wrapperAssignHops && len(exprs) > 0; hop++ {
		out = append(out, exprs...)
		var next []*metadata.CallArgument
		for _, e := range exprs {
			for _, name := range identsIn(e, wrapperExprDepth) {
				if name == "" || seen[name] {
					continue
				}
				seen[name] = true
				for _, assign := range params.assignmentsOf(w, name) {
					value := assign.Value
					next = append(next, &value)
				}
			}
		}
		exprs = next
	}
	return out
}

// isVerbPrefixLiteral reports whether a quoted literal is only an HTTP verb and
// a space — the `"GET "` in `mux.HandleFunc("GET "+pattern, h)`. For a pattern
// that reads its verb from the path (MethodFromPath) that text is the verb
// carrier, not path text, so it does not count as text the wrapper adds.
func isVerbPrefixLiteral(quoted string) bool {
	_, ok := verbPrefix(quoted[1 : len(quoted)-1])
	return ok
}

// verbPrefix returns the verb of a text that is only an HTTP verb and a space.
func verbPrefix(text string) (string, bool) {
	verb, rest, ok := strings.Cut(text, " ")
	return verb, ok && rest == "" && isHTTPMethod(verb)
}

// identityFormatRE matches a format that is a single string verb, such as the
// "%s" in fmt.Sprintf("%s", pattern): it writes no text of its own. Several
// verbs ("%s%s") join values, so they are not an identity and stay rejected.
// The exemption applies only to the format position of a Sprintf call.
var identityFormatRE = regexp.MustCompile(`^%[sv]$`)

// isIdentityFormat reports whether format is the first argument of a Sprintf
// call and a single string verb. Only that position is exempt: a bare "%s"
// anywhere else (`prefix + "%s"`) is literal text the wrapper adds.
func isIdentityFormat(call, format *metadata.CallArgument) bool {
	if call.Fun == nil || calleeNameOf(call.Fun) != "Sprintf" || len(call.Args) != 2 || format == nil ||
		format.GetKind() != metadata.KindLiteral {
		return false
	}
	v := format.GetValue()
	return len(v) > 2 && (v[0] == '"' || v[0] == '`') && identityFormatRE.MatchString(v[1:len(v)-1])
}

// hasStringLiteral reports whether an expression contains a non-empty string
// literal, searching the same sub-expressions identsIn does.
func hasStringLiteral(arg *metadata.CallArgument, depth int, verbPrefixOK bool) bool {
	if arg == nil || depth <= 0 {
		return false
	}
	if arg.GetKind() == metadata.KindLiteral {
		v := arg.GetValue()
		if len(v) > 2 && (v[0] == '"' || v[0] == '`') && (!verbPrefixOK || !isVerbPrefixLiteral(v)) {
			return true
		}
	}
	for _, child := range []*metadata.CallArgument{arg.X, arg.Sel, arg.Fun} {
		if hasStringLiteral(child, depth-1, verbPrefixOK) {
			return true
		}
	}
	for i, a := range arg.Args {
		if i == 0 && isIdentityFormat(arg, a) {
			continue
		}
		if hasStringLiteral(a, depth-1, verbPrefixOK) {
			return true
		}
	}
	return false
}

// valueRootIdent returns the identifier an expression is a part of — the
// variable itself, or the variable a field selector chain, address-of or
// dereference starts from — and "" for anything that computes a new value.
func valueRootIdent(arg *metadata.CallArgument) string {
	if root := valueRoot(arg); root != nil {
		return root.GetName()
	}
	return ""
}

// valueRoot is valueRootIdent returning the identifier node itself, for a caller
// that resolves it further (a parameter traced back to its caller's argument).
// nil when the expression computes a new value — a call, a literal — since
// that value is no part of any variable.
func valueRoot(arg *metadata.CallArgument) *metadata.CallArgument {
	for depth := 0; arg != nil && depth < wrapperExprDepth; depth++ {
		switch arg.GetKind() {
		case metadata.KindIdent:
			return arg
		case metadata.KindSelector, metadata.KindUnary, metadata.KindStar, metadata.KindParen:
			arg = arg.X
		default:
			return nil
		}
	}
	return nil
}
