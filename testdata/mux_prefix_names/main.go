// A prefix that is not known beside a path parameter of the same name.
package main

import (
	"net/http"
	"os"

	"github.com/gorilla/mux"
)

func h(w http.ResponseWriter, r *http.Request) { _ = mux.Vars(r)["base"]; w.WriteHeader(204) }

func base() string { return os.Getenv("BASE") }

func main() {
	r := mux.NewRouter()
	r.Methods("GET").PathPrefix("/a/{base}").PathPrefix(base()).HandlerFunc(h)
	r.Methods("GET").PathPrefix("/b").PathPrefix(base()).PathPrefix("/{base}").HandlerFunc(h)
	r.Methods("GET").PathPrefix("/c").PathPrefix(base()).PathPrefix(base()).HandlerFunc(h)
	s := r.PathPrefix("/d/{base}").Subrouter()
	s.Methods("GET").PathPrefix(base()).HandlerFunc(h)

	// The place of this one is not known at all: reported, not documented.
	u := r.PathPrefix(base()).Subrouter()
	u.Methods("PUT").PathPrefix(base()).HandlerFunc(h)
	_ = http.ListenAndServe(":3000", r)
}
