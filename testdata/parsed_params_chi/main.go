package main

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

// show insists on a numeric id and page (issue #911).
func show(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil {
		http.Error(w, "invalid page", http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode([]int{id, page})
}

// loose reads a bad id as 0, so the id is any text.
func loose(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(chi.URLParam(r, "id"))
	_ = json.NewEncoder(w).Encode(id)
}

func main() {
	r := chi.NewRouter()
	r.Get("/items/{id}", show)
	r.Get("/loose/{id}", loose)
	_ = http.ListenAndServe(":8080", r)
}
