// Package main registers on a router through a local function variable inside
// the helper that returns the router, so the mount in main gives the prefix.
package main

import "net/http"

func h(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func registerDeep(m *http.ServeMux) { m.HandleFunc("GET /deep", h) }

func sub() *http.ServeMux {
	m := http.NewServeMux()
	f := registerDeep
	f(m)
	return m
}

// unknown registers on a router read from a field, which no mount reaches.
type app struct{ mux *http.ServeMux }

func registerLost(m *http.ServeMux) { m.HandleFunc("GET /lost", h) }

func unknown(a *app) {
	f := registerLost
	f(a.mux)
}

func main() {
	root := http.NewServeMux()
	root.Handle("/v/", http.StripPrefix("/v", sub()))
	unknown(&app{})
	_ = http.ListenAndServe(":8080", root)
}
