// Fixture for issue #760 on gorilla/mux: a subrouter a helper makes at its
// prefix parameter and returns, called from several sites, with one site's
// result passed on to a function that registers on it.
//
//	/gt/c/own, /gt/d/own,    dirAt called from four sites; only the
//	/dt/c/own, /dt/d/own,      `gc := dirAt(gt, "/c")` result is passed to
//	/gt/c/regmore              reg, so its route sits under that site's
//	                           subrouter only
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

	"github.com/gorilla/mux"
)

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }

func dirAt(parent *mux.Router, at string) *mux.Router {
	s := parent.PathPrefix(at).Subrouter()
	s.HandleFunc("/own", h).Methods(http.MethodGet)
	return s
}

func reg(s *mux.Router) {
	s.HandleFunc("/regmore", h).Methods(http.MethodGet)
}

func hopAt(parent *mux.Router, at string) *mux.Router {
	s := parent.PathPrefix(at).Subrouter()
	s.HandleFunc("/own", h).Methods(http.MethodGet)
	return s
}

func reg2(s *mux.Router) {
	regHop(s)
}

func regHop(s *mux.Router) {
	s.HandleFunc("/hopmore", h).Methods(http.MethodGet)
}

func bothAt(parent *mux.Router, at string) *mux.Router {
	s := parent.PathPrefix(at).Subrouter()
	s.HandleFunc("/own", h).Methods(http.MethodGet)
	return s
}

func regBoth(s *mux.Router) {
	s.HandleFunc("/bothmore", h).Methods(http.MethodGet)
}

func inlAt(parent *mux.Router, at string) *mux.Router {
	s := parent.PathPrefix(at).Subrouter()
	s.HandleFunc("/own", h).Methods(http.MethodGet)
	return s
}

func regInl(s *mux.Router) {
	s.HandleFunc("/inlmore", h).Methods(http.MethodGet)
}

func main() {
	r := mux.NewRouter()

	gt := r.PathPrefix("/gt").Subrouter()
	gc := dirAt(gt, "/c")
	reg(gc)
	dirAt(gt, "/d")
	dt := r.PathPrefix("/dt").Subrouter()
	dirAt(dt, "/c")
	dirAt(dt, "/d")

	ht := r.PathPrefix("/ht").Subrouter()
	hc := hopAt(ht, "/c")
	reg2(hc)
	hopAt(ht, "/d")

	bt := r.PathPrefix("/bt").Subrouter()
	bc := bothAt(bt, "/c")
	regBoth(bc)
	bothAt(bt, "/d")
	et := r.PathPrefix("/et").Subrouter()
	bothAt(et, "/c")
	ed := bothAt(et, "/d")
	regBoth(ed)

	it := r.PathPrefix("/it").Subrouter()
	regInl(inlAt(it, "/c"))
	inlAt(it, "/d")

	_ = http.ListenAndServe(":8080", r)
}
