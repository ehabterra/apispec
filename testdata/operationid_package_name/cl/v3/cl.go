package client

import "net/http"

// Get is in a package named after neither the version nor the parent directory.
func Get(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
