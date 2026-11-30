// Package server holds the root router and the sub-routers other packages
// register on.
package server

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Item struct {
	ID string `json:"id"`
}

func OK(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(Item{}) }

var (
	Engine = chi.NewRouter()
	API    chi.Router
	V2     chi.Router
	Ambig  chi.Router
	Wired  chi.Router
)

func Setup() {
	API = chi.NewRouter()
	Engine.Mount("/api", API)
	V2 = Engine.Route("/v2", func(r chi.Router) {})

	// Mounted through an in-module wrapper: the Mount argument is mountAt's
	// parameter, bound at this call site to the package variable.
	Wired = chi.NewRouter()
	mountAt(Engine, "/wired", Wired)

	// The same wrapper with a local, for comparison.
	loc := chi.NewRouter()
	loc.Get("/x", OK)
	mountAt(Engine, "/loc", loc)
}

func mountAt(p chi.Router, path string, sub chi.Router) { p.Mount(path, sub) }

func SetupA() {
	Ambig = chi.NewRouter()
	Engine.Mount("/a", Ambig)
}

func SetupB() {
	Ambig = chi.NewRouter()
	Engine.Mount("/b", Ambig)
}
