// Command generic_component_names gives generic types arguments whose Go
// spelling holds characters an OpenAPI component name may not.
package main

import (
	"encoding/json"
	"net/http"
)

type User struct {
	Name string `json:"name"`
}

type Env[T any] struct {
	Data T `json:"data"`
}

type Page[T any] struct {
	Items []T `json:"items"`
}

type Triple[A, B, C any] struct {
	A A `json:"a"`
	B B `json:"b"`
	C C `json:"c"`
}

// A type called ptr must not read as the spelling of a pointer.
type ptr struct {
	P string `json:"p"`
}

type X struct {
	N int `json:"n"`
}

func of[T any]() (v T) { return }

func envelope[T any](f func() T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Env[T]{Data: f()})
	}
}

// The written forms: the same types, without a factory.
func writtenRequest(w http.ResponseWriter, r *http.Request) {
	var in Env[*User]
	_ = json.NewDecoder(r.Body).Decode(&in)
	w.WriteHeader(http.StatusNoContent)
}

func writtenNested(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Env[Page[*User]]{})
}

func pointerFirst(w http.ResponseWriter, r *http.Request) {
	var in Triple[Env[*User], ptr, X]
	_ = json.NewDecoder(r.Body).Decode(&in)
	w.WriteHeader(http.StatusNoContent)
}

func pointerLast(w http.ResponseWriter, r *http.Request) {
	var in Triple[Env[ptr], User, *X]
	_ = json.NewDecoder(r.Body).Decode(&in)
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	http.HandleFunc("POST /pointer-first", pointerFirst)
	http.HandleFunc("POST /pointer-last", pointerLast)
	http.HandleFunc("GET /value", envelope(of[User]))
	http.HandleFunc("GET /pointer", envelope(of[*User]))
	http.HandleFunc("GET /slice-of-pointers", envelope(of[[]*User]))
	http.HandleFunc("GET /map-of-pointers", envelope(of[map[string]*User]))
	http.HandleFunc("GET /nested", envelope(of[Page[*User]]))
	http.HandleFunc("GET /anonymous", envelope(of[struct{ A int }]))
	http.HandleFunc("GET /function", envelope(of[func(int)]))
	http.HandleFunc("GET /methods", envelope(of[interface{ Name() string }]))
	http.HandleFunc("POST /written-request", writtenRequest)
	http.HandleFunc("GET /written-nested", writtenNested)

	_ = http.ListenAndServe(":8080", nil)
}
