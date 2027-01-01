package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func auth(n http.Handler) http.Handler          { return n }
func log(n http.Handler) http.Handler           { return n }
func h(w http.ResponseWriter, r *http.Request)  { w.WriteHeader(204) }
func h2(w http.ResponseWriter, r *http.Request) { w.WriteHeader(202) }

// two verbs on one held router
func crud(r chi.Router, p string) {
	q := r.With(auth)
	q.Get(p, h)
	q.Post(p, h2)
}

// held value, group callback
func grp(r chi.Router, p string) {
	q := r.With(auth)
	q.Group(func(g chi.Router) { g.Get(p+"/in", h) })
	q.Route(p, func(g chi.Router) { g.Get("/route", h) })
}

// returned With (same on main)
func ret(r chi.Router) chi.Router   { return r.With(log) }
func useRet(r chi.Router, p string) { q := ret(r); q.Get(p, h) }

// conditional held
func cond(r chi.Router, p string, a bool) {
	q := r
	if a {
		q = r.With(auth)
	}
	q.Get(p, h)
}

// fixed path + variable path
func mixed(r chi.Router, p string) {
	q := r.With(auth)
	q.Get("/fixed", h)
	q.Get(p, h)
}

type api struct{ r chi.Router }

func (a api) reg(p string) { q := a.r.With(auth); q.Delete(p, h) }

func main() {
	r := chi.NewRouter()
	crud(r, "/users")
	crud(r, "/orders")
	grp(r, "/g1")
	grp(r, "/g2")
	useRet(r, "/ret/a")
	useRet(r, "/ret/b")
	cond(r, "/c1", true)
	cond(r, "/c2", false)
	mixed(r, "/m1")
	mixed(r, "/m2")
	a := api{r}
	a.reg("/d1")
	a.reg("/d2")
	r.Route("/v1", func(s chi.Router) { crud(s, "/in"); crud(s, "/in2") })
	r.Route("/v2", func(s chi.Router) { crud(s, "/in") })
	for _, p := range []string{"/l1", "/l2"} {
		crud(r, p)
	}
	_ = chi.Walk(r, func(m, p string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		println("RT", m, p)
		return nil
	})
	if len(p0) > 0 {
		http.ListenAndServe(":0", r)
	}
}

var p0 string
