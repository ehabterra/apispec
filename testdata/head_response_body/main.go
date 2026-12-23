package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Bin struct {
	ID string `json:"id"`
}

// HeadOnly is the body of the HEAD-only routes: it leaves no component.
type HeadOnly struct {
	Token string `json:"token"`
}

func getBin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Bin", "1")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(Bin{ID: "1"})
}
func headOnly(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(HeadOnly{Token: "t"})
}
func main() {
	http.HandleFunc("GET /bin/{id}", getBin)
	http.HandleFunc("HEAD /bin/{id}", getBin)
	http.HandleFunc("HEAD /only", headOnly)
	r := chi.NewRouter()
	r.Get("/items/{id}", getBin)
	r.Head("/items/{id}", getBin)
	r.Head("/head-only", headOnly)
	go func() { _ = http.ListenAndServe(":9090", nil) }()
	_ = http.ListenAndServe(":8080", r)
}
