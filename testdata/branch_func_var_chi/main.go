// A local variable that an if may leave as one of two functions (issue #1250).
//
//	reg := public
//	if os.Getenv("ADMIN") != "" {
//		reg = private
//	}
//	reg(r)
//
// Either function can run, so both routes are documented. On main neither
// was, and --strict still passed.
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func public(r chi.Router)  { r.Get("/public", h) }
func private(r chi.Router) { r.Get("/private", h) }

func main() {
	r := chi.NewRouter()
	reg := public
	if os.Getenv("ADMIN") != "" {
		reg = private
	}
	reg(r)
	http.ListenAndServe(":8080", r)
}
