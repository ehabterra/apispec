// Package main reuses one variable for more than one route group (#1053): a
// route registered on the variable is documented under the group the variable
// held at the registration, not the one it holds last. Cases, each with its own
// prefix: a plain reuse (/plain1, /plain2), a reuse carried round a loop (the
// registration in the body sees each router in turn: documented under both), a
// reuse in one branch only (one mount, so one path), a nested group made from a reused
// variable, the group kept in a field, and a := that shadows it in an inner
// block.
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

func cond() bool { return os.Getenv("X") != "" }

func h(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) }

type app struct{ s chi.Router }

func plain(r chi.Router) {
	s := chi.NewRouter()
	s.Get("/x", h)
	r.Mount("/plain1", s)
	s = chi.NewRouter()
	s.Get("/y", h)
	r.Mount("/plain2", s)
}

func loop(r chi.Router) {
	s := chi.NewRouter()
	for i := 0; i < 2; i++ {
		s.Get("/in", h)
		r.Mount("/loop1", s)
		s = chi.NewRouter()
	}
	r.Mount("/loop2", s)
}

func branch(r chi.Router) {
	s := chi.NewRouter()
	if cond() {
		s = chi.NewRouter()
	}
	s.Get("/x", h)
	r.Mount("/branch", s)
}

func nested(r chi.Router) {
	s := chi.NewRouter()
	t := chi.NewRouter()
	t.Get("/x", h)
	s.Mount("/t", t)
	r.Mount("/nested1", s)
	s = chi.NewRouter()
	u := chi.NewRouter()
	u.Get("/y", h)
	s.Mount("/u", u)
	r.Mount("/nested2", s)
}

func field(r chi.Router) {
	a := &app{}
	a.s = chi.NewRouter()
	a.s.Get("/x", h)
	r.Mount("/field1", a.s)
	a.s = chi.NewRouter()
	a.s.Get("/y", h)
	r.Mount("/field2", a.s)
}

func shadow(r chi.Router) {
	s := chi.NewRouter()
	s.Get("/x", h)
	r.Mount("/shadow1", s)
	{
		s := chi.NewRouter()
		s.Get("/y", h)
		r.Mount("/shadow2", s)
	}
	s.Get("/z", h)
}

// sub mounts a router on a new one and returns that.
func sub(r *chi.Mux, prefix string) *chi.Mux {
	outer := chi.NewRouter()
	outer.Mount(prefix, r)
	return outer
}

// The variable's next value is a helper's, made from the one it holds. What the
// helper does to it is not followed per write, and the mount below still counts.
func handedBack(r chi.Router) {
	s := chi.NewRouter()
	s.Get("/x", h)
	s = sub(s, "/sub")
	s.Get("/y", h)
	r.Mount("/back", s)
}

func main() {
	r := chi.NewRouter()
	plain(r)
	loop(r)
	branch(r)
	nested(r)
	field(r)
	shadow(r)
	handedBack(r)
	// The variable is reassigned in main itself, the entry function.
	s := chi.NewRouter()
	s.Get("/x", h)
	r.Mount("/m4a", s)
	s = chi.NewRouter()
	s.Get("/y", h)
	r.Mount("/m4b", s)
	_ = http.ListenAndServe(":8080", r)
}
