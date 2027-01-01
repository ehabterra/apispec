// Package main fills routers through function variables in helpers that return
// them. Where such a router is mounted decides whether its paths are complete.
package main

import "net/http"

func h(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func registerDeep(m *http.ServeMux)   { m.HandleFunc("GET /deep", h) }
func registerNamed(m *http.ServeMux)  { m.HandleFunc("GET /named", h) }
func registerRoot(m *http.ServeMux)   { m.HandleFunc("GET /root", h) }
func registerServed(m *http.ServeMux) { m.HandleFunc("GET /served", h) }
func registerStored(m *http.ServeMux) { m.HandleFunc("GET /stored", h) }
func registerShared(m *http.ServeMux) { m.HandleFunc("GET /shared", h) }
func registerListed(m *http.ServeMux) { m.HandleFunc("GET /listed", h) }

func deep() *http.ServeMux {
	m := http.NewServeMux()
	register := registerDeep
	register(m)
	return m
}

func named() (m *http.ServeMux) {
	m = http.NewServeMux()
	register := registerNamed
	register(m)
	return
}

func atRoot() *http.ServeMux {
	m := http.NewServeMux()
	register := registerRoot
	register(m)
	return m
}

// server keeps a router that is only served: its paths are complete.
type server struct{ handler *http.ServeMux }

func newServer() *server {
	m := http.NewServeMux()
	register := registerServed
	register(m)
	return &server{handler: m}
}

// module keeps a router that another function mounts from the field: the prefix
// is not found, and the route is reported.
type module struct{ routes *http.ServeMux }

func newModule() *module {
	m := http.NewServeMux()
	register := registerStored
	register(m)
	return &module{routes: m}
}

// listed keeps its router in a slice, where it cannot be followed.
func listed() []*http.ServeMux {
	m := http.NewServeMux()
	register := registerListed
	register(m)
	return []*http.ServeMux{m}
}

func main() {
	root := http.NewServeMux()
	root.Handle("/v/", http.StripPrefix("/v", deep()))
	n := named()
	root.Handle("/n/", http.StripPrefix("/n", n))
	root.Handle("/", atRoot())

	mod := newModule()
	root.Handle("/m/", http.StripPrefix("/m", mod.routes))
	for _, m := range listed() {
		root.Handle("/l/", http.StripPrefix("/l", m))
	}

	// The mux of net/http can be mounted anywhere.
	shared := http.DefaultServeMux
	register := registerShared
	register(shared)
	root.Handle("/d/", http.StripPrefix("/d", http.DefaultServeMux))

	go func() { _ = http.ListenAndServe(":8081", newServer().handler) }()
	_ = http.ListenAndServe(":8080", root)
}
