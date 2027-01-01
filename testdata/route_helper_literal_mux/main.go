// Package main registers gorilla/mux routes through a function literal that
// captures a subrouter and chains the method on the route.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
)

type User struct {
	Name string `json:"name"`
}

type Order struct {
	ID int `json:"id"`
}

func users(w http.ResponseWriter, r *http.Request)  { json.NewEncoder(w).Encode([]User{}) }
func orders(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Order{}) }

func main() {
	r := mux.NewRouter()
	api := r.PathPrefix("/api").Subrouter()
	reg := func(method, path string, h http.HandlerFunc) {
		api.HandleFunc(path, h).Methods(method)
	}
	reg("GET", "/users", users)
	reg("POST", "/orders", orders)
	reg("GET", "/orders/{id}", orders)

	_ = http.ListenAndServe(":8080", r)
}
