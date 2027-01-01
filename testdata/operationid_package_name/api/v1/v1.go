package v1

import "net/http"

// List is in a package named after its version directory.
func List(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
