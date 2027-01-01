// Package main holds a writer as the project's own interface that a forwarder
// and a recorder both satisfy. Which one answers is not known, so the status is
// not claimed; the call inside the forwarder, which is a write only when the
// call that entered it is, is left to say what it says.
package main

import (
	"encoding/json"
	"net/http"
)

type Item struct{ ID int }

type M interface {
	http.ResponseWriter
	Mixed()
}

// fwd forwards the code.
type fwd struct{ http.ResponseWriter }

func (f *fwd) WriteHeader(c int) { f.ResponseWriter.WriteHeader(c) }
func (f *fwd) Mixed()            {}

// rec only records it.
type rec struct {
	h http.Header
	c int
}

func (r *rec) Header() http.Header         { return r.h }
func (r *rec) Write(p []byte) (int, error) { return 0, nil }
func (r *rec) WriteHeader(c int)           { r.c = c }
func (r *rec) Mixed()                      {}

func mixed(w http.ResponseWriter, r *http.Request) {
	var x M = &fwd{w}
	x.WriteHeader(201)
	_ = json.NewEncoder(x).Encode(Item{})
}

func other(w http.ResponseWriter, r *http.Request) {
	var x M = &rec{}
	x.WriteHeader(201)
	_ = json.NewEncoder(w).Encode(Item{})
}

func main() {
	m := http.NewServeMux()
	m.HandleFunc("GET /mixed", mixed)
	m.HandleFunc("GET /other", other)
	_ = http.ListenAndServe(":1", m)
}
