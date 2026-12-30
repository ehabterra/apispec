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
	// Each read below runs on more verbs than the arm beside it names.
	mixedLabels(r)
	initializers(r)
	fallsThrough(r)
	if token == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	next.ServeHTTP(w, r)
}

var configured = http.MethodGet

// mixedLabels has a label only the running program knows, so any verb may enter.
func mixedLabels(r *http.Request) {
	switch r.Method {
	case http.MethodPost, configured:
		_ = r.Header.Get("X-Mixed")
	}
}

// initializers reads ahead of the guarded blocks, in initializers and
// conditions that share a line with a block or precede it.
func initializers(r *http.Request) {
	if v := r.Header.Get("X-Init"); r.Method == http.MethodPost {
		_ = v
	}
	if r.Method == http.MethodDelete {
		return
	} else if v := r.Header.Get("X-Else-Init"); r.Method == http.MethodPost {
		_ = v
	}
	if r.Method == http.MethodPost &&
		r.Header.Get("X-Cond") != "" {
		return
	}
	switch v := r.Header.Get("X-Switch-Init"); r.Method {
	case http.MethodPost:
		_ = v
	}
}

// fallsThrough enters the DELETE case from the POST one as well.
func fallsThrough(r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		fallthrough
	case http.MethodDelete:
		_ = r.Header.Get("X-Fall")
	}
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
