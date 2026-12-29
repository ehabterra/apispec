// Package main writes generic literals with pointer type arguments straight
// into the call that sends them (#1223).
package main

import (
	"encoding/json"
	"net/http"

	"github.com/ehabterra/apispec/testdata/generic_pointer_type_args/models"
)

type User struct {
	Name string `json:"name"`
}

type Env[T any] struct {
	Data T `json:"data"`
}

type Pair[K, V any] struct {
	Key   K `json:"key"`
	Value V `json:"value"`
}

func write(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }

func wrap[T any](w http.ResponseWriter, v *T) { _ = json.NewEncoder(w).Encode(Env[*T]{Data: v}) }

func main() {
	http.HandleFunc("GET /pointer", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Env[*User]{Data: &User{}})
	})
	http.HandleFunc("GET /address", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(&Env[*User]{Data: &User{}})
	})
	http.HandleFunc("GET /helper", func(w http.ResponseWriter, r *http.Request) {
		write(w, Env[*User]{Data: &User{}})
	})
	http.HandleFunc("GET /generic-helper", func(w http.ResponseWriter, r *http.Request) {
		wrap(w, &User{})
	})
	http.HandleFunc("GET /slice-of-pointers", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Env[[]*User]{})
	})
	http.HandleFunc("GET /builtin", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Env[*string]{})
	})
	http.HandleFunc("GET /other-package", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Env[*models.Item]{})
	})
	http.HandleFunc("GET /pair", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Pair[string, *User]{})
	})
	http.HandleFunc("GET /nested", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Env[*Env[User]]{})
	})
	http.HandleFunc("GET /slice-of-nested", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Env[[]Env[User]]{})
	})
	http.HandleFunc("GET /gap-under-pointer", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Env[*Pair[struct{ A string }, User]]{})
	})
	http.HandleFunc("POST /request", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&Env[*User]{})
		w.WriteHeader(http.StatusNoContent)
	})

	// Controls: these were right before.
	http.HandleFunc("GET /value", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(Env[User]{})
	})
	http.HandleFunc("GET /variable", func(w http.ResponseWriter, r *http.Request) {
		v := Env[*User]{Data: &User{}}
		_ = json.NewEncoder(w).Encode(v)
	})
	_ = http.ListenAndServe(":8080", nil)
}
