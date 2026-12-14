package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

// This file sorts first on purpose: detection makes the first framework it
// sees the primary one, so gorilla/mux leads and gin merges in as a secondary.

// adminReport streams a CSV through the stdlib header map: the primary's own
// Content-Type write and response header must survive the merge unchanged.
func adminReport(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("X-Report-Id", "r-1")
	_, _ = w.Write([]byte("users,orders\n"))
}

func adminRouter() *mux.Router {
	m := mux.NewRouter()
	m.HandleFunc("/admin/report", adminReport).Methods(http.MethodGet)
	return m
}
