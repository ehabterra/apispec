// Package main pins chi's `With` held in a variable (issue #1169): every
// registration made on the variable, or on what it is passed to, is guarded by
// the middleware, and nothing registered on the outer router ever is.
//
//	A  a := r.With(auth); a.Get(...)        and var / chained / several forms
//	B  a.Route / a.Group / a.Mount          what hangs below the variable: not guarded, reported
//	C  helper(a)                            the variable handed on
//	D  the same in a function, a method and a function literal
//	E  r := r.With(auth) in a block         its own variable, the outer r is not it
//	F  a router that may or may not hold   not guessed: no security, reported
//	   the middleware
//	G  the same name in another scope       a literal's parameter, a second literal
//	H  a write that does not reach          before it, after a return, conditional
//	I  a helper handed a router             per call: its middleware and its own
//	J  one helper, a guarded and an open    an operation cannot show both: reported
//	   router on the same path
//	K  a write that is not authentication   no report
//	L  a callback's captured routers        Route/Group/Mount are not guarded: reported
//	M  a parameter read inside a literal    read for the function that declares it
//	N  written twice on a guarded base      reported
//	O  one operation, a guarded and an open both orders, a field or a local, a
//	   router, however it is wired           router written twice: open, reported
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
)

// auth validates a JWT, so the bearerAuth preset maps it to a scheme.
func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = jwt.Parse(r.Header.Get("Authorization"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		next.ServeHTTP(w, r)
	})
}

// admin is a second scheme: it refuses without a credential.
func admin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Admin") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// logger guards nothing.
func logger(next http.Handler) http.Handler { return next }

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

func mounted() chi.Router {
	s := chi.NewRouter()
	s.Get("/x", h)
	return s
}

// guardedHelper is handed a router that carries auth.
func guardedHelper(x chi.Router) { x.Get("/helper", h) }

// openHelper is handed the outer router.
func openHelper(x chi.Router) { x.Get("/helper_open", h) }

// relay hands its router on.
func relay(x chi.Router) { guardedHelper(x) }

func inFunc(r chi.Router) {
	a := r.With(auth)
	a.Get("/func/in", h)
	r.Get("/func/out", h)
}

type server struct{}

func (s *server) routes(r chi.Router) {
	var a = r.With(auth)
	a.Get("/method/in", h)
	r.Get("/method/out", h)
}

// maybe holds the scoped router on one path only, so what guards /maybe is not
// known: it stays without security of its own and the variable is reported
// (golden rule #7).
func maybe(r chi.Router, on bool) {
	a := r
	if on {
		a = r.With(auth)
	}
	a.Get("/maybe", h)
}

// shadowParam declares a router named like its parameter in a block: the block's
// r is its own variable, so only its routes are guarded.
func shadowParam(r chi.Router) {
	{
		r := r.With(auth)
		r.Get("/shadow_param/in", h)
	}
	r.Get("/shadow_param/out", h)
}

// G: a name that belongs to another scope.
func litParam(root chi.Router) {
	r := root.With(auth)
	r.Get("/g_litparam/guard", h)
	root.Group(func(r chi.Router) { r.Get("/g_litparam/open", h) })
}

func twoGroups(root chi.Router) {
	root.Group(func(r chi.Router) { a := r.With(auth); a.Get("/g_two/guard", h) })
	root.Group(func(a chi.Router) { a.Get("/g_two/open", h) })
}

type methodScope struct{}

func (methodScope) routes(a chi.Router) {
	a.Get("/g_method/open", h)
	a.Route("/g_method_x", func(r chi.Router) {
		var a = r.With(auth)
		a.Get("/guard", h)
	})
}

// H: a variable that is written again is undecided (reported, documented open).
func beforeReassign(r chi.Router) {
	r.Get("/h_before/open", h)
	r = r.With(auth)
	r.Get("/h_before/later", h)
}

func earlyReturn(r chi.Router, on bool) {
	if on {
		r = r.With(auth)
		r.Get("/h_early/guard", h)
		return
	}
	r.Get("/h_early/open", h)
}

func condParam(r chi.Router, on bool) {
	if on {
		r = r.With(auth)
	}
	r.Get("/h_cond", h)
}

// I: a helper is handed a router that carries middleware, and adds its own.
func adminHelper(x chi.Router) {
	b := x.With(admin)
	b.Get("/i_param", h)
	b.Route("/i_param_sub", func(y chi.Router) { y.Get("/x", h) })
}

func adminHelper2(x chi.Router) {
	b := x.With(admin)
	b.Get("/i_param2", h)
	b.Route("/i_param2_sub", func(y chi.Router) { y.Get("/x", h) })
}

func nested(x chi.Router) {
	x.Get("/i_direct", h)
	x.Route("/i_route", func(y chi.Router) { y.Get("/x", h) })
	x.Group(func(y chi.Router) { y.Get("/i_group", h) })
}

func inlineTop(r chi.Router) {
	nested(r.With(auth))
	r.Get("/i_top_open", h)
}

// deep stacks more With variables than any limit would keep.
func deep(r chi.Router) {
	a := r.With(auth)
	b := a.With(logger)
	c := b.With(logger)
	d := c.With(logger)
	e := d.With(logger)
	f := e.With(logger)
	g := f.With(logger)
	k := g.With(logger)
	k.Get("/i_deep", h)
}

// J: one helper reached with a guarded and an open router on the same path.
func sameOp(x chi.Router) { x.Get("/j_same", h) }

// K: the other write is not authentication, and the route has no guard of its
// own to lose, so nothing is reported.
func rateLimit(next http.Handler) http.Handler { return next }

func onlyLogging(r chi.Router, on bool) {
	login := r.With(logger)
	if on {
		login = login.With(rateLimit)
	}
	login.Get("/k_login", h)
}

// covered is already guarded by Use, so the variable that may add the same
// middleware changes nothing.
func covered(r chi.Router, on bool) {
	r.Use(auth)
	a := r
	if on {
		a = r.With(auth)
	}
	a.Get("/k_covered", h)
}

// L: the callback of a mount registers on routers captured from outside it as
// well, and the walk cannot tell which router a route belongs to. What With
// put on the router is not applied below a Route, Group or Mount, so /l_outer/outside
// is never documented as guarded; the router is reported.
func outerInGuard(r chi.Router) {
	r.With(auth).Group(func(s chi.Router) {
		s.Get("/l_outer/inside", h)
		r.Get("/l_outer/outside", h)
	})
}

// M: a parameter used in a literal is the parameter of the function around it.
func capturedOpen(r chi.Router) { func() { r.Get("/m_cap/open", h) }() }

func capturedGuard(r chi.Router) { func() { r.Get("/m_cap/guard", h) }() }

func capturedPartial(r chi.Router) {
	func() {
		b := r.With(admin)
		b.Get("/m_cap/both", h)
	}()
}

// N: written twice, on a base that is guarded.
func multiBase(r chi.Router, on bool) {
	b := r.With(auth)
	a := b
	if on {
		a = b.With(logger)
	}
	a.Get("/n_multi", h)
}

// O: one helper reached with a guarded and with an open router.
type pubHolder struct{ pub chi.Router }

func oGuardFirst(r chi.Router, s *pubHolder, on bool) {
	if on {
		oLeaf1(r.With(auth))
	} else {
		oLeaf1(s.pub)
	}
}
func oOpenFirst(r chi.Router, s *pubHolder, on bool) {
	if on {
		oLeaf2(s.pub)
	} else {
		oLeaf2(r.With(auth))
	}
}
func oLeaf1(x chi.Router) { x.Get("/o_field_guard_first", h) }
func oLeaf2(x chi.Router) { x.Get("/o_field_open_first", h) }

func oLocal(r chi.Router, on bool) {
	pub := chi.NewRouter()
	if on {
		oLeaf3(r.With(auth))
	} else {
		oLeaf3(pub)
	}
}
func oLeaf3(x chi.Router) { x.Get("/o_local", h) }

// A router written more than once: it may hold the admin guard.
func oWritten(a, b chi.Router, on bool) {
	if on {
		b = a.With(admin)
	}
	oLeaf4(a.With(auth))
	oLeaf4(b)
}
func oLeaf4(x chi.Router) { x.Get("/o_written", h) }

// Controls: every invocation guarded, one invocation only.
func oControls(r chi.Router, on bool) {
	if on {
		oLeaf5(r.With(auth))
	} else {
		oLeaf5(r.With(auth))
	}
	oLeaf6(r.With(auth))
}
func oLeaf5(x chi.Router) { x.Get("/o_both_guarded", h) }
func oLeaf6(x chi.Router) { x.Get("/o_single_guarded", h) }

func main() {
	r := chi.NewRouter()
	oh := &pubHolder{pub: r}
	oGuardFirst(r, oh, true)
	oOpenFirst(r, oh, true)
	oLocal(r, true)
	oWritten(r, r, true)
	oControls(r, true)
	r.Get("/public", h)

	// A: the forms of the variable.
	a := r.With(auth)
	a.Get("/named", h)
	r.Get("/after_named", h)
	var v = r.With(auth)
	v.Get("/var", h)
	var w chi.Router
	w = r.With(auth)
	w.Get("/assigned", h)
	c := r.With(logger).With(auth)
	c.Get("/chain", h)
	m := r.With(logger, auth)
	m.Get("/multi", h)
	l := r.With(logger)
	l.Get("/logonly", h)
	d := a.With(logger)
	d.Get("/derived", h)
	a.With(logger).Get("/derived_chained", h)
	r.With(auth).Get("/chained", h)

	// B: what hangs below the variable.
	a.Route("/sub", func(s chi.Router) { s.Get("/x", h) })
	a.Group(func(s chi.Router) { s.Get("/grp", h) })
	a.Mount("/mnt", mounted())

	// C: the variable handed on.
	guardedHelper(a)
	openHelper(r)
	relay(a)
	func() { a.Get("/captured", h) }()

	// D: the same in a function, a method and a function literal.
	r.Route("/fn", inFunc)
	r.Route("/srv", (&server{}).routes)
	r.Route("/lit", func(r chi.Router) {
		a := r.With(auth)
		a.Get("/in", h)
		r.Get("/out", h)
	})
	r.Group(func(r chi.Router) {
		a := r.With(auth)
		a.Get("/grouped", h)
		r.Get("/grouped_out", h)
	})

	// F: not told apart, so not guessed.
	maybe(r, true)
	r.Route("/sp", shadowParam)

	r.Route("/g1", func(r chi.Router) { litParam(r) })
	r.Route("/g2", func(r chi.Router) { twoGroups(r) })
	methodScope{}.routes(r)
	r.Route("/h1", beforeReassign)
	earlyReturn(r, true)
	condParam(r, true)
	a.Route("/i1", adminHelper)
	adminHelper2(a)
	inlineTop(r)
	deep(r)
	sameOp(r.With(auth))
	sameOp(r)
	r.Route("/k1", func(r chi.Router) { onlyLogging(r, true) })
	r.Route("/k2", func(r chi.Router) { covered(r, true) })

	outerInGuard(r)
	capturedOpen(r)
	capturedGuard(r.With(auth))
	capturedPartial(r.With(auth))
	multiBase(r, true)

	// E: the block's `r` is the one `With` made.
	{
		r := r.With(auth)
		r.Get("/shadowed", h)
	}
	r.Get("/after_shadow", h)

	_ = http.ListenAndServe(":8080", r)
}
