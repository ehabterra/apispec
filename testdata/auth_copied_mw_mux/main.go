// Package main copies a middleware variable before gorilla/mux uses it: on a
// subrouter's Use and as a wrapper around a handler (`mw(h)`). A copy is what its
// source held where it was made (#996). Each case is a function of its own with
// an open sibling route, since two subrouters in one function share a Use.
package main

import (
	"net/http"
	"os"

	"auth-copied-mw-mux/auth"

	"github.com/gorilla/mux"
)

type mw = func(http.Handler) http.Handler

func h(w http.ResponseWriter, r *http.Request) {}

func cond() bool { return os.Getenv("X") != "" }

// --- resolved: Use on a subrouter -----------------------------------------

func useDirect(r *mux.Router) {
	src := auth.Bearer()
	s := r.PathPrefix("/direct").Subrouter()
	s.Use(src)
	s.HandleFunc("/x", h).Methods("GET")
	r.HandleFunc("/direct-sibling", h).Methods("GET")
}

func useCopy(r *mux.Router) {
	src := auth.Bearer()
	cp := src
	s := r.PathPrefix("/copy").Subrouter()
	s.Use(cp)
	s.HandleFunc("/x", h).Methods("GET")
	r.HandleFunc("/copy-sibling", h).Methods("GET")
}

func useCopy2(r *mux.Router) {
	src := auth.Bearer()
	cp := src
	cp2 := cp
	s := r.PathPrefix("/copy2").Subrouter()
	s.Use(cp2)
	s.HandleFunc("/x", h).Methods("GET")
	r.HandleFunc("/copy2-sibling", h).Methods("GET")
}

func useOpenCopy(r *mux.Router) {
	open := auth.Log()
	oc := open
	s := r.PathPrefix("/copy-open").Subrouter()
	s.Use(oc) // @copy-open
	s.HandleFunc("/x", h).Methods("GET")
}

func useSnapshot(r *mux.Router) {
	re := auth.Bearer()
	before := re
	re = auth.Log()
	s := r.PathPrefix("/snap-guarded").Subrouter()
	s.Use(before)
	s.HandleFunc("/x", h).Methods("GET")
	r.HandleFunc("/snap-sibling", h).Methods("GET")
}

func useSnapshotOpen(r *mux.Router) {
	re := auth.Bearer()
	before := re
	re = auth.Log()
	_ = before
	s := r.PathPrefix("/snap-open").Subrouter()
	s.Use(re)
	s.HandleFunc("/x", h).Methods("GET")
}

func useSwapOpen(r *mux.Router) {
	a, b := auth.Bearer(), auth.Log()
	a, b = b, a
	_ = b
	s := r.PathPrefix("/swap-open").Subrouter()
	s.Use(a) // @swap-open
	s.HandleFunc("/x", h).Methods("GET")
}

func useSwapGuarded(r *mux.Router) {
	a, b := auth.Bearer(), auth.Log()
	a, b = b, a
	_ = a
	s := r.PathPrefix("/swap-guarded").Subrouter()
	s.Use(b)
	s.HandleFunc("/x", h).Methods("GET")
}

func useSame(r *mux.Router) {
	b := auth.Bearer()
	if cond() {
		b = auth.Bearer2()
	}
	cp := b
	s := r.PathPrefix("/same").Subrouter()
	s.Use(cp)
	s.HandleFunc("/x", h).Methods("GET")
	r.HandleFunc("/same-sibling", h).Methods("GET")
}

func useParam(r *mux.Router, p mw) {
	m := p
	s := r.PathPrefix("/param-copy").Subrouter()
	s.Use(m)
	s.HandleFunc("/x", h).Methods("GET")
}

func useParamDirect(r *mux.Router, p mw) {
	s := r.PathPrefix("/param-direct").Subrouter()
	s.Use(p)
	s.HandleFunc("/x", h).Methods("GET")
}

func useRange(r *mux.Router) {
	src := auth.Bearer()
	list := []mw{auth.Log(), src}
	s := r.PathPrefix("/guse").Subrouter()
	for _, m := range list {
		s.Use(m)
	}
	s.HandleFunc("/all", h).Methods("GET")
	r.HandleFunc("/guse-sibling", h).Methods("GET")
}

func useRangeOpen(r *mux.Router) {
	s := r.PathPrefix("/guse-open").Subrouter()
	for _, m := range []mw{auth.Log(), auth.Log2()} {
		s.Use(m) // @guse-open
	}
	s.HandleFunc("/all", h).Methods("GET")
}

// --- resolved: a wrapper ----------------------------------------------------

// A copy used as a wrapper, `mw(h)`, is what it was copied from.
func wrappers(r *mux.Router) {
	src := auth.Bearer()
	r.Handle("/wrap-direct", src(http.HandlerFunc(h)))
	cp := src
	r.Handle("/wrap-copy", cp(http.HandlerFunc(h)))
	cp2 := cp
	r.Handle("/wrap-copy2", cp2(http.HandlerFunc(h)))
	open := auth.Log()
	oc := open
	r.Handle("/wrap-open", oc(http.HandlerFunc(h)))
	r.Handle("/wrap-sibling", http.HandlerFunc(h))
}

func wrapSnapshot(r *mux.Router) {
	re := auth.Bearer()
	before := re
	re = auth.Log()
	r.Handle("/wrap-snap-guarded", before(http.HandlerFunc(h)))
	r.Handle("/wrap-snap-open", re(http.HandlerFunc(h)))
	r.Handle("/wrap-snap-sibling", http.HandlerFunc(h))
}

func wrapParam(r *mux.Router, p mw) {
	r.Handle("/wrap-param-direct", p(http.HandlerFunc(h)))
	m := p
	r.Handle("/wrap-param-copy", m(http.HandlerFunc(h)))
}

// --- cannot be read: reported ------------------------------------------------

func useBranch(r *mux.Router) {
	src := auth.Bearer()
	br := auth.Log()
	if cond() {
		br = src
	}
	cp := br
	s := r.PathPrefix("/u-branch").Subrouter()
	s.Use(cp) // @u-branch
	s.HandleFunc("/x", h).Methods("GET")
	r.HandleFunc("/u-branch-sibling", h).Methods("GET")
}

func useConditional(r *mux.Router) {
	list := []mw{auth.Log(), auth.Bearer()}
	s := r.PathPrefix("/u-cond").Subrouter()
	for _, m := range list {
		if cond() {
			s.Use(m) // @u-cond
		}
	}
	s.HandleFunc("/x", h).Methods("GET")
	r.HandleFunc("/u-cond-sibling", h).Methods("GET")
}

func useHeld(r *mux.Router, list []mw) {
	s := r.PathPrefix("/u-held").Subrouter()
	for _, m := range list {
		s.Use(m) // @u-held
	}
	s.HandleFunc("/x", h).Methods("GET")
	r.HandleFunc("/u-held-sibling", h).Methods("GET")
}

func useIndex(r *mux.Router) {
	list := []mw{auth.Bearer()}
	ix := list[0]
	s := r.PathPrefix("/u-index").Subrouter()
	s.Use(ix) // @u-index
	s.HandleFunc("/x", h).Methods("GET")
	r.HandleFunc("/u-index-sibling", h).Methods("GET")
}

func wrapBranch(r *mux.Router) {
	src := auth.Bearer()
	br := auth.Log()
	if cond() {
		br = src
	}
	r.Handle("/u-wrap-branch", br(http.HandlerFunc(h)))
	r.Handle("/u-wrap-sibling", http.HandlerFunc(h))
}

func wrapCycle(r *mux.Router) {
	a, b := auth.Log(), auth.Log()
	for i := 0; i < 2; i++ {
		a = b
		b = a
	}
	r.Handle("/u-wrap-cycle", a(http.HandlerFunc(h)))
}

func main() {
	r := mux.NewRouter()
	useDirect(r)
	useCopy(r)
	useCopy2(r)
	useOpenCopy(r)
	useSnapshot(r)
	useSnapshotOpen(r)
	useSwapOpen(r)
	useSwapGuarded(r)
	useSame(r)
	useParam(r, auth.Bearer())
	useParamDirect(r, auth.Bearer())
	useRange(r)
	useRangeOpen(r)
	wrappers(r)
	wrapSnapshot(r)
	wrapParam(r, auth.Bearer())
	useBranch(r)
	useConditional(r)
	useHeld(r, nil)
	useIndex(r)
	wrapBranch(r)
	wrapCycle(r)
	_ = http.ListenAndServe(":8080", r)
}
