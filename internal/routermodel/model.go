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
	// Middleware lists every list of middleware the route can have. More than one
	// means it depends on something that is only decided when the program runs.
	Middleware [][]string
	Handler    string
	Pos        token.Position
	// Unknown says why a part of the answer is not known; empty when it is.
	Unknown string
	// Unserved marks a route on a router that no server was seen to run.
	Unserved bool
}

// Note is something the model saw and could not follow.
type Note struct {
	Pos  token.Position
	Text string
}

// Result is what the model found.
type Result struct {
	Routes []Route
	Notes  []Note
	Instrs int // instructions read, the measure of cost
}

// maxPlaces bounds the places one route can be served at.
const maxPlaces = 512

// Analyze reads the programs in pkgs. Without a main package, every function
// that registers routes and that nothing calls is a start.
func Analyze(pkgs []*packages.Package) (res *Result) {
	// The model runs beside the engine and must never be able to stop it.
	defer func() {
		if r := recover(); r != nil {
			res = &Result{Notes: []Note{{Text: fmt.Sprint("the model failed: ", r)}}}
		}
	}()
	sl := newSlicer(pkgs, newTable())
	res = &Result{}
	notes := map[Note]bool{}
	reached := map[*types.Func]bool{}
	finish := func(in *interp) {
		maps.Copy(reached, in.seen)
		res.Routes = append(res.Routes, in.routes()...)
		for n := range in.notes {
			notes[n] = true
		}
	}
	// A value is not known while a function that writes it has not run. When that
	// function is reached later in the program, the program is read again.
	read := func(start []*ssa.Function) {
		var before map[*types.Func]bool
		for range maxReadings - 1 {
			in := readOnce(sl, start, before)
			res.Instrs += in.instrs
			if !in.again() || in.exhausted {
				finish(in)
				return
			}
			before = in.seen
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
	slices.SortStableFunc(res.Routes, compareRoutes)
	res.Routes = slices.CompactFunc(res.Routes, func(a, b Route) bool { return compareRoutes(a, b) == 0 })
	for n := range notes {
		res.Notes = append(res.Notes, n)
	}
	slices.SortFunc(res.Notes, func(a, b Note) int { return cmp.Or(comparePos(a.Pos, b.Pos), cmp.Compare(a.Text, b.Text)) })
	return res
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
	return cmp.Or(cmp.Compare(a.Path, b.Path), slices.Compare(a.Verbs, b.Verbs), comparePos(a.Pos, b.Pos),
		cmp.Compare(a.Handler, b.Handler), cmp.Compare(flat(a), flat(b)))
}

// ---- from registrations to routes ----

type place struct {
	path    string
	base    string // the part of path that comes from outside the root
	mw      value
	unknown string
	served  bool
}

func (in *interp) routes() (out []Route) {
	for _, r := range in.regList {
		verbs := r.verbs
		if len(verbs) == 0 {
			for _, v := range in.stateOf(r.on, "verbs") {
				verbs = append(verbs, in.texts(nil, value{v})...)
			}
		}
		verbs = slices.Clone(verbs)
		for i := range verbs {
			verbs[i] = strings.ToUpper(render(verbs[i]))
		}
		slices.Sort(verbs)
		verbs = slices.Compact(verbs)
		for _, p := range in.places(r.on, r.mw, "", map[*object]bool{}) {
			rt := Route{Framework: r.on.fw.Name, Verbs: verbs, Path: render(p.path), Pos: in.sl.prog.Fset.Position(r.pos), Unknown: p.unknown, Unserved: !p.served && in.anyServed && !in.hidden}
			if r.on.open && !strings.HasSuffix(rt.Path, "*") {
				rt.Path = strings.TrimRight(rt.Path, "/") + "/*"
			}
			if rt.Path == "" { // the root router, with nothing behind it
				rt.Path = "/"
			}
			rt.Middleware = in.lists(in.chain(p.mw, r.own))
			rt.Handler = in.nameOf(r.handler)
			if rt.Unknown == "" && hasHole(p.path) {
				rt.Unknown = "a part of the path is not known"
			}
			out = append(out, rt)
		}
	}
	return out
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
			out = append(out, place{o.fw.join(h.strip, at), h.strip, in.chain(h.wraps, mw), why, in.served[root] || root.unknown})
		}
	}
	for _, l := range links {
		full := root.fw.join(l.path, root.fw.join(at, rest))
		if l.whole && !below(l.covers, full) {
			in.note(o.pos, "never served: requests for "+render(l.covers)+" keep that prefix, and the router below it has "+render(root.fw.join(at, rest)))
			continue
		}
		for _, up := range in.places(l.parent, l.mw, full, busy) {
			p := up
			p.mw = in.chain(up.mw, mw)
			if l.whole {
				p.base = l.parent.fw.join(up.base, l.path)
			} else {
				p.base = l.parent.fw.join(up.path, l.path)
			}
			p.path = root.fw.join(p.base, at)
			p.unknown = cmp.Or(up.unknown, why)
			out = append(out, p)
			if len(out) >= maxPlaces {
				in.note(o.pos, "served at too many places; the rest is left out")
				return out
			}
		}
	}
	return out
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
	for _, id := range v {
		l, ok := in.atoms[id].(aList)
		if !ok {
			out = append(out, []string{"?"})
			continue
		}
		names := []string{}
		for _, m := range l.t.vs {
			names = append(names, in.nameOf(m))
		}
		out = append(out, names)
	}
	slices.SortFunc(out, slices.Compare)
	return slices.CompactFunc(out, func(a, b []string) bool { return slices.Equal(a, b) })
}

func (in *interp) nameOf(v value) string {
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
			out = append(out, "?"+a.label)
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
