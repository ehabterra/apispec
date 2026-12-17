// Package kit holds a registrar declared away from main, so every call to it
// and every registration inside it is a cross-package selector call.
package kit

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Kit struct{ R chi.Router }

type Extra struct {
	Extra string `json:"extra"`
}

// Remove registers one route with a fixed verb.
func (k *Kit) Remove(p string, f http.HandlerFunc) { k.R.Delete(p, f) }

// Pair registers the caller's route and one of its own.
func (k *Kit) Pair(p string, f http.HandlerFunc) {
	k.R.Put(p, f)
	k.R.Get(p+"/extra", extra)
}

// Health registers a route of its own; RegisterHealth is the same as a plain
// function. A method that calls either registers more than its own route.
func (k *Kit) Health() { k.R.Get("/kit/health", extra) }

func RegisterReady(r chi.Router) { r.Get("/kit/ready", extra) }

func extra(w http.ResponseWriter, r *http.Request) {
	_ = json.NewEncoder(w).Encode(Extra{})
}

// Create reads a request body, for a caller in another package to register.
func Create(w http.ResponseWriter, r *http.Request) {
	var in Extra
	_ = json.NewDecoder(r.Body).Decode(&in)
	_ = json.NewEncoder(w).Encode(Extra{})
}

// Both registers the caller's handler twice. Its parameter is spelled like the
// function the caller passes, in another package.
func (k *Kit) Both(p string, create http.HandlerFunc) {
	k.R.Post(p, create)
	k.R.Put(p, create)
}
