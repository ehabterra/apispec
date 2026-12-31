// Package main registers its routes through function literals that capture the
// mux and take the pattern and the handler, a common way to wrap every handler
// alike.
package main

import (
	"encoding/json"
	"log"
	"net/http"
)

type User struct {
	Name string `json:"name"`
}

type Order struct {
	ID int `json:"id"`
}

func listUsers(w http.ResponseWriter, r *http.Request)   { json.NewEncoder(w).Encode([]User{}) }
func createOrder(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Order{}) }
func getOrder(w http.ResponseWriter, r *http.Request)    { json.NewEncoder(w).Encode(Order{}) }

func logged(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Println(r.URL.Path)
		h(w, r)
	}
}

func main() {
	mux := http.NewServeMux()

	handleFunc := func(pattern string, handler func(http.ResponseWriter, *http.Request)) {
		mux.HandleFunc(pattern, handler)
	}
	handleFunc("GET /users", listUsers)
	handleFunc("POST /orders", createOrder)

	// A helper that calls another one.
	get := func(path string, handler http.HandlerFunc) { handleFunc("GET /v2"+path, handler) }
	get("/orders/{id}", getOrder)
	get("/users", logged(listUsers))

	log.Fatal(http.ListenAndServe(":8080", mux))
}
