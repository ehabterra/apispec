// Package main reproduces issue #935: a body type read through a package-level
// variable was recorded with its own package trimmed (`Article`), so the mapper
// keyed a second component on the bare name next to the qualified one a
// composite literal produces.
package main

import (
	"encoding/json"
	"net/http"

	"example.com/pv/models"
	"example.com/pv/other"
)

type Article struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

var local = Article{}

func viaLiteral(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(models.Article{})
}

func viaVar(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(models.Default)
}

func viaPtr(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(models.DefaultPtr)
}

func viaList(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(models.Defaults)
}

func localLiteral(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(Article{})
}

func localVar(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(local)
}

func otherVar(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(other.Default)
}

func main() {
	http.HandleFunc("GET /via-literal", viaLiteral)
	http.HandleFunc("GET /via-var", viaVar)
	http.HandleFunc("GET /via-ptr", viaPtr)
	http.HandleFunc("GET /via-list", viaList)
	http.HandleFunc("GET /local-literal", localLiteral)
	http.HandleFunc("GET /local-var", localVar)
	http.HandleFunc("GET /other-var", otherVar)
	http.ListenAndServe(":8080", nil)
}
