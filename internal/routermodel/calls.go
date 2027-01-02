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

package routermodel

import (
	"cmp"
	"fmt"
	"go/token"
	"go/types"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ssa"
)

// This file is the calls: what a framework, the standard library, a function of
// the project, or code that is not read does to the state.

type objectKey struct {
	parent *object
	cell   *cell
	path   string
	pos    token.Pos
	ctx    int32
	name   string
}

type regKey struct {
	on   *object
	pos  token.Pos
	verb string
}

// registration is one route as it was registered; where it is served follows
// from the routers above it, which is only known at the end.
type registration struct {
	on      *object
	verbs   []string // nil: read from the route object at the end
	mw      value    // the router's middleware when the call was made
	own     value    // middleware written in the call, or wrapped around the handler
	handler value
	runs    value // the handler and the functions wrapped around it
	pos     token.Pos
	deep    *ssa.Function // see interp.deep
	// from are the calls that led to it, outermost first, one list for each way.
	from [][]token.Pos
}

// link is one place a router is mounted at.
type link struct {
	parent *object
	path   string
	mw     value
	// whole: the mounted router sees the whole path, and only gets the requests
	// below covers.
	whole  bool
	covers string
	// on and verbs: the route whose handler the router is, and the verbs of its
	// call. nil when the router is mounted, which every verb goes through.
	on    *object
	verbs []string
	// at are the calls that mount it so.
	at []token.Pos
}

// handed is a router that a handler gives the request to.
type handed struct {
	o     *object
	strip string
	wraps value
}

// aList is a list of middleware, outermost first. Lists are never changed.
type aList struct{ t *tuple }

// aUse is a middleware that covers a path of the app, not a router (fiber).
type aUse struct {
	path string
	v    *tuple
}

func (in *interp) note(pos token.Pos, text string) {
	if !pos.IsValid() {
		pos = in.site()
	}
	in.notes[Note{Pos: in.sl.prog.Fset.Position(pos), Text: text}] = true
}

// stop records that something was left out, so the result is not the whole
// program.
func (in *interp) stop(why string) { in.cut = cmp.Or(in.cut, why) }

const tooManyRounds = "the loops have more rounds than are read one by one"

// lost says why routes may be missing though those that were found are right: a
// function that calls itself was left when each call still added a route.
func (in *interp) lost() string {
	for _, r := range in.regList {
		if in.recursed[r.deep] && !slices.ContainsFunc(in.regList, func(q *registration) bool {
			return q.deep == nil && q.pos == r.pos && q.on.root() == r.on.root() && q.on.within() == r.on.within()
		}) {
			return r.deep.Name() + " registers routes and calls itself, and was followed for three calls"
		}
	}
	if in.cutShort {
		return tooManyRounds
	}
	return ""
}

// site is the innermost call that has a place in the source.
func (in *interp) site() token.Pos {
	for i := len(in.sites) - 1; i >= 0; i-- {
		if in.sites[i].IsValid() {
			return in.sites[i]
		}
	}
	return token.NoPos
}

// ---- router objects ----

func (in *interp) object(k objectKey, kind typeKind) *object {
	in.once()
	o := in.objects[k]
	if o == nil {
		o = &object{id: int32(len(in.objects) + 1), fw: kind.fw, kind: kind.kind, parent: k.parent, path: k.path, pos: k.pos, held: k.cell}
		if o.parent != nil {
			o.depth = o.parent.depth + 1
		}
		o.cell = in.baseCell(k.ctx, k.pos, "router "+strconv.Itoa(int(o.id)), nil)
		o.temp = in.collect != nil
		in.objects[k] = o
	}
	return o
}

func (in *interp) fresh(o *object, mw, verbs value) {
	in.born(o.cell)
	in.put(in.sub(o.cell, "mw", nil).id, mw)
	in.put(in.sub(o.cell, "verbs", nil).id, verbs)
}

func (in *interp) stateOf(o *object, what string) value {
	v, _ := in.get(in.sub(o.cell, what, nil).id)
	return v
}

func (in *interp) noList() value { return in.one(aList{in.tup()}) }

// objectAt is the router stored by value in a variable or field.
func (in *interp) objectAt(c *cell, k typeKind) *object {
	o := in.object(objectKey{cell: c}, k)
	if _, ok := in.get(-o.cell.id); !ok {
		in.fresh(o, in.noList(), nil)
	}
	return o
}

// routerAt is the router a variable or field of a router type is: its own, or the
// one that was copied into it.
func (in *interp) routerAt(c *cell, k typeKind) value {
	if v, ok := in.get(c.id); ok && len(v) > 0 {
		return v
	}
	return in.one(aObj{in.objectAt(c, k)})
}

// unknownObject stands for a router whose origin was not found. What is
// registered on it is reported with a hole in front.
func (in *interp) unknownObject(k typeKind, label string, ctx int32) *object {
	o := in.object(objectKey{ctx: ctx, name: "unknown " + label}, k)
	o.unknown, o.why = true, label
	if _, ok := in.get(-o.cell.id); !ok {
		in.fresh(o, in.join(in.noList(), in.unk(label)), nil)
	}
	return o
}

// derive makes the router or route that a call on o returns. It is nil past the
// limit: o in its place would document the routes that follow at a wrong path.
func (in *interp) derive(o *object, p, kind string, pos token.Pos, ctx int32, name string) *object {
	if o.depth > maxDepth {
		in.note(pos, "routers nested too deeply; not followed further")
		return nil
	}
	n := in.object(objectKey{parent: o, path: p, pos: pos, ctx: ctx, name: name}, typeKind{o.fw, kind})
	mw := in.noList()
	if o.fw.Scopes[o.kind] == Snapshot {
		mw = in.stateOf(o, "mw")
	}
	in.fresh(n, mw, in.stateOf(o, "verbs"))
	// A verb or header rule keeps an open path open; a new path decides anew.
	n.open = o.open && p == "" && kind == o.kind
	return n
}

// addMW puts middleware behind each list; one function is in a list at most once.
func (in *interp) addMW(lists value, more []value) value {
	if len(more) == 0 {
		return lists
	}
	var out value
	for _, id := range lists {
		l, ok := in.atoms[id].(aList)
		if !ok {
			out = in.join(out, value{id})
			continue
		}
		vs := append(in.vs[:0], l.t.vs...)
		for _, m := range more {
			if len(m) > 0 && !slices.ContainsFunc(vs, func(v value) bool { return slices.Equal(v, m) }) {
				vs = append(vs, m)
			}
		}
		in.vs = vs
		out = in.join(out, in.one(aList{in.tup(vs...)}))
	}
	return out
}

// guards marks middleware with the call that is being read.
func (in *interp) guards(vs []value) []value {
	out := make([]value, len(vs))
	for i, m := range vs {
		if len(m) > 0 {
			out[i] = in.one(aGuard{in.site(), in.tup(m)})
		}
	}
	return out
}

// use puts one of the lists in alts on a router.
func (in *interp) use(o *object, p string, alts [][]value, weak bool) {
	byPath, at := o.fw.Scopes[o.kind] == ByPath, o.fw.join(o.within(), p)
	if byPath {
		o = o.root()
	}
	old := in.stateOf(o, "mw")
	var now value
	for _, more := range alts {
		more = in.guards(more)
		if byPath {
			for i, m := range more {
				more[i] = in.one(aUse{at, in.tup(m)})
			}
		}
		now = in.join(now, in.addMW(old, more))
	}
	if weak {
		now = in.join(old, now)
	}
	in.put(in.sub(o.cell, "mw", nil).id, now)
}

// covering is the middleware of o for a route at full path p, right now.
func (in *interp) covering(o *object, p string) value {
	switch o.fw.Scopes[o.kind] {
	case Late:
		return in.noList()
	case Snapshot:
		return in.stateOf(o, "mw")
	}
	var out value
	for _, id := range in.stateOf(o.root(), "mw") {
		l, ok := in.atoms[id].(aList)
		if !ok {
			out = in.join(out, value{id})
			continue
		}
		alts := in.noList()
		for _, e := range l.t.vs {
			u, ok := in.atoms[e[0]].(aUse)
			if !ok {
				continue
			}
			switch coversPath(u.path, p) {
			case 1:
				alts = in.addMW(alts, u.v.vs)
			case 0:
				alts = in.join(alts, in.addMW(alts, u.v.vs))
			}
		}
		out = in.join(out, alts)
	}
	return out
}

// within is the path of a router inside its own root.
func (o *object) within() string {
	if o.parent == nil {
		return o.path
	}
	return o.fw.join(o.parent.within(), o.path)
}

// coversPath compares part by part: 1 yes, -1 no, 0 not known.
func coversPath(prefix, p string) int {
	ps, qs := strings.Split(strings.Trim(prefix, "/"), "/"), strings.Split(strings.Trim(p, "/"), "/")
	if ps[0] == "" || ps[0] == "*" {
		return 1
	}
	for i, x := range ps {
		if hasHole(x) {
			if i < len(qs) && qs[i] == x {
				continue
			}
			return 0
		}
		if x == "*" {
			return 1
		}
		if i >= len(qs) {
			return -1
		}
		if hasHole(qs[i]) {
			return 0
		}
		if x != qs[i] && !strings.HasPrefix(x, ":") {
			return -1
		}
	}
	return 1
}

// ---- calls ----

func pack(in *interp, vs []value) value {
	switch len(vs) {
	case 0:
		return nil
	case 1:
		return vs[0]
	}
	return in.one(aTup{in.tup(vs...)})
}

func (in *interp) unknownResults(sig *types.Signature, name string) []value {
	out := make([]value, sig.Results().Len())
	for i := range out {
		out[i] = in.unk(name)
	}
	return out
}

func (in *interp) dispatch(f *frame, ci ssa.CallInstruction) value {
	args, callee := in.operands(f, ci.Common())
	return in.call(f.ctx, ci, args, callee)
}

// prepare reads what a deferred call needs and returns the call.
func (in *interp) prepare(f *frame, ci ssa.CallInstruction) func() {
	args, callee := in.operands(f, ci.Common())
	ctx := f.ctx
	return func() { in.call(ctx, ci, args, callee) }
}

func (in *interp) operands(f *frame, c *ssa.CallCommon) (args []value, callee value) {
	args = make([]value, len(c.Args))
	for i, a := range c.Args {
		args[i] = in.val(f, a)
	}
	return args, in.val(f, c.Value)
}

func (in *interp) call(up int32, ci ssa.CallInstruction, args []value, callee value) value {
	c := ci.Common()
	pos := ci.Pos()
	at := pos
	if !at.IsValid() {
		b := ci.Block()
		at = token.Pos(-1<<20 - b.Index*4096 - slices.Index(b.Instrs, ci.(ssa.Instruction)))
	}
	ctx := in.ctx(up, at, 0)
	in.sites = append(in.sites, pos)
	defer func() { in.sites = in.sites[:len(in.sites)-1] }()
	if b, ok := c.Value.(*ssa.Builtin); ok {
		return in.builtin(b.Name(), args, ci, ctx)
	}
	if g := c.StaticCallee(); g != nil {
		var bind *cell
		if _, ok := c.Value.(*ssa.MakeClosure); ok {
			if len(callee) == 1 {
				bind = in.atoms[callee[0]].(aFn).c
			}
		}
		return in.callFn(g, args, c.Args, bind, ctx)
	}
	// The callee is a value: try each one from the same state, then join.
	start := in.share()
	var out value
	var end *node
	n, stopped := 0, 0
	alt := func(do func() value) {
		in.st = start
		v := do()
		if in.dead {
			in.dead = false
			stopped++
			return
		}
		out = in.join(out, v)
		if n == 0 {
			end = in.share()
		} else {
			end = in.joinStates(end, in.share())
		}
		n++
	}
	if c.IsInvoke() {
		name := c.Method.Name()
		if k, ok := in.tab.kindOf(c.Value.Type()); ok {
			var routers, rest value
			for _, id := range callee {
				if b, ok := in.atoms[id].(aBox); ok && in.ownMethod(b.t, c.Method) != nil {
					rest = append(rest, id)
				} else {
					routers = append(routers, id)
				}
			}
			if len(routers) > 0 {
				alt(func() value { return in.router(k, name, routers, args, c.Args, c.Signature(), ctx) })
			}
			callee = rest
		}
		for _, id := range callee {
			switch a := in.atoms[id].(type) {
			case aNull:
			case aObj:
				alt(func() value {
					return in.router(typeKind{a.o.fw, a.o.kind}, name, value{id}, args, c.Args, c.Signature(), ctx)
				})
			case aBox:
				if m := in.ownMethod(a.t, c.Method); m != nil {
					alt(func() value {
						return in.callFn(m, append([]value{a.v.vs[0]}, args...), append([]ssa.Value{c.Value}, c.Args...), nil, ctx)
					})
				} else {
					alt(func() value { return in.outside(c.Method, name, value{id}, args, c.Args, c.Signature()) })
				}
			default:
				// The object is not known. Its methods that register routes are
				// still read, for an object of which nothing is known.
				if _, ok := a.(aUnk); ok && in.collect == nil {
					for _, m := range in.sl.routingMethods(c.Value.Type(), name) {
						alt(func() value {
							in.note(pos, "which object this is called on is not known; "+m.String()+" was read for any")
							return in.callFn(m, append([]value{{id}}, args...), append([]ssa.Value{c.Value}, c.Args...), nil, ctx)
						})
					}
				}
				alt(func() value { return in.outside(c.Method, name, value{id}, args, c.Args, c.Signature()) })
			}
		}
	} else {
		for _, id := range callee {
			switch a := in.atoms[id].(type) {
			case aNull:
			case aFn:
				alt(func() value { return in.callFn(a.f, args, c.Args, a.c, ctx) })
			case aIter:
				alt(func() value { return in.iterate(a, args, c.Args, ctx) })
			case aExt:
				alt(func() value { return in.outside(nil, a.name, value{id}, args, c.Args, c.Signature()) })
			case aUnk:
				alt(func() value {
					return in.outside(nil, in.labelled(a, c.Value), value{id}, args, c.Args, c.Signature())
				})
			}
		}
	}
	if n == 0 {
		in.dead = stopped > 0
		return pack(in, in.unknownResults(c.Signature(), label(c.Value)))
	}
	in.st = end
	return out
}

// iterate runs the body of a range loop over a standard iterator.
func (in *interp) iterate(a aIter, args []value, avs []ssa.Value, ctx int32) value {
	vs, exact := in.items(a.v.vs[0])
	if in.sl.spent() && len(vs) > shortRounds {
		// Read as a whole: one element that is any of them.
		var any value
		for _, v := range vs {
			any = in.join(any, v)
		}
		vs, exact = []value{any}, false
		in.cutShort = true
	}
	own := len(vs) // what is read is counted, and a break leaves the rest unread
	if !exact {
		vs = append(vs, vs...) // any element, any number of times
	}
	var left *node // the state of the runs that ended early
	leave := func() {
		if left == nil {
			left = in.share()
		} else {
			left = in.joinStates(left, in.share())
		}
	}
	for i, v := range vs {
		if i < own {
			in.sl.unroll()
		}
		if !exact {
			leave()
		}
		one := []value{v}
		if a.pairs {
			n := in.unk("index")
			if exact {
				n = in.one(aNum{int64(i)})
			}
			one = []value{n, v}
		}
		var more value
		for _, id := range args[0] {
			if f, ok := in.atoms[id].(aFn); ok {
				more = in.callFn(f.f, one, []ssa.Value{nil, nil}[:len(one)], f.c, in.ctx(ctx, token.NoPos, i+1))
			}
		}
		if in.dead {
			break
		}
		if len(more) != 1 || in.atoms[more[0]] != (aBool{true}) {
			leave()
			if len(more) == 1 && in.atoms[more[0]] == (aBool{false}) {
				return nil
			}
		}
	}
	if left != nil && !in.dead {
		leave()
		in.st = left
	} else if left != nil {
		in.st, in.dead = left, false
	}
	return nil
}

func (in *interp) ownMethod(t types.Type, m *types.Func) *ssa.Function {
	if _, ok := t.Underlying().(*types.Interface); ok {
		return nil
	}
	sel := in.sl.prog.MethodSets.MethodSet(t).Lookup(m.Pkg(), m.Name())
	if sel == nil {
		return nil
	}
	return in.sl.prog.MethodValue(sel)
}

func (in *interp) callFn(g *ssa.Function, args []value, avs []ssa.Value, bind *cell, ctx int32) value {
	in.sl.run.Check()
	wrapper := g.Synthetic != "" && g.Origin() == nil && len(g.Blocks) > 0
	o, _ := g.Object().(*types.Func)
	if o != nil && !wrapper {
		if fw := in.tab.framework(o.Pkg()); fw != nil {
			if g.Signature.Recv() == nil {
				if v, ok := in.frameworkFunc(fw, o, args, avs, ctx); ok {
					return v
				}
			} else if k, ok := in.tab.kindOf(g.Signature.Recv().Type()); ok {
				return in.router(k, o.Name(), args[0], args[1:], avs[1:], g.Signature, ctx)
			}
		}
	}
	if !wrapper {
		p := in.sl.source(g)
		if p == nil {
			var recv value
			if g.Signature.Recv() != nil && len(args) > 0 {
				recv, args, avs = args[0], args[1:], avs[1:]
			}
			name := g.Name()
			if o != nil {
				name = o.Name() // an instance of a generic function has the types in its name
			}
			return in.outside(o, name, recv, args, avs, g.Signature)
		}
		in.sl.build(p)
	}
	if len(g.Blocks) == 0 {
		return in.skip(g, args)
	}
	if !wrapper && !in.sl.routing[g] && !in.givesRouting(g.Signature) && !slices.ContainsFunc(args, in.carriesRouting) && (in.collect == nil || !in.sl.handing[g]) {
		if in.shapeOf(g).size > maxHelperSize || in.helpers >= maxHelperNest || in.collect != nil && !in.givesHandler(g.Signature) {
			return in.skip(g, args)
		}
		return in.helper(g, args, bind, ctx)
	}
	// Not a helper: whatever limit the caller has does not count here.
	limit, helpers, before := in.limit, in.helpers, in.instrs
	in.limit, in.helpers = 0, 0
	out := in.run(g, args, bind, ctx)
	in.helpers = helpers
	if limit > 0 {
		in.limit = limit + in.instrs - before
	}
	return pack(in, out)
}

// helper reads a function that has no routing in it, for what it returns and
// writes. One that takes too much work counts as not read at all.
func (in *interp) helper(g *ssa.Function, args []value, bind *cell, ctx int32) value {
	if in.costly[g] {
		return in.skip(g, args)
	}
	in.helpers++
	defer func() { in.helpers-- }()
	if in.limit > 0 {
		return in.remember(g, args, bind, ctx)
	}
	st, marked, memos := in.share(), len(in.marked), len(in.memoLog)
	in.limit = in.instrs + maxHelperCost
	out := in.remember(g, args, bind, ctx)
	in.limit = 0
	if !in.over {
		return out
	}
	for _, k := range in.memoLog[memos:] {
		delete(in.memos, k) // they count on functions that now were not read
	}
	in.memoLog = in.memoLog[:memos]
	for _, o := range in.marked[marked:] {
		delete(in.seen, o)
	}
	in.st, in.marked, in.over, in.dead, in.costly[g] = st, in.marked[:marked], false, false, true
	return in.skip(g, args)
}

func (in *interp) givesRouter(sig *types.Signature) bool {
	for i := range sig.Results().Len() {
		if _, ok := in.tab.kindOf(sig.Results().At(i).Type()); ok {
			return true
		}
	}
	return false
}

// carriesRouting reports a function value that registers routes, itself or
// through a function it captured: whoever gets it may run it.
func (in *interp) carriesRouting(v value) bool { return in.carries(v, 4, map[int32]int{}) }

// carries looks depth values into v. seen is how deep each value has been
// looked into without finding routing.
func (in *interp) carries(v value, depth int, seen map[int32]int) bool {
	if depth == 0 {
		return false
	}
	for _, id := range v {
		if seen[id] >= depth {
			continue
		}
		seen[id] = depth
		in.look()
		switch a := in.atoms[id].(type) {
		case aFn:
			if in.sl.routing[a.f] {
				return true
			}
			if a.c != nil {
				for _, k := range in.parts(a.c) {
					if w, ok := in.get(k.id); ok && in.carries(w, depth-1, seen) {
						return true
					}
				}
			}
		case aBox:
			if in.carries(a.v.vs[0], depth-1, seen) {
				return true
			}
		case aRef: // a captured variable
			if a.c.typ != nil && !aggregate(a.c.typ) {
				if w, ok := in.get(a.c.id); ok && in.carries(w, depth-1, seen) {
					return true
				}
			}
		}
	}
	return false
}

func (in *interp) givesRouting(sig *types.Signature) bool {
	for i := range sig.Results().Len() {
		if in.sl.bears(sig.Results().At(i).Type()) {
			return true
		}
	}
	return false
}

func (in *interp) givesHandler(sig *types.Signature) bool {
	return sig.Results().Len() > 0 && in.sl.isHandler(sig.Results().At(0).Type())
}

// skip stands for a function of the project that is not followed. The fields it
// may write are found by writtenElsewhere; what it was given is marked here.
func (in *interp) skip(g *ssa.Function, args []value) value {
	for _, a := range args {
		in.touch(a, false)
	}
	return pack(in, in.unknownResults(g.Signature, g.Name()))
}

// unfollowed gives what fn writes through its arguments an unknown value beside
// the one it has: a call of fn that is not read may have written it.
func (in *interp) unfollowed(fn *ssa.Function, args []value) {
	var at func(ssa.Value) value
	at = func(v ssa.Value) value {
		switch v := v.(type) {
		case *ssa.Parameter:
			if i := slices.Index(fn.Params, v); i >= 0 && i < len(args) {
				return args[i]
			}
		case *ssa.FieldAddr:
			if x := at(v.X); len(x) > 0 {
				return in.field(x, v.X.Type(), v.Field, true)
			}
		}
		return nil
	}
	for _, b := range fn.Blocks {
		for _, i := range b.Instrs {
			st, ok := i.(*ssa.Store)
			if !ok {
				continue
			}
			for _, id := range at(st.Addr) {
				a, ok := in.atoms[id].(aRef)
				if !ok {
					continue
				}
				if a.c.typ == nil || aggregate(a.c.typ) {
					in.escape(a.c)
					continue
				}
				old, held := in.get(a.c.id)
				if !held {
					old = in.zero(a.c.typ)
				}
				in.put(a.c.id, in.join(old, in.unk(a.c.label())))
			}
		}
	}
}

// touch marks memory that code we do not read can write.
func (in *interp) touch(v value, structs bool) {
	for _, id := range v {
		switch a := in.atoms[id].(type) {
		case aBox:
			in.touch(a.v.vs[0], structs)
		case aSeq:
			if a.n != 0 {
				in.escape(a.c)
			}
		case aRef:
			if !a.byval && (structs || a.c.typ == nil || !aggregate(a.c.typ)) {
				in.escape(a.c)
			}
		}
	}
}

// items lists the elements of a slice value. exact is false when their number or
// order is not known; then there is one item that stands for all.
func (in *interp) items(v value) (out []value, exact bool) {
	if len(v) == 1 {
		switch a := in.atoms[v[0]].(type) {
		case aNull:
			return nil, true
		case aSeq:
			if a.n >= 0 && !in.escaped(a.c) {
				for i := range a.n {
					out = append(out, in.loadAll([]*cell{in.sub(a.c, index(a.off+i), in.elemType(a.c))}))
				}
				return out, true
			}
		}
	}
	var all value
	for _, id := range v {
		switch a := in.atoms[id].(type) {
		case aSeq:
			if a.n != 0 {
				all = in.join(all, in.loadAll(in.elements(a.c, in.elemType(a.c))))
			}
		case aNull:
		default:
			all = in.join(all, in.unk("element"))
		}
	}
	return []value{all}, false
}

func (in *interp) elemType(c *cell) types.Type {
	if c.typ != nil {
		if a, ok := c.typ.Underlying().(*types.Array); ok {
			return a.Elem()
		}
	}
	for _, k := range in.parts(c) {
		if k.typ != nil {
			return k.typ
		}
	}
	return nil
}

func (in *interp) builtin(name string, args []value, ci ssa.CallInstruction, ctx int32) value {
	switch name {
	case "append":
		return in.appendTo(args, ci, ctx)
	case "ssa:wrapnilchk":
		return args[0]
	case "len":
		var out value
		for _, id := range args[0] {
			switch a := in.atoms[id].(type) {
			case aSeq:
				if a.n < 0 {
					return nil
				}
				out = in.join(out, in.one(aNum{int64(a.n)}))
			case aNull:
				out = in.join(out, in.one(aNum{0}))
			case aStr:
				if hasHole(a.s) {
					return nil
				}
				out = in.join(out, in.one(aNum{int64(len(a.s))}))
			default:
				return nil
			}
		}
		return out
	case "copy", "delete", "clear":
		in.touch(args[0], true)
	}
	return nil
}

func (in *interp) appendTo(args []value, ci ssa.CallInstruction, ctx int32) value {
	st, ok := ci.Common().Args[0].Type().Underlying().(*types.Slice)
	if !ok || len(args) < 2 {
		return args[0]
	}
	if isString(ci.Common().Args[1].Type()) {
		return nil
	}
	a, okA := in.items(args[0])
	b, okB := in.items(args[1])
	c := in.baseCell(ctx, ci.Pos(), appended, nil)
	if okA && okB && len(a)+len(b) <= maxElements {
		in.born(c)
		for i, v := range append(a, b...) {
			d := in.sub(c, index(i), st.Elem())
			in.born(d)
			in.assign(d, v, true)
		}
		return in.one(aSeq{c, 0, len(a) + len(b)})
	}
	in.born(c)
	d := in.sub(c, anyIndex, st.Elem())
	for _, v := range append(a, b...) {
		if len(v) > 0 {
			in.assign(d, v, !in.present(d))
			in.written(d)
		}
	}
	return in.one(aSeq{c, 0, -1})
}

// appended names the list an append makes.
const appended = "append"

// ---- framework calls ----

func (in *interp) frameworkFunc(fw *Framework, o *types.Func, args []value, avs []ssa.Value, ctx int32) (value, bool) {
	row := fw.call("", o.Name())
	if row == nil {
		return nil, false
	}
	if row.Do == New {
		n := in.object(objectKey{pos: in.site(), ctx: ctx, name: o.Name()}, typeKind{fw, row.Returns})
		in.fresh(n, in.noList(), nil)
		return in.one(aObj{n}), true
	}
	// A package function that registers works on the package's own router.
	k := typeKind{fw, "router"}
	d := in.defaultRouter(k)
	return in.apply(row, k, o.Name(), d, args, avs, ctx, false), true
}

// defaultKey is the identity of the router a library has of its own.
func defaultKey(fw *Framework) objectKey { return objectKey{name: "default " + fw.Name} }

// defaultRouter is that router where it is used without being named, which is
// how the program that serves it uses it.
func (in *interp) defaultRouter(k typeKind) *object {
	d := in.ownRouter(k)
	in.served[d] = true
	return d
}

func (in *interp) ownRouter(k typeKind) *object {
	d := in.object(defaultKey(k.fw), k)
	if _, ok := in.get(-d.cell.id); !ok {
		in.fresh(d, in.noList(), nil)
	}
	return d
}

// router makes one framework call on every router the receiver can be.
func (in *interp) router(k typeKind, name string, recv value, args []value, avs []ssa.Value, sig *types.Signature, ctx int32) value {
	in.once()
	recv = in.unbox(recv)
	if name == "ServeHTTP" {
		if in.collect != nil {
			for _, id := range recv {
				if a, ok := in.atoms[id].(aObj); ok {
					*in.collect = append(*in.collect, handed{o: a.o, wraps: in.wrappers()})
				}
			}
		}
		return nil
	}
	var out value
	for _, id := range recv {
		var o *object
		switch a := in.atoms[id].(type) {
		case aNull:
			continue
		case aObj:
			o = a.o
		case aUnk:
			o = in.unknownObject(k, bare(a.label), ctx)
		default:
			o = in.unknownObject(k, name, ctx)
		}
		row := o.fw.call(o.kind, name)
		if row == nil {
			if sig.Results().Len() > 0 {
				t := sig.Results().At(0).Type()
				if _, ok := in.tab.kindOf(t); ok || in.sl.isHandler(t) {
					out = in.join(out, in.one(aObj{o}))
				} else {
					out = in.join(out, pack(in, in.unknownResults(sig, name)))
				}
			}
			in.note(token.NoPos, "router method "+name+" is not in the table")
			continue
		}
		out = in.join(out, in.apply(row, k, name, o, args, avs, ctx, len(recv) > 1))
	}
	return out
}

func (in *interp) pathsAt(i int, args []value, avs []ssa.Value) []string {
	if i == None || i >= len(args) {
		return []string{""}
	}
	return in.usual(in.texts(avs[i], in.unbox(args[i])))
}

// maxLists bounds the lists one variadic argument can be.
const maxLists = 16

// flats is flat for a list of middleware, which can be one of several:
// mws = append(mws, auth) under a condition is a guard that may not be there.
func (in *interp) flats(i int, args []value, avs []ssa.Value) [][]value {
	if i == None {
		return [][]value{nil}
	}
	outs := [][]value{nil}
	for ; i < len(args); i++ {
		alts := [][]value{{args[i]}}
		if _, ok := avs[i].Type().Underlying().(*types.Slice); ok {
			alts = nil
			for _, id := range args[i] {
				vs, exact := in.items(value{id})
				if alts = append(alts, vs); !exact {
					alts = append(alts, nil)
				}
			}
			if len(alts) == 0 || len(alts)*len(outs) > maxLists {
				vs, _ := in.items(args[i])
				alts = [][]value{nil, vs}
			}
		}
		var next [][]value
		for _, o := range outs {
			for _, a := range alts {
				next = append(next, append(slices.Clone(o), a...))
			}
		}
		outs = next
	}
	return outs
}

// flat lists the arguments from i on, with a variadic one opened.
func (in *interp) flat(i int, args []value, avs []ssa.Value) (out []value) {
	if i == None {
		return nil
	}
	for ; i < len(args); i++ {
		if _, ok := avs[i].Type().Underlying().(*types.Slice); ok {
			vs, _ := in.items(args[i])
			out = append(out, vs...)
		} else {
			out = append(out, args[i])
		}
	}
	return out
}

func (in *interp) apply(row *Call, k typeKind, name string, o *object, args []value, avs []ssa.Value, ctx int32, weak bool) value {
	self := in.one(aObj{o})
	pos := in.site()
	switch row.Do {
	case Same:
		return self
	case Serve:
		in.served[o.root()], in.anyServed = true, true
		return in.unk(name)
	case Prefix:
		return in.str(o.fw.join("", o.within()))
	case Use:
		return in.applyUse(row, o, self, args, avs, weak)
	case Narrow:
		n := o
		if row.Returns != "" && row.Returns != o.kind {
			if n = in.derive(o, "", row.Returns, pos, ctx, name); n == nil {
				return in.unk(name)
			}
		}
		var vs value
		for _, v := range in.flat(row.VerbArg, args, avs) {
			vs = in.join(vs, v)
		}
		in.put(in.sub(n.cell, "verbs", nil).id, vs)
		return in.one(aObj{n})
	case Group:
		kind := row.Returns
		if kind == "" {
			kind = o.kind
		}
		var out value
		for _, p := range in.pathsAt(row.Path, args, avs) {
			n := in.derive(o, p, kind, pos, ctx, name)
			if n == nil {
				out = in.join(out, in.unk(name))
				continue
			}
			n.open = n.open || row.Open
			if row.MW != None {
				in.use(n, "", in.flats(row.MW, args, avs), false)
			}
			if row.Callback != None && row.Callback < len(args) {
				in.callback(args[row.Callback], in.one(aObj{n}), ctx, pos)
			}
			out = in.join(out, in.one(aObj{n}))
		}
		return out
	case Mount:
		for _, p := range in.pathsAt(row.Path, args, avs) {
			in.mount(o, p, args[row.Target], !row.Strips, nil, nil, pos)
		}
		return self
	case Register:
		return in.register(row, name, o, args, avs, ctx, pos)
	}
	return self
}

func (in *interp) callback(fns, router value, ctx int32, pos token.Pos) {
	for _, id := range fns {
		switch a := in.atoms[id].(type) {
		case aFn:
			in.callFn(a.f, []value{router}, []ssa.Value{nil}, a.c, ctx)
		case aNull:
		default:
			in.note(pos, "the function that fills this router is not known; its routes are missing")
		}
	}
}

// pathArg reads an argument that can be a path, a list of paths or a handler.
// The type tells which, also when the text is not known. sure is false when only
// one of the paths is meant.
func (in *interp) pathArg(v value) (paths []string, sure, ok bool) {
	sure = len(v) == 1
	for _, id := range v {
		b, boxed := in.atoms[id].(aBox)
		if !boxed {
			return nil, false, false
		}
		if isString(b.t) {
			ts := in.usual(in.texts(nil, b.v.vs[0]))
			paths, sure = append(paths, ts...), sure && len(ts) == 1
			continue
		}
		list, ok := b.t.Underlying().(*types.Slice)
		if !ok || !isString(list.Elem()) {
			return nil, false, false
		}
		vs, exact := in.items(b.v.vs[0])
		for _, x := range vs {
			ts := in.texts(nil, x)
			paths, sure = append(paths, ts...), sure && exact && len(ts) == 1
		}
	}
	return paths, sure, len(paths) > 0
}

func (in *interp) applyUse(row *Call, o *object, self value, args []value, avs []ssa.Value, weak bool) value {
	lists := in.flats(row.MW, args, avs)
	list := lists[0]
	paths := []string{""}
	if row.OptionalPath && len(list) > 0 {
		if at, sure, ok := in.pathArg(list[0]); ok {
			paths, weak = at, weak || !sure
			for i, l := range lists {
				lists[i] = l[min(1, len(l)):]
			}
		}
	}
	for _, p := range paths {
		var alts [][]value
		for _, list := range lists {
			var more []value
			for _, m := range list {
				m = in.unbox(m)
				if row.Strips && slices.ContainsFunc(m, func(id int32) bool { _, ok := in.atoms[id].(aObj); return ok }) {
					in.mount(o, p, m, false, nil, nil, in.site())
					continue
				}
				more = append(more, m)
			}
			alts = append(alts, more)
		}
		in.use(o, p, alts, weak)
	}
	return self
}

// mount puts the routers h hands requests to below o. It reports whether there
// were any: a handler that sends a request back to its own router is an ordinary
// route.
func (in *interp) mount(o *object, p string, h value, whole bool, on *object, verbs []string, pos token.Pos) bool {
	hs, unknown := in.delegates(h)
	if unknown {
		in.note(pos, "a handler that is not known is mounted at "+render(o.fw.join(o.within(), p)))
	}
	mounted := false
	for _, x := range hs {
		x.o = x.o.root()
		if x.o == o.root() {
			continue
		}
		// Other modules add routes to a library's own router (net/http/pprof), so
		// without any of the project's it stays a handler like another.
		mounted = mounted || x.o != in.objects[defaultKey(x.o.fw)] || slices.ContainsFunc(in.regList, func(r *registration) bool { return r.on.root() == x.o })
		l := link{parent: o, path: p, whole: whole, covers: o.fw.join(o.within(), p), on: on, verbs: verbs, at: []token.Pos{pos}}
		if whole {
			l.path = x.strip
			if x.strip == "" && o.fw.Shares && x.o.fw == o.fw {
				l.path = o.within()
			}
		}
		l.mw = in.covering(o, o.fw.join(o.within(), p))
		for _, id := range x.wraps {
			if w, ok := in.atoms[id].(aList); ok {
				l.mw = in.addMW(l.mw, in.guards(w.t.vs))
			}
		}
		if i := slices.IndexFunc(in.mounts[x.o], func(m link) bool {
			return m.parent == l.parent && m.path == l.path && m.covers == l.covers && m.whole == l.whole && m.on == l.on && slices.Equal(m.verbs, l.verbs) && slices.Equal(m.mw, l.mw)
		}); i >= 0 {
			if m := &in.mounts[x.o][i]; !slices.Contains(m.at, pos) {
				m.at = append(m.at, pos)
			}
		} else {
			in.mounts[x.o] = append(in.mounts[x.o], l)
		}
	}
	return mounted
}

func (in *interp) register(row *Call, name string, o *object, args []value, avs []ssa.Value, ctx int32, pos token.Pos) value {
	if in.collect != nil {
		return in.one(aObj{o})
	}
	verbSets := [][]string{row.Verbs}
	switch row.Verb {
	case VerbName:
		verbSets = [][]string{{strings.ToUpper(name)}}
	case VerbArg:
		verbSets = [][]string{in.verbs(args[row.VerbArg], avs[row.VerbArg])}
	}
	var handler, own value
	chains := [][]value{nil}
	if row.Handler != None {
		all := in.flats(row.Handler, args, avs)
		chains = nil
		for _, chain := range all {
			switch n := len(chain); {
			case n == 0 && len(all) > 1: // a list that is not known, taken as empty
			case row.LastIsOne && n > 0:
				handler, chains = in.join(handler, chain[n-1]), append(chains, chain[:n-1])
			case n > 0:
				handler, chains = in.join(handler, chain[0]), append(chains, nil)
			default:
				chains = append(chains, nil)
			}
		}
	}
	if row.MW != None {
		chains = in.flats(row.MW, args, avs)
	}
	for _, chain := range chains {
		chain = slices.Clone(chain)
		for i := range chain {
			chain[i] = in.unbox(chain[i])
		}
		own = in.join(own, in.addMW(in.noList(), in.guards(chain)))
	}
	inner, wraps := in.unwrap(handler)
	own = in.addMW(own, in.guards(wraps))
	runs := inner
	for _, w := range wraps {
		runs = in.join(runs, w)
	}

	var out value
	for _, p := range in.pathsAt(row.Path, args, avs) {
		verbs := verbSets[0]
		if row.Verb == VerbPattern {
			if i := strings.IndexAny(p, " \t"); i > 0 {
				verbs, p = []string{p[:i]}, strings.TrimLeft(p[i:], " \t")
			}
			if i := strings.IndexByte(p, '/'); i > 0 && !hasHole(p[:i]) {
				p = p[i:] // GET example.com/users: the host is not in the path
			}
		}
		n := o
		if row.Path != None {
			if n = in.derive(o, p+row.PathSuffix, "route", pos, ctx, name); n == nil {
				continue
			}
		}
		if in.mount(o, p, handler, true, n, verbs, pos) {
			in.mountedAt = append(in.mountedAt, pos)
			if row.Returns != "" { // mux.Handle("/x", sub).Methods("GET") restricts it
				out = in.join(out, in.one(aObj{n}))
			}
			continue
		}
		k := regKey{n, pos, strings.Join(verbs, ",")}
		r := in.regs[k]
		if r == nil {
			r = &registration{on: n, verbs: verbs, pos: pos, deep: in.deep}
			in.regs[k] = r
			in.regList = append(in.regList, r)
		}
		if in.deep == nil {
			r.deep = nil
		}
		if !slices.ContainsFunc(r.from, func(f []token.Pos) bool { return slices.Equal(f, in.sites) }) && len(r.from) < maxPlaces {
			r.from = append(r.from, slices.Clone(in.sites))
		}
		r.mw = in.join(r.mw, in.covering(o, n.within()))
		r.own = in.join(r.own, own)
		r.handler, r.runs = in.join(r.handler, inner), in.join(r.runs, runs)
		if row.Returns != "" {
			out = in.join(out, in.one(aObj{n}))
		}
	}
	if row.Uses {
		in.use(o, "", in.flats(row.Handler, args, avs), false)
	}
	if len(out) == 0 {
		out = in.one(aObj{o})
	}
	return out
}

// verbs reads a verb argument, one text or a list of them.
func (in *interp) verbs(v value, e ssa.Value) (out []string) {
	vs := []value{v}
	if _, ok := e.Type().Underlying().(*types.Slice); ok {
		vs, _ = in.items(v)
	}
	for _, x := range vs {
		out = append(out, in.texts(nil, x)...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// ---- handlers ----

// wrappers names the functions a request passes before it is handed on.
func (in *interp) wrappers() value {
	var vs []value
	for _, fn := range in.stack[in.collectFrom:] {
		if in.sl.handing[fn] && fn.Synthetic == "" {
			vs = append(vs, in.one(aFn{fn, nil}))
		}
	}
	return in.addMW(in.noList(), vs)
}

// unwrap takes the wrappers off a handler: a closure that captured another
// handler is a middleware around it.
func (in *interp) unwrap(h value) (inner value, wraps []value) {
	h = in.unbox(h)
	for range 20 {
		if len(h) != 1 {
			return h, wraps
		}
		var next value
		switch a := in.atoms[h[0]].(type) {
		case aFn:
			if a.c == nil || !in.sl.handing[a.f] {
				return h, wraps
			}
			for i, fv := range a.f.FreeVars {
				t, load := fv.Type(), false
				if p, ok := t.(*types.Pointer); ok && in.sl.isHandler(p.Elem()) {
					t, load = p.Elem(), true
				}
				if !in.sl.isHandler(t) {
					continue
				}
				v, _ := in.get(in.sub(a.c, index(i), fv.Type()).id)
				if load {
					var w value
					for _, id := range v {
						if r, ok := in.atoms[id].(aRef); ok {
							w = in.join(w, in.load(r.c))
						}
					}
					v = w
				}
				next = in.join(next, v)
			}
		case aExt:
			next = a.v.vs[0]
		}
		if len(next) == 0 {
			return h, wraps
		}
		if fn, ok := in.atoms[h[0]].(aFn); !ok || fn.f.Synthetic == "" { // not the method value h.ServeHTTP
			wraps = append(wraps, h)
		}
		h = in.unbox(next)
	}
	return h, wraps
}

// delegation is what delegates found in one value.
type delegation struct {
	out     []handed
	unknown bool
}

// delegates runs a handler without knowing the request, to see which routers it
// hands the request to.
func (in *interp) delegates(h value) (out []handed, unknown bool) {
	return in.delegatesIn(h, map[int32]delegation{})
}

// delegatesIn is delegates with what this walk has found in each value: a value
// reached by several paths is looked through once (issue #1342).
func (in *interp) delegatesIn(h value, seen map[int32]delegation) (out []handed, unknown bool) {
	for _, id := range h {
		d, ok := seen[id]
		if !ok {
			in.look()
			d.out, d.unknown = in.delegatesOf(id, seen)
			seen[id] = d
		}
		unknown = unknown || d.unknown
		for _, x := range d.out {
			out = in.addHanded(out, x)
		}
	}
	return out, unknown
}

// addHanded adds x unless one that says the same is there. Only what guardsOf
// reads of the wrappers reaches the result, so two ways that differ in which
// call made a wrapper that is not known are one: wrappers put around each other
// in turn, h = m(h), would else give one for every path through them.
func (in *interp) addHanded(out []handed, x handed) []handed {
	said := in.guardsOf(x.wraps, token.NoPos)
	for _, y := range out {
		in.meter.spend(1)
		if y.o == x.o && y.strip == x.strip && (slices.Equal(y.wraps, x.wraps) || slices.EqualFunc(in.guardsOf(y.wraps, token.NoPos), said, sameWay)) {
			return out
		}
	}
	return append(out, x)
}

func sameWay(a, b []guard) bool { return slices.EqualFunc(a, b, sameGuard) }

func (in *interp) delegatesOf(id int32, seen map[int32]delegation) (out []handed, unknown bool) {
	switch a := in.atoms[id].(type) {
	case aObj:
		out = append(out, handed{o: a.o, wraps: in.noList()})
	case aExt:
		hs, u := in.delegatesIn(a.v.vs[0], seen)
		unknown = u
		for _, x := range hs {
			x.strip = a.strip + x.strip
			if a.strip == "" {
				x.wraps = in.join(in.addMW(in.one(aList{in.tup(value{id})}), in.first(x.wraps)))
			}
			out = append(out, x)
		}
	case aFn:
		if in.sl.handing[a.f] {
			out = append(out, in.trace(a.f, nil, a.c)...)
		}
	case aBox:
		if fn, ok := in.atoms[a.v.vs[0][0]].(aFn); ok {
			return in.delegatesIn(in.one(fn), seen)
		}
		sel := in.sl.prog.MethodSets.MethodSet(a.t).Lookup(nil, "ServeHTTP")
		if sel == nil {
			break
		}
		m := in.sl.prog.MethodValue(sel)
		if m != nil && (in.sl.handing[m] || m.Synthetic != "") {
			out = append(out, in.trace(m, a.v.vs[0], nil)...)
		}
	case aUnk:
		unknown = true
	}
	return out, unknown
}

func (in *interp) first(lists value) []value {
	for _, id := range lists {
		if l, ok := in.atoms[id].(aList); ok {
			return l.t.vs
		}
	}
	return nil
}

// traces is what one walk through handlers, from the first that is traced down,
// has found in each function.
type traces struct {
	found map[traceKey][]handed
	done  map[traceKey]bool // traced, or being traced, in this round
	open  map[traceKey]bool // being traced now
	// read: what a function hands on was asked for while it was being traced,
	// and was not yet all of it. grew: this round found more than the last.
	read, grew bool
}

// traceKey tells one traced function from another: its code, the closure it is
// and what it is a method of.
type traceKey struct {
	fn   *ssa.Function
	recv *tuple
	bind *cell
}

// trace runs a handler to see which routers it hands the request to.
//
// Handlers often lead back to each other: a loop that wraps a handler in its
// middleware, h = m(h), leaves wrappers whose next handler is any of them.
// Tracing along every path through such a ring takes time that multiplies with
// each one in it (issue #1342). So a function is traced once in a round; asked
// again, it gives what it is known to hand on, and rounds are repeated while
// one that was asked for before it was done still finds more.
//
// What a round finds is only ever added to, so the rounds end with the same
// sets whatever function was come to first. A walk that is not done after
// maxWrappers rounds is short of some of them, and the model is set aside.
func (in *interp) trace(fn *ssa.Function, recv value, bind *cell) []handed {
	t, key := &in.traces, traceKey{fn, in.tup(recv), bind}
	if in.tracing > 0 {
		return in.traceOnce(key, recv)
	}
	t.found, t.open = map[traceKey][]handed{}, map[traceKey]bool{}
	var out []handed
	for range maxWrappers {
		t.done, t.read, t.grew = map[traceKey]bool{}, false, false
		out = in.traceOnce(key, recv)
		if !t.read || !t.grew {
			return out
		}
	}
	in.stop(ringNotEnded)
	return out
}

const ringNotEnded = "handlers that lead back to each other were still being followed after the last round, so none of the model of the routers is used and routes are documented from the call graph alone"

func (in *interp) traceOnce(key traceKey, recv value) []handed {
	t := &in.traces
	if in.tracing > maxWrappers {
		// Too deep to be followed: it says so, and nothing is kept of it as
		// what the function hands on.
		return in.traceNow(key.fn, recv, key.bind)
	}
	if t.done[key] {
		t.read = t.read || t.open[key]
		in.meter.spend(1 + len(t.found[key]))
		return t.found[key]
	}
	t.done[key], t.open[key] = true, true
	out := in.traceNow(key.fn, recv, key.bind)
	delete(t.open, key)
	all, known := t.found[key]
	if !known {
		all, t.grew = out, t.grew || len(out) > 0
	} else {
		all = slices.Clip(all) // what was handed out stays as it was
		for _, x := range out {
			all = in.addHanded(all, x)
		}
		t.grew = t.grew || len(all) > len(t.found[key])
	}
	t.found[key] = all
	return all
}

func (in *interp) traceNow(fn *ssa.Function, recv value, bind *cell) []handed {
	if in.tracing > maxWrappers {
		in.note(fn.Pos(), "too many handlers around each other; not followed further")
		return nil
	}
	st, from, collect := in.share(), in.collectFrom, in.collect
	var got []handed
	in.collect, in.collectFrom = &got, len(in.stack)
	in.tracing++
	var args []value
	if recv != nil {
		args = append(args, recv)
	}
	in.callFn(fn, args, make([]ssa.Value, len(args)), bind, in.ctx(0, fn.Pos(), 0))
	in.st, in.collectFrom, in.collect, in.dead = st, from, collect, false
	in.tracing--
	var out []handed
	for _, h := range got {
		// A router made while a request is handled is not part of the program's
		// routes.
		if h.o.temp {
			continue
		}
		// A wrapper that asks for a credential in one branch only hands on the
		// same router twice, each time with other wrappers.
		if !slices.ContainsFunc(out, func(x handed) bool { return x.o == h.o && x.strip == h.strip && slices.Equal(x.wraps, h.wraps) }) {
			out = append(out, h)
		}
	}
	return out
}

// ---- code that is not read ----

// readers are packages that never write what they are given.
var readers = map[string]bool{
	"fmt": true, "log": true, "log/slog": true, "errors": true, "strings": true, "strconv": true, "path": true,
	"path/filepath": true, "context": true, "time": true, "os": true, "net/http": true, "sync": true, "net": true, "net/url": true,
}

func (in *interp) outside(fn *types.Func, name string, recv value, args []value, avs []ssa.Value, sig *types.Signature) value {
	pkg := ""
	if fn != nil && fn.Pkg() != nil {
		pkg = fn.Pkg().Path()
	}
	if name == "ServeHTTP" {
		if in.collect != nil {
			hs, _ := in.delegates(in.unbox(recv))
			for _, h := range hs {
				w := in.wrappers()
				h.wraps = in.addMW(w, in.first(h.wraps))
				*in.collect = append(*in.collect, h)
			}
		}
		return nil
	}
	if pkg == "log" && strings.HasPrefix(name, "Fatal") || pkg == "os" && name == "Exit" {
		// The arguments were read first: log.Fatal(http.ListenAndServe(...)).
		in.dead = true
		return nil
	}
	if recv == nil {
		if v, ok := in.pure(pkg, name, args, avs); ok {
			return v
		}
	}
	full := name
	if pkg != "" {
		full = pkg + "." + name
	}
	if key := in.settingName(args, avs, sig); key != "" {
		return pack(in, in.outsideResults(fn, sig, settingMark+key))
	}
	var handlers value
	for i, a := range args {
		if avs[i] != nil && in.sl.isHandler(avs[i].Type()) {
			handlers = in.join(handlers, a)
		}
	}
	res := sig.Results()
	if res.Len() > 0 {
		t := res.At(0).Type()
		_, isFunc := t.Underlying().(*types.Signature)
		if in.sl.isHandler(t) || isFunc {
			e := aExt{name: full, fn: fn, v: in.tup(handlers)}
			if pkg == "net/http" && name == "StripPrefix" {
				e.name = "StripPrefix"
				var out value
				for _, p := range in.texts(avs[0], args[0]) {
					e.strip = p
					out = in.join(out, in.one(e))
				}
				return out
			}
			vs := in.outsideResults(fn, sig, name)
			vs[0] = in.one(e)
			return pack(in, vs)
		}
	}
	for i, a := range args {
		if avs[i] == nil {
			continue
		}
		list := []value{a}
		if _, ok := avs[i].Type().Underlying().(*types.Slice); ok {
			list, _ = in.items(a)
		}
		for _, v := range list {
			in.passed(v, avs[i].Type(), pkg+"."+name)
			if !readers[pkg] {
				in.touch(v, true)
			}
		}
	}
	if in.fromSetting(recv) || slices.ContainsFunc(args, in.fromSetting) {
		name = settingMark + name
	}
	return pack(in, in.outsideResults(fn, sig, name))
}

// settingName is the key of a call that reads a text by its name, such as
// os.Getenv("API_PREFIX"): what is not known is better named after the key.
func (in *interp) settingName(args []value, avs []ssa.Value, sig *types.Signature) string {
	if sig.Results().Len() == 0 || !isString(sig.Results().At(0).Type()) {
		return ""
	}
	key := ""
	for i, a := range args {
		if avs[i] == nil || !isString(avs[i].Type()) {
			continue
		}
		texts := in.texts(avs[i], a)
		if key != "" || len(texts) != 1 {
			return ""
		}
		if key = texts[0]; !settingKey.MatchString(key) {
			return ""
		}
	}
	return key[strings.LastIndexAny(key, ".-")+1:]
}

var settingKey = regexp.MustCompile(`^[A-Za-z]\w*([.-]\w+)*$`)

// outsideResults is unknownResults, with the texts the function always returns.
func (in *interp) outsideResults(fn *types.Func, sig *types.Signature, name string) []value {
	vs := in.unknownResults(sig, name)
	if fn == nil || !slices.ContainsFunc(slices.Collect(sig.Results().Variables()), func(v *types.Var) bool { return isString(v.Type()) }) {
		return vs
	}
	for i, text := range in.sl.constantTexts(fn, len(vs)) {
		if text != nil && isString(sig.Results().At(i).Type()) {
			vs[i] = in.one(aStr{*text})
		}
	}
	return vs
}

// passed is a value given to code that is not read: a function is run, a handler
// is served.
func (in *interp) passed(v value, t types.Type, to string) {
	defer func() { in.dead = false }()
	if in.collect != nil {
		return
	}
	if in.sl.handler != nil && types.Identical(t.Underlying(), in.sl.handler) {
		in.serve(v)
		return
	}
	for _, id := range v {
		switch a := in.atoms[id].(type) {
		case aFn:
			if in.carriesRouting(value{id}) {
				in.callFn(a.f, nil, nil, a.c, in.ctx(0, a.f.Pos(), 1))
			}
		case aBox:
			in.passed(a.v.vs[0], a.t, to)
		case aObj:
			// Only a parameter that takes requests is a server: chi.Walk is not.
			if _, ok := t.Underlying().(*types.Signature); ok {
				in.anyServed, in.served[a.o.root()] = true, true
			}
			in.note(token.NoPos, "a router is given to "+to+", which may add routes")
		}
	}
}

func (in *interp) serve(v value) {
	in.once()
	if len(v) == 1 && in.atoms[v[0]] == (aNull{}) {
		for _, fw := range in.tab.fws {
			if fw.pkg.MatchString("net/http") {
				in.defaultRouter(typeKind{fw, "router"})
			}
		}
		return
	}
	hs, unknown := in.delegates(v)
	in.anyServed = in.anyServed || unknown || len(hs) > 0
	for _, h := range hs {
		root := h.o.root() // chi's With gives a view of the same routes
		in.served[root] = true
		if h.strip != "" || len(in.first(h.wraps)) > 0 {
			in.outer[root] = append(in.outer[root], h)
		}
	}
	in.hidden = in.hidden || unknown
}

// handOver is a value stored in a struct of code that is not read. A function is
// run at the end, when the program has filled what it uses.
func (in *interp) handOver(v value) {
	if in.collect != nil {
		return
	}
	for _, id := range v {
		switch a := in.atoms[id].(type) {
		case aFn:
			if in.carriesRouting(value{id}) {
				in.once()
				if !slices.Contains(in.late, a) {
					in.late = append(in.late, a)
				}
				continue
			}
			in.serveIfHandler(id)
		case aObj, aExt:
			in.serve(value{id})
		case aBox:
			in.serveIfHandler(id)
		}
	}
}

func (in *interp) serveIfHandler(id int32) {
	if hs, _ := in.delegates(value{id}); len(hs) > 0 {
		in.serve(value{id})
	}
}

// ---- text functions of the standard library ----

func (in *interp) pure(pkg, name string, args []value, avs []ssa.Value) (value, bool) {
	switch pkg + "." + name {
	case "path.Join":
		vs, exact := in.items(args[0])
		if !exact {
			return in.unk("Join"), true
		}
		return in.text(in.textLists(vs), func(p []string) string { return path.Join(p...) }), true
	case "net/url.JoinPath":
		vs, exact := in.items(args[1])
		if !exact {
			return nil, false
		}
		v := in.text(in.textLists(append([]value{args[0]}, vs...)), func(p []string) string {
			return strings.TrimRight(p[0], "/") + "/" + strings.TrimLeft(path.Join(p[1:]...), "/")
		})
		return in.one(aTup{in.tup(v, in.one(aNull{}))}), true
	case "fmt.Sprintf":
		vs, exact := in.items(args[1])
		if !exact {
			return in.unk("Sprintf"), true
		}
		return in.text(in.textLists(append([]value{args[0]}, vs...)), sprintf), true
	case "strings.Join":
		vs, exact := in.items(args[0])
		if !exact {
			return in.unk("Join"), true
		}
		return in.text(in.textLists(append([]value{args[1]}, vs...)), func(p []string) string { return strings.Join(p[1:], p[0]) }), true
	case "strings.SplitSeq", "strings.FieldsSeq":
		if v, ok := in.pure(pkg, strings.TrimSuffix(name, "Seq"), args, avs); ok {
			return in.one(aIter{in.tup(v), false}), true
		}
		return nil, false
	case "slices.Values", "slices.All":
		return in.one(aIter{in.tup(args[0]), name == "All"}), true
	case "strings.Split", "strings.Fields", "strings.SplitN":
		if len(args[0]) != 1 {
			return nil, false
		}
		a, ok := in.atoms[args[0][0]].(aStr)
		if !ok || hasHole(a.s) {
			return nil, false
		}
		parts := strings.Fields(a.s)
		if name != "Fields" {
			sep, ok := in.atoms[append(args[1], 0)[0]].(aStr)
			if !ok || len(args[1]) != 1 || hasHole(sep.s) {
				return nil, false
			}
			n := int64(-1)
			if name == "SplitN" {
				if n, ok = in.number(args[2]); !ok {
					return nil, false
				}
			}
			parts = strings.SplitN(a.s, sep.s, int(n))
		}
		c := in.baseCell(0, token.NoPos, "parts "+strings.Join(parts, "\x01"), nil)
		in.born(c)
		for i, p := range parts {
			in.assign(in.sub(c, index(i), types.Typ[types.String]), in.str(p), true)
		}
		return in.one(aSeq{c, 0, len(parts)}), true
	case "strings.TrimSuffix", "strings.TrimPrefix", "strings.TrimRight", "strings.TrimLeft", "strings.Trim":
		fns := map[string]func(a, b string) string{
			"TrimSuffix": strings.TrimSuffix, "TrimPrefix": strings.TrimPrefix, "TrimRight": strings.TrimRight,
			"TrimLeft": strings.TrimLeft, "Trim": strings.Trim,
		}
		return in.text([][]string{in.texts(avs[0], args[0]), in.texts(avs[1], args[1])}, func(p []string) string {
			return fns[name](p[0], p[1])
		}), true
	case "strings.ToLower", "strings.ToUpper", "strings.TrimSpace":
		fns := map[string]func(string) string{"ToLower": strings.ToLower, "ToUpper": strings.ToUpper, "TrimSpace": strings.TrimSpace}
		return in.text([][]string{in.texts(avs[0], args[0])}, func(p []string) string {
			if hasHole(p[0]) {
				return p[0]
			}
			return fns[name](p[0])
		}), true
	case "strings.ReplaceAll":
		return in.text([][]string{in.texts(avs[0], args[0]), in.texts(avs[1], args[1]), in.texts(avs[2], args[2])}, func(p []string) string {
			if hasHole(p[0]) || hasHole(p[1]) {
				return hole("ReplaceAll")
			}
			return strings.ReplaceAll(p[0], p[1], p[2])
		}), true
	case "strings.HasPrefix", "strings.HasSuffix", "strings.Contains":
		fns := map[string]func(a, b string) bool{"HasPrefix": strings.HasPrefix, "HasSuffix": strings.HasSuffix, "Contains": strings.Contains}
		var out value
		for _, a := range in.texts(avs[0], args[0]) {
			for _, b := range in.texts(avs[1], args[1]) {
				if hasHole(a) || hasHole(b) {
					return in.unk(name), true
				}
				out = in.join(out, in.one(aBool{fns[name](a, b)}))
			}
		}
		return out, true
	case "errors.New", "fmt.Errorf":
		// Which error it is stays unknown, but it is never nil.
		return in.one(aBox{types.Universe.Lookup("error").Type(), in.tup(in.unk(name))}), true
	case "strings.Cut", "strings.CutPrefix", "strings.CutSuffix":
		if len(args[0]) != 1 || len(args[1]) != 1 {
			return nil, false
		}
		s, ok := in.atoms[args[0][0]].(aStr)
		sep, known := in.atoms[args[1][0]].(aStr)
		if !ok || !known || hasHole(s.s) || hasHole(sep.s) {
			return nil, false
		}
		if name == "Cut" {
			a, b, found := strings.Cut(s.s, sep.s)
			return in.one(aTup{in.tup(in.str(a), in.str(b), in.one(aBool{found}))}), true
		}
		cut := map[string]func(s, sep string) (string, bool){"CutPrefix": strings.CutPrefix, "CutSuffix": strings.CutSuffix}[name]
		a, found := cut(s.s, sep.s)
		return in.one(aTup{in.tup(in.str(a), in.one(aBool{found}))}), true
	case "strconv.Itoa":
		return in.text([][]string{in.texts(avs[0], args[0])}, func(p []string) string { return p[0] }), true
	}
	return nil, false
}

func (in *interp) textLists(vs []value) (out [][]string) {
	for _, v := range vs {
		out = append(out, in.texts(nil, v))
	}
	return out
}

// sprintf formats text and numbers only; any other verb leaves a hole.
func sprintf(p []string) string {
	var b strings.Builder
	args := p[1:]
	f := p[0]
	for i := 0; i < len(f); i++ {
		if f[i] != '%' || i+1 == len(f) {
			b.WriteByte(f[i])
			continue
		}
		i++
		if f[i] == '%' {
			b.WriteByte('%')
			continue
		}
		if len(args) == 0 {
			return hole("Sprintf")
		}
		if strings.IndexByte("svd", f[i]) < 0 {
			return hole("Sprintf")
		}
		b.WriteString(args[0])
		args = args[1:]
	}
	return b.String()
}

func (in *interp) labelled(a aUnk, e ssa.Value) string {
	if a.label != "" {
		return a.label
	}
	if l := label(e); l != "" {
		return l
	}
	return fmt.Sprintf("call at %v", in.sl.prog.Fset.Position(in.site()))
}
