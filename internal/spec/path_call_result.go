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
	"slices"

	"github.com/ehabterra/apispec/internal/metadata"
)

// callResultPath resolves a path operand that is a CALL by reading what the
// called function returns (issue #686).
//
// The shape is a service that builds its API base from configuration:
//
//	APIv1 = router.Group(conf.BaseUri(config.ApiUri))
//
//	func (c *Config) BaseUri(res string) string {
//		if c.SiteUrl() == "" {
//			return res
//		}
//		return strings.TrimRight(u.EscapedPath(), "/") + res
//	}
//
// Before this every route under the group was documented at `/{path}/…`: the
// ladder had no rung for a call, so the whole prefix became a placeholder for
// the one part of it that is a deployment setting.
//
// The call contributes its argument only under a narrow rule, which is what
// keeps it honest (golden rule #7): every return statement is either the bare
// parameter or `<runtime value> + parameter`, and at least one is the bare
// parameter. The runtime part is then a base path the server is deployed
// under — configuration, not an API segment, and absent in the bare branch —
// so the API's own path is the parameter. Anything else declines and keeps the
// placeholder: two different literals, a value unrelated to the parameter, or
// a constant prefix, which IS a segment of the API and would be lost.
//
// A callee with no bare-parameter return (only `dyn + res`) declines too. Its
// prefix is present on every path through the body, so dropping it would claim
// a path the server never serves; the rule above earns the drop only because
// the body itself shows the prefix can be absent.
//
// The call-site argument is resolved by the rest of the ladder in node's frame,
// where the call is written, and read at `at` (see variableValue); with no node
// (a call-site rung with no frame to evaluate in) only a frame-free value — a
// literal or a constant — is accepted.
func (b *BasePatternMatcher) callResultPath(call *metadata.CallArgument, node TrackerNodeInterface, at codePos, depth int) (string, bool) {
	if call == nil || call.GetKind() != metadata.KindCall || depth >= maxPathVarDepth {
		return "", false
	}
	// The standard library's path.Join has no body to read, and its result is
	// known exactly once its arguments are (issue #708).
	if isPathJoin(call) {
		return b.joinedPath(call, node, at, depth)
	}
	meta := b.metadata()
	if meta == nil {
		return "", false
	}
	// The edge names the callee as the call graph resolved it, which is the
	// only package-correct answer for a cross-package method call (golden rule
	// #10): its Fun is a selector whose ident name is empty.
	edge := call.Edge
	if edge == nil {
		edge = callEdgeAt(meta, call, node)
	}
	if edge == nil {
		return "", false
	}
	body := bodyOfCall(meta, &edge.Callee)
	param, ok := b.passedThroughParam(body, call.ParamArgMap)
	if !ok {
		return "", false
	}
	bound := call.ParamArgMap[param]
	if node == nil {
		return b.callSiteArgValue(&bound, depth+1)
	}
	return b.pathValue(&bound, node, at, depth+1)
}

// pathValue resolves a whole path expression in node's frame, read at `at`,
// reporting false when any part of it would have needed a placeholder.
func (b *BasePatternMatcher) pathValue(arg *metadata.CallArgument, node TrackerNodeInterface, at codePos, depth int) (string, bool) {
	if arg.GetKind() == metadata.KindBinary {
		v, dyn := b.resolveConcatenatedPath(arg, node, at, depth)
		return v, len(dyn) == 0
	}
	v, name := b.resolvePathOperand(arg, node, at, depth)
	return v, name == ""
}

// passedThroughParam returns the parameter a callee hands back as the API's
// path under callResultPath's rule, and false when the body does not fit it.
//
// params is the call's parameter→argument binding, so its keys are the
// callee's parameter names.
func (b *BasePatternMatcher) passedThroughParam(body calleeBody, params map[string]metadata.CallArgument) (string, bool) {
	if body.naked || len(body.returns) == 0 || len(params) == 0 {
		return "", false
	}
	param, bare := "", false
	for _, ret := range body.returns {
		if len(ret) != 1 {
			return "", false
		}
		name, isBare, ok := b.returnedParam(&ret[0], params)
		if !ok || (param != "" && name != param) {
			return "", false
		}
		param, bare = name, bare || isBare
	}
	if !bare {
		return "", false
	}
	// Reassigned in the body, shadowed by a local of the same name, or handed
	// out by address (`rewrite(&res)`, a pointer method): the identifier the
	// return names is then not (only) what the caller passed.
	if len(body.assigns[param]) > 0 || slices.Contains(body.shadowed, param) || slices.Contains(body.addressed, param) {
		return "", false
	}
	return param, true
}

// returnedParam classifies one returned value: the bare parameter, or the
// parameter concatenated after a runtime prefix.
func (b *BasePatternMatcher) returnedParam(rv *metadata.CallArgument, params map[string]metadata.CallArgument) (name string, bare, ok bool) {
	rv = unwrapValue(rv)
	if name, ok := paramIdent(rv, params); ok {
		return name, true, true
	}
	operands := flattenConcat(rv, nil)
	if len(operands) < 2 {
		return "", false, false
	}
	name, ok = paramIdent(operands[len(operands)-1], params)
	if !ok {
		return "", false, false
	}
	for _, op := range operands[:len(operands)-1] {
		if !b.runtimeOperand(op, params) {
			return "", false, false
		}
	}
	return name, false, true
}

// paramIdent reports the parameter an identifier names, through parentheses
// and conversions.
func paramIdent(arg *metadata.CallArgument, params map[string]metadata.CallArgument) (string, bool) {
	arg = unwrapValue(arg)
	if arg.GetKind() != metadata.KindIdent {
		return "", false
	}
	name := arg.GetName()
	_, ok := params[name]
	return name, ok && name != ""
}

// runtimeOperand reports whether a prefix operand is a value known only at
// runtime — a call or a field read — rather than something the path would be
// wrong without.
//
// Only those two forms are accepted, after looking through parentheses and
// conversions; every other kind is refused rather than assumed runtime, since a
// kind this does not classify can hold a constant — `("/v0") + res` is a
// constant segment in parentheses. An identifier is refused whatever it names:
// a parameter's value comes from the caller and may well be a literal segment,
// and a local may hold a constant. A constant is refused because it IS a
// segment of the API. An operand that reads any parameter is refused too, since
// its value then depends on the path rather than on the deployment.
func (b *BasePatternMatcher) runtimeOperand(op *metadata.CallArgument, params map[string]metadata.CallArgument) bool {
	op = unwrapValue(op)
	switch op.GetKind() {
	case metadata.KindCall, metadata.KindSelector:
	default:
		return false
	}
	if _, isConst := b.contextProvider.ConstantValue(op); isConst {
		return false
	}
	return !readsParam(op, params)
}

// unwrapValue looks through parentheses and the conversions that keep the
// string an operand holds; a code-point conversion is left in place (see
// conversionOperand), so it is neither the parameter nor a runtime prefix.
func unwrapValue(arg *metadata.CallArgument) *metadata.CallArgument {
	for arg != nil {
		if arg.GetKind() == metadata.KindParen {
			arg = arg.X
			continue
		}
		inner, ok := conversionOperand(arg)
		if !ok {
			return arg
		}
		arg = inner
	}
	return nil
}

// callEdgeAt finds the call graph edge of a call expression that carries none
// of its own — an assignment's right-hand side is recorded as a separate copy
// of the expression, so `base := conf.BaseUri(…)` reaches the ladder without
// the edge its call made. The edge is the one the function enclosing node made
// at the call's position, to the callee it names; with two candidates there is
// no one callee to read, and none is returned.
func callEdgeAt(meta *metadata.Metadata, call *metadata.CallArgument, node TrackerNodeInterface) *metadata.CallGraphEdge {
	if node == nil || node.GetEdge() == nil {
		return nil
	}
	name, pos := calleeNameOf(call.Fun), call.GetPosition()
	if name == "" || pos == "" {
		return nil
	}
	site := node.GetEdge()
	scopes := []*metadata.Call{&site.Caller}
	if site.ParentFunction != nil {
		scopes = append(scopes, site.ParentFunction)
	}
	for _, scope := range scopes {
		var found *metadata.CallGraphEdge
		for _, e := range meta.Callers[scope.BaseID()] {
			if getString(meta, e.Position) != pos || getString(meta, e.Callee.Name) != name {
				continue
			}
			if found != nil {
				return nil
			}
			found = e
		}
		if found != nil {
			return found
		}
	}
	return nil
}
