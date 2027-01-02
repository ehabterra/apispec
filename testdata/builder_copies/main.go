// Package main answers through a builder chain from several places in one
// handler (issue #1297): each place is one response, however long its chain.
package main

import (
	"net/http"

	"github.com/ehabterra/apispec/testdata/builder_copies/resp"
)

func remove(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("token") == "" {
		resp.Fail(w, r, http.StatusUnauthorized)
		return
	}
	if q.Get("user") == "" {
		resp.Fail(w, r, http.StatusForbidden)
		return
	}
	if q.Get("id") == "" {
		resp.Fail(w, r, http.StatusBadRequest)
		return
	}
	if q.Get("id") == "0" {
		resp.Fail(w, r, http.StatusNotFound)
		return
	}
	resp.NoContent(w, r)
}

// admin holds routes that a handler adds to.
var admin = http.NewServeMux()

// mount sets up a route and answers through a chain. A function that sets up
// routes keeps every listing of its chains' links, which carry what is chained
// onto a registration.
func mount(w http.ResponseWriter, r *http.Request) {
	admin.HandleFunc("GET /users", ping)
	resp.New(w, r).WithStatus(http.StatusAccepted).WithHeader("X-A", "1").Write()
}

func ping(http.ResponseWriter, *http.Request) {}

// guard answers through a chain before it lets a request past.
func guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			resp.Fail(w, r, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func list(w http.ResponseWriter, r *http.Request) { resp.NoContent(w, r) }

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /items", remove)
	mux.HandleFunc("GET /items", guard(list))
	mux.HandleFunc("POST /mount", mount)
	mux.Handle("/admin/", http.StripPrefix("/admin", admin))
	http.ListenAndServe(":8080", mux)
}
