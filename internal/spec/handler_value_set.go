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

// The values an interface-typed handler may hold (issue #814).
//
// An interface names no concrete type, so on its type alone a handler value
// stands for every recorded implementer — types the code never assigns to it
// included. What it can hold is what the code gives it: the assignments that
// reach the read, what the helper it comes from returns, what its caller
// passed. Followed to the end, those are a COMPLETE set, of one or of several,
// and the route documents exactly it. Where any of them cannot be read — a
// field, an element, an address handed out, a function outside the analysed
// packages — the set is unbounded, and no implementer is known to serve
// (golden rule #7).
//
// A handler may also WRAP others: `h = logging(h)` holds a func that calls the
// h above it. Nothing says what the func calls, but the call that made it was
// given the handlers it can, and those are the route's as they are when the
// call is written in the registration itself (handlerSelection).

// maxHandlerValueSteps bounds one resolution by the values it reads in total,
// not by its depth: each assignment may name a variable with several of its
// own, so the paths multiply while the depth stays small (golden rule #6).
const maxHandlerValueSteps = 64

// handlerValueSet accumulates one resolution.
type handlerValueSet struct {
	meta    *metadata.Metadata
	flow    *blockIndex
	methods []string

	handlerTally
	steps   int
	foreign int
	// open holds the assignments being read, so that one met again through
	// itself (`for … { h = logging(h) }`) adds nothing to what it already adds.
	open map[openWrite]bool
}

// handlerTally is what a set has gathered so far.
type handlerTally struct {
	keys []string
	// values counts the alternatives the keys come from. A call that wraps
	// handlers is one, however many it was given.
	values int
	// silent records a concrete value that declares no configured handler
	// method: it can serve, with a body nothing here can read.
	silent bool
	// unknown records a wrapped handler whose own values are not known.
	unknown bool
}

// openWrite is one assignment to a variable, in one entry of its function.
type openWrite struct {
	frame *handlerFrame
	name  string
	pos   codePos
}

// handlerFrame is one function body values are read in: the one the
// registration is written in, or one a value led into.
type handlerFrame struct {
	body calleeBody
	// binds maps a callee's parameters to the arguments of the call that
	// entered it, which are read in parent at the point parentAt.
	binds    map[string]metadata.CallArgument
	parent   *handlerFrame
	parentAt readPoint
	// edge and node place the registration's own frame: node is the tracker
	// node its caller is found above, nil where there is none (a plan).
	edge *metadata.CallGraphEdge
	node TrackerNodeInterface
	// builds reports that a value read in this body was made there and may
	// hold what the body was given: a func, a struct with the handler in a
	// field.
	builds bool
}

// handlerValueMethodKeys is handlerMethodKeys for a registration's handler
// argument, narrowed to the values an interface-typed one may hold at the
// call. edge is the call the argument is passed to, in the function the
// argument is written in.
//
// serves are the handlers known to serve: every one the value can be, or none
// when that is not known. The one set that may be short is a wrapping call's,
// given one handler that can be followed and one that cannot: it keeps the
// first, as the same call written in the registration does.
//
// reaches is what a walk that only needs to REACH code may follow. It is the
// same list when all of it is known, and otherwise the fan-out to every
// recorded implementer, which no route may document.
//
// The tracker and the extractor both ask here, so they cannot disagree, but
// they know different things. A plan is shared by every path to its node, so
// the tracker passes no node and a parameter's value stays unknown to it; the
// extractor passes the node it walked to, and a parameter is followed to what
// this path's caller passed.
//
// The lookup runs only for a value of interface type with a candidate, so the
// common shapes cost what they did. With exactly one, the answer is that one
// unless the lookup met a function outside the analysed packages.
func handlerValueMethodKeys(meta *metadata.Metadata, cp ContextProvider, handlerMethods []string, edge *metadata.CallGraphEdge, node TrackerNodeInterface, arg *metadata.CallArgument) (serves, reaches []string) {
	pkg, name, pointer := handlerValueTypeOf(arg)
	keys := handlerMethodKeys(meta, handlerMethods, pkg, name, pointer)
	if len(keys) == 0 || !handlerInterfaceType(meta, pkg, name) {
		return keys, keys
	}
	sole := len(keys) == 1
	impl, ok := cp.(*ContextProviderImpl)
	if !ok || edge == nil {
		if sole {
			return keys, keys
		}
		return nil, keys
	}
	set := &handlerValueSet{meta: meta, flow: impl.controlFlow(), methods: handlerMethods, open: map[openWrite]bool{}}
	frame := &handlerFrame{body: enclosingBody(meta, edge), edge: edge, node: node}
	known := set.add(arg, 0, frame, callPoint(edge)) && set.steps <= maxHandlerValueSteps
	if sole && set.foreign == 0 {
		return keys, keys
	}
	if !known || (set.values > 1 && (set.silent || set.unknown)) {
		// One value of several with no readable body leaves the others only
		// some of what may serve.
		return nil, keys
	}
	slices.Sort(set.keys)
	serves = slices.Compact(set.keys)
	if set.unknown || sole {
		return serves, keys
	}
	return serves, serves
}

// enclosingBody returns the recorded body an edge's call is written in. A
// function literal has no record of its own: its writes are filed under the
// declaration around it.
func enclosingBody(meta *metadata.Metadata, edge *metadata.CallGraphEdge) calleeBody {
	if body := bodyOfCall(meta, &edge.Caller); body.found {
		return body
	}
	return bodyOfCall(meta, edge.ParentFunction)
}

// add adds every handler value can be, read at a point of frame, and reports
// whether that is known. idx is the result taken when value is a call that
// yields several.
func (s *handlerValueSet) add(value *metadata.CallArgument, idx int, frame *handlerFrame, at readPoint) bool {
	if s.steps++; value == nil || s.steps > maxHandlerValueSteps {
		return false
	}
	if value.GetKind() == metadata.KindIdent && value.GetName() == "nil" && value.GetType() == "nil" && value.GetPkg() == "" {
		// The predeclared nil belongs to no package. A variable that took the
		// name does, and so it is told apart even when its type is called nil.
		return true
	}
	if value.GetKind() == metadata.KindCall {
		return s.addCall(value, idx, frame, at)
	}
	if s.addConcrete(value) {
		frame.builds = frame.builds || !emptyLiteral(value)
		return true
	}
	switch value.GetKind() {
	case metadata.KindParen:
		return s.add(value.X, idx, frame, at)
	case metadata.KindTypeConversion:
		// `http.Handler(health{})` is the value it converts.
		to := value.Fun
		for to != nil && to.GetKind() == metadata.KindParen {
			to = to.X
		}
		if len(value.Args) == 1 && handlerInterfaceType(s.meta, calleePkgOf(to), calleeNameOf(to)) {
			return s.add(value.Args[0], 0, frame, at)
		}
		// `http.HandlerFunc(func(…){…})` is a value of the type it names.
		if name := calleeNameOf(to); name != "" {
			s.addType(calleePkgOf(to), name, false)
			frame.builds = true
			return true
		}
	case metadata.KindIdent:
		return s.addVariable(value, frame, at)
	}
	return false
}

// addConcrete adds a value whose type is not an interface, and reports whether
// it is one. It serves through its own methods only: one that declares no
// configured handler method (a func, or an embedded http.Handler supplies it,
// or its package is not analysed) has no body to read.
func (s *handlerValueSet) addConcrete(value *metadata.CallArgument) bool {
	pkg, name, pointer := handlerValueTypeOf(value)
	if name == "" || handlerInterfaceType(s.meta, pkg, name) {
		return false
	}
	s.addType(pkg, name, pointer)
	return true
}

// addType adds one value of a concrete type.
func (s *handlerValueSet) addType(pkg, name string, pointer bool) {
	keys := handlerMethodKeys(s.meta, s.methods, pkg, name, pointer)
	s.silent = s.silent || len(keys) == 0
	s.keys = append(s.keys, keys...)
	s.values++
}

// emptyLiteral reports whether a value is a composite literal with nothing in
// it, or the address of one: what it was made beside, it does not hold.
func emptyLiteral(value *metadata.CallArgument) bool {
	if value.GetKind() == metadata.KindUnary && value.X != nil {
		value = value.X
	}
	return value.GetKind() == metadata.KindCompositeLit && len(value.Args) == 0
}

// addVariable adds every value a variable may hold where it is read: the one
// pinned there when a write certainly settles it, every write that can reach
// the read otherwise, and for a parameter what its caller passed too.
func (s *handlerValueSet) addVariable(v *metadata.CallArgument, frame *handlerFrame, at readPoint) bool {
	name := v.GetName()
	if !frame.body.found {
		return false
	}
	vars := frame.body.vars
	self, ok := variableNamed(vars, v)
	if !ok || (self != nil && self.Indirect) {
		return false
	}
	writes := frame.body.assigns[name]
	if vars != nil && len(vars.Decls[name]) > 0 {
		writes = append(slices.Clone(vars.Decls[name]), writes...)
	}
	if self != nil && self.At != nil {
		// The writes filed under the name belong to several variables.
		var own []metadata.Assignment
		for i := range writes {
			if standsFor(self, &writes[i].Lhs) {
				own = append(own, writes[i])
			}
		}
		writes = own
	}
	for i := range writes {
		if pv := writes[i].Target; pv != nil && s.meta.PackageVarAddressed(getString(s.meta, pv.Pkg), getString(s.meta, pv.Name)) {
			return false
		}
	}
	// Past a goto, neither order nor nesting says which writes ran: each may
	// be the one the read sees.
	ordered := vars == nil || !vars.Jumps
	if ordered {
		if w := s.pinned(writes, at); w != nil {
			return s.addWrite(name, w, frame)
		}
	}
	reaching, settled, ok := s.reaching(writes, at, ordered)
	if !ok {
		return false
	}
	for _, w := range reaching {
		if !s.addWrite(name, w, frame) {
			return false
		}
	}
	switch {
	case settled:
		return true
	case self != nil && self.Given:
		return false
	case v.Local:
		// A local starts out nil, which serves nothing. One with no write at
		// all was given its value in some form that records none.
		return len(reaching) > 0
	}
	return s.addParameter(v, len(writes) == 0, frame)
}

// variableNamed returns what the body's facts say about the variable an
// identifier names, nil when they have nothing to say. ok is false when the
// name is several variables' and none of them is known to be this one.
func variableNamed(vars *metadata.InterfaceVars, ident *metadata.CallArgument) (self *metadata.InterfaceVar, ok bool) {
	if vars == nil {
		return nil, true
	}
	ok = true
	for i := range vars.Vars {
		v := &vars.Vars[i]
		if v.Name != ident.GetName() {
			continue
		}
		if v.At == nil || standsFor(v, ident) {
			return v, true
		}
		ok = false
	}
	return nil, ok
}

// standsFor reports whether an identifier is one of those that name a variable
// sharing its name with others.
func standsFor(v *metadata.InterfaceVar, ident *metadata.CallArgument) bool {
	_, line, col := parsePosition(ident.GetPosition())
	return slices.Contains(v.At, metadata.SourcePoint{Line: line, Col: col})
}

// addWrite adds every value one assignment gives a variable, read where it is
// written.
func (s *handlerValueSet) addWrite(name string, w *metadata.Assignment, frame *handlerFrame) bool {
	write := openWrite{frame: frame, name: name, pos: assignmentPos(s.meta, w)}
	if s.open[write] {
		return true
	}
	s.open[write] = true
	defer delete(s.open, write)
	return s.add(&w.Value, w.ReturnIndex, frame, readPoint{pos: write.pos, strict: true})
}

// addParameter adds what the caller passed for a parameter. A package-level
// variable and a closure's own parameter land here too: nothing binds either
// by name, so they are unknown.
func (s *handlerValueSet) addParameter(v *metadata.CallArgument, unwritten bool, frame *handlerFrame) bool {
	if frame.parent != nil {
		arg, ok := frame.binds[v.GetName()]
		return ok && s.add(&arg, 0, frame.parent, frame.parentAt)
	}
	if frame.node == nil {
		return false
	}
	arg, caller := paramViaParent(v, frame.node, unwritten)
	if arg == nil || caller == nil || caller.GetEdge() == nil {
		return false
	}
	edge := caller.GetEdge()
	if !unwritten && edge.Callee.BaseID() != frame.edge.Caller.BaseID() {
		// Bound further out than the call into this function, past a frame
		// that was not asked whether it forwards the value untouched.
		return false
	}
	return s.add(arg, 0, &handlerFrame{body: enclosingBody(s.meta, edge), edge: edge, node: caller}, callPoint(edge))
}

// addCall adds every handler a call's result can be or wrap.
//
// What the callee returns answers for it when every value returned is one it
// was given or one that holds nothing (`return h`, `return health{}`). A value
// it builds around its arguments, or one that cannot be read, serves through
// the handlers it was given: each is judged by itself, as handlerSelection
// judges those of a call written in the registration, and one that is not
// known leaves the others standing.
func (s *handlerValueSet) addCall(call *metadata.CallArgument, idx int, frame *handlerFrame, at readPoint) bool {
	before := s.handlerTally
	body, found := s.calledBody(call, frame)
	known, builds := false, false
	if found {
		known, builds = s.addResult(call, body, idx, frame, at)
	}
	if known && !builds {
		return true
	}
	if !known {
		s.handlerTally = before
		known = s.addConcrete(call)
	}
	if !found && !known && s.outsideAnalysis(call) {
		s.foreign++
	}
	// A body that was read and gives no answer may return a handler of its own
	// as well; one that cannot be read at all is taken for a wrapper.
	unread := found && !known
	silent := s.silent
	s.silent = before.silent
	wrapped, readable := s.addWrapped(call, frame, at)
	if !wrapped {
		// Given no handler here, but perhaps something that holds one.
		frame.builds = frame.builds || builds
		s.silent = silent
		return known
	}
	s.values = before.values + 1
	s.unknown = s.unknown || unread
	return readable
}

// addWrapped adds the values of the handlers among a call's arguments, and
// among those of the calls written in them. wrapped reports whether there are
// any; readable is false when a func converted to a handler stands beside
// them, whose body is none of a handler method's and so not among the keys.
//
// An argument for a parameter the callee never names is none of them: whatever
// the result holds, it is not that.
func (s *handlerValueSet) addWrapped(call *metadata.CallArgument, frame *handlerFrame, at readPoint) (wrapped, readable bool) {
	readable = true
	body, found := s.calledBody(call, frame)
	outside := !found && s.outsideAnalysis(call)
	for i, arg := range call.Args {
		if arg == nil || unreadArgument(body, call, i) {
			continue
		}
		inner, innerReadable := s.addPassed(arg, outside, frame, at)
		wrapped, readable = wrapped || inner, readable && innerReadable
	}
	return wrapped, readable || !wrapped
}

// addPassed is addWrapped for one argument. A callee outside the module
// (outside) also serves through the handler a call returns beside an error
// (`lo.Must(newItems())`) and through those a literal holds
// (`lib.New(lib.Options{Handler: h})`): it has no body to say otherwise.
func (s *handlerValueSet) addPassed(arg *metadata.CallArgument, outside bool, frame *handlerFrame, at readPoint) (wrapped, readable bool) {
	pkg, name, pointer := handlerValueTypeOf(arg)
	if keys := handlerMethodKeys(s.meta, s.methods, pkg, name, pointer); len(keys) > 0 {
		before, foreign := s.handlerTally, s.foreign
		if s.add(arg, 0, frame, at) {
			return true, true
		}
		s.handlerTally = before
		if s.foreign != foreign || ambiguousHandlerValue(s.meta, keys, pkg, name) {
			s.unknown = true
		} else {
			s.keys = append(s.keys, keys...)
		}
		return true, true
	}
	if arg.GetKind() == metadata.KindCall {
		if outside {
			if added, addedReadable := s.addReturned(arg, frame, at); added {
				return true, addedReadable
			}
		}
		return s.addWrapped(arg, frame, at)
	}
	if convertsFunc(arg) {
		return false, false
	}
	readable = true
	if outside {
		for _, value := range literalValues(arg) {
			inner, innerReadable := s.addPassed(value, true, frame, at)
			wrapped, readable = wrapped || inner, readable && innerReadable
		}
	}
	return wrapped, readable
}

func (s *handlerValueSet) addReturned(call *metadata.CallArgument, frame *handlerFrame, at readPoint) (added, readable bool) {
	if _, found := s.calledBody(call, frame); !found {
		return false, false
	}
	before := s.handlerTally
	readable = s.addCall(call, 0, frame, at)
	if len(s.keys) > len(before.keys) {
		return true, readable
	}
	s.handlerTally = before
	return false, false
}

func literalValues(arg *metadata.CallArgument) []*metadata.CallArgument {
	if arg.GetKind() == metadata.KindUnary && arg.X != nil {
		arg = arg.X
	}
	if arg.GetKind() != metadata.KindCompositeLit {
		return nil
	}
	var values []*metadata.CallArgument
	for _, elt := range arg.Args {
		if elt != nil && elt.GetKind() == metadata.KindKeyValue {
			elt = elt.Fun
		}
		if elt != nil {
			values = append(values, elt)
		}
	}
	return values
}

// outsideAnalysis reports whether a call names a function of a package that is
// not analysed. Such a call may return a handler of its own, so the module's
// only implementer is no longer the answer by elimination.
func (s *handlerValueSet) outsideAnalysis(call *metadata.CallArgument) bool {
	pkg := calleePkgOf(call.Fun)
	if pkg == "" {
		return false
	}
	_, analysed := s.meta.Packages[pkg]
	return !analysed
}

// unreadArgument reports whether a call binds its i-th argument to a parameter
// the callee never names.
func unreadArgument(body calleeBody, call *metadata.CallArgument, i int) bool {
	if body.vars == nil {
		return false
	}
	// A variadic parameter is bound to the first of its arguments and takes the
	// rest as well. It is told by its name, not by its place: the arguments of a
	// method expression (`T.wrap(v, h)`) start with a receiver the parameters do
	// not list. Several blank parameters share one binding, which may be any of
	// theirs, so then only the argument bound is known to be unused.
	variadic := ""
	if n := len(body.params); n > 0 && body.params[n-1].GetKind() == metadata.KindEllipsis {
		variadic = body.params[n-1].GetName()
	}
	blanks := 0
	for _, name := range body.vars.Unread {
		if name == "_" {
			blanks++
		}
	}
	for _, name := range body.vars.Unread {
		bound, ok := call.ParamArgMap[name]
		if !ok || bound.Position <= 0 || bound.GetKind() == metadata.KindCall && bound.GetType() == "" {
			// Nothing is passed for it, or a call with several results is,
			// which stands for the parameters after it too.
			continue
		}
		first := slices.IndexFunc(call.Args, func(arg *metadata.CallArgument) bool {
			return arg != nil && arg.Position == bound.Position
		})
		takesRest := name == variadic && (name != "_" || blanks == 1)
		if first == i || takesRest && first >= 0 && first < i {
			return true
		}
	}
	return false
}

// convertsFunc reports whether an argument is a func converted to a named type
// (`http.HandlerFunc(get)`).
func convertsFunc(arg *metadata.CallArgument) bool {
	if arg.GetKind() != metadata.KindTypeConversion || len(arg.Args) != 1 || arg.Args[0] == nil {
		return false
	}
	return arg.Args[0].GetKind() == metadata.KindFuncLit || strings.HasPrefix(arg.Args[0].GetType(), "func(")
}

// addResult adds every value a call's callee returns at index idx, and reports
// whether they are known: not where the results change after the callee's
// return statements ran. builds is handlerFrame's, for the callee's body.
func (s *handlerValueSet) addResult(call *metadata.CallArgument, body calleeBody, idx int, frame *handlerFrame, at readPoint) (known, builds bool) {
	if body.naked || len(body.returns) == 0 {
		return false, false
	}
	if body.vars != nil && slices.Contains(body.vars.RewrittenResults, idx) {
		return false, false
	}
	callee := &handlerFrame{body: body, binds: call.ParamArgMap, parent: frame, parentAt: at}
	for _, values := range body.returns {
		value, take := (*metadata.CallArgument)(nil), 0
		switch {
		case idx < len(values):
			value = &values[idx]
		case len(values) == 1 && values[0].GetKind() == metadata.KindCall:
			// `return other()` hands on every result of the call.
			value, take = &values[0], idx
		}
		if value == nil {
			return false, false
		}
		file, line, col := parsePosition(value.GetPosition())
		if !s.add(value, take, callee, readPoint{pos: codePos{file: file, line: line, col: col}}) {
			return false, false
		}
	}
	return true, callee.builds
}

// calledBody returns the recorded body of the function a call names, none for
// a callee outside the analysed packages or one reached through an interface
// or a func value. The name
// may sit on a selector (golden rule #10), and it names a function only when
// the selector is a package's or a method's: a func-typed variable or field
// can share a function's name.
func (s *handlerValueSet) calledBody(call *metadata.CallArgument, frame *handlerFrame) (calleeBody, bool) {
	fun := call.Fun
	if fun == nil {
		return calleeBody{}, false
	}
	recv := ""
	switch fun.GetKind() {
	case metadata.KindIdent:
		if fun.Local || slices.ContainsFunc(frame.body.params, func(p *metadata.CallArgument) bool {
			return p != nil && p.GetName() == fun.GetName()
		}) {
			return calleeBody{}, false
		}
	case metadata.KindSelector:
		if fun.ReceiverType != nil {
			recv = fun.ReceiverType.GetName()
		} else if fun.X == nil || fun.X.GetKind() != metadata.KindIdent || fun.X.GetType() != "" {
			return calleeBody{}, false
		}
	default:
		return calleeBody{}, false
	}
	body := bodyOfNamed(s.meta, calleePkgOf(fun), recv, calleeNameOf(fun))
	return body, body.found
}

// pinned returns the write that certainly settles a variable where it is read,
// or nil: every write sits above the read, dominates it and is in scope there,
// so all of them ran and the last one is the value. It is localAt's test over a
// frame's own writes.
func (s *handlerValueSet) pinned(writes []metadata.Assignment, at readPoint) *metadata.Assignment {
	var last *metadata.Assignment
	var lastPos codePos
	for i := range writes {
		pos := assignmentPos(s.meta, &writes[i])
		if writes[i].Range || !s.settles(pos, at) {
			return nil
		}
		if last == nil || lastPos.beforeOrAt(pos) {
			last, lastPos = &writes[i], pos
		}
	}
	return last
}

// settles reports whether a write at pos has certainly run when the read does.
// A range clause's write is not one: it sits in the statement's header, outside
// the loop's region, but only runs when the loop does (callers skip it).
func (s *handlerValueSet) settles(pos codePos, at readPoint) bool {
	return pos.valid() && at.pos.valid() && pos.file == at.pos.file && at.above(pos) &&
		s.flow.dominates(pos, at.pos) && s.flow.inScope(pos, at.pos)
}

// reaching returns the writes whose value the variable may hold at the read.
// settled reports that one of them always runs before the read, so whatever
// the variable held before it is gone. ok is false when a write or the read
// cannot be placed.
//
// Source order says what ran first only between statements of one function
// literal, or of none: a write in a closure runs when the closure does, and a
// read in one sees whatever was written by then, so across that boundary every
// write counts. Within it a write is dropped when it provably cannot arrive —
// a later write that always runs replaces it, or it sits below the read, or in
// an arm the read excludes, with no loop to carry it back.
//
// All of that takes source order to mean something; where ordered is false
// (a body with a goto) every write counts and none settles.
func (s *handlerValueSet) reaching(writes []metadata.Assignment, at readPoint, ordered bool) (out []*metadata.Assignment, settled, ok bool) {
	if len(writes) == 0 {
		return nil, false, true
	}
	if !at.pos.valid() {
		return nil, false, false
	}
	positions := make([]codePos, len(writes))
	var settlers []codePos
	for i := range writes {
		positions[i] = assignmentPos(s.meta, &writes[i])
		if !s.flow.sameDecl(positions[i], at.pos) {
			return nil, false, false
		}
		if ordered && s.flow.sameLiteral(positions[i], at.pos) && !writes[i].Range && s.settles(positions[i], at) {
			settlers = append(settlers, positions[i])
		}
	}
	for i, pos := range positions {
		if !ordered || s.reaches(pos, at, settlers) {
			out = append(out, &writes[i])
		}
	}
	return out, len(settlers) > 0, true
}

// reaches is reaching's test for one write.
func (s *handlerValueSet) reaches(pos codePos, at readPoint, settlers []codePos) bool {
	if !s.flow.sameLiteral(pos, at.pos) {
		return true
	}
	if at.above(pos) && !s.flow.exclusive(pos, at.pos) {
		return !slices.ContainsFunc(settlers, func(later codePos) bool {
			return later != pos && pos.beforeOrAt(later)
		})
	}
	// Not on the way to the read: only a region that runs again brings it
	// back, and a write that always runs inside that region replaces it.
	again, ok := s.flow.repeatedRegion(pos, at.pos)
	return ok && !slices.ContainsFunc(settlers, func(later codePos) bool {
		return blockContains(again, later)
	})
}
