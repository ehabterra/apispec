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

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /items", remove)
	http.ListenAndServe(":8080", mux)
}
