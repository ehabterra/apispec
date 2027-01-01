// Command guard_values_chi puts one guard in front of routes in ways where the
// call that does it doesn't name the guard.
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

type middleware = func(http.Handler) http.Handler

func ok(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, _, ok := r.BasicAuth(); !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func logged(next http.Handler) http.Handler { return next }

// newKey returns the guard, as most libraries do.
func newKey(header string) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Key") == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

var (
	root     = chi.NewRouter()
	private  = root.With(auth)
	packaged = []middleware{logged, auth}
)

type server struct {
	router chi.Router
	guards []middleware
}

func (s server) routes() { s.router.With(s.guards...).Get("/field", ok) }

func main() {
	r := chi.NewRouter()
	r.Mount("/root", root)
	private.Get("/router", ok)
	root.Get("/open", ok)

	list := []middleware{logged, auth}
	r.With(list...).Get("/list", ok)
	r.With(packaged...).Get("/packaged", ok)
	r.With([]middleware{auth}...).Get("/literal", ok)
	r.With(append([]middleware{logged}, newKey("X-Key"))...).Get("/made", ok)
	r.Group(func(g chi.Router) {
		g.Use(list...)
		g.Get("/group", ok)
	})
	server{r, []middleware{auth}}.routes()

	open := []middleware{logged}
	r.With(open...).Get("/open", ok)

	// Under a condition the guard is documented, as for a Use under one.
	some := []middleware{logged}
	if os.Getenv("GUARD") != "" {
		some = append(some, auth)
	}
	r.With(some...).Get("/some", ok)

	// One of two guards: neither can be named.
	either := []middleware{newKey("X-Key")}
	if os.Getenv("GUARD") != "" {
		either = []middleware{auth}
	}
	r.With(either...).Get("/either", ok)

	_ = http.ListenAndServe(":8080", r)
}
