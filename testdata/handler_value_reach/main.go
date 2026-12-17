// Fixture: which handler a value holds when the write that gives it one is not
// above the registration, when the function it comes from was given another one
// too, and when the interface is the module's own (issue #814). Never is
// registered nowhere.
package main

import (
	"encoding/json"
	"net/http"
)

type Cat struct {
	Lives int `json:"lives"`
}

type Dog struct {
	Tricks int `json:"tricks"`
}

type Never struct {
	Why string `json:"why"`
}

type cats struct{}

func (cats) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	_ = json.NewEncoder(w).Encode(Cat{})
}

type dogs struct{}

func (dogs) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	_ = json.NewEncoder(w).Encode(Dog{})
}

type never struct{}

func (never) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusTeapot)
	_ = json.NewEncoder(w).Encode(Never{})
}

// guarded serves what it holds through the embedded interface.
type guarded struct{ http.Handler }

// primary ignores its second handler.
func primary(h, fallback http.Handler) http.Handler { return guarded{h} }

// chained ignores every handler after its first.
func chained(h http.Handler, rest ...http.Handler) http.Handler { return guarded{h} }

// fallback may hold either.
func fallback(h, other http.Handler) http.Handler {
	if h == nil {
		return guarded{other}
	}
	return guarded{h}
}

func named() http.Handler {
	var nil http.Handler = dogs{}
	return nil
}

// typed has a variable and its type both called nil.
func typed() http.Handler {
	type nil interface{ http.Handler }
	{
		var nil nil = dogs{}
		return nil
	}
}

// Server is the module's own handler interface.
type Server interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
}

func logged(next Server) Server {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
	})
}

func main() {
	mux := http.NewServeMux()

	var post http.Handler = cats{}
	for i := 0; i < 1; mux.Handle("GET /post", post) {
		post = dogs{}
		i++
	}

	first := primary(cats{}, dogs{})
	mux.Handle("GET /primary", first)
	chain := chained(cats{}, dogs{}, never{})
	mux.Handle("GET /chained", chain)
	either := fallback(cats{}, dogs{})
	mux.Handle("GET /fallback", either)

	shadowed := named()
	mux.Handle("GET /nil", shadowed)
	both := typed()
	mux.Handle("GET /nil/typed", both)

	held := logged(cats{})
	mux.Handle("GET /own/held", held)
	mux.Handle("GET /own/inline", logged(cats{}))

	_ = http.ListenAndServe(":8080", mux)
}
