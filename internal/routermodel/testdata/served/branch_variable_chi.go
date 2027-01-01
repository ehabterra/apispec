package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }

func A(r chi.Router) { r.Get("/A", h) }
func B(r chi.Router) { r.Get("/B", h) }
func C(r chi.Router) { r.Get("/C", h) }

func on() bool { return os.Getenv("ON") != "" }

func sub(r chi.Router, p string, f func(chi.Router)) { r.Route(p, f) }

// early return: after the if only A
func early(r chi.Router) {
	reg := A
	if on() {
		reg = B
		r.Route("/early-in", func(g chi.Router) { B(g) })
		return
	}
	g := chi.NewRouter()
	reg(g)
	r.Mount("/early", g)
}

// written twice in the if: never B
func twice(r chi.Router) {
	reg := A
	if on() {
		reg = B
		reg = C
	}
	g := chi.NewRouter()
	reg(g)
	r.Mount("/twice", g)
}

func ifelse(r chi.Router) {
	reg := A
	if on() {
		reg = B
	} else {
		reg = C
	}
	g := chi.NewRouter()
	reg(g)
	r.Mount("/ifelse", g)
}

func nested(r chi.Router) {
	reg := A
	if on() {
		if len(os.Args) > 0 {
			reg = B
		}
	}
	g := chi.NewRouter()
	reg(g)
	r.Mount("/nested", g)
}

// panics: B can't reach
func pan(r chi.Router) {
	reg := A
	if len(os.Args) > 99 {
		reg = B
		_ = reg
		panic("no")
	}
	g := chi.NewRouter()
	reg(g)
	r.Mount("/pan", g)
}

func sw(r chi.Router) {
	reg := A
	switch os.Getenv("ON") {
	case "1":
		reg = B
	}
	g := chi.NewRouter()
	reg(g)
	r.Mount("/sw", g)
}

// nested if fully overwrites within the branch
func deep(r chi.Router) {
	reg := A
	if on() {
		reg = B
		if len(os.Args) > 0 {
			reg = C
		} else {
			reg = A
		}
	}
	g := chi.NewRouter()
	reg(g)
	r.Mount("/deep", g)
}

func main() {
	r := chi.NewRouter()
	early(r)
	twice(r)
	ifelse(r)
	nested(r)
	pan(r)
	sw(r)
	deep(r)
	_ = chi.Walk(r, func(m, p string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		println("RT", m, p)
		return nil
	})
	if len(p0) > 0 {
		http.ListenAndServe(":0", r)
	}
}

var p0 string
