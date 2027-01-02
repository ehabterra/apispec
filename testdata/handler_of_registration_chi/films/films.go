// Package films has a handler with the name of one in another package.
package films

import "net/http"

// List lists the films.
func List(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("film_key") }
