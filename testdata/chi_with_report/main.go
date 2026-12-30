// Package main holds chi routers made by With. A With called directly in front
// of a registration guards that route; a router it returns that is kept in a
// variable or passed on is not read, so its routes are documented without the
// middleware, and the run says so (#1169). Lines marked "// reported" are the
// With calls named in that report; every other With here stays out of it.
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }

func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

// skipped reads a credential, and a mapping says it is no security.
func skipped(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen", r.Header.Get("Authorization"))
		next.ServeHTTP(w, r)
	})
}

// anyone marks what it guards as public, by a mapping.
func anyone(next http.Handler) http.Handler { return next }

func reg(x chi.Router) { x.Get("/arg", h) }

func sub() chi.Router {
	s := chi.NewRouter()
	s.Get("/in", h)
	return s
}

func reassign(r chi.Router) {
	r = r.With(guard) // reported
	r.Get("/reassign", h)
}

func guarded(r chi.Router) chi.Router { return r.With(guard) } // reported

// The next helpers are not called by name where the router is handed to them.
type module interface{ Register(chi.Router) }

type users struct{}

func (users) Register(x chi.Router) { x.Get("/iface", h) }

type module2 interface{ Two(a, b chi.Router) }

func (users) Two(a, b chi.Router) { two(a, b) }

func viaValue(x chi.Router) { x.Get("/value", h) }

func two(pub, priv chi.Router) {
	pub.Get("/pub", h)
	priv.Get("/priv", h)
}

func idle(x chi.Router) { _ = x.Routes() }

// handed gives a guarded router to calls that do not name the function.
func handed(r chi.Router) {
	a := r.With(guard) // reported
	var m module = users{}
	m.Register(a)
	b := r.With(guard) // no report: viaValue's routes are left out
	f := viaValue
	f(b)
	c := r.With(guard) // reported
	func(x chi.Router) { x.Get("/spot", h) }(c)
	d := r.With(guard).(*chi.Mux) // reported
	d.Get("/asserted", h)
}

// quiet has routes of an open router next to a router whose own routes are all
// guarded by Use, so none of its With calls is to blame for an open route.
func quiet(open, used chi.Router) {
	g := used.With(guard)
	g.Get("/first", h)
	g = open.With(logger)
	g.Get("/second", h)
	{
		k := used.With(guard)
		k.Get("/third", h)
	}
	{
		k := open.With(logger)
		k.Get("/fourth", h)
	}
	p := used.With(guard)
	two(open, p)
	var m module2 = users{}
	m.Two(open, p)
	two(open, used.With(guard))

	s := open.With(skipped)
	s.Get("/skipped", h)
	// Declared public, which a With in front of the route would not change.
	open.Group(func(o chi.Router) {
		o.Use(anyone)
		v := o.With(guard)
		v.Get("/public", h)
	})
	// The path cannot be read, so the document has no such route.
	u := open.With(guard)
	u.Get(os.Getenv("ROUTE"), h)

	// Nothing is registered on this one.
	n := open.With(guard)
	idle(n)
	f := idle
	f(n)
}

// copied is guarded by a mapping on the name of the variable.
func copied(r chi.Router) {
	src := logger
	mapped := src
	a := r.With(mapped) // reported
	a.Get("/copied", h)
}

func main() {
	r := chi.NewRouter()

	// Reported: the router is held, passed on, or has a callback or mount below.
	a := r.With(guard) // reported
	a.Get("/var", h)
	var b = r.With(guard) // reported
	b.Get("/decl", h)
	reg(r.With(guard))                              // reported
	r.With(guard).Route("/rt", func(s chi.Router) { // reported
		s.Get("/in", h)
	})
	r.With(guard).Group(func(s chi.Router) { // reported
		s.Get("/grp", h)
	})
	r.With(guard).Mount("/m", sub()) // reported
	reassign(r)
	d := r.With(logger, guard) // reported
	d.Get("/two", h)

	// Not reported: the route carries the middleware, or there is none to carry.
	r.With(guard).Get("/direct", h)
	r.With(guard).With(logger).Get("/chain", h)
	l := r.With(logger)
	l.Get("/logged", h)
	r.Group(func(s chi.Router) {
		s.Use(guard)
		u := s.With(guard)
		u.Get("/covered", h)
	})
	r.Group(func(s chi.Router) {
		s.With(guard).Get("/inside", h)
	})
	r.Route("/used", func(s chi.Router) {
		s.Use(guard)
		s.Get("/plain", h)
	})
	// A router returned from a function is read where the route is below it.
	guarded(r).Get("/returned", h)

	r.Route("/handed", handed)
	copied(r)
	usedAPI := chi.NewRouter()
	usedAPI.Use(guard)
	quiet(r, usedAPI)
	r.Mount("/quiet", usedAPI)

	_ = http.ListenAndServe(":8080", r)
}
