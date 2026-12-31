// Package main rewrites r.Method after the route was matched, so the verb of a
// route no longer says which arm its requests enter.
package main

import (
	"log"
	"net/http"
)

func override(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			r.Method = http.MethodDelete
		}
		if r.Method == http.MethodDelete {
			_ = r.Header.Get("X-Rewritten")
		}
		next.ServeHTTP(w, r)
	})
}

func post(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }

func main() {
	wrap := func(fn http.HandlerFunc) http.Handler {
		return override(fn)
	}

	mux := http.NewServeMux()
	mux.Handle("POST /items", wrap(post))
	log.Fatal(http.ListenAndServe(":8080", mux))
}
