package uipkg

import (
	"encoding/json"
	"net/http"
)

type Thing struct {
	Name string `json:"name"`
}

// Handler is a package-level handler value.
var Handler = wrap()

func wrap() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

// Fn is a plain function handler.
func Fn(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

// Get encodes a body.
func Get(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(Thing{Name: "x"})
}

// H is a handler type with a method handler.
type H struct{}

func (h *H) List(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
