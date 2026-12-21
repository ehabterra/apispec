// Package widgets lives in go-widgets/: its directory and name differ, and importers
// reach it unaliased (the common go-foo directory shape).
package widgets

import "net/http"

// Show is a plain function handler.
func Show(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

// Other is a second handler reached through a differently aliased import.
func Other(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
