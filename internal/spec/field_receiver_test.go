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
	"testing"

	"github.com/ehabterra/apispec/internal/metadata"
)

// Every field pair is its own type with its own field names: writes to a field
// are found by name, so one shape's aliasing write would otherwise decide
// another's.
const fieldRecvSrc = `package main

type R interface {
	Use(m func())
	Get(p string)
	Mount(p string, sub R)
	With(m func()) R
}

type mux struct{}

func (m *mux) With(f func()) R { return m }

func (*mux) Use(m func())          {}
func (*mux) Get(p string)          {}
func (*mux) Mount(p string, sub R) {}

func New() R    { return &mux{} }
func Shared() R { return shared }
func mw()       {}

var shared R = &mux{}

type P struct{ Public, Admin R }

func fields(admin R) {
	p := &P{Public: New(), Admin: New()}
	p.Admin.Use(mw)
	p.Public.Get("/pub")
	p.Admin.Get("/adm")
	p.Public.Mount("/sub", p.Admin)
	admin.Get("/var")
}

func copied() {
	p := &P{Public: New(), Admin: New()}
	x := p
	x.Admin.Use(mw)
	p.Public.Get("/pub")
}

type S struct{ A, B R }

func sharedLit(r R) {
	s := &S{A: r, B: r}
	s.B.Use(mw)
	s.A.Get("/a")
}

type T struct{ C, D R }

func link(t *T) { t.C = t.D }

func written() {
	t := &T{C: New(), D: New()}
	t.D.Use(mw)
	t.C.Get("/c")
}

type G struct{ E, F R }

func global() {
	g := &G{E: Shared(), F: Shared()}
	g.F.Use(mw)
	g.E.Get("/e")
}

type H struct{ I, J R }

type U struct{ K, L R }

type V struct{ U }

func embedded() {
	v := &V{U: U{K: New(), L: New()}}
	v.L.Use(mw)
	v.K.Get("/k")
}

func param(h *H) {
	h.J.Use(mw)
	h.I.Get("/i")
}

type Q struct{ Q1, Q2 R }

func positional() {
	q := &Q{New(), New()}
	q.Q2.Use(mw)
	q.Q1.Get("/q")
}

func anonymous() {
	a := &struct{ X1, X2 R }{X1: New(), X2: New()}
	a.X2.Use(mw)
	a.X1.Get("/x")
}

type N struct{ N1, N2 R }

func nested() {
	ns := []N{{N1: Shared(), N2: New()}}
	_ = ns
}

func chained() {
	p := &P{Public: New(), Admin: New()}
	p.Admin.With(mw).Get("/c")
}

type O struct{ in *P }

func deep(o *O) {
	o.in.Admin.Get("/deep")
}

type W struct{ W1, W2 R }

func (w *W) wroutes() {
	w.W2.Use(mw)
	w.W1.Get("/w")
}

func viaRecv() {
	w := &W{W1: New(), W2: New()}
	w.wroutes()
}

type Z struct{ Z1, Z2 R }

func zroutes(z *Z) {
	z.Z2.Use(mw)
	z.Z1.Get("/z")
}

func viaArg() { zroutes(&Z{Z1: New(), Z2: New()}) }

type Y struct{ Y1, Y2 R }

func yroutes(y *Y) {
	y.Y2.Use(mw)
	y.Y1.Get("/y")
}

func viaSharedArg() { yroutes(&Y{Y1: Shared(), Y2: New()}) }

type X struct{ X3, X4 R }

func xroutes(x *X) {
	x.X4.Use(mw)
	x.X3.Get("/x")
}

func viaVarArg(r R) { xroutes(&X{X3: r, X4: New()}) }

type F struct{ F1, F2 R }

func froutes(f *F) {
	f.F2.Use(mw)
	f.F1.Get("/f")
}

type FH struct{ f *F }

func viaField(h *FH) { froutes(h.f) }

type WholePos struct{ P5, P6 R }

func wholePos(r R) {
	w := &WholePos{P5: New(), P6: New()}
	*w = WholePos{r, r}
	w.P6.Use(mw)
	w.P5.Get("/p")
}

type WholeCall struct{ C5, C6 R }

func mkWhole(r R) WholeCall { return WholeCall{C5: r, C6: r} }

func wholeCall(r R) {
	w := &WholeCall{C5: New(), C6: New()}
	*w = mkWhole(r)
	w.C6.Use(mw)
	w.C5.Get("/c")
}

type WholeFresh struct{ F5, F6 R }

func wholeFresh() {
	w := &WholeFresh{F5: New(), F6: New()}
	*w = WholeFresh{F5: New(), F6: New()}
	w.F6.Use(mw)
	w.F5.Get("/f")
}

type WholePosFresh struct{ G5, G6 R }

func wholePosFresh() {
	w := &WholePosFresh{G5: New(), G6: New()}
	*w = WholePosFresh{New(), New()}
	w.G6.Use(mw)
	w.G5.Get("/g")
}

type Wr struct {
	R
	Name string
}

type Wraps struct{ S5, S6 *Wr }

func wrapped(r R) {
	w := &Wraps{S5: &Wr{R: r}, S6: &Wr{R: r}}
	w.S6.Use(mw)
	w.S5.Get("/s")
}

type FreshWraps struct{ T5, T6 *Wr }

func freshWrapped(name string) {
	w := &FreshWraps{T5: &Wr{R: New(), Name: name}, T6: &Wr{New(), "x"}}
	w.T6.Use(mw)
	w.T5.Get("/t")
}
`

// fieldRecvEdge returns the call graph edge of the first call to callee made
// inside caller on the field of a variable, or on the variable named by recv.
func fieldRecvEdge(t *testing.T, md *metadata.Metadata, caller, callee, recv string) *metadata.CallGraphEdge {
	t.Helper()
	for i := range md.CallGraph {
		e := &md.CallGraph[i]
		if md.StringPool.GetString(e.Caller.Name) != caller || md.StringPool.GetString(e.Callee.Name) != callee {
			continue
		}
		if e.CalleeVarName == recv {
			return e
		}
		if root, path := selectorPath(e.Receiver); root != nil && len(path) == 1 && root.GetName()+"."+path[0] == recv {
			return e
		}
	}
	t.Fatalf("no %s.%s call on %s", caller, callee, recv)
	return nil
}

// TestRouterSecurityForTellsFieldsApart covers issue #740: a Use on one field
// of a value leaves the routes of a sibling field alone, but only where nothing
// can put one router in both fields. Every undecided shape keeps the caller's
// middleware, as before.
func TestRouterSecurityForTellsFieldsApart(t *testing.T) {
	md := typedMeta(t, fieldRecvSrc)
	cfg := &APISpecConfig{Framework: FrameworkConfig{
		RoutePatterns: []RoutePattern{{CallRegex: `^Get$`, PathFromArg: true, PathArgIndex: 0}},
		MountPatterns: []MountPattern{{CallRegex: `^Mount$`, PathFromArg: true, PathArgIndex: 0, RouterArgIndex: 1, IsMount: true}},
		SecurityPatterns: []SecurityPattern{
			{CallRegex: `^Use$`, Scope: SecurityScopeRouter, MiddlewareArgIndex: 0, MiddlewareVariadic: true},
		},
	}}
	e := NewExtractor(NewMockTrackerTree(md, metadata.TrackerLimits{}), cfg)

	// frame, when set, is the call ({caller, receiver}) that enters caller:
	// the frame the holder's producer is climbed into.
	reached := func(caller string, frame [2]string, calls ...[2]string) []bool {
		var parent TrackerNodeInterface
		if frame[0] != "" {
			parent = &fakeNode{edge: fieldRecvEdge(t, md, frame[0], caller, frame[1])}
		}
		nodes := make([]TrackerNodeInterface, len(calls))
		for i, c := range calls {
			nodes[i] = &fakeNode{parent: parent, edge: fieldRecvEdge(t, md, caller, c[0], c[1])}
		}
		byCaller := e.collectRouterSecurityByCaller(nodes)
		got := make([]bool, len(nodes))
		for i, n := range nodes {
			got[i] = len(e.routerSecurityFor(byCaller, n)) > 0
		}
		return got
	}

	t.Run("receiver names the variable and the field", func(t *testing.T) {
		got := e.receiverOf(newEdgeNode(fieldRecvEdge(t, md, "copied", "Use", "x.Admin")))
		if want := (routerRecv{name: "p", field: "Admin"}); got != want {
			t.Errorf("receiverOf(x.Admin) = %+v, want %+v", got, want)
		}
		got = e.receiverOf(newEdgeNode(fieldRecvEdge(t, md, "chained", "Get", "p")))
		if want := (routerRecv{name: "p", field: "Admin"}); got != want {
			t.Errorf("receiverOf(p.Admin.With(mw).Get) = %+v, want %+v", got, want)
		}
		// A field selected through another field, and a call on no
		// receiver, name nothing.
		for _, n := range []TrackerNodeInterface{
			nil,
			newEdgeNode(fieldRecvEdge(t, md, "deep", "Get", "")),
			newEdgeNode(fieldRecvEdge(t, md, "fields", "New", "")),
		} {
			if got := e.receiverOf(n); got != (routerRecv{}) {
				t.Errorf("receiverOf = %+v, want none", got)
			}
		}
		if e.passesRecv(newEdgeNode(nil), routerRecv{name: "p", field: "Admin"}) {
			t.Error("passesRecv on a node without an edge = true, want false")
		}
	})

	// Each negative is undecided for its own reason: the field writes, read
	// program-wide by name, or (for the parameter) the missing producer.
	t.Run("field writes", func(t *testing.T) {
		for field, want := range map[string]bool{"Public": true, "Admin": true, "A": false, "C": false, "E": false, "I": true, "K": true, "L": true, "N1": false, "N2": true, "F1": true, "X3": true, "Y1": false,
			// Replaced wholesale with a positional literal or a call holding
			// a variable, or set to a wrapper of one: not fresh.
			"P5": false, "C5": false, "S5": false,
			"F5": true, "G5": true, "T5": true, "T6": true,
		} {
			if got := e.fieldWritesFresh(field); got != want {
				t.Errorf("fieldWritesFresh(%s) = %v, want %v", field, got, want)
			}
		}
	})

	cases := []struct {
		name, caller string
		frame        [2]string
		calls        [][2]string
		want         []bool
	}{
		{
			// The sibling field's route is left out; the Use's own field, a
			// mount handed it, and a variable (which may hold either field's
			// router) keep it.
			name:   "two fields made apart",
			caller: "fields",
			calls:  [][2]string{{"Use", "p.Admin"}, {"Get", "p.Public"}, {"Get", "p.Admin"}, {"Mount", "p.Public"}, {"Get", "admin"}},
			want:   []bool{true, false, true, true, true},
		},
		{
			name:   "a copy of the holder",
			caller: "copied",
			calls:  [][2]string{{"Use", "x.Admin"}, {"Get", "p.Public"}},
			want:   []bool{true, false},
		},
		{
			name:   "a holder bound to the receiver of the method registering",
			caller: "wroutes",
			frame:  [2]string{"viaRecv", "w"},
			calls:  [][2]string{{"Use", "w.W2"}, {"Get", "w.W1"}},
			want:   []bool{true, false},
		},
		{
			// The value is replaced wholesale, but with fresh routers, by key
			// or by position.
			name:   "a holder replaced with fresh fields",
			caller: "wholeFresh",
			calls:  [][2]string{{"Use", "w.F6"}, {"Get", "w.F5"}},
			want:   []bool{true, false},
		},
		{
			name:   "a holder replaced with fresh positional fields",
			caller: "wholePosFresh",
			calls:  [][2]string{{"Use", "w.G6"}, {"Get", "w.G5"}},
			want:   []bool{true, false},
		},
		{
			// A wrapper around a router it makes, beside a basic value.
			name:   "fields holding wrappers of fresh routers",
			caller: "freshWrapped",
			calls:  [][2]string{{"Use", "w.T6"}, {"Get", "w.T5"}},
			want:   []bool{true, false},
		},
		{
			name:   "a holder literal handed straight to a parameter",
			caller: "zroutes",
			frame:  [2]string{"viaArg", ""},
			calls:  [][2]string{{"Use", "z.Z2"}, {"Get", "z.Z1"}},
			want:   []bool{true, false},
		},
		// Negatives: one router may sit in both fields.
		{
			name:   "both fields set from one variable",
			caller: "sharedLit",
			calls:  [][2]string{{"Use", "s.B"}, {"Get", "s.A"}},
			want:   []bool{true, true},
		},
		{
			name:   "one field set to the other elsewhere",
			caller: "written",
			calls:  [][2]string{{"Use", "t.D"}, {"Get", "t.C"}},
			want:   []bool{true, true},
		},
		{
			name:   "fields set by a function returning a package-level router",
			caller: "global",
			calls:  [][2]string{{"Use", "g.F"}, {"Get", "g.E"}},
			want:   []bool{true, true},
		},
		{
			// Every write is fresh, but K and L are promoted from the
			// embedded U: the literal keys U, so the fields are not read
			// off it, and what an embedded value holds is not followed.
			name:   "fields promoted from an embedded struct",
			caller: "embedded",
			calls:  [][2]string{{"Use", "v.L"}, {"Get", "v.K"}},
			want:   []bool{true, true},
		},
		{
			// Nothing binds the parameter to the value that made it.
			name:   "a holder from an unbound parameter",
			caller: "param",
			calls:  [][2]string{{"Use", "h.J"}, {"Get", "h.I"}},
			want:   []bool{true, true},
		},
		{
			// The literal is never assigned, but its call element is recorded
			// as a store to the field, so the field's writes show it.
			name:   "a holder literal handed in with a field not fresh",
			caller: "yroutes",
			frame:  [2]string{"viaSharedArg", ""},
			calls:  [][2]string{{"Use", "y.Y2"}, {"Get", "y.Y1"}},
			want:   []bool{true, true},
		},
		{
			// No write records a variable element of a literal never
			// assigned: only the literal itself shows it.
			name:   "a holder literal handed in with a field set from a variable",
			caller: "xroutes",
			frame:  [2]string{"viaVarArg", ""},
			calls:  [][2]string{{"Use", "x.X4"}, {"Get", "x.X3"}},
			want:   []bool{true, true},
		},
		{
			// The producer of a field is not followed.
			name:   "a holder handed in from a field",
			caller: "froutes",
			frame:  [2]string{"viaField", ""},
			calls:  [][2]string{{"Use", "f.F2"}, {"Get", "f.F1"}},
			want:   []bool{true, true},
		},
		{
			name:   "a positional literal",
			caller: "positional",
			calls:  [][2]string{{"Use", "q.Q2"}, {"Get", "q.Q1"}},
			want:   []bool{true, true},
		},
		{
			name:   "a holder replaced by a positional literal of one router",
			caller: "wholePos",
			calls:  [][2]string{{"Use", "w.P6"}, {"Get", "w.P5"}},
			want:   []bool{true, true},
		},
		{
			name:   "a holder replaced by a call's value",
			caller: "wholeCall",
			calls:  [][2]string{{"Use", "w.C6"}, {"Get", "w.C5"}},
			want:   []bool{true, true},
		},
		{
			// Two wrappers are two values forwarding to one router.
			name:   "fields holding wrappers of one router",
			caller: "wrapped",
			calls:  [][2]string{{"Use", "w.S6"}, {"Get", "w.S5"}},
			want:   []bool{true, true},
		},
		{
			name:   "an anonymous struct",
			caller: "anonymous",
			calls:  [][2]string{{"Use", "a.X2"}, {"Get", "a.X1"}},
			want:   []bool{true, true},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := reached(tc.caller, tc.frame, tc.calls...); !slices.Equal(got, tc.want) {
				t.Errorf("reached %v, want %v", got, tc.want)
			}
		})
	}
}

const freshValueSrc = `package main

type R interface{ Get(p string) }

type mux struct{}

func (*mux) Get(p string) {}

type Cfg struct {
	Name string
	Tags []string
}

type Srv struct{ r R }

func (s *Srv) Router() R { return s.r }

func NewWith(name string) R { return &mux{} }
func NewCfg(c Cfg) R        { return &mux{} }
func NewPtr(c *Cfg) R       { return &mux{} }
func NewLocal() R {
	m := &mux{}
	return m
}
func NewOrNil(ok int) R {
	if ok == 0 {
		return nil
	}
	return &mux{}
}
func NewTwice(ok int) R {
	var m R
	if ok == 0 {
		m = &mux{}
	} else {
		m = &mux{}
	}
	return m
}
func OnlyNil() R          { return nil }
func Same(r R) R          { return r }
func Wrap() R             { return Same(nil) }
func Deep1() R            { return Deep2() }
func Deep2() R            { return Deep3() }
func Deep3() R            { return Deep4() }
func Deep4() R            { return &mux{} }
func name() string        { return "" }
func NewNamed() (m R) {
	m = &mux{}
	return
}

var shared R = &mux{}

func NewMixed(ok int) (m R) {
	m = shared
	if ok == 0 {
		return &mux{}
	}
	return
}

type Wrapped struct {
	R
	Name string
}

func fresh(r R, f func() R, s *Srv, c *Cfg, label string) {
	lit := &mux{}
	withLit := NewWith("x")
	withCfg := NewCfg(Cfg{Name: "a", Tags: []string{"t"}})
	withPtr := NewPtr(&Cfg{Name: "a"})
	local := NewLocal()
	orNil := NewOrNil(1)
	twice := NewTwice(1)
	onlyNil := OnlyNil()
	same := Same(r)
	wrap := Wrap()
	deep := Deep1()
	value := f()
	method := s.Router()
	cfgVar := NewCfg(Cfg{Name: name()})
	ptrVar := NewPtr(c)
	funcLit := func() R { return &mux{} }()
	named := NewNamed()
	mixed := NewMixed(1)
	wrapVar := &Wrapped{R: r}
	wrapFresh := &Wrapped{R: &mux{}, Name: label}
	wrapNil := Wrapped{nil, "x"}
	wrapCall := &Wrapped{R: NewWith("x")}
	wrapDeep := &Wrapped{R: Deep2()}
	_, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _, _ = lit, withLit, withCfg, withPtr, local, orNil, twice, onlyNil, same, wrap, deep, value, method, cfgVar, ptrVar, funcLit, named
	_, _, _, _, _, _ = mixed, wrapVar, wrapFresh, wrapNil, wrapCall, wrapDeep
}
`

// TestFreshValue covers what freshValue takes to make a value no other place
// holds: a literal, or a call that can only return one — no variable handed in
// (inertArg), no method or function value, every return of a program function
// fresh in turn, within freshValueDepth.
func TestFreshValue(t *testing.T) {
	md := typedMeta(t, freshValueSrc)
	e := NewExtractor(NewMockTrackerTree(md, metadata.TrackerLimits{}), &APISpecConfig{})
	fn := md.FunctionInPackage("main", "fresh")
	if fn == nil {
		t.Fatal("no fresh function")
	}
	for v, want := range map[string]bool{
		"lit": true, "withLit": true, "withCfg": true, "withPtr": true, "local": true, "orNil": true,
		// A literal holding only fresh, literal, nil or basic values.
		"wrapFresh": true, "wrapNil": true, "wrapCall": true,
		// A literal holding a variable that may be a router, or a call past
		// the depth bound; a function whose bare return of its named result
		// may hand back a router it did not make, beside a fresh one.
		"wrapVar": false, "wrapDeep": false, "mixed": false,
		// A local written twice, a function returning only nil or a value
		// handed in (directly or through a call handed nil), a chain of calls
		// past the depth bound, a function value, a method, and a call handed
		// a non-literal argument; a function literal called in place, and a
		// bare return of a named result, which is not read.
		"funcLit": false, "named": false,
		"twice": false, "onlyNil": false, "same": false, "wrap": false, "deep": false,
		"value": false, "method": false, "cfgVar": false, "ptrVar": false,
	} {
		assigns := fn.AssignmentMap[v]
		if len(assigns) != 1 {
			t.Fatalf("%s: %d assignments, want 1", v, len(assigns))
		}
		if got := e.freshValue(&assigns[0].Value, 0); got != want {
			t.Errorf("freshValue(%s) = %v, want %v", v, got, want)
		}
	}
}
