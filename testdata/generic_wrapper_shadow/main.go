// Package main registers generic handler factories wrapped in generic wrappers
// that share the same type parameter name T (issue #1224).
package main

import (
	"encoding/json"
	"net/http"
)

type User struct {
	Name string `json:"name"`
}

type Order struct {
	Total int `json:"total"`
}

type Item struct {
	SKU string `json:"sku"`
}

type Env[T any] struct {
	Data T `json:"data"`
}

func echo[T any]() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var v T
		_ = json.NewDecoder(r.Body).Decode(&v)
		_ = json.NewEncoder(w).Encode(v)
	}
}

func echoV[T any](_ T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var v T
		_ = json.NewDecoder(r.Body).Decode(&v)
		_ = json.NewEncoder(w).Encode(v)
	}
}

func echoEnv[T any]() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var v Env[T]
		_ = json.NewDecoder(r.Body).Decode(&v)
		_ = json.NewEncoder(w).Encode(v)
	}
}

func wrap[T any](_ T, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r) }
}

func wrapT[T any](next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r) }
}

func wrapA[A any](next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r) }
}

func main() {
	http.HandleFunc("POST /inferred", wrap(User{}, echoV(Item{})))
	http.HandleFunc("POST /written", wrapT[User](echo[Item]()))
	http.HandleFunc("POST /other-name", wrapA[User](echo[Item]()))
	http.HandleFunc("POST /bare", echo[Item]())
	http.HandleFunc("POST /double", wrap(User{}, wrapT[Order](echo[Item]())))
	http.HandleFunc("POST /env", wrapT[User](echoEnv[Item]()))

	_ = http.ListenAndServe(":8080", nil)
}
