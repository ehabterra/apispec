// Package main has a method of a generic type that passes its type parameter on
// through another method. The run never finished on it (#1165).
package main

import (
	"encoding/json"
	"net/http"
)

type Item struct {
	ID int `json:"id"`
}

func dec[T any](r *http.Request) (v T) {
	_ = json.NewDecoder(r.Body).Decode(&v)
	return
}

type Box[T any] struct{}

func (b Box[T]) Get(r *http.Request) T { return dec[T](r) }
func (b Box[T]) Via(r *http.Request) T { return b.Get(r) }

func via(w http.ResponseWriter, r *http.Request) {
	Box[Item]{}.Via(r)
	w.WriteHeader(http.StatusNoContent)
}

func direct(w http.ResponseWriter, r *http.Request) {
	dec[Item](r)
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /via", via)
	mux.HandleFunc("POST /direct", direct)
	_ = http.ListenAndServe(":8080", mux)
}
