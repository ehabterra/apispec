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

// Package routermodel answers one question for every route registration of a
// program: on which router value is it made, and so with which verb, path and
// middleware. It reads the program like an interpreter that keeps, for each
// value, the set of things it can be; "not known" is one of them. The router
// libraries are described by a table (see Frameworks), not by code.
//
// It is an experiment that runs beside the engine and changes no output.
package routermodel

import (
	"cmp"
	"fmt"
	runguard "github.com/ehabterra/apispec/internal/guard"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
)

// Route is one route.
type Route struct {
	Framework string
	Verbs     []string // empty: every verb
	Path      string   // in the library's own notation; {name} also marks a part that is not known
	// Group is the part of Path that comes from the router the route is on.
	Group string
	// Middleware lists every list of middleware the route can have. More than one
	// means it depends on something that is only decided when the program runs.
	Middleware [][]string
	Handler    string
	// Handlers are the functions that can answer the route, its handler and the
	// functions around it. Empty when one of them is not known.
	Handlers []Func
	Pos      token.Position
	// Unknown says why a part of the answer is not known; empty when it is.
	Unknown string
	// Unserved marks a route on a router that no server was seen to run.
	Unserved bool
	// NoPath says that the route names no path: it takes what comes to its router.
	NoPath bool
	// Lost says that the router is not known, so the path only has its own part.
	Lost bool
	// Holes names the parts of Path that are not known.
	Holes []string
	// Listed says that the route's own part of Path is an entry of a list that is
	// only filled when the program runs, and nothing else: it stands for as many
	// routes as there are entries then.
	Listed bool
	// Sites are the calls the registration was reached through, itself included,
	// each written as the position it starts at.
	Sites []string
	// Guards are the calls that can put middleware in front of the route, the one
	// that registers it among them: one list for each way the program can go.
	// Empty when they are not known.
	Guards [][]Guard
	// Through are the calls that mount the router of the route, of those in
	// Result.Mounts.
	Through []string

	via  []token.Pos
	from [][]token.Pos
	by   [][]guard
}

// Note is something the model saw and could not follow.
type Note struct {
	Pos  token.Position
	Text string
}

// Result is what the model found.
type Result struct {
	Routes []Route
	// Mounts are the calls that look like a route, mux.Handle("/x/", h), and hand
	// everything below their path to a router.
	Mounts []string
	Notes  []Note
	Instrs int // instructions read, the measure of cost
	// Spent counts every step of the model against Budget, see meter.
	Spent, Budget int
	// Cut says why the model did not read everything, so routes may be missing.
	// Empty when it did.
	Cut string
	// Lost says why routes may be missing though those that are here are right.
	Lost string
}

// maxPlaces bounds the places one route can be served at.
const maxPlaces = 512

// Analyze reads the programs in pkgs. Without a main package, every function
// that registers routes and that nothing calls is a start.
func Analyze(pkgs []*packages.Package) *Result { return AnalyzeGuarded(pkgs, nil) }

// AnalyzeGuarded is Analyze inside a run that has a guard. A stop leaves it by
// panicking, which the caller must recover: see the guard package's Is.
func AnalyzeGuarded(pkgs []*packages.Package, run *runguard.Guard) (res *Result) {
	// The model runs beside the engine and must never be able to stop it.
	defer func() {
		if r := recover(); r != nil {
			if runguard.Is(r) {
				panic(r) // the run is stopped, which is not a fault of the model
			}
			res = &Result{Cut: fmt.Sprint("an internal error: ", r)}
		}
	}()
	return analyzeWithBudget(pkgs, run, budget(pkgs))
}

// analyzeWithBudget is AnalyzeGuarded with the work it may do.
func analyzeWithBudget(pkgs []*packages.Package, run *runguard.Guard, m *meter) (res *Result) {
	// A model that is over its budget is left as a whole: a part of it would
	// document some routes one way and some the other.
	defer func() {
		r := recover()
		if over, ok := r.(overBudget); ok {
			res = &Result{Cut: over.why()}
		} else if r != nil {
			panic(r)
		}
		res.Spent, res.Budget = m.spent, m.limit
	}()
	sl := newSlicer(pkgs, newTable(), run)
	sl.meter = m
	// A program is first read round by round. One too large for that is read
	// again with the loops that multiply read as a whole, and says so. What ends
	// within the limits is not touched by the second way of reading (#1308).
	sl.first = true
	res, over := readPrograms(pkgs, sl)
	if over {
		// From the start: the first reading builds packages as it reaches them
		// and remembers what it found there, and that must not depend on where
		// it was given up.
		sl = newSlicer(pkgs, newTable(), run)
		sl.whole, sl.meter = true, m
		res, _ = readPrograms(pkgs, sl)
		res.Lost = cmp.Or(res.Lost, tooManyRounds)
	}
	return res
}

// overLimit ends the first reading of a program.
type overLimit struct{}

// readPrograms reads every program in pkgs. over reports that the first reading
// was given up, with nothing to keep of it.
func readPrograms(pkgs []*packages.Package, sl *slicer) (res *Result, over bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(overLimit); !ok {
				panic(r)
			}
			over = true
		}
	}()
	res = &Result{}
	notes := map[Note]bool{}
	reached := map[*types.Func]bool{}
	var mounts []token.Pos
	finish := func(in *interp) {
		mounts = append(mounts, in.mountedAt...)
		maps.Copy(reached, in.seen)
		res.Routes = append(res.Routes, in.routes()...)
		res.Cut, res.Lost = cmp.Or(res.Cut, in.cut), cmp.Or(res.Lost, in.lost())
		for n := range in.notes {
			notes[n] = true
		}
	}
	// A value is not known while a function that writes it has not run. When that
	// function is reached later in the program, the program is read again.
	read := func(start []*ssa.Function) {
		var before map[*types.Func]bool
		// A reading that is read again is discarded, and what it counted with it.
		from := sl.unrolled
		for range maxReadings - 1 {
			in := readOnce(sl, start, before)
			res.Instrs += in.instrs
			if !in.again() || in.exhausted {
				finish(in)
				return
			}
			if sl.spent() { // another reading would take its loops as a whole
				in.cutShort = true
				finish(in)
				return
			}
			before, sl.unrolled = in.seen, from
		}
		in := readOnce(sl, start, before)
		res.Instrs += in.instrs
		finish(in)
	}
	mains := 0
	for _, p := range pkgs {
		if sp := sl.module[p.Types]; p.Name == "main" && sp != nil && sl.scanned[sp] && sp.Func("main") != nil && len(sp.Func("main").Blocks) > 0 {
			mains++
			read([]*ssa.Function{sp.Func("main")})
		}
	}
	if mains == 0 {
		var start []*ssa.Function
		for _, fn := range sl.funcs {
			if sl.routing[fn] && fn.Parent() == nil && fn.Synthetic == "" && len(sl.callers[fn]) == 0 && len(sl.through[fn]) == 0 {
				start = append(start, fn)
			}
		}
		if len(start) > 0 {
			read(start)
		}
	}
	res.Cut = cmp.Or(res.Cut, sl.unbuilt)
	for _, n := range sl.skipped {
		notes[n] = true
	}
	for _, fn := range sl.funcs {
		if o := outermost(fn); o != nil && sl.direct[fn] && !reached[o] {
			notes[Note{Pos: sl.prog.Fset.Position(fn.Pos()), Text: fn.Name() + " makes router calls, but no program was seen to reach it"}] = true
		}
	}
	// The same line can register on a router that is served and on one that is
	// not (a test server, a second command); the served one answers for it.
	served := map[token.Position]bool{}
	for _, r := range res.Routes {
		served[r.Pos] = served[r.Pos] || !r.Unserved
	}
	res.Routes = slices.DeleteFunc(res.Routes, func(r Route) bool {
		if r.Unserved && served[r.Pos] {
			notes[Note{Pos: r.Pos, Text: r.Path + " is also put on a router that no server runs; that one is left out"}] = true
			return true
		}
		return false
	})
	res.Routes, res.Mounts = settle(res.Routes, mounts, pkgs)
	for n := range notes {
		res.Notes = append(res.Notes, n)
	}
	slices.SortFunc(res.Notes, func(a, b Note) int { return cmp.Or(comparePos(a.Pos, b.Pos), cmp.Compare(a.Text, b.Text)) })
	return res, false
}

// maxReadings bounds how often a program is read again.
const maxReadings = 3

// again reports that a function which was waited for did run in the end.
func (in *interp) again() bool {
	for fn := range in.waited {
		if in.seen[fn] {
			return true
		}
	}
	return false
}

func readOnce(sl *slicer, start []*ssa.Function, before map[*types.Func]bool) *interp {
	in := newInterp(sl, before)
	for _, fn := range start {
		if fn.Pkg != nil {
			in.initialise(fn.Pkg)
		}
		in.run(fn, nil, nil, in.ctx(0, fn.Pos(), 2))
		in.dead = false
	}
	for i := 0; i < len(in.late); i++ {
		in.callFn(in.late[i].f, nil, nil, in.late[i].c, in.ctx(0, in.late[i].f.Pos(), 3))
		in.dead = false
	}
	return in
}

// either joins what two routes can be answered by; not known when one is not.
func either(a, b []Func) []Func {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	a = slices.Clone(a)
	for _, fn := range b {
		if !slices.Contains(a, fn) {
			a = append(a, fn)
		}
	}
	return a
}

// settle sorts the routes, makes one of those that say the same, and writes out
// the calls each was reached through, and the mounts.
func settle(routes []Route, mounts []token.Pos, pkgs []*packages.Package) ([]Route, []string) {
	slices.SortStableFunc(routes, compareRoutes)
	out := routes[:0]
	for _, r := range routes {
		if n := len(out); n > 0 && compareRoutes(out[n-1], r) == 0 {
			out[n-1].from = append(slices.Clone(out[n-1].from), r.from...)
			out[n-1].by = append(slices.Clone(out[n-1].by), r.by...)
			out[n-1].via = append(slices.Clone(out[n-1].via), r.via...)
			out[n-1].Handlers = either(out[n-1].Handlers, r.Handlers)
			continue
		}
		out = append(out, r)
	}
	// The form the model reads names a call by its parenthesis.
	wanted := map[token.Pos]CallAt{}
	for _, pos := range mounts {
		wanted[pos] = CallAt{}
	}
	for _, r := range out {
		for _, way := range r.from {
			for _, pos := range way {
				wanted[pos] = CallAt{}
			}
		}
		for _, way := range r.by {
			for _, g := range way {
				wanted[g.pos] = CallAt{}
			}
		}
	}
	for _, p := range pkgs {
		for _, file := range p.Syntax {
			ast.Inspect(file, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if _, ok := wanted[call.Lparen]; ok {
						wanted[call.Lparen] = CallAt{p.Fset.Position(call.Pos()).String(), chainLink(call)}
					}
				}
				return true
			})
		}
	}
	for i := range out {
		for _, way := range out[i].from {
			for _, pos := range way {
				if at := wanted[pos].At; at != "" && !slices.Contains(out[i].Sites, at) {
					out[i].Sites = append(out[i].Sites, at)
				}
			}
		}
		for _, way := range out[i].by {
			calls := make([]Guard, len(way))
			for j, g := range way {
				calls[j] = Guard{wanted[g.pos], g.passed, g.may, g.partly}
			}
			out[i].Guards = append(out[i].Guards, calls)
		}
		for _, pos := range out[i].via {
			if at := wanted[pos].At; at != "" && !slices.Contains(out[i].Through, at) {
				out[i].Through = append(out[i].Through, at)
			}
		}
		out[i].from, out[i].by, out[i].via = nil, nil, nil
	}
	var at []string
	for _, pos := range mounts {
		if s := wanted[pos].At; s != "" {
			at = append(at, s)
		}
	}
	slices.Sort(at)
	return out, slices.Compact(at)
}

// CallAt names a call in the source. The calls of one chain, r.Get(…).Post(…), all
// begin where the chain does: Link is how many of them come before this one.
type CallAt struct {
	At   string
	Link int
}

// Guard is a call that puts middleware in front of a route.
type Guard struct {
	CallAt
	// Passed are the functions of the middleware it puts there, in their order.
	Passed []Func
	// May are the ones it puts there on some runs, one of several.
	May []Func
	// Partly: it can put more there, which is not known.
	Partly bool
}

// Func is a function of the program, or of a library.
type Func struct {
	Pkg, Recv, Name string
	// Literal is the position of a function without a name. With one, the name
	// is that of the function that returns it, or something else.
	Literal string
}

// guard is a Guard whose call is not written out yet.
type guard struct {
	pos    token.Pos
	passed []Func
	may    []Func
	partly bool
}

func chainLink(call *ast.CallExpr) (n int) {
	for {
		sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok {
			return n
		}
		if call, ok = ast.Unparen(sel.X).(*ast.CallExpr); !ok {
			return n
		}
		n++
	}
}

func comparePos(a, b token.Position) int {
	return cmp.Or(cmp.Compare(a.Filename, b.Filename), cmp.Compare(a.Offset, b.Offset))
}

func compareRoutes(a, b Route) int {
	flat := func(r Route) string {
		var s []string
		for _, l := range r.Middleware {
			s = append(s, strings.Join(l, ","))
		}
		return strings.Join(s, "|")
	}
	if c := cmp.Or(cmp.Compare(a.Path, b.Path), slices.Compare(a.Verbs, b.Verbs), comparePos(a.Pos, b.Pos),
		cmp.Compare(a.Handler, b.Handler)); c != 0 {
		return c
	}
	if c := cmp.Compare(flat(a), flat(b)); c != 0 || a.Listed == b.Listed {
		return c
	}
	if b.Listed {
		return -1
	}
	return 1
}

// ---- from registrations to routes ----

type place struct {
	path    string
	base    string // the part of path that comes from outside the root
	mw      value
	unknown string
	lost    bool // the router itself is not known
	served  bool
	// limited: only requests with one of verbs get here.
	limited bool
	verbs   []string
	// exact: the path is all there is, even when the route takes more below it.
	exact bool
	via   []token.Pos // the calls that mount the routers on the way
}

func (in *interp) routes() (out []Route) {
	var raw []string // the path of each route, its holes still marked
	for _, r := range in.regList {
		in.sl.run.Check()
		own := in.verbsOf(r.on, r.verbs)
		for _, p := range in.places(r.on, r.mw, "", map[*object]bool{}) {
			verbs := own
			if p.limited {
				if verbs = both(own, p.verbs); len(verbs) == 0 {
					in.note(r.pos, "never served: "+strings.Join(own, ", ")+" "+render(p.path)+" is behind a route for "+strings.Join(p.verbs, ", "))
					continue
				}
			}
			rt := Route{Framework: r.on.fw.Name, Verbs: verbs, Path: render(distinct(p.path)), Pos: in.sl.prog.Fset.Position(r.pos), Unknown: p.unknown, Unserved: !p.served && in.anyServed && !in.hidden}
			if r.on.open && !p.exact && !strings.HasSuffix(rt.Path, "*") {
				rt.Path = strings.TrimRight(rt.Path, "/") + "/*"
			}
			if rt.Path == "" { // the root router, with nothing behind it
				rt.Path, rt.NoPath = "/", r.on.kind == "route"
			}
			on := r.on
			for on.kind == "route" && on.parent != nil {
				on = on.parent
			}
			rt.Group = beginning(rt.Path, on.fw.join(p.base, on.within()))
			rt.Lost, rt.via = p.lost, p.via
			rt.Holes, rt.from = holes(distinct(p.path)), r.from
			rt.Listed = listed(p.path, rt.Group)
			mw := in.chain(p.mw, r.own)
			rt.Middleware, rt.by = in.lists(mw), in.guardsOf(mw, r.pos)
			rt.Handler, rt.Handlers = in.nameOf(r.handler), in.functions(r.runs)
			if rt.Unknown == "" && hasHole(p.path) {
				rt.Unknown = "a part of the path is not known"
			}
			out, raw = append(out, rt), append(raw, p.path)
		}
	}
	return withDefaults(out, raw)
}

// listed reports whether what path has after group is holes, and an entry of a
// list among them. The holes of path are still marked.
func listed(path, group string) bool {
	own := strings.Split(strings.Trim(path, "/"), "/")
	if g := strings.Trim(group, "/"); g != "" {
		own = own[min(strings.Count(g, "/")+1, len(own)):]
	}
	entry := false
	for i, part := range strings.Split(strings.Join(own, ""), holeMark) {
		if i%2 == 0 && part != "" {
			return false
		}
		entry = entry || i%2 == 1 && strings.HasPrefix(part, entryMark)
	}
	return entry
}

// beginning is as much of a path as group covers.
func beginning(path, group string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	n := 0
	if g := strings.Trim(render(group), "/"); g != "" {
		n = min(strings.Count(g, "/")+1, len(parts))
	}
	if n == 0 {
		return ""
	}
	return "/" + strings.Join(parts[:n], "/")
}

// withDefaults drops the routes that another one is when a setting is left as it
// is: `if base != "" { r = r.Group(base) }` registers at one of two places.
func withDefaults(routes []Route, raw []string) []Route {
	type place struct {
		pos           token.Position
		path, handler string
	}
	known := map[place]int{}
	for i, r := range routes {
		if !hasSetting(raw[i]) {
			known[place{r.Pos, r.Path, r.Handler}] = i + 1
		}
	}
	drop := make([]bool, len(routes))
	for i, r := range routes {
		if hasSetting(raw[i]) {
			if at := known[place{r.Pos, render(distinct(withoutSettings(raw[i]))), r.Handler}]; at > 0 {
				drop[i] = true
				routes[at-1].via = append(slices.Clone(routes[at-1].via), r.via...)
			}
		}
	}
	out := routes[:0]
	for i, r := range routes {
		if drop[i] {
			continue
		}
		out = append(out, r)
	}
	return out
}

// verbsOf lists the verbs of a route: those of its call, or those set on it later.
func (in *interp) verbsOf(on *object, verbs []string) []string {
	if len(verbs) == 0 && on != nil {
		for _, v := range in.stateOf(on, "verbs") {
			verbs = append(verbs, in.texts(nil, value{v})...)
		}
	}
	verbs = slices.Clone(verbs)
	for i := range verbs {
		verbs[i] = strings.ToUpper(render(verbs[i]))
	}
	slices.Sort(verbs)
	return slices.Compact(verbs)
}

// both gives the verbs two routes behind each other let through. No verbs means
// every verb, and a verb that is not known may be any.
func both(a, b []string) []string {
	switch {
	case len(a) == 0:
		return b
	case len(b) == 0 || slices.ContainsFunc(b, hasHole):
		return a
	}
	return slices.DeleteFunc(slices.Clone(a), func(v string) bool { return !hasHole(v) && !slices.Contains(b, v) })
}

// chain puts every list of b behind every list of a.
func (in *interp) chain(a, b value) (out value) {
	for _, id := range b {
		if l, ok := in.atoms[id].(aList); ok {
			out = in.join(out, in.addMW(a, l.t.vs))
		} else {
			out = in.join(out, a, value{id})
		}
	}
	return out
}

// places lists where a router is served: its own path below each place its root
// is mounted at. Middleware that covers a router whenever it was added is read
// here, from the end of the program. rest is what a request has behind the path
// of the router, when that is not a route but a router mounted on it.
func (in *interp) places(o *object, mw value, rest string, busy map[*object]bool) (out []place) {
	in.sl.run.Check()
	in.meter.spend(1)
	root := o.root()
	if busy[root] {
		return nil
	}
	busy[root] = true
	defer delete(busy, root)
	for p := o; p != nil; p = p.parent {
		if p.fw.Scopes[p.kind] == Late {
			mw = in.chain(in.stateOf(p, "mw"), mw)
		}
	}
	at := o.within()
	why := ""
	if root.unknown {
		at, why = hole(root.why)+at, "the router comes from "+cmp.Or(root.why, "a place that was not read")
	}
	links := in.mounts[root]
	if in.served[root] || len(links) == 0 {
		hs := in.outer[root]
		if len(hs) == 0 {
			hs = []handed{{wraps: in.noList()}}
		}
		for _, h := range hs {
			out = append(out, place{path: o.fw.join(h.strip, at), base: h.strip, mw: in.chain(h.wraps, mw), unknown: why, lost: root.unknown, served: in.served[root] || root.unknown})
		}
	}
	for _, l := range links {
		full := root.fw.join(l.path, root.fw.join(at, rest))
		if l.whole && !below(l.covers, full) {
			in.note(o.pos, "never served: requests for "+render(l.covers)+" keep that prefix, and the router below it has "+render(root.fw.join(at, rest)))
			continue
		}
		only := ""
		if l.whole && l.on != nil && exact(l.covers, l.parent.fw.Shares) && !l.on.open && !hasHole(full) {
			// The "/" of a sub-router also answers without the slash.
			slash := root.fw.Shares && (rest == "/" && at != "" || rest == "" && o.path == "/" && o.parent != nil && o.parent.within() != "")
			if only = meet(l.covers, full, slash); only == "" {
				in.note(o.pos, "never served: only "+render(l.covers)+" gets to the router that has "+render(full))
				continue
			}
			full = only
		}
		var limit []string
		if l.on != nil {
			limit = in.verbsOf(l.on, l.verbs)
		}
		for _, up := range in.places(l.parent, l.mw, full, busy) {
			p := up
			if len(limit) > 0 {
				p.verbs = limit
				if up.limited {
					if p.verbs = both(limit, up.verbs); len(p.verbs) == 0 {
						continue
					}
				}
				p.limited = true
			}
			p.mw = in.chain(up.mw, mw)
			p.via = append(slices.Clone(up.via), l.at...)
			if l.whole {
				p.base = l.parent.fw.join(up.base, l.path)
			} else {
				p.base = l.parent.fw.join(up.path, l.path)
			}
			p.path = root.fw.join(p.base, at)
			if only != "" {
				p.path, p.exact = l.parent.fw.join(up.base, only), true
			}
			p.unknown, p.lost = cmp.Or(up.unknown, why), up.lost || root.unknown
			in.meter.spend(1 + len(p.mw))
			out = append(out, p)
			if in.sl.placed++; in.sl.first && in.sl.placed > firstPlaces {
				panic(overLimit{})
			}
			if len(out) >= maxPlaces {
				in.stop("a route is served at too many places")
				in.note(o.pos, "served at too many places; the rest is left out")
				return out
			}
		}
	}
	return out
}

// exact reports whether a pattern takes one path and nothing below it. slash says
// that a slash at its end is an ordinary part of the path (chi).
func exact(pattern string, slash bool) bool {
	return !hasHole(pattern) && pattern != "" && (slash || !strings.HasSuffix(pattern, "/")) && !strings.Contains(pattern, "*") && !strings.Contains(pattern, "...}")
}

// meet gives the path that both an exact pattern and the route p behind it take,
// or "". slash says that p also answers without the slash at its end.
func meet(pattern, p string, slash bool) string {
	if slash && !strings.HasSuffix(pattern, "/") {
		p = strings.TrimSuffix(p, "/")
	}
	a, b := parts(pattern), parts(p)
	for i, s := range b {
		if strings.HasPrefix(s, "*") || strings.HasSuffix(s, "...}") {
			return strings.Join(append(b[:i:i], a[min(i, len(a)):]...), "/")
		}
		switch {
		case i >= len(a):
			return ""
		case strings.ContainsAny(s, ":{"):
			if !strings.ContainsAny(a[i], ":{") {
				b[i] = a[i]
			}
		case s != a[i] && !strings.ContainsAny(a[i], ":{"):
			return ""
		}
	}
	if len(a) != len(b) {
		return ""
	}
	return strings.Join(b, "/")
}

// parts splits a path at the slashes that are not inside a parameter's pattern.
func parts(p string) (out []string) {
	depth, from := 0, 0
	for i := range len(p) {
		switch p[i] {
		case '{':
			depth++
		case '}':
			depth--
		case '/':
			if depth <= 0 {
				out, from = append(out, p[from:i]), i+1
			}
		}
	}
	return append(out, p[from:])
}

// below reports whether a pattern lets requests for p through.
func below(pattern, p string) bool {
	if hasHole(pattern) || hasHole(p) {
		return true
	}
	if i := strings.IndexAny(pattern, "*:{"); i >= 0 {
		pattern = pattern[:i]
	}
	pattern = strings.TrimRight(pattern, "/")
	return strings.HasPrefix(p, pattern)
}

func (in *interp) lists(v value) (out [][]string) {
	var seen []value
	for _, id := range v {
		l, ok := in.atoms[id].(aList)
		if !ok {
			out = append(out, []string{"?"})
			continue
		}
		names := make([]string, 0, len(l.t.vs))
		seen = seen[:0]
		for _, m := range l.t.vs {
			if g, ok := in.atoms[m[0]].(aGuard); ok {
				m = g.v.vs[0]
			}
			if slices.ContainsFunc(seen, func(v value) bool { return slices.Equal(v, m) }) {
				continue
			}
			seen = append(seen, m)
			names = append(names, in.nameOf(m))
		}
		out = append(out, names)
	}
	slices.SortFunc(out, slices.Compare)
	return slices.CompactFunc(out, func(a, b []string) bool { return slices.Equal(a, b) })
}

// guardsOf lists the calls that put middleware in front of a route registered at
// own, one list for each way the program can go. nil when a part is not known.
func (in *interp) guardsOf(v value, own token.Pos) (out [][]guard) {
	for _, id := range v {
		l, ok := in.atoms[id].(aList)
		if !ok {
			return nil
		}
		calls := []guard{}
		add := func(pos token.Pos, m value) {
			i := slices.IndexFunc(calls, func(g guard) bool { return g.pos == pos })
			if i < 0 {
				i, calls = len(calls), append(calls, guard{pos: pos})
			}
			fn, known := in.funcOf(m)
			if !known {
				for _, id := range m {
					switch one, known := in.funcOf(value{id}); {
					case !known:
						calls[i].partly = true
					case one != (Func{}) && !slices.Contains(calls[i].may, one):
						calls[i].may = append(calls[i].may, one)
					}
				}
			} else if fn != (Func{}) && !slices.Contains(calls[i].passed, fn) {
				calls[i].passed = append(calls[i].passed, fn)
			}
		}
		for _, m := range l.t.vs {
			if g, ok := in.atoms[m[0]].(aGuard); ok {
				add(g.pos, g.v.vs[0])
			} else {
				add(own, m)
			}
		}
		add(own, nil)
		in.meter.spend(1 + len(l.t.vs) + len(out))
		if !slices.ContainsFunc(out, func(o []guard) bool { return slices.EqualFunc(o, calls, sameGuard) }) {
			out = append(out, calls)
		}
	}
	return out
}

func sameGuard(a, b guard) bool {
	return a.pos == b.pos && a.partly == b.partly && slices.Equal(a.passed, b.passed) && slices.Equal(a.may, b.may)
}

// funcOf is the function a value holds, and none for nil. It is not known when it
// can be one of several.
func (in *interp) funcOf(v value) (out Func, known bool) {
	for _, id := range v {
		var fn Func
		switch a := in.atoms[id].(type) {
		case aNull:
			continue
		case aBox:
			fn, _ = in.funcOf(a.v.vs[0])
		case aFn:
			fn = in.funcAt(a.f)
		case aExt:
			fn = named(a.fn)
		}
		if fn == (Func{}) || out != (Func{}) && out != fn {
			return Func{}, false
		}
		out = fn
	}
	return out, true
}

// functions lists the functions v can be, each by its own name or place. nil when
// one of them is not known.
func (in *interp) functions(v value) (out []Func) {
	for _, id := range v {
		switch a := in.atoms[id].(type) {
		case aNull:
		case aFn:
			if a.f.Parent() != nil {
				out = append(out, Func{Literal: in.sl.prog.Fset.Position(a.f.Pos()).String()})
			} else if o, _ := a.f.Object().(*types.Func); o != nil {
				out = append(out, named(o))
			} else {
				return nil
			}
		case aBox:
			fns := in.functions(a.v.vs[0])
			if fns == nil {
				return nil
			}
			out = append(out, fns...)
		default:
			return nil
		}
	}
	return out
}

// funcAt names a function. A literal that a function returns is known by that
// function, as NewAuth(key) is, and any other by its place.
func (in *interp) funcAt(fn *ssa.Function) (out Func) {
	for fn.Parent() != nil {
		returned, only := returnsLiteral(fn.Parent(), fn)
		if at := in.sl.prog.Fset.Position(fn.Pos()).String(); !returned {
			return Func{Literal: at}
		} else if !only && out.Literal == "" {
			out.Literal = at
		}
		fn = fn.Parent()
	}
	o, _ := fn.Object().(*types.Func)
	n := named(o)
	n.Literal = out.Literal
	return n
}

func named(o *types.Func) Func {
	if o == nil || o.Pkg() == nil {
		return Func{}
	}
	fn := Func{Pkg: o.Pkg().Path(), Name: o.Name()}
	if recv := o.Signature().Recv(); recv != nil {
		t := types.Unalias(recv.Type())
		if p, ok := t.(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		if n, ok := t.(*types.Named); ok {
			fn.Recv = n.Obj().Name()
		}
	}
	return fn
}

// returnsLiteral reports whether fn returns lit, and whether it returns no other
// function.
func returnsLiteral(fn, lit *ssa.Function) (returned, only bool) {
	only = true
	for _, b := range fn.Blocks {
		for _, ins := range b.Instrs {
			ret, ok := ins.(*ssa.Return)
			if !ok {
				continue
			}
			for _, v := range ret.Results {
				if literalOf(v) == lit {
					returned = true
				} else if _, null := v.(*ssa.Const); !null {
					_, fn := v.Type().Underlying().(*types.Signature)
					only = only && !fn
				}
			}
		}
	}
	return returned, only
}

// literalOf is the function a value is made of, through conversions.
func literalOf(v ssa.Value) *ssa.Function {
	for {
		switch x := v.(type) {
		case *ssa.Function:
			return x
		case *ssa.MakeClosure:
			v = x.Fn
		case *ssa.ChangeType:
			v = x.X
		case *ssa.MakeInterface:
			v = x.X
		default:
			return nil
		}
	}
}

func (in *interp) nameOf(v value) string {
	if len(v) == 1 { // most often one function
		if a, ok := in.atoms[v[0]].(aFn); ok {
			fn := a.f
			for fn.Parent() != nil {
				fn = fn.Parent()
			}
			return strings.TrimSuffix(fn.Name(), "$bound")
		}
	}
	var out []string
	for _, id := range v {
		switch a := in.atoms[id].(type) {
		case aFn:
			fn := a.f
			for fn.Parent() != nil {
				fn = fn.Parent()
			}
			out = append(out, strings.TrimSuffix(fn.Name(), "$bound"))
		case aExt:
			out = append(out, a.name)
		case aBox:
			if n := in.nameOf(a.v.vs[0]); n != "" && n != "?" {
				out = append(out, n)
			} else {
				out = append(out, a.t.String())
			}
		case aUnk:
			out = append(out, "?"+bare(a.label))
		case aNull:
		default:
			out = append(out, "?")
		}
	}
	slices.Sort(out)
	return strings.Join(slices.Compact(out), "|")
}

// JoinRule says how a library puts a prefix and a path together.
type JoinRule int

const (
	// JoinSlash puts exactly one slash between them (chi, mux, fiber).
	JoinSlash JoinRule = iota
	// JoinText puts one text behind the other (echo).
	JoinText
	// JoinClean cleans the result and keeps a slash at the end (gin).
	JoinClean
)

func (fw *Framework) join(a, b string) string {
	switch {
	case b == "":
		return a
	case fw.Join == JoinText:
		if strings.HasPrefix(b, holeMark) && a != "" && !strings.HasSuffix(a, "/") {
			return a + "/" + b // what is not known is taken to begin as a path does
		}
		return a + b
	case fw.Join == JoinClean:
		p := path.Join("/", a, b)
		if strings.HasSuffix(b, "/") && !strings.HasSuffix(p, "/") {
			p += "/"
		}
		return p
	case strings.HasPrefix(b, "/"):
		return strings.TrimRight(a, "/") + b
	}
	return strings.TrimRight(a, "/") + "/" + b
}
