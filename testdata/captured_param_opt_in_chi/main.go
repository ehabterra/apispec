// Package main passes a router on to functions that register routes in a
// literal on their router parameter (#1133). Only a function every use of which
// is a call, or a Route/Group callback, is placed by its parameter; one that is
// also used as a value runs on whatever router its holder passes it, which no
// call says.
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, q *http.Request) { w.WriteHeader(204) }

func apply(g chi.Router, f func(chi.Router)) { f(g) }

func withG(g chi.Router, f func(chi.Router)) { f(g) }

type Setup func(chi.Router)

// Callbacks of Route and Group, directly and through a conversion.
func cbRoute(g chi.Router) { g.Route("/in", func(q chi.Router) { g.Get("/cb", h) }) }
func cbGroup(g chi.Router) { g.Route("/in", func(q chi.Router) { g.Get("/grp", h) }) }
func cbConv(g chi.Router)  { g.Route("/in", func(q chi.Router) { g.Get("/conv", h) }) }

// called is only ever called, with its router.
func called(g chi.Router) { g.Route("/in", func(q chi.Router) { g.Get("/called", h) }) }

func viaInline(g chi.Router) { g.Route("/in", func(q chi.Router) { g.Get("/inline", h) }) }
func viaVar(g chi.Router)    { g.Route("/in", func(q chi.Router) { g.Get("/var", h) }) }
func viaField(g chi.Router)  { g.Route("/in", func(q chi.Router) { g.Get("/field", h) }) }
func viaLit(g chi.Router)    { g.Route("/in", func(q chi.Router) { g.Get("/lit", h) }) }

type App struct {
	g chi.Router
	f func(chi.Router)
}

func (a *App) Run() { a.f(a.g) }

// Route is this program's own helper: it shares a name with chi's method only.
func Route(g chi.Router, f func(chi.Router)) { f(g) }

// also hands g on, so a call of another method may be chained on it.
func also(g chi.Router, f func(chi.Router)) chi.Router { f(g); return g }

func helper(g chi.Router) {
	g.Route("/in", func(q chi.Router) { g.Get("/helper", h) })
}

func chained(g chi.Router) {
	g.Route("/in", func(q chi.Router) { g.Get("/chained", h) })
}

// outer is used as a value, so the router it hands inner is not known either.
func outer(g chi.Router) { inner(g) }

func inner(g chi.Router) {
	g.Route("/in", func(q chi.Router) { g.Get("/inner", h) })
}

func leaf(g chi.Router) {
	g.Route("/in", func(q chi.Router) { g.Get("/leaf", h) })
}

// Module's Install is called through the interface, which binds no parameter.
type Module interface{ Install(g chi.Router) }

type Users struct{}

func (Users) Install(g chi.Router) {
	g.Route("/in", func(q chi.Router) { g.Get("/iface", h) })
}

// Page is generic: the value use names Page[int], the declaration Page[T].
type Page[T any] struct{}

func (*Page[T]) Setup(g chi.Router) {
	g.Route("/in", func(q chi.Router) { g.Get("/generic", h) })
}

// Setup hands on a router read from a field, directly and through a copy.
func (a *App) Setup() {
	fromField(a.g)
	g := a.g
	fromCopy(g)
}

func fromField(g chi.Router) {
	g.Route("/in", func(q chi.Router) { g.Get("/fromfield", h) })
}

func fromCopy(g chi.Router) {
	g.Route("/in", func(q chi.Router) { g.Get("/fromcopy", h) })
}

// Method shares its name with Worker's only: no call through Worker runs it.
type Worker interface{ Method() }

type job struct{}

func (job) Method() {}

func (Users) Method(g chi.Router) {
	g.Route("/in", func(q chi.Router) { g.Get("/method", h) })
}

// forward hands on a only; that b is read from a field says nothing about it.
func forward(a, b chi.Router) {
	one(a)
	_ = b
}

func one(g chi.Router) {
	g.Route("/in", func(q chi.Router) { g.Get("/one", h) })
}

func main() {
	r := chi.NewRouter()
	r.Route("/c", cbRoute)
	r.Group(cbGroup)
	r.Route("/v", Setup(cbConv))
	sub := chi.NewRouter()
	r.Mount("/x", sub)
	called(sub)

	apply(r.Group(func(chi.Router) {}), viaInline)

	g := chi.NewRouter()
	r.Mount("/b", g)
	apply(g, viaVar)

	(&App{g: g, f: viaField}).Run()

	withG(g, func(x chi.Router) { apply(x, viaLit) })

	Route(g, helper)
	apply(g, outer)
	withG(g, func(x chi.Router) { leaf(x) })
	var m Module = Users{}
	m.Install(g)
	page := &Page[int]{}
	apply(g, page.Setup)
	(&App{g: g}).Setup()
	also(g, chained).Route("/z", func(q chi.Router) { q.Get("/z", h) })
	r.Route("/p", page.Setup)
	r.Route("/m", Users{}.Method)
	var w Worker = job{}
	w.Method()
	app := &App{g: g}
	r.Route("/f", func(q chi.Router) { forward(q, app.g) })

	r.Get("/top", h)
	_ = http.ListenAndServe("", r)
}
