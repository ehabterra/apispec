package opid

import "net/http"

// Item is an element of a Page.
type Item struct {
	ID int `json:"id"`
}

// Page is a generic type written in place by the main package.
type Page[T any] struct {
	Items []T `json:"items"`
}

// Show is a handler in a major-version directory.
func Show(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

// local is registered from inside its own package.
func local(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

// Users answers two verbs.
func Users(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.WriteHeader(http.StatusOK)
	case http.MethodPost:
		w.WriteHeader(http.StatusCreated)
	}
}

// Register adds the package's own routes.
func Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /v2-local", local)
	mux.HandleFunc("GET /v2-literal", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}
