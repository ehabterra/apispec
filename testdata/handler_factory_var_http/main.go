// Package main registers handlers made by a factory held in a variable:
// `factory := factories[0]; mux.Handle(p, factory(db))`. A factory takes a
// dependency, not a handler, so it is not a wrapper and nothing is read as a
// guard; a call handed a handler (`mw(h)`) is a wrapper whatever else it takes.
// The distinction is the callee's signature, never the call's argument count.
package main

import "net/http"

type DB struct{}

type Server struct{ db *DB }

func (s *Server) health() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
}

func newHealth(db *DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
}

func newInfo(db *DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) })
}

func h(w http.ResponseWriter, r *http.Request) {}

// --- handler factories: nothing to report -----------------------------------

func fromSlice(mux *http.ServeMux, db *DB) {
	factories := []func(*DB) http.Handler{newHealth, newInfo}
	factory := factories[0]
	mux.Handle("/slice", factory(db))
}

func fromMap(mux *http.ServeMux, db *DB) {
	byName := map[string]func(*DB) http.Handler{"info": newInfo}
	info := byName["info"]
	mux.Handle("/map", info(db))
}

func methodValue(mux *http.ServeMux) {
	s := &Server{db: &DB{}}
	f := s.health
	mux.Handle("/method", f())
}

func fromParam(mux *http.ServeMux, db *DB, make func(*DB) http.Handler) {
	mux.Handle("/param", make(db))
}

func noArgs(mux *http.ServeMux) {
	factories := []func() http.Handler{func() http.Handler { return http.HandlerFunc(h) }}
	factory := factories[0]
	mux.Handle("/noargs", factory())
}

// --- wrappers that cannot be read: still reported ---------------------------

func wrapped(mux *http.ServeMux) {
	mws := []func(http.Handler) http.Handler{func(n http.Handler) http.Handler { return n }}
	mw := mws[0]
	mux.Handle("/w-handler", mw(http.HandlerFunc(h))) // @w-handler
}

func wrappedFunc(mux *http.ServeMux) {
	mws := []func(http.HandlerFunc) http.Handler{func(n http.HandlerFunc) http.Handler { return n }}
	mw := mws[0]
	mux.Handle("/w-func", mw(h)) // @w-func
}

func wrappedPlain(mux *http.ServeMux) {
	mws := []func(func(http.ResponseWriter, *http.Request)) http.Handler{func(n func(http.ResponseWriter, *http.Request)) http.Handler { return http.HandlerFunc(n) }}
	mw := mws[0]
	mux.Handle("/w-plain", mw(h)) // @w-plain
}

func wrappedWithDep(mux *http.ServeMux, log func(string)) {
	mws := []func(func(string), http.Handler) http.Handler{func(l func(string), n http.Handler) http.Handler { return n }}
	logging := mws[0]
	mux.Handle("/w-dep", logging(log, http.HandlerFunc(h))) // @w-dep
}

func main() {
	mux := http.NewServeMux()
	db := &DB{}
	fromSlice(mux, db)
	fromMap(mux, db)
	methodValue(mux)
	fromParam(mux, db, newHealth)
	noArgs(mux)
	wrapped(mux)
	wrappedFunc(mux)
	wrappedPlain(mux)
	wrappedWithDep(mux, func(string) {})
	_ = http.ListenAndServe(":8080", mux)
}
