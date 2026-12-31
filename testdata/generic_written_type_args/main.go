// Package main registers one generic handler factory with its type arguments
// inferred, all written, and partly written (#1176).
package main

import (
	"encoding/json"
	"net/http"
)

type Item struct {
	ID int `json:"id"`
}

type User struct {
	Name string `json:"name"`
}

func handle[Req, Res any](fn func(Req) Res) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in Req
		_ = json.NewDecoder(r.Body).Decode(&in)
		_ = json.NewEncoder(w).Encode(fn(in))
	}
}

func echo[T any]() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in T
		_ = json.NewDecoder(r.Body).Decode(&in)
		_ = json.NewEncoder(w).Encode(in)
	}
}

func toUser(Item) User { return User{} }

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /inferred", handle(toUser))
	mux.HandleFunc("POST /written", handle[Item, User](toUser))
	mux.HandleFunc("POST /partial", handle[Item](toUser))
	mux.HandleFunc("POST /items", echo[Item]())
	mux.HandleFunc("POST /users", echo[User]())
	_ = http.ListenAndServe(":8080", mux)
}
