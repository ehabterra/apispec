// Package main takes middleware from outside the function: a parameter, a field,
// a package variable, a call's result, or a part or copy of one. Nothing here
// was ever read, so on the default config it is quiet and --strict passes
// (#1044 is what would read them). The /w- routes are the contrast: the same
// shapes made in the function, whose own code hides what they hold, and a guard
// beside a value from outside. Those are reported (#996).
package main

import (
	"net/http"
	"os"

	"auth-outside-mw-chi/auth"

	"github.com/go-chi/chi/v5"
)

type H = func(http.Handler) http.Handler

func h(w http.ResponseWriter, r *http.Request) {}
func cond() bool                               { return os.Getenv("X") != "" }
func opts() []H                                { return []H{auth.Log()} }
func fill(l []H)                               { l[0] = auth.Bearer() }

type cfg struct {
	mws []H
	by  map[string]H
}

var pkgList = []H{auth.Log()}
var pkgMap = map[string]H{"a": auth.Log()}

func f1(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := mws
		_ = l
		for _, m := range mws {
			g.Use(m) // @q-param
		}
		g.Get("/q-param", h)
	})
	r.Get("/q-param-sib", h)
}
func f2(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := mws
		for _, m := range l {
			g.Use(m) // @q-param-copy
		}
		g.Get("/q-param-copy", h)
	})
	r.Get("/q-param-copy-sib", h)
}
func f3(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		for _, m := range c.mws {
			g.Use(m) // @q-field
		}
		g.Get("/q-field", h)
	})
	r.Get("/q-field-sib", h)
}
func f4(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := c.mws
		for _, m := range l {
			g.Use(m) // @q-field-copy
		}
		g.Get("/q-field-copy", h)
	})
	r.Get("/q-field-copy-sib", h)
}
func f5(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		for _, m := range pkgList {
			g.Use(m) // @q-pkg
		}
		g.Get("/q-pkg", h)
	})
	r.Get("/q-pkg-sib", h)
}
func f6(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		for _, m := range opts() {
			g.Use(m) // @q-call
		}
		g.Get("/q-call", h)
	})
	r.Get("/q-call-sib", h)
}
func f7(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := opts()
		for _, m := range l {
			g.Use(m) // @q-call-copy
		}
		g.Get("/q-call-copy", h)
	})
	r.Get("/q-call-copy-sib", h)
}
func f8(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := append(mws, auth.Log())
		for _, m := range l {
			g.Use(m) // @q-param-append
		}
		g.Get("/q-param-append", h)
	})
	r.Get("/q-param-append-sib", h)
}
func f9(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := []H{auth.Log()}
		l = append(l, mws...)
		for _, m := range l {
			g.Use(m) // @q-std-plus-param
		}
		g.Get("/q-std-plus-param", h)
	})
	r.Get("/q-std-plus-param-sib", h)
}
func f10(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := []H{}
		for _, o := range mws {
			l = append(l, o)
		}
		for _, m := range l {
			g.Use(m) // @q-loop-param
		}
		g.Get("/q-loop-param", h)
	})
	r.Get("/q-loop-param-sib", h)
}
func f11(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := []H{}
		for i := 0; i < 2; i++ {
			l = append(l, auth.Log())
		}
		for _, m := range l {
			g.Use(m) // @q-loop-log
		}
		g.Get("/q-loop-log", h)
	})
	r.Get("/q-loop-log-sib", h)
}
func f12(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		m := mws[0]
		g.Use(m) // @q-index-param
		g.Get("/q-index-param", h)
	})
	r.Get("/q-index-param-sib", h)
}
func f13(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		m := c.by["a"]
		g.Use(m) // @q-map-field
		g.Get("/q-map-field", h)
	})
	r.Get("/q-map-field-sib", h)
}
func f14(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		m := pkgMap["a"]
		g.Use(m) // @q-map-pkg
		g.Get("/q-map-pkg", h)
	})
	r.Get("/q-map-pkg-sib", h)
}
func f15(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		if m, ok := c.by["a"]; ok {
			g.Use(m) // @q-map-field-ok
		}
		g.Get("/q-map-field-ok", h)
	})
	r.Get("/q-map-field-ok-sib", h)
}
func f16(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		for _, m := range mws {
			m := m
			g.Use(m) // @q-shadow-param
		}
		g.Get("/q-shadow-param", h)
	})
	r.Get("/q-shadow-param-sib", h)
}
func f17(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		for _, m := range mws[1:] {
			g.Use(m) // @q-reslice-param
		}
		g.Get("/q-reslice-param", h)
	})
	r.Get("/q-reslice-param-sib", h)
}
func f18(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := append(mws, auth.Bearer())
		if cond() {
			l = nil
		}
		for _, m := range l {
			g.Use(m) // @w-param-guard
		}
		g.Get("/w-param-guard", h)
	})
	r.Get("/w-param-guard-sib", h)
}
func f19(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := []H{}
		for i := 0; i < 2; i++ {
			l = append(l, auth.Bearer())
		}
		for _, m := range l {
			g.Use(m) // @w-loop-guard
		}
		g.Get("/w-loop-guard", h)
	})
	r.Get("/w-loop-guard-sib", h)
}
func f20(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := append(mws, auth.Bearer())
		for _, m := range l {
			g.Use(m) // @w-param-plus-guard
		}
		g.Get("/w-param-plus-guard", h)
	})
	r.Get("/w-param-plus-guard-sib", h)
}
func f21(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := []H{auth.Log()}
		l[0] = auth.Bearer()
		for _, m := range l {
			g.Use(m) // @w-store
		}
		g.Get("/w-store", h)
	})
	r.Get("/w-store-sib", h)
}
func f22(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := []H{auth.Log()}
		fill(l)
		for _, m := range l {
			g.Use(m) // @w-fill
		}
		g.Get("/w-fill", h)
	})
	r.Get("/w-fill-sib", h)
}
func f23(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := []H{auth.Bearer()}
		m := l[0]
		g.Use(m) // @w-index
		g.Get("/w-index", h)
	})
	r.Get("/w-index-sib", h)
}
func f24(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := map[string]H{"a": auth.Bearer()}
		m := l["a"]
		g.Use(m) // @w-map
		g.Get("/w-map", h)
	})
	r.Get("/w-map-sib", h)
}
func f25(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		l := []H{auth.Log(), auth.Bearer()}
		for _, m := range l[1:] {
			g.Use(m) // @w-reslice
		}
		g.Get("/w-reslice", h)
	})
	r.Get("/w-reslice-sib", h)
}
func f26(r chi.Router, c cfg, mws ...H) {
	r.Group(func(g chi.Router) {
		a, b := auth.Log(), auth.Log()
		for i := 0; i < 2; i++ {
			a = b
			b = a
		}
		g.Use(a) // @w-cycle
		g.Get("/w-cycle", h)
	})
	r.Get("/w-cycle-sib", h)
}

// Two middleware handed in and applied one by one: ordinary plumbing.
func setup(r chi.Router, mws ...H) {
	for _, mw := range mws {
		r.Use(mw) // @setup
	}
}

func setupApp() {
	e := chi.NewRouter()
	setup(e, auth.Log(), auth.Log2())
	e.Get("/setup", h)
}

func main() {
	r := chi.NewRouter()
	f1(r, cfg{}, auth.Log())
	f2(r, cfg{}, auth.Log())
	f3(r, cfg{}, auth.Log())
	f4(r, cfg{}, auth.Log())
	f5(r, cfg{}, auth.Log())
	f6(r, cfg{}, auth.Log())
	f7(r, cfg{}, auth.Log())
	f8(r, cfg{}, auth.Log())
	f9(r, cfg{}, auth.Log())
	f10(r, cfg{}, auth.Log())
	f11(r, cfg{}, auth.Log())
	f12(r, cfg{}, auth.Log())
	f13(r, cfg{}, auth.Log())
	f14(r, cfg{}, auth.Log())
	f15(r, cfg{}, auth.Log())
	f16(r, cfg{}, auth.Log())
	f17(r, cfg{}, auth.Log())
	f18(r, cfg{}, auth.Log())
	f19(r, cfg{}, auth.Log())
	f20(r, cfg{}, auth.Log())
	f21(r, cfg{}, auth.Log())
	f22(r, cfg{}, auth.Log())
	f23(r, cfg{}, auth.Log())
	f24(r, cfg{}, auth.Log())
	f25(r, cfg{}, auth.Log())
	f26(r, cfg{}, auth.Log())
	setupApp()
	_ = http.ListenAndServe(":8080", r)
}
