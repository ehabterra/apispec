// What guards a route, where the text alone does not tell.
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

func ok(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

// readScope and writeScope are mapped to two scopes of one scheme.
func readScope(next http.Handler) http.Handler  { return next }
func writeScope(next http.Handler) http.Handler { return next }

type lookup struct{ Key string }

// configured is told where to look for its key.
func configured(lookup) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

func logged(next http.Handler) http.Handler { return next }

// keyed asks for a key.
func keyed(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// gate asks for the key in one of its branches, whichever comes first.
func gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/gated/health" {
			next.ServeHTTP(w, r)
			return
		}
		keyed(next).ServeHTTP(w, r)
	})
}

func main() {
	r := chi.NewRouter()
	r.With(readScope, writeScope).Get("/both", ok)
	list := []func(http.Handler) http.Handler{readScope, writeScope}
	second := list[1]
	r.With(readScope, second).Get("/second", ok)
	r.With(readScope).Get("/one", ok)

	from := []func(http.Handler) http.Handler{configured(lookup{Key: "query:key"})}
	held := from[0]
	r.With(held).Get("/configured", ok)

	// Here the variable holds writeScope, and the text has the configuration.
	r.With(configured(lookup{Key: "query:key"}), readScope, second).Get("/three", ok)
	// The text has one configuration, and the variable holds another.
	r.With(configured(lookup{Key: "header:key"}), held).Get("/two-keys", ok)
	// It holds another, or one that only logs.
	maybe := logged
	if len(os.Args) > 1 {
		maybe = configured(lookup{Key: "query:key"})
	}
	r.With(configured(lookup{Key: "header:key"}), maybe).Get("/maybe-two", ok)

	// The same path with a verb that is not read: it is reported.
	r.Get("/verbs", ok)
	post := r.With(logged).Post
	post("/verbs", ok)

	gated := chi.NewRouter()
	gated.Get("/status", ok)
	r.Mount("/gated", gate(gated))
	http.ListenAndServe(":8080", r)
}
