package main

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"os"
)

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }
func on() bool                                 { return os.Getenv("ON") != "" }
func earlyA(r chi.Router)                      { r.Get("/A", h) }
func earlyB(r chi.Router)                      { r.Get("/B", h) }
func earlyC(r chi.Router)                      { r.Get("/C", h) }
func d_early(r chi.Router) {
	r.Route("/d/early", func(g chi.Router) {
		reg := earlyA
		if on() {
			reg = earlyB
			return
		}
		reg(g)
	})
	_ = r
}
func m_early(r chi.Router) {
	g := chi.NewRouter()
	reg := earlyA
	if on() {
		reg = earlyB
		return
	}
	reg(g)
	r.Mount("/m/early", g)
	_ = r
}
func twiceA(r chi.Router) { r.Get("/A", h) }
func twiceB(r chi.Router) { r.Get("/B", h) }
func twiceC(r chi.Router) { r.Get("/C", h) }
func d_twice(r chi.Router) {
	r.Route("/d/twice", func(g chi.Router) {
		reg := twiceA
		if on() {
			reg = twiceB
			reg = twiceC
		}
		reg(g)
	})
	_ = r
}
func m_twice(r chi.Router) {
	g := chi.NewRouter()
	reg := twiceA
	if on() {
		reg = twiceB
		reg = twiceC
	}
	reg(g)
	r.Mount("/m/twice", g)
	_ = r
}
func ifelseA(r chi.Router) { r.Get("/A", h) }
func ifelseB(r chi.Router) { r.Get("/B", h) }
func ifelseC(r chi.Router) { r.Get("/C", h) }
func d_ifelse(r chi.Router) {
	r.Route("/d/ifelse", func(g chi.Router) {
		reg := ifelseA
		if on() {
			reg = ifelseB
		} else {
			reg = ifelseC
		}
		reg(g)
	})
	_ = r
}
func m_ifelse(r chi.Router) {
	g := chi.NewRouter()
	reg := ifelseA
	if on() {
		reg = ifelseB
	} else {
		reg = ifelseC
	}
	reg(g)
	r.Mount("/m/ifelse", g)
	_ = r
}
func nestedA(r chi.Router) { r.Get("/A", h) }
func nestedB(r chi.Router) { r.Get("/B", h) }
func nestedC(r chi.Router) { r.Get("/C", h) }
func d_nested(r chi.Router) {
	r.Route("/d/nested", func(g chi.Router) {
		reg := nestedA
		if on() {
			if on() {
				reg = nestedB
			}
		}
		reg(g)
	})
	_ = r
}
func m_nested(r chi.Router) {
	g := chi.NewRouter()
	reg := nestedA
	if on() {
		if on() {
			reg = nestedB
		}
	}
	reg(g)
	r.Mount("/m/nested", g)
	_ = r
}
func panA(r chi.Router) { r.Get("/A", h) }
func panB(r chi.Router) { r.Get("/B", h) }
func panC(r chi.Router) { r.Get("/C", h) }
func d_pan(r chi.Router) {
	r.Route("/d/pan", func(g chi.Router) {
		reg := panA
		if len(os.Args) > 99 {
			reg = panB
			panic("x")
		}
		reg(g)
	})
	_ = r
}
func m_pan(r chi.Router) {
	g := chi.NewRouter()
	reg := panA
	if len(os.Args) > 99 {
		reg = panB
		panic("x")
	}
	reg(g)
	r.Mount("/m/pan", g)
	_ = r
}
func simpleA(r chi.Router) { r.Get("/A", h) }
func simpleB(r chi.Router) { r.Get("/B", h) }
func simpleC(r chi.Router) { r.Get("/C", h) }
func d_simple(r chi.Router) {
	r.Route("/d/simple", func(g chi.Router) {
		reg := simpleA
		if on() {
			reg = simpleB
		}
		reg(g)
	})
	_ = r
}
func m_simple(r chi.Router) {
	g := chi.NewRouter()
	reg := simpleA
	if on() {
		reg = simpleB
	}
	reg(g)
	r.Mount("/m/simple", g)
	_ = r
}
func threeA(r chi.Router) { r.Get("/A", h) }
func threeB(r chi.Router) { r.Get("/B", h) }
func threeC(r chi.Router) { r.Get("/C", h) }
func d_three(r chi.Router) {
	r.Route("/d/three", func(g chi.Router) {
		reg := threeA
		if on() {
			reg = threeB
		} else if len(os.Args) > 5 {
			reg = threeC
		}
		reg(g)
	})
	_ = r
}
func m_three(r chi.Router) {
	g := chi.NewRouter()
	reg := threeA
	if on() {
		reg = threeB
	} else if len(os.Args) > 5 {
		reg = threeC
	}
	reg(g)
	r.Mount("/m/three", g)
	_ = r
}
func afterA(r chi.Router) { r.Get("/A", h) }
func afterB(r chi.Router) { r.Get("/B", h) }
func afterC(r chi.Router) { r.Get("/C", h) }
func d_after(r chi.Router) {
	r.Route("/d/after", func(g chi.Router) {
		reg := afterA
		if on() {
			reg = afterB
		}
		if on() {
			reg = afterC
		}
		reg(g)
	})
	_ = r
}
func m_after(r chi.Router) {
	g := chi.NewRouter()
	reg := afterA
	if on() {
		reg = afterB
	}
	if on() {
		reg = afterC
	}
	reg(g)
	r.Mount("/m/after", g)
	_ = r
}
func main() {
	r := chi.NewRouter()
	d_early(r)
	m_early(r)
	d_twice(r)
	m_twice(r)
	d_ifelse(r)
	m_ifelse(r)
	d_nested(r)
	m_nested(r)
	d_pan(r)
	m_pan(r)
	d_simple(r)
	m_simple(r)
	d_three(r)
	m_three(r)
	d_after(r)
	m_after(r)
	http.ListenAndServe(":0", r)
}
