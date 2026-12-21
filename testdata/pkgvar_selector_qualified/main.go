// Package main reproduces issue #935: a body read through another package's
// package-level variable was named without its package.
package main

import (
	"encoding/json"
	"net/http"

	"example.com/pv/models"
)

func viaVar(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(models.Default)
}

func viaLiteral(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(models.Article{})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /via-var", viaVar)
	mux.HandleFunc("GET /via-literal", viaLiteral)
	http.ListenAndServe(":8080", mux)
}
