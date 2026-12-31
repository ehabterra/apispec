// Package main mounts net/http routers passed through http.Handler parameters
// and return types behind http.StripPrefix (issue #1249).
package main

import "net/http"

func h(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func users() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /users", h)
	return m
}

func versioned(sub http.Handler) http.Handler {
	m := http.NewServeMux()
	m.Handle("/v/", http.StripPrefix("/v", sub))
	return m
}

func mount(m *http.ServeMux, prefix string, sub http.Handler) {
	m.Handle(prefix+"/", http.StripPrefix(prefix, sub))
}

func main() {
	m := http.NewServeMux()
	m.Handle("/a/", http.StripPrefix("/a", versioned(users())))
	m.Handle("/direct/", http.StripPrefix("/direct", users()))
	mount(m, "/m-router", users())
	mount(m, "/m-files", http.FileServer(http.Dir(".")))
	_ = http.ListenAndServe(":8080", m)
}
