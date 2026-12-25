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

package metadata

import (
	"go/ast"
	"go/types"
	"sort"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/internal/typemodel"
)

func metadataFor(t *testing.T, src string) *Metadata {
	t.Helper()
	file, info, fset := sweepTypeCheck(t, src)
	return GenerateMetadata(
		map[string]map[string]*ast.File{"p": {"sweep.go": file}},
		map[*ast.File]*types.Info{file: info},
		map[string]string{"sweep.go": "p"},
		fset,
	)
}

// An assignment with no call on its right-hand side is not handed to the next
// call the walk meets. `c := &Ctx{}` followed by `c.Do()` recorded c.Do as the
// producer of c (issue #550).
func TestPendingAssignmentDoesNotLeakToNextCall(t *testing.T) {
	meta := metadataFor(t, `package p

type Ctx struct{}

func (c *Ctx) Do() {}

func handler() {
	c := &Ctx{}
	c.Do()
}

func main() { handler() }
`)
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if meta.StringPool.GetString(e.Callee.Name) == "Do" && e.CalleeRecvVarName != "" {
			t.Errorf("c.Do() recorded as the producer of %q", e.CalleeRecvVarName)
		}
	}
}

// A variable assigned inside a function with no call behind it has no
// producer. It used to be linked to the INVOCATION of the function it is
// written in — for a handler closure, the route registration — which made the
// registration's whole subtree the variable's value (issue #550).
func TestAssignmentWithoutProducingCallHasNoRelation(t *testing.T) {
	meta := metadataFor(t, `package p

type Req struct{ Path string }

func save(string) {}

func register(r *Req) {
	name := r.Path
	save(name)
}

func main() { register(&Req{}) }
`)
	for key, rel := range meta.BuildAssignmentRelationships() {
		if key.Name != "name" {
			continue
		}
		t.Errorf("name is linked to %q, but no call produced it",
			meta.StringPool.GetString(rel.Edge.Callee.Name))
	}
}

// The case the fallback exists for keeps working: an assignment in the
// CALLER's own scope, recorded on the edge that produced it — `main`'s
// `g := newGroup()`, every variable of a tuple included.
func TestCallerScopeAssignmentKeepsItsProducer(t *testing.T) {
	meta := metadataFor(t, `package p

type Group struct{}

func newGroup() (*Group, error) { return &Group{}, nil }

func main() {
	g, err := newGroup()
	_, _ = g, err
}
`)
	linked := map[string]string{}
	for key, rel := range meta.BuildAssignmentRelationships() {
		linked[key.Name] = meta.StringPool.GetString(rel.Edge.Callee.Name)
	}
	for _, v := range []string{"g", "err"} {
		if linked[v] != "newGroup" {
			t.Errorf("%s linked to %q, want its producing newGroup() call; have %v", v, linked[v], linked)
		}
	}
}

// In a parallel assignment each call produces its own name only (issue #631).
// Every name used to be recorded on the first call, the last one as its
// result's variable, and the walk cleared the pending statement at the first
// call, so `b` was produced by f() and g() produced nothing. A call nested in
// an earlier right-hand side (x() inside f's arguments) must not end the
// statement for the calls after it.
func TestParallelAssignmentLinksEachNameToItsOwnCall(t *testing.T) {
	meta := metadataFor(t, `package p

type R struct{}

func x() int     { return 0 }
func f(int) *R   { return &R{} }
func g() *R      { return &R{} }
func h() *R      { return &R{} }
func y() int     { return 0 }
func k(int) *R   { return &R{} }
func m() *R      { return &R{} }
func use(...*R)  {}

func main() {
	a, b, c := f(x()), g(), (h())
	use(a, b, c)
	// A nested assignment inside an earlier right-hand side must not take
	// the place of the outer one: m() still produces e.
	d, e := k(func() int { n := y(); return n }()), m()
	use(d, e)
}
`)
	linked := map[string]string{}
	for key, rel := range meta.BuildAssignmentRelationships() {
		linked[key.Name] = meta.StringPool.GetString(rel.Edge.Callee.Name)
	}
	for v, want := range map[string]string{"a": "f", "b": "g", "c": "h", "d": "k", "e": "m"} {
		if linked[v] != want {
			t.Errorf("%s linked to %q, want %s(); have %v", v, linked[v], want, linked)
		}
	}
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		name := meta.StringPool.GetString(e.Callee.Name)
		want := map[string]string{"f": "a", "g": "b", "h": "c", "k": "d", "m": "e", "y": "n"}[name]
		if got := e.CalleeRecvVarName; got != want {
			t.Errorf("%s() recorded its result as %q, want %q", name, got, want)
		}
	}
}

// Two calls of one function in a parallel assignment are two producers, told
// apart by their call sites (issue #711). `c1, c2 := New(), New()` linked both
// names to one New() edge, so a router mounted under either prefix carried the
// routes registered on both.
func TestParallelAssignmentOfOneCalleeLinksEachNameToItsOwnCall(t *testing.T) {
	meta := metadataFor(t, `package p

type R struct{}

func New() *R   { return &R{} }
func use(...*R) {}

func main() {
	c1, c2 := New(), New()
	use(c1, c2)
}
`)
	var calls []*CallGraphEdge
	for i := range meta.CallGraph {
		if e := &meta.CallGraph[i]; meta.StringPool.GetString(e.Callee.Name) == "New" {
			calls = append(calls, e)
		}
	}
	if len(calls) != 2 {
		t.Fatalf("got %d New() edges, want 2", len(calls))
	}
	sort.Slice(calls, func(i, j int) bool { return calls[i].Position < calls[j].Position })
	if calls[0].Position == calls[1].Position {
		t.Fatalf("both New() edges sit at position %d: the call sites are indistinguishable", calls[0].Position)
	}
	for i, want := range []string{"c1", "c2"} {
		if got := calls[i].CalleeRecvVarName; got != want {
			t.Errorf("New() #%d recorded its result as %q, want %q", i+1, got, want)
		}
	}

	linked := map[string]*CallGraphEdge{}
	for key, rel := range meta.BuildAssignmentRelationships() {
		linked[key.Name] = rel.Edge
	}
	for i, name := range []string{"c1", "c2"} {
		if linked[name] != calls[i] {
			t.Errorf("%s is not linked to New() #%d (position %d)", name, i+1, calls[i].Position)
		}
	}
}

// fieldProducers returns, for every relation whose key names a struct field,
// the callee of the edge that produces it.
func fieldProducers(meta *Metadata) map[string]string {
	out := map[string]string{}
	for key, rel := range meta.BuildAssignmentRelationships() {
		out[key.Name] = meta.StringPool.GetString(rel.Edge.Callee.Name)
	}
	return out
}

// A router stored in a struct field keeps its producer when the value stored
// IS a parameter the invoking call binds: the functional-options closure and
// the plain setter. #550 dropped every callee-body assignment without a call on
// its right-hand side, and with them these two, so a router mounted from the
// field lost its prefix on every route it registered — found and documented at
// the root, which no count of routes notices.
func TestFieldStoreOfBoundParameterKeepsProducer(t *testing.T) {
	got := fieldProducers(metadataFor(t, `package p

type Router interface{ Get() }
type mux struct{}

func (*mux) Get() {}

type App struct{ opt, set Router }

func NewApp(options ...func(*App)) *App {
	app := &App{}
	for _, option := range options {
		option(app)
	}
	return app
}

func WithOpt(r Router) func(*App) { return func(app *App) { app.opt = r } }

func (a *App) SetSet(r Router) { a.set = r }

func API() Router { return &mux{} }

func main() {
	app := NewApp(WithOpt(API()))
	app.SetSet(API())
}
`))
	for field, want := range map[string]string{"p.App.opt": "WithOpt", "p.App.set": "SetSet"} {
		if got[field] != want {
			t.Errorf("%s produced by %q, want the %s call that bound its argument; have %v", field, got[field], want, got)
		}
	}
}

// The parameter rule links only the parameter ITSELF, bound by the call that
// is the edge. Each negative here is a shape #550 exists to keep unlinked.
func TestFieldStoreOfParameterStaysHonest(t *testing.T) {
	cases := map[string]string{
		// A value DERIVED from a parameter is not the argument.
		"derived": `package p

type Req struct{ Path string }
type Store struct{ path string }

func (s *Store) Keep(r *Req) { s.path = r.Path }

func main() { (&Store{}).Keep(&Req{}) }
`,
		// A closure parameter shadowing the outer one: the stored r is the
		// closure's *Req, not the Router the registration was given.
		"shadowed": `package p

type Router interface{ Handle(func(*Req)) }
type Req struct{}
type Store struct{ last *Req }

var s Store

func Register(r Router) {
	r.Handle(func(r *Req) { s.last = r })
}

func main() { Register(nil) }
`,
		// A name the edge does not bind is not an argument of that call.
		"unbound": `package p

type Store struct{ n int }

var global = 3

func (s *Store) Reset(x int) { n := global; s.n = n }

func main() { (&Store{}).Reset(1) }
`,
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			for field, producer := range fieldProducers(metadataFor(t, src)) {
				if strings.Contains(field, "Store.") {
					t.Errorf("%s linked to %q, but the stored value is not an argument that call bound", field, producer)
				}
			}
		})
	}
}

// A signature records a parameter's type as declared (`Router`); an
// identifier's is package-qualified. The comparison has to see those as the
// same type, or the rule never fires on a real project — which is how the
// first version of this fix passed a single-package test and still left every
// cross-package mount without its prefix.
func TestSameDeclaredType(t *testing.T) {
	ref := typemodel.Parse
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"Router", "github.com/go-chi/chi/v5.Router", true},
		{"*App", "*example.com/app.App", true},
		{"Router", "Router", true},
		{"example.com/a.Router", "example.com/b.Router", false},
		{"*Req", "Router", false},
		{"Router", "*github.com/go-chi/chi/v5.Router", false},
		{"[]Router", "[]github.com/go-chi/chi/v5.Router", true},
		{"map[string]Router", "map[int]Router", false},
	} {
		if got := sameDeclaredType(ref(tc.a), ref(tc.b)); got != tc.want {
			t.Errorf("sameDeclaredType(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

// A struct literal's keyed call element is the same fact as an explicit store
// into that field, and has to be recorded under the same key: the tracker
// looks a mounted field up by the name, field type and receiver type an
// explicit `x.f = …` renders, so a literal store rendered any other way would
// miss that lookup silently (issue #565).
func TestLiteralFieldStoreMatchesExplicitStore(t *testing.T) {
	meta := metadataFor(t, `package p

type Router interface{ Get() }
type App struct{ lit, set Router }
type Val struct{ lit, set Router }

func API() Router { return nil }

func NewApp() *App {
	app := &App{lit: API()}
	app.set = API()
	return app
}

func NewVal() Val {
	v := Val{lit: API()}
	v.set = API()
	return v
}

func main() { NewApp(); NewVal() }
`)
	stores := map[string]*Assignment{}
	for i := range meta.CallGraph {
		for k, a := range meta.CallGraph[i].AssignmentMap {
			stores[k] = &a[len(a)-1]
		}
	}
	for _, pair := range [][2]string{{"p.App.lit", "p.App.set"}, {"Val.lit", "Val.set"}} {
		lit, set := stores[pair[0]], stores[pair[1]]
		if lit == nil || set == nil {
			t.Errorf("%s / %s not recorded; have %v", pair[0], pair[1], mapKeys(stores))
			continue
		}
		if got, want := lit.Lhs.X.GetType(), set.Lhs.X.GetType(); got != want {
			t.Errorf("%s: literal store's receiver type %q, explicit store's %q — the lookup keys on it", pair[0], got, want)
		}
		if got, want := meta.StringPool.GetString(lit.ConcreteType), meta.StringPool.GetString(set.ConcreteType); got != want {
			t.Errorf("%s: literal store's field type %q, explicit store's %q", pair[0], got, want)
		}
		if lit.Value.GetKind() != KindCall {
			t.Errorf("%s: literal store's value kind %q, want the call", pair[0], lit.Value.GetKind())
		}
	}
}

func mapKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// Each literal shape links its field to the call that built the value: a
// pointer literal assigned or returned, a value literal, and one built in main,
// whose own assignments are recorded on a different path from a callee's.
func TestLiteralFieldStoreKeepsProducer(t *testing.T) {
	got := fieldProducers(metadataFor(t, `package p

type Router interface{ Get() }
type A struct{ r Router }
type B struct{ r Router }
type C struct{ r Router }
type D struct{ r Router }

func MakeA() Router { return nil }
func MakeB() Router { return nil }
func MakeC() Router { return nil }
func MakeD() Router { return nil }

func NewA() *A { a := &A{r: MakeA()}; return a }
func NewB() *B { return &B{r: MakeB()} }
func NewC() C  { return C{r: MakeC()} }

func main() {
	NewA()
	NewB()
	NewC()
	d := &D{r: MakeD()}
	_ = d
}
`))
	// A value (non-pointer) receiver renders without its package — `C.r`, not
	// `p.C.r` — exactly as an explicit store on a value does; parity is what
	// matters, and TestLiteralFieldStoreMatchesExplicitStore holds it.
	for field, want := range map[string]string{"p.A.r": "MakeA", "p.B.r": "MakeB", "C.r": "MakeC", "p.D.r": "MakeD"} {
		if got[field] != want {
			t.Errorf("%s produced by %q, want %s; have %v", field, got[field], want, got)
		}
	}
}

// Only a keyed call element of a STRUCT literal is a field store worth a
// producer. The others are left out, and `&T{…}` — which the walk meets twice,
// as the unary expression and as its operand — is recorded once.
func TestLiteralFieldStoreScope(t *testing.T) {
	meta := metadataFor(t, `package p

type Router interface{ Get() }
type T struct {
	r    Router
	name string
}
type Pair struct{ a, b Router }

func API() Router { return nil }

func Build() {
	_ = &T{r: API(), name: "x"}           // name is a literal, not a call
	_ = Pair{API(), API()}                // positional: no field key
	_ = map[string]Router{"k": API()}     // a map, not a struct
	_ = []Router{API()}                   // a slice
}

func main() { Build() }
`)
	fn := meta.FunctionInPackage("p", "Build")
	if fn == nil {
		t.Fatal("Build not recorded")
	}
	var keys []string
	for k, as := range fn.AssignmentMap {
		if strings.Contains(k, ".") {
			keys = append(keys, k)
			if len(as) != 1 {
				t.Errorf("%s recorded %d times, want once", k, len(as))
			}
		}
	}
	if len(keys) != 1 || keys[0] != "p.T.r" {
		t.Errorf("field stores = %v, want only p.T.r", keys)
	}
}

// A method records its literal field stores in its own assignment map, beside
// the explicit ones, as a function does: consumers resolving a variable inside
// a method body read that map.
func TestLiteralFieldStoreInMethod(t *testing.T) {
	meta := metadataFor(t, `package p

type Router interface{ Get() }
type App struct{ r Router }
type Server struct{}

func API() Router { return nil }

func (s *Server) Build() *App { return &App{r: API()} }

func main() { (&Server{}).Build() }
`)
	var found bool
	for _, file := range meta.Packages["p"].Files {
		for _, typ := range file.Types {
			for _, m := range typ.Methods {
				if meta.StringPool.GetString(m.Name) == "Build" && len(m.AssignmentMap["p.App.r"]) == 1 {
					found = true
				}
			}
		}
	}
	if !found {
		t.Error("Server.Build's literal store p.App.r not recorded in its assignment map")
	}
}

// A type conversion is not the call that produced a value: the store belongs
// to the call it converts, in a literal element and in an explicit store alike.
// Both had no producer — the conversion is not a call the graph records, and
// it consumed the pending assignment before the call inside it was reached.
func TestConversionWrappedStoreKeepsProducer(t *testing.T) {
	got := fieldProducers(metadataFor(t, `package p

type Router interface{ Get() }
type mux struct{}

func (*mux) Get() {}

type App struct{ lit, set Router }

func NewMux() *mux { return &mux{} }

func NewApp() *App {
	app := &App{lit: Router(NewMux())}
	app.set = Router((NewMux()))
	return app
}

func main() { NewApp() }
`))
	for field, want := range map[string]string{"p.App.lit": "NewMux", "p.App.set": "NewMux"} {
		if got[field] != want {
			t.Errorf("%s produced by %q, want the converted %s call; have %v", field, got[field], want, got)
		}
	}
}

// Looking through a conversion must not reopen the #550 leak: a conversion of
// a non-call leaves the assignment pending, and the next call the walk meets —
// not a right-hand side — still must not claim it.
func TestConversionDoesNotLeakPendingAssignment(t *testing.T) {
	meta := metadataFor(t, `package p

type ID int
type Ctx struct{}

func (c *Ctx) Do() {}

func handler(n int) {
	id := ID(n)
	c := &Ctx{}
	c.Do()
	_ = id
}

func main() { handler(1) }
`)
	for i := range meta.CallGraph {
		e := &meta.CallGraph[i]
		if meta.StringPool.GetString(e.Callee.Name) == "Do" && e.CalleeRecvVarName != "" {
			t.Errorf("c.Do() recorded as the producer of %q", e.CalleeRecvVarName)
		}
	}
}

// A caller-scope variable is produced by the call it is assigned from, even
// when the callee builds its result in a local of the same name. Matching the
// caller's `same` by name against the factory's own `same := newRouter()`
// made that inner call the producer, so a router mounted from the variable had
// no routes beneath it and lost its prefix (issue #628). The factory's local
// keeps its own producer under its own scope.
func TestCallerScopeAssignmentIgnoresCalleeLocalOfSameName(t *testing.T) {
	meta := metadataFor(t, `package p

type Router struct{}

func newRouter() *Router { return &Router{} }

func (r *Router) Get(string) {}

func Same() *Router {
	same := newRouter()
	same.Get("/same")
	return same
}

func main() {
	same := Same()
	_ = same
}
`)
	type link struct{ caller, callee string }
	linked := map[string]link{}
	for key, rel := range meta.BuildAssignmentRelationships() {
		if key.Name != "same" {
			continue
		}
		linked[key.Container] = link{
			caller: meta.StringPool.GetString(rel.Edge.Caller.Name),
			callee: meta.StringPool.GetString(rel.Edge.Callee.Name),
		}
	}
	if got, want := linked["main"], (link{"main", "Same"}); got != want {
		t.Errorf("main's same produced by %s -> %s, want %s -> %s; have %v",
			got.caller, got.callee, want.caller, want.callee, linked)
	}
	if got, want := linked["Same"], (link{"Same", "newRouter"}); got != want {
		t.Errorf("Same's same produced by %s -> %s, want %s -> %s; have %v",
			got.caller, got.callee, want.caller, want.callee, linked)
	}
}

// The callee-body lookup is what links a helper's own variables: `same :=
// Same()` in setup is recorded on main's call of setup, and its producer is the
// call in setup's body, not that invocation, and not the factory's inner
// `same := newRouter()` either (issue #628).
func TestCalleeScopeAssignmentLinksItsBodyCall(t *testing.T) {
	meta := metadataFor(t, `package p

type Router struct{}

func newRouter() *Router { return &Router{} }

func use(*Router) {}

func Same() *Router {
	same := newRouter()
	return same
}

func setup() {
	same := Same()
	use(same)
}

func main() { setup() }
`)
	linked := map[string]string{}
	for key, rel := range meta.BuildAssignmentRelationships() {
		if key.Name == "same" {
			linked[key.Container] = meta.StringPool.GetString(rel.Edge.Caller.Name) + " -> " +
				meta.StringPool.GetString(rel.Edge.Callee.Name)
		}
	}
	if got, want := linked["setup"], "setup -> Same"; got != want {
		t.Errorf("setup's same produced by %q, want %q; have %v", got, want, linked)
	}
	if got, want := linked["Same"], "Same -> newRouter"; got != want {
		t.Errorf("Same's same produced by %q, want %q; have %v", got, want, linked)
	}
}

// TestStoredParameterNamesTheParameter covers issue #1060: an assignment that
// stores a parameter is linked to the call that passed the value, and says which
// of the call's arguments the value is. A call's own result names none.
func TestStoredParameterNamesTheParameter(t *testing.T) {
	meta := metadataFor(t, `package main

type MW func()
type R struct{ mw MW }

func mk() MW { return func() {} }
func use(MW) {}
func setup(r *R, p MW) {
	mw := p
	use(mw)
	r.mw = p
	made := mk()
	use(made)
}

func main() { setup(&R{}, mk()) }
`)
	got := map[string]string{}
	for key, link := range meta.GetAssignmentRelationships() {
		got[key.Name] = meta.StringPool.GetString(link.Edge.Callee.Name) + ":" + link.StoredParam
	}
	for name, want := range map[string]string{"mw": "setup:p", "made": "mk:"} {
		if got[name] != want {
			t.Errorf("%s is linked to %q, want %q (all: %v)", name, got[name], want, got)
		}
	}
}
