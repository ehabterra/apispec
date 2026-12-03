// Package main mounts routers on an http.ServeMux next to gorilla/mux, so the
// ServeMux.Handle mount is read through the stdlib view merged into the mux
// config (issue #730).
//
// ServeMux never strips what it matched: `Handle(p, sub)` hands sub the full
// request path. Only `Handle(p, http.StripPrefix(s, sub))` serves sub's routes
// under s, and a strip further in composes onto it.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
)

type Item struct {
	ID string `json:"id"`
}

func bareHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "bare"})
}

func fullHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "full"})
}

func usersHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "users"})
}

func deepHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "deep"})
}

func lateHandler(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: "late"})
}

func main() {
	std := http.NewServeMux()

	// Unstripped mux router registering a bare path: served at /b, never at
	// the invented /sb/b.
	sb := mux.NewRouter()
	sb.HandleFunc("/b", bareHandler).Methods("GET")
	std.Handle("/sb/", sb)

	// Unstripped sub-mux spelling the whole path: served at /full/c, never at
	// /full/full/c.
	full := http.NewServeMux()
	full.HandleFunc("GET /full/c", fullHandler)
	std.Handle("/full/", full)

	// Stripped control: served at /api/users.
	api := mux.NewRouter()
	api.HandleFunc("/users", usersHandler).Methods("GET")
	std.Handle("/api/", http.StripPrefix("/api", api))

	// A mux router served stripped under /x, stripping /y itself: inner
	// receives `/z` and is served at /x/y/z. The inner strip composes onto
	// the /x stripped further out.
	muxR := mux.NewRouter()
	inner := mux.NewRouter()
	inner.HandleFunc("/z", deepHandler).Methods("GET")
	muxR.PathPrefix("/y").Handler(http.StripPrefix("/y", inner))
	std.Handle("/x/", http.StripPrefix("/x", muxR))

	// A mux stripped mount through a local wrapper whose prefix variable is
	// reassigned after the wrapper is built: the wrapper strips "/q", so the
	// route is served at /x/q/late, never /x/gone/late.
	lateR := mux.NewRouter()
	lateR.HandleFunc("/late", lateHandler).Methods("GET")
	qp := "/q"
	qw := http.StripPrefix(qp, lateR)
	qp = "/gone"
	muxR.PathPrefix("/q").Handler(qw)
	_ = qp

	_ = http.ListenAndServe(":8080", std)
}
