// Package main reads a parameter in one r.Method arm only, inside a middleware
// wired through a function variable: each operation documents what its own verb
// reads.
package main

import (
	"log"
	"net/http"
)

type auth struct{}

func (a *auth) validate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.serve(w, r, next)
	})
}

// serve takes the token from the form of a POST and from a header otherwise.
func (a *auth) serve(w http.ResponseWriter, r *http.Request, next http.Handler) {
	_ = r.Header.Get("X-Request-ID")

	var token string
	if r.Method == http.MethodPost {
		token = r.FormValue("T")
	} else {
		token = r.Header.Get("Authorization")
	}
	switch r.Method {
	case http.MethodDelete:
		confirm(r)
	default:
		_ = r.Header.Get("X-Trace")
	}
	if token == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	next.ServeHTTP(w, r)
}

// confirm is only reached from the DELETE arm, so what it reads is DELETE's.
func confirm(r *http.Request) {
	_ = r.Header.Get("X-Confirm")
}

func get(w http.ResponseWriter, r *http.Request)    { w.WriteHeader(http.StatusOK) }
func post(w http.ResponseWriter, r *http.Request)   { w.WriteHeader(http.StatusOK) }
func remove(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
func anyVerb(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}

func main() {
	a := &auth{}
	wrap := func(fn http.HandlerFunc) http.Handler {
		return a.validate(fn)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /items", wrap(get))
	mux.Handle("POST /items", wrap(post))
	mux.Handle("DELETE /items", wrap(remove))
	// No verb: any of them may arrive, so nothing is left out.
	mux.Handle("/any", wrap(anyVerb))
	log.Fatal(http.ListenAndServe(":8080", mux))
}
