// Fixture for issue #760 on chi: a router a helper mounts at its prefix
// parameter and returns, called from several sites, with one site's result
// passed on to a function that registers on it.
//
//	/gt/c/own, /gt/d/own,    dirAt called from four sites; only the
//	/dt/c/own, /dt/d/own,      `gc := dirAt(gt, "/c")` result is passed to
//	/gt/c/regmore              reg, so its route sits under that site's
//	                           mount only
//	/ht/c/own, /ht/d/own,    hopAt's result reaches the registering function
//	/ht/c/hopmore              through two hops, reg2 -> regHop
//	/bt/c/own, /bt/d/own,    bothAt's results from two of its four sites are
//	/et/c/own, /et/d/own,      passed to regBoth: exactly those two document
//	/bt/c/bothmore,            its route
//	/et/d/bothmore
//	/it/c/own, /it/d/own,    inlAt's result passed to regInl inline
//	/it/c/inlmore
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }

func base() chi.Router { b := chi.NewRouter(); b.Get("/own", h); return b }

func dirAt(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

func reg(s chi.Router) { s.Get("/regmore", h) }

func hopAt(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

func reg2(s chi.Router) { regHop(s) }

func regHop(s chi.Router) { s.Get("/hopmore", h) }

func bothAt(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

func regBoth(s chi.Router) { s.Get("/bothmore", h) }

func inlAt(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

func regInl(s chi.Router) { s.Get("/inlmore", h) }

func main() {
	r := chi.NewRouter()

	gt := chi.NewRouter()
	gc := dirAt(gt, "/c")
	reg(gc)
	dirAt(gt, "/d")
	dt := chi.NewRouter()
	dirAt(dt, "/c")
	dirAt(dt, "/d")

	ht := chi.NewRouter()
	hc := hopAt(ht, "/c")
	reg2(hc)
	hopAt(ht, "/d")

	bt := chi.NewRouter()
	bc := bothAt(bt, "/c")
	regBoth(bc)
	bothAt(bt, "/d")
	et := chi.NewRouter()
	bothAt(et, "/c")
	ed := bothAt(et, "/d")
	regBoth(ed)

	it := chi.NewRouter()
	regInl(inlAt(it, "/c"))
	inlAt(it, "/d")

	r.Mount("/gt", gt)
	r.Mount("/dt", dt)
	r.Mount("/ht", ht)
	r.Mount("/bt", bt)
	r.Mount("/et", et)
	r.Mount("/it", it)

	_ = http.ListenAndServe(":8080", r)
}
