// Package main is the gorilla/mux form of handler_factory_var_http: a factory
// held in a variable takes a dependency and is not read as a guard, a call
// handed a handler is a wrapper and is reported when it cannot be read.
package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

type DB struct{}

func newHealth(db *DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
}

func newInfo(db *DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) })
}

func h(w http.ResponseWriter, r *http.Request) {}

func fromSlice(r *mux.Router, db *DB) {
	factories := []func(*DB) http.Handler{newHealth, newInfo}
	factory := factories[0]
	r.Handle("/slice", factory(db)).Methods("GET")
}

func fromMap(r *mux.Router, db *DB) {
	byName := map[string]func(*DB) http.Handler{"info": newInfo}
	info := byName["info"]
	r.Handle("/map", info(db)).Methods("GET")
}

func fromParam(r *mux.Router, db *DB, make func(*DB) http.Handler) {
	r.Handle("/param", make(db)).Methods("GET")
}

func wrapped(r *mux.Router) {
	mws := []func(http.Handler) http.Handler{func(n http.Handler) http.Handler { return n }}
	mw := mws[0]
	r.Handle("/w-handler", mw(http.HandlerFunc(h))).Methods("GET") // @w-handler
}

func main() {
	r := mux.NewRouter()
	db := &DB{}
	fromSlice(r, db)
	fromMap(r, db)
	fromParam(r, db, newHealth)
	wrapped(r)
	_ = http.ListenAndServe(":8080", r)
}
