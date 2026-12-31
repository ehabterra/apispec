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
	"strings"

	"github.com/ehabterra/apispec/internal/metadata"
)

// This file reads verbs that code splits out of one text (issue #1242):
//
//	r.HandleFunc(path, h).Methods(strings.Split(verbs, ",")...)
//	for _, m := range strings.Split(verbs, ",") { r.Method(m, path, h) }
//
// The text and the separator are read through the caller's arguments, and the
// split is then done as the program does it. A part that is no verb an OpenAPI
// path item can hold is skipped, as in a list literal (verbsFromList). A split
// whose parts can't be told names no verb, and its route is reported instead of
// documented under the default one (RouteInfo.SplitUnread).

// splitVerbs is what a verb argument made by a split names. known is false when
// the text or the separator could not be read, or the parts are changed after
// the split; sep is the separator, "" when it is not known.
type splitVerbs struct {
	verbs []string
	known bool
	sep   string
}

// textFuncs are the functions of package strings a verb or its list is cleaned
// with, each applied to what it is given.
var textFuncs = map[string]func(string) string{
	"TrimSpace": strings.TrimSpace,
	"ToUpper":   strings.ToUpper,
	"ToLower":   strings.ToLower,
}

func sameText(s string) string { return s }

// splitVerbsAt reads the verb argument at index when it is the result of a
// split or one part of it, and returns nil when it is anything else.
func (r *RoutePatternMatcherImpl) splitVerbsAt(edge *metadata.CallGraphEdge, node TrackerNodeInterface, index int) *splitVerbs {
	p := r.pattern
	if (!p.MethodFromArg && !p.MethodArgVariadic) || edge == nil || index < 0 || index >= len(edge.Args) ||
		(p.PathFromArg && index == p.PathArgIndex) || (p.HandlerFromArg && index == p.HandlerArgIndex) {
		return nil
	}
	arg, clean := cleanedText(edge.Args[index])
	passed, at := resolveValueThroughParams(arg, node)
	call, cleanPart, made := r.splitBehind(passed, scopeOf(at, edge))
	if !made {
		// A parameter the function assigns stops the walk above. When its caller
		// passes a split, the verbs are what is left of that one.
		caller, from := resolveArgThroughParams(arg, node)
		if caller == passed {
			return nil
		}
		if _, _, made = r.splitBehind(caller, scopeOf(from, edge)); !made {
			return nil
		}
		return &splitVerbs{}
	}
	if call == nil || (arg.GetKind() == metadata.KindIdent && r.elementWritten(edge, arg.GetName())) {
		return &splitVerbs{}
	}

	sep, ok := r.textAt(call.Args[1], at, scopeOf(at, edge), paramHopLimit)
	if !ok {
		return &splitVerbs{}
	}
	text, ok := r.textAt(call.Args[0], at, scopeOf(at, edge), paramHopLimit)
	if !ok {
		return &splitVerbs{sep: sep}
	}
	out := &splitVerbs{known: true, sep: sep}
	for _, part := range strings.Split(text, sep) {
		verb := strings.ToUpper(clean(cleanPart(part)))
		if r.isValidHTTPMethod(verb) && !slices.Contains(out.verbs, verb) {
			out.verbs = append(out.verbs, verb)
		}
	}
	return out
}

// splitUnread reports whether a verb argument of the call is made by a split
// whose verbs could not be read.
func (r *RoutePatternMatcherImpl) splitUnread(edge *metadata.CallGraphEdge, node TrackerNodeInterface) bool {
	if edge == nil {
		return false
	}
	last := r.pattern.MethodArgIndex
	if r.pattern.MethodArgVariadic {
		last = len(edge.Args) - 1
	}
	for i := r.pattern.MethodArgIndex; i <= last; i++ {
		if split := r.splitVerbsAt(edge, node, i); split != nil && !split.known {
			return true
		}
	}
	return false
}

// splitUnreadAhead reports whether the calls node's is chained after name its
// verbs by a split that could not be read. Such a call is no verb modifier
// (IsVerbModifier), so what follows it in `r.Methods(strings.Split(verbs,
// ",")...).Path(p).HandlerFunc(h)` registers by itself, under the default verb.
// A sub-router made in between is a router of its own.
func (e *Extractor) splitUnreadAhead(node TrackerNodeInterface) bool {
	cp, ok := e.contextProvider.(*ContextProviderImpl)
	if !ok || node == nil || node.GetEdge() == nil {
		return false
	}
	for call := node.GetEdge().ChainParent; call != nil && !opensSubrouter(cp, e.cfg, call); call = call.ChainParent {
		for _, m := range e.routeMatchers {
			r, ok := m.(*RoutePatternMatcherImpl)
			if ok && !r.pattern.PathFromArg && !r.pattern.HandlerFromArg && r.MatchEdge(call) && r.splitUnread(call, node) {
				return true
			}
		}
	}
	return false
}

// scopeOf is the call an argument resolved at is written in, or edge.
func scopeOf(at TrackerNodeInterface, edge *metadata.CallGraphEdge) *metadata.CallGraphEdge {
	if at != nil && at.GetEdge() != nil {
		return at.GetEdge()
	}
	return edge
}

// splitBehind follows an argument written at scope to the split that makes it:
// through a loop variable to the list it walks, and through a local to the one
// value it is assigned. clean is what each part goes through on the way.
//
// made reports that a split is behind the argument at all. call is nil when it
// is not the split alone: a part of the list, the list with more appended, or a
// variable that is written more than once.
func (r *RoutePatternMatcherImpl) splitBehind(arg *metadata.CallArgument, scope *metadata.CallGraphEdge) (call *metadata.CallArgument, clean func(string) string, made bool) {
	clean = sameText
	changed := false
	for range wrapperExprDepth {
		inner, cleaned := cleanedText(arg)
		arg, clean = inner, after(cleaned, clean)
		if isSplitCall(arg) {
			if changed {
				return nil, nil, true
			}
			return arg, clean, true
		}
		if whole := wholeList(arg); whole != nil {
			arg, changed = whole, true
			continue
		}
		if arg.GetKind() != metadata.KindIdent || !arg.Local {
			break
		}
		writes := r.localWrites(arg.GetName(), scope)
		if len(writes) != 1 {
			made = slices.ContainsFunc(writes, func(w metadata.Assignment) bool {
				value, _ := cleanedText(&w.Value)
				return isSplitCall(value)
			})
			break
		}
		changed = changed || r.elementWritten(scope, arg.GetName())
		arg = &writes[0].Value
	}
	return nil, nil, made
}

// localWrites returns the writes, a range clause's included, that can give the
// local of that name its value at the call.
func (r *RoutePatternMatcherImpl) localWrites(name string, scope *metadata.CallGraphEdge) []metadata.Assignment {
	impl, ok := r.contextProvider.(*ContextProviderImpl)
	if !ok {
		return nil
	}
	// A function literal has no record of its own: the declared function around
	// it holds its variables too.
	body := bodyOfCall(impl.meta, &scope.Caller)
	if !body.found && scope.ParentFunction != nil {
		body = bodyOfCall(impl.meta, scope.ParentFunction)
	}
	writes := body.assigns[name]
	if len(writes) == 0 {
		writes = assignmentsAt(impl, scope, name)
	}
	writes = withMethodDecls(writes, body, name, impl.meta)
	return writesOfVariableAt(writes, callPoint(scope), impl.controlFlow(), impl.meta)
}

// isSplitCall reports whether arg calls strings.Split or strings.SplitSeq.
func isSplitCall(arg *metadata.CallArgument) bool {
	name, args := stringsCall(arg)
	return (name == "Split" || name == "SplitSeq") && len(args) == 2
}

// wholeList returns the list an element, a reslice or an append starts from, or
// nil when arg is none of them.
func wholeList(arg *metadata.CallArgument) *metadata.CallArgument {
	switch arg.GetKind() {
	case metadata.KindIndex, metadata.KindSlice:
		return arg.X
	case metadata.KindCall:
		if arg.Fun.GetKind() == metadata.KindIdent && arg.Fun.GetName() == "append" && len(arg.Args) > 0 {
			return arg.Args[0]
		}
	}
	return nil
}

// textAt returns the text an argument written at scope holds in the invocation
// at belongs to. It is followed through parameters to the caller, through a
// local with a single assignment, and into the operands of a `+`. A parameter
// the function assigns is not what the caller passed, so its text is not known.
func (r *RoutePatternMatcherImpl) textAt(arg *metadata.CallArgument, at TrackerNodeInterface, scope *metadata.CallGraphEdge, depth int) (string, bool) {
	clean := sameText
	for ; depth > 0; depth-- {
		inner, cleaned := cleanedText(arg)
		arg, clean = inner, after(cleaned, clean)
		if text, ok := r.contextProvider.ConstantValue(arg); ok {
			return clean(text), true
		}
		if arg.GetKind() == metadata.KindBinary {
			var joined strings.Builder
			operands := flattenConcat(arg, nil)
			for _, operand := range operands {
				text, ok := r.textAt(operand, at, scope, depth-1)
				if !ok {
					return "", false
				}
				joined.WriteString(text)
			}
			return clean(joined.String()), len(operands) > 0
		}
		if arg.GetKind() == metadata.KindIdent {
			assigns := assignmentsAt(r.contextProvider, scope, arg.GetName())
			if len(assigns) > 1 || (len(assigns) == 1 && !arg.Local) {
				return "", false
			}
			if len(assigns) == 1 {
				arg = &assigns[0].Value
				continue
			}
		}
		passed, from := resolveValueThroughParams(arg, at)
		if passed == arg {
			break
		}
		arg, at, scope = passed, from, scopeOf(from, scope)
	}
	return "", false
}

// cleanedText looks through the calls that clean a text (textFuncs) and returns
// what they are given with the function they add up to.
func cleanedText(arg *metadata.CallArgument) (*metadata.CallArgument, func(string) string) {
	clean := sameText
	for range wrapperExprDepth {
		if arg.GetKind() == metadata.KindParen {
			arg = arg.X
			continue
		}
		name, args := stringsCall(arg)
		f := textFuncs[name]
		if f == nil || len(args) != 1 {
			break
		}
		arg, clean = args[0], after(f, clean)
	}
	return arg, clean
}

// after is first, then next.
func after(first, next func(string) string) func(string) string {
	return func(s string) string { return next(first(s)) }
}

// stringsCall returns the name and arguments of a call to a function of the
// standard library's strings package.
func stringsCall(arg *metadata.CallArgument) (string, []*metadata.CallArgument) {
	for arg.GetKind() == metadata.KindParen {
		arg = arg.X
	}
	if arg.GetKind() != metadata.KindCall || calleePkgOf(arg.Fun) != "strings" {
		return "", nil
	}
	return calleeNameOf(arg.Fun), arg.Args
}
