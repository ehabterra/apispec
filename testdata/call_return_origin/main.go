// Fixture for issue #640: a router built by a constructor that returns a
// value which is not a variable — a composite literal or a call — passed on to
// a registering function, then mounted:
//
//	comp := New()        // New returns &Router{mux: chi.NewRouter()}
//	V1(comp)             // V1 registers /x on its parameter
//	root.Mount("/comp", comp)
//
// The parameter of V1 is bound to the value the caller passed by tracing the
// argument back to its origin. The trace followed comp into New's return and,
// finding no variable there, answered with the literal's TYPE name ("Router",
// in New) — a variable no scope declares, so V1's routes found no producer and
// were documented at the root, without the mount's prefix.
//
//	/comp/x           New returns &Router{...}: the issue's shape
//	/method/m         the same through a method constructor
//	/wrapped/y        Wrapped returns New(): a returned call (control)
//	/plain/p          Plain returns chi.NewRouter(): a returned call (control)
//	/namedcall/z      NamedCall returns a local assigned from New() (control)
//	/nameddirect/nd   Named's result registered on directly (control)
//
// Negative case:
//
//	/pick             Pick returns either of two routers; both are mounted,
//	                  under /pa and /pb, and the route belongs to neither
//	                  prefix rather than to the first return statement's
//
//	/mixed/mx         Mixed assigns a literal and then a call, so a call produced the
//	                  result: the trace still follows the callee (control)
//	/named/n          Named returns a local assigned a composite literal: no
//	                  call produced that local, so the origin is the caller's
//	                  variable, as for a returned literal (issue #712)
package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Router wraps chi; its constructors are the shapes under test.
type Router struct {
	mux *chi.Mux
}

func New() *Router { return &Router{mux: chi.NewRouter()} }

func Wrapped() *Router { return New() }

func Named() *Router { r := &Router{mux: chi.NewRouter()}; return r }

func NamedCall() *Router { r := New(); return r }

// Mixed assigns a literal and then a call, so a call produced the result.
func Mixed(alt bool) *Router {
	r := &Router{mux: chi.NewRouter()}
	if alt {
		r = New()
	}
	return r
}

func Plain() *chi.Mux { return chi.NewRouter() }

func Pick(a, b *Router, alt bool) *Router {
	if alt {
		return a
	}
	return b
}

// Factory builds routers from a method, the other branch of the trace.
type Factory struct{}

func (f *Factory) Make() *Router { return &Router{mux: chi.NewRouter()} }

func (r *Router) Get(p string, h http.HandlerFunc) { r.mux.Get(p, h) }

func (r *Router) Mount(p string, sub *Router) { r.mux.Mount(p, sub.mux) }

func (r *Router) MountMux(p string, sub *chi.Mux) { r.mux.Mount(p, sub) }

type Reply struct {
	Name string `json:"name"`
}

func h(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(Reply{}) }

func V1(r *Router)    { r.Get("/x", h) }
func V2(r *Router)    { r.Get("/y", h) }
func V3(r *Router)    { r.Get("/z", h) }
func V4(r *Router)    { r.Get("/n", h) }
func V5(r *Router)    { r.Get("/m", h) }
func VP(m *chi.Mux)   { m.Get("/p", h) }
func VPick(r *Router) { r.Get("/pick", h) }
func VM(r *Router)    { r.Get("/mx", h) }

func main() {
	root := New()

	comp := New()
	V1(comp)
	root.Mount("/comp", comp)

	f := &Factory{}
	made := f.Make()
	V5(made)
	root.Mount("/method", made)

	wr := Wrapped()
	V2(wr)
	root.Mount("/wrapped", wr)

	pl := Plain()
	VP(pl)
	root.MountMux("/plain", pl)

	nc := NamedCall()
	V3(nc)
	root.Mount("/namedcall", nc)

	nd := Named()
	nd.Get("/nd", h)
	root.Mount("/nameddirect", nd)

	named := Named()
	V4(named)
	root.Mount("/named", named)

	mx := Mixed(true)
	VM(mx)
	root.Mount("/mixed", mx)

	a := New()
	b := New()
	p := Pick(a, b, true)
	VPick(p)
	root.Mount("/pa", a)
	root.Mount("/pb", b)

	_ = http.ListenAndServe(":8080", root.mux)
}
