// A gorilla/mux subrouter made after Methods, including one chained on the
// call that creates it (review of #1126).
package main

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
)

func list(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode([]string{"a"})
}

func create(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusCreated)
}

func main() {
	r := mux.NewRouter()
	get := r.Methods("GET").Subrouter()
	get.HandleFunc("/items", list)
	r.Methods("POST").Subrouter().HandleFunc("/items", create)
	r.PathPrefix("/admin").Methods("PUT").Subrouter().HandleFunc("/items", create)
	http.ListenAndServe(":3000", r)
}
