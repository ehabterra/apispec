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

	r.Get("/top", h)
	_ = http.ListenAndServe("", r)
}
