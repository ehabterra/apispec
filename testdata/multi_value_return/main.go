// Fixture for issue #717: a router returned from a multi-value call lost its
// mount prefix, while the single-result form kept it:
//
//	d, _ := Direct()          // Direct() (*chi.Mux, error)
//	r.Mount("/direct", d)
//
// documented GET /d instead of GET /direct/d.
//
//	/direct/d   the result in slot 0 (`d, _ :=`)
//	/second/s   the result in slot 1 (`_, s :=`)
//	/kept/k     the error kept and checked (`k, err := ...; if err != nil`)
//	/declared/v a var declaration (`var v, verr = ...`)
//	/varsingle/sv a single-result var declaration (`var sv = ...`), which
//	            bound no producer either
//	/single/one the single-result form (control)
//	/direct/dx  a route the caller registers on the returned router
//	/a/ta       negative: a call returning two routers with only the first
//	/a/tax      mounted — the second's routes, from the producer (/tb) and
//	/tb /tbx    from the caller (/tbx), stay at the root, never under /a
//	/pb/pb      the second of two routers mounted one function deeper; the
//	/pa         first stays at the root, never under /pb
//	/built/ba   slot 0 holds a call (`return buildA(), buildB()`): only that
//	/bb         call's routes are the mounted router's; the sibling's stay at
//	            the root, never under /built
//	/mixed/mc   slot 1 holds a call next to a local in slot 0; the local's
//	/mx         routes stay at the root, never under /mixed
//	/na /nb     a naked return names no value per slot: the producer's routes
//	            are not linked, so both stay at the root (missing prefix),
//	            never /naked/nb
//	/naked/nax  the caller's own registration on the variable still is
//	/unwrap/ux  a producer whose body makes no call has no statements to
//	            narrow; the caller's own registration on the variable is
//	            still the mounted router's
package main

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Item struct {
	ID string `json:"id"`
}

func h(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(Item{ID: "1"}) }

func Direct() (*chi.Mux, error) {
	m := chi.NewRouter()
	m.Get("/d", h)
	return m, nil
}

func Second() (error, *chi.Mux) {
	m := chi.NewRouter()
	m.Get("/s", h)
	return nil, m
}

func Kept(fail bool) (*chi.Mux, error) {
	m := chi.NewRouter()
	m.Get("/k", h)
	if fail {
		return nil, errors.New("fail")
	}
	return m, nil
}

func Declared() (*chi.Mux, error) {
	m := chi.NewRouter()
	m.Get("/v", h)
	return m, nil
}

func SingleVar() *chi.Mux {
	m := chi.NewRouter()
	m.Get("/sv", h)
	return m
}

func Single() *chi.Mux {
	m := chi.NewRouter()
	m.Get("/one", h)
	return m
}

func Two() (a, b *chi.Mux) {
	a = chi.NewRouter()
	a.Get("/ta", h)
	b = chi.NewRouter()
	b.Get("/tb", h)
	return a, b
}

func Pair() (*chi.Mux, *chi.Mux) {
	x := chi.NewRouter()
	x.Get("/pa", h)
	y := chi.NewRouter()
	y.Get("/pb", h)
	return x, y
}

func buildA() *chi.Mux {
	m := chi.NewRouter()
	m.Get("/ba", h)
	return m
}

func buildB() *chi.Mux {
	m := chi.NewRouter()
	m.Get("/bb", h)
	return m
}

func buildC() *chi.Mux {
	m := chi.NewRouter()
	m.Get("/mc", h)
	return m
}

func Built() (*chi.Mux, *chi.Mux) { return buildA(), buildB() }

func Mixed() (*chi.Mux, *chi.Mux) {
	x := chi.NewRouter()
	x.Get("/mx", h)
	return x, buildC()
}

func Naked() (a, b *chi.Mux) {
	a = chi.NewRouter()
	a.Get("/na", h)
	b = chi.NewRouter()
	b.Get("/nb", h)
	return
}

type Server struct{ Router *chi.Mux }

// Unwrap's body makes no call: the producer has no statements in the tree.
func Unwrap(s *Server) (*chi.Mux, error) { return s.Router, nil }

// mountAt mounts one function deeper than the value is produced.
func mountAt(r chi.Router, p string, sub chi.Router) { r.Mount(p, sub) }

func main() {
	r := chi.NewRouter()

	d, _ := Direct()
	d.Get("/dx", h)
	r.Mount("/direct", d)

	_, s := Second()
	r.Mount("/second", s)

	k, err := Kept(false)
	if err != nil {
		panic(err)
	}
	r.Mount("/kept", k)

	var v, verr = Declared()
	if verr != nil {
		panic(verr)
	}
	r.Mount("/declared", v)

	var sv = SingleVar()
	r.Mount("/varsingle", sv)

	one := Single()
	r.Mount("/single", one)

	ta, tb := Two()
	ta.Get("/tax", h)
	tb.Get("/tbx", h)
	r.Mount("/a", ta)

	pa, pb := Pair()
	_ = pa
	mountAt(r, "/pb", pb)

	ba, _ := Built()
	r.Mount("/built", ba)

	_, mc := Mixed()
	r.Mount("/mixed", mc)

	na, _ := Naked()
	na.Get("/nax", h)
	r.Mount("/naked", na)

	srv := &Server{Router: chi.NewRouter()}
	u, _ := Unwrap(srv)
	u.Get("/ux", h)
	r.Mount("/unwrap", u)

	_ = http.ListenAndServe(":8080", r)
}
