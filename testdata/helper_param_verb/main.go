// Issue #694: an HTTP verb that reaches the registration as a helper's
// parameter. The verb is resolved through the caller's argument at each call
// site; a value that names no verb (or is only known at runtime) keeps the
// default.
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/mux"
)

const verbDel = "DELETE"

func h(w http.ResponseWriter, r *http.Request) {}

// muxVerbFirst puts the verb at the head of the chain.
func muxVerbFirst(r *mux.Router, m string, path string) {
	r.Methods(m).Path(path).HandlerFunc(h)
}

// muxVerbLast puts the verb at the tail of the chain.
func muxVerbLast(r *mux.Router, m string, path string) {
	r.HandleFunc(path, h).Methods(m)
}

// muxFixedFirst is the issue's shape: only the verb is the caller's.
func muxFixedFirst(r *mux.Router, m string) {
	r.Methods(m).Path("/fixedfirst").HandlerFunc(h)
}

// muxFixedLast keeps the path literal with the verb at the tail.
func muxFixedLast(r *mux.Router, m string) {
	r.HandleFunc("/fixedlast", h).Methods(m)
}

// muxForward forwards the verb one helper deeper.
func muxForward(r *mux.Router, verb string, path string) {
	muxVerbFirst(r, verb, path)
}

// chiVerb registers through chi's r.Method(verb, path, h).
func chiVerb(r chi.Router, m string, path string) {
	r.Method(m, path, http.HandlerFunc(h))
}

// chiVerbFunc registers through chi's r.MethodFunc(verb, path, fn).
func chiVerbFunc(r chi.Router, m string, path string) {
	r.MethodFunc(m, path, h)
}

func muxRoutes() *mux.Router {
	r := mux.NewRouter()

	muxVerbFirst(r, "DELETE", "/paramverb")

	// One helper, two invocations: each documents its own caller's verb.
	muxVerbFirst(r, "PUT", "/twice/put")
	muxVerbFirst(r, "PATCH", "/twice/patch")
	muxVerbLast(r, "PUT", "/same")
	muxVerbLast(r, "PATCH", "/same")

	muxVerbFirst(r, verbDel, "/constverb")
	muxForward(r, "GET", "/forwarded")
	muxForward(r, "GET", "/forwarded2")

	muxFixedFirst(r, "PUT")
	muxFixedFirst(r, "PATCH")
	muxFixedLast(r, "PUT")
	muxFixedLast(r, "PATCH")

	// Honest: neither names a verb, so the default stays.
	muxVerbFirst(r, "everything", "/notverb")
	muxVerbFirst(r, os.Getenv("M"), "/runtimeverb")
	return r
}

func chiRoutes() chi.Router {
	r := chi.NewRouter()

	chiVerb(r, "DELETE", "/chiverb")
	chiVerb(r, "PUT", "/chitwice")
	chiVerb(r, "PATCH", "/chitwice")
	chiVerbFunc(r, verbDel, "/chiconst")

	chiVerb(r, "everything", "/chinotverb")
	chiVerb(r, os.Getenv("M"), "/chiruntimeverb")
	return r
}

func main() {
	go func() { _ = http.ListenAndServe(":8081", chiRoutes()) }()
	_ = http.ListenAndServe(":8080", muxRoutes())
}
