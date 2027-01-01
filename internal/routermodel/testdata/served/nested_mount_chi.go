package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }

func mount(r chi.Router, p string, s http.Handler) { r.Mount(p, s) }
func users() chi.Router                            { r := chi.NewRouter(); r.Get("/users", h); return r }
func items() chi.Router                            { r := chi.NewRouter(); r.Get("/items", h); r.Post("/items", h); return r }

func same() chi.Router {
	v := chi.NewRouter()
	mount(v, "/v", users())
	return v
}

func main() {
	r := chi.NewRouter()
	// same prefix nested in itself
	in := chi.NewRouter()
	mount(in, "/v1", users())
	mount(r, "/v1", in)
	// two siblings below one level
	s := chi.NewRouter()
	mount(s, "/u", users())
	mount(s, "/i", items())
	s.Get("/own", h)
	mount(r, "/s", s)
	// one router mounted at two places through the helper
	sh := chi.NewRouter()
	mount(sh, "/deep", items())
	mount(r, "/p1", sh)
	mount(r, "/p2", sh)
	// constructor
	mount(r, "/c", same())
	// inside a group and a route
	r.Route("/api", func(a chi.Router) { mount(a, "/x", same()) })
	r.Group(func(a chi.Router) { mount(a, "/y", same()) })
	_ = chi.Walk(r, func(m, p string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		println("RT", m, p)
		return nil
	})
	if len(p0) > 0 {
		http.ListenAndServe(":0", r)
	}
}

var p0 string
