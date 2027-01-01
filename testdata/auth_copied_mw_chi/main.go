// Package main copies a middleware variable before chi uses it: per route
// (`With`), on a router (`Use`) inside a Group or Route callback and on a
// mounted sub-router. A copy is what its source held where it was made (#996).
// Each case is a function of its own with an open sibling route.
package main

import (
	"net/http"
	"os"

	"auth-copied-mw-chi/auth"

	"github.com/go-chi/chi/v5"
)

type mw = func(http.Handler) http.Handler

func h(w http.ResponseWriter, r *http.Request) {}

func cond() bool { return os.Getenv("X") != "" }

// --- resolved ---------------------------------------------------------------

func copies(r chi.Router) {
	src := auth.Bearer()
	r.With(src).Get("/direct", h)
	cp := src
	r.With(cp).Get("/copy", h)
	cp2 := cp
	r.With(cp2).Get("/copy2", h)
	var vc = src
	r.With(vc).Get("/copy-var", h)
	var vt mw = src
	r.With(vt).Get("/copy-typed", h)
	r.Get("/copies-open", h)
}

func openCopy(r chi.Router) {
	open := auth.Log()
	oc := open
	r.With(oc).Get("/copy-open", h)
	r.With(open).Get("/open-open", h)
}

func snapshot(r chi.Router) {
	re := auth.Bearer()
	before := re
	re = auth.Log()
	r.With(before).Get("/snap-guarded", h)
	r.With(re).Get("/snap-open", h)
	r.Get("/snap-sibling", h)
}

func swap(r chi.Router) {
	a, b := auth.Bearer(), auth.Log()
	a, b = b, a
	r.With(a).Get("/swap-open", h)
	r.With(b).Get("/swap-guarded", h)
}

func inLiteral(r chi.Router) {
	src := auth.Bearer()
	func() {
		in := src
		r.With(in).Get("/lit-copy", h)
	}()
	r.Get("/lit-sibling", h)
}

func sameSecurity(r chi.Router) {
	b := auth.Bearer()
	if cond() {
		b = auth.Bearer2()
	}
	cp := b
	r.With(cp).Get("/same", h)
	r.Get("/same-sibling", h)
}

// `Use` in a Group callback, in a Route callback and on a mounted sub-router.
func useGroup(r chi.Router) {
	src := auth.Bearer()
	cp := src
	r.Group(func(g chi.Router) {
		g.Use(cp)
		g.Get("/group", h)
	})
	r.Get("/group-sibling", h)
}

func useRoute(r chi.Router) {
	src := auth.Bearer()
	cp := src
	r.Route("/route", func(sr chi.Router) {
		sr.Use(cp)
		sr.Get("/x", h)
	})
	r.Get("/route-sibling", h)
}

func useMount(r chi.Router) {
	src := auth.Bearer()
	cp := src
	sub := chi.NewRouter()
	sub.Use(cp)
	sub.Get("/x", h)
	r.Mount("/mount", sub)
	r.Get("/mount-sibling", h)
}

func paramCopy(r chi.Router, p mw) {
	r.With(p).Get("/param-direct", h)
	m := p
	r.With(m).Get("/param-copy", h)
	r.Get("/param-sibling", h)
}

func rangePerRoute(r chi.Router) {
	src := auth.Bearer()
	for _, m := range []mw{auth.Log(), src} {
		r.With(m).Get("/range-lit", h)
	}
	list := []mw{auth.Log(), src}
	for _, m := range list {
		r.With(m).Get("/range-var", h)
	}
	logs := []mw{auth.Log(), auth.Log2()}
	for _, m := range logs {
		r.With(m).Get("/range-open", h)
	}
	r.Get("/range-sibling", h)
}

// `Use` directly in the loop applies every element.
func useRange(r chi.Router) {
	src := auth.Bearer()
	list := []mw{auth.Log(), src}
	r.Group(func(g chi.Router) {
		for _, m := range list {
			g.Use(m)
		}
		g.Get("/guse/all", h)
	})
	r.Get("/guse-sibling", h)
}

func useRangeOpen(r chi.Router) {
	r.Group(func(g chi.Router) {
		for _, m := range []mw{auth.Log(), auth.Log2()} {
			g.Use(m) // @guse-open
		}
		g.Get("/guse-open/all", h)
	})
}

// --- cannot be read: reported ------------------------------------------------

func branch(r chi.Router) {
	src := auth.Bearer()
	br := auth.Log()
	if cond() {
		br = src
	}
	cp := br
	r.With(cp).Get("/u-branch", h)
	r.Get("/u-branch-sibling", h)
}

func useConditional(r chi.Router) {
	list := []mw{auth.Log(), auth.Bearer()}
	r.Group(func(g chi.Router) {
		for _, m := range list {
			if cond() {
				g.Use(m) // @u-cond
			}
		}
		g.Get("/u-cond/x", h)
	})
	r.Get("/u-cond-sibling", h)
}

func heldList(r chi.Router, list []mw) {
	for _, m := range list {
		r.With(m).Get("/u-held", h)
	}
	r.Get("/u-held-sibling", h)
}

func index(r chi.Router) {
	list := []mw{auth.Bearer()}
	ix := list[0]
	r.With(ix).Get("/u-index", h)
	r.Get("/u-index-sibling", h)
}

func cycle(r chi.Router) {
	a, b := auth.Log(), auth.Log()
	for i := 0; i < 2; i++ {
		a = b
		b = a
	}
	r.With(a).Get("/u-cycle", h)
	r.Get("/u-cycle-sibling", h)
}

// --- used as they are: unchanged ----------------------------------------------

type deps struct{ mw mw }

var pkgMW = auth.Bearer()

// --- lists changed in place, and lists spread into Use --------------------

// A list stored into after it was written is not what it was written with: in
// place, through a helper, or through an alias.
func storedGuard(r chi.Router) {
	l := []mw{auth.Log()}
	l[0] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @l-store
		}
		g.Get("/l-store", h)
	})
	r.Get("/l-store-sibling", h)
}

func storedOpen(r chi.Router) {
	l := []mw{auth.Bearer()}
	l[0] = auth.Log()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @l-store-open
		}
		g.Get("/l-store-open", h)
	})
	r.Get("/l-store-open-sibling", h)
}

func fill(l []mw) { l[0] = auth.Bearer() }

func storedByHelper(r chi.Router) {
	l := []mw{auth.Log()}
	fill(l)
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @l-fill
		}
		g.Get("/l-fill", h)
	})
	r.Get("/l-fill-sibling", h)
}

func storedByAlias(r chi.Router) {
	l := []mw{auth.Log()}
	l2 := l
	l2[0] = auth.Bearer()
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m) // @l-alias
		}
		g.Get("/l-alias", h)
	})
	r.Get("/l-alias-sibling", h)
}

func storedPerRoute(r chi.Router) {
	l := []mw{auth.Log()}
	l[0] = auth.Bearer()
	for _, m := range l {
		r.With(m).Get("/l-store-route", h)
	}
	r.Get("/l-store-route-sibling", h)
}

func unchangedList(r chi.Router) {
	l := []mw{auth.Log(), auth.Bearer()}
	r.Group(func(g chi.Router) {
		for _, m := range l {
			g.Use(m)
		}
		g.Get("/l-same", h)
	})
	r.Get("/l-same-sibling", h)
}

// A list of middleware that guards nothing, ranged over into Use or With: ordinary
// code, and nothing to report with the default config.
func spreadStd(r chi.Router) {
	std := []mw{auth.Log(), auth.Log2()}
	r.Group(func(g chi.Router) {
		for _, m := range std {
			g.Use(m) // @sp-std
		}
		g.Get("/sp-std", h)
	})
	r.Get("/sp-std-sibling", h)
}

func spreadAppended(r chi.Router) {
	std := []mw{auth.Log()}
	if cond() {
		std = append(std, auth.Log2())
	}
	r.Group(func(g chi.Router) {
		for _, m := range std {
			g.Use(m) // @sp-app
		}
		g.Get("/sp-app", h)
	})
	r.Get("/sp-app-sibling", h)
}

// A listed that holds a guard applies it.
func spreadAuth(r chi.Router) {
	std := []mw{auth.Log(), auth.Bearer()}
	r.Group(func(g chi.Router) {
		for _, m := range std {
			g.Use(m) // @sp-auth
		}
		g.Get("/sp-auth", h)
	})
	r.Get("/sp-auth-sibling", h)
}

// A guard added on one path may or may not be there: reported, not guessed.
func spreadAuthMaybe(r chi.Router) {
	std := []mw{auth.Log()}
	if cond() {
		std = append(std, auth.Bearer())
	}
	r.Group(func(g chi.Router) {
		for _, m := range std {
			g.Use(m) // @sp-maybe
		}
		g.Get("/sp-maybe", h)
	})
	r.Get("/sp-maybe-sibling", h)
}

func direct(r chi.Router) {
	d := deps{mw: auth.Bearer()}
	r.With(d.mw).Get("/field-direct", h)
	dm := d.mw
	r.With(dm).Get("/field-copy", h)
	r.With(pkgMW).Get("/pkgvar", h)
	pk := pkgMW
	r.With(pk).Get("/pkgvar-copy", h)
	r.Get("/direct-sibling", h)
}

func main() {
	r := chi.NewRouter()
	copies(r)
	openCopy(r)
	snapshot(r)
	swap(r)
	inLiteral(r)
	sameSecurity(r)
	useGroup(r)
	useRoute(r)
	useMount(r)
	paramCopy(r, auth.Bearer())
	rangePerRoute(r)
	useRange(r)
	useRangeOpen(r)
	branch(r)
	useConditional(r)
	heldList(r, nil)
	index(r)
	cycle(r)
	storedGuard(r)
	storedOpen(r)
	storedByHelper(r)
	storedByAlias(r)
	storedPerRoute(r)
	unchangedList(r)
	spreadStd(r)
	spreadAppended(r)
	spreadAuth(r)
	spreadAuthMaybe(r)
	direct(r)
	_ = http.ListenAndServe(":8080", r)
}
