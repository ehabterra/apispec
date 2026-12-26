// Package main registers handlers held in variables whose value comes from a
// net/http call (issue #895). The call has no body in the analysed code, so the
// route carries the call itself: `h := http.TimeoutHandler(http.HandlerFunc(one),
// …); mux.Handle("GET /x", h)` documents one's 201 as the inline form does.
//
// The negatives register a variable that no longer holds that call's value: it
// was overwritten before the registration, or a function it was passed to
// returned something else. They document only what is registered (200).
//
// The module path must sort after net/http: under one that sorts before it,
// /reassigned-type passes even when the write linked to ty is the wrong one.
package main

import (
	"encoding/json"
	"net/http"
	"time"
)

type Item struct {
	ID int `json:"id"`
}

type Other struct {
	Name string `json:"name"`
}

func one(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(Item{})
}

func two(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(Other{})
}

// items answers like two, through its own ServeHTTP.
type items struct{}

func (items) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(Other{})
}

type server struct {
	h http.Handler
}

// drop ignores the handler it is given.
func drop(_ http.Handler) http.Handler { return items{} }

var pkgH http.Handler

func init() {
	w := http.TimeoutHandler(http.HandlerFunc(one), time.Second, "")
	pkgH = drop(w)
}

func main() {
	mux := http.NewServeMux()

	// The form issue #895 names documents what the inline form does.
	mux.Handle("GET /timeout-inline", http.TimeoutHandler(http.HandlerFunc(one), time.Second, ""))
	h := http.TimeoutHandler(http.HandlerFunc(one), time.Second, "")
	mux.Handle("GET /timeout", h)

	// Overwritten with a conversion: two is registered.
	re := http.TimeoutHandler(http.HandlerFunc(one), time.Second, "")
	re = http.HandlerFunc(two)
	mux.Handle("GET /reassigned", re)

	// Overwritten with a value whose type has its own ServeHTTP.
	ty := http.TimeoutHandler(http.HandlerFunc(one), time.Second, "")
	ty = items{}
	mux.Handle("GET /reassigned-type", ty)

	// A struct field written twice.
	s := &server{}
	s.h = http.TimeoutHandler(http.HandlerFunc(one), time.Second, "")
	s.h = http.HandlerFunc(two)
	mux.Handle("GET /field", s.h)

	// A package variable built in init by a function that drops its argument.
	mux.Handle("GET /pkg-drop", pkgH)

	http.ListenAndServe(":8080", mux)
}
