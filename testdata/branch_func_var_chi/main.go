// A local variable that an if may leave as one of two functions (issue #1250).
//
//	reg := public
//	if os.Getenv("ADMIN") != "" {
//		reg = private
//	}
//	reg(r)
//
// Either function can run, so both routes are documented. On main neither
// was, and --strict still passed.
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func public(r chi.Router)  { r.Get("/public", h) }
func private(r chi.Router) { r.Get("/private", h) }

func on() bool { return os.Getenv("ON") != "" }

func regA(g chi.Router) { g.Get("/A", h) }
func regB(g chi.Router) { g.Get("/B", h) }
func regC(g chi.Router) { g.Get("/C", h) }

// The branch leaves the function, so only regA can run at the call.
func leavesByReturn(g chi.Router) {
	reg := regA
	if on() {
		reg = regB
		return
	}
	reg(g)
}

func leavesByPanic(g chi.Router) {
	reg := regA
	if on() {
		reg = regB
		panic("not supported")
	}
	reg(g)
}

// regB is replaced before the branch ends: regA or regC runs.
func overwritten(g chi.Router) {
	reg := regA
	if on() {
		reg = regB
		reg = regC
	}
	reg(g)
}

// The router is mounted after the routes are registered on it.
func mountedAfter(r chi.Router) {
	g := chi.NewRouter()
	reg := regA
	if on() {
		reg = regB
	}
	reg(g)
	r.Mount("/var", g)
}

// Both functions hand the router on to the same helper, with their own path.
func fwdA(g chi.Router) { register(g, "/fwd-a") }
func fwdB(g chi.Router) { register(g, "/fwd-b") }

func register(g chi.Router, path string) { g.Get(path, h) }

func mountedAfterForwarding(r chi.Router) {
	g := chi.NewRouter()
	reg := fwdA
	if on() {
		reg = fwdB
	}
	reg(g)
	r.Mount("/fwd", g)
}

// The function takes the path and the handler too.
func withArgsA(g chi.Router, path string, fn http.HandlerFunc) { g.Get(path+"/a", fn) }
func withArgsB(g chi.Router, path string, fn http.HandlerFunc) { g.Post(path+"/b", fn) }

func mountedAfterWithArgs(r chi.Router) {
	g := chi.NewRouter()
	reg := withArgsA
	if on() {
		reg = withArgsB
	}
	reg(g, "/item", search)
	r.Mount("/args", g)
}

func search(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("q")
	w.WriteHeader(http.StatusNoContent)
}

// The function returns an error, which says nothing about the routes.
func tryA(g chi.Router) error { g.Get("/A", h); return nil }
func tryB(g chi.Router) error { g.Get("/B", h); return nil }

func checked(g chi.Router) {
	reg := tryA
	if on() {
		reg = tryB
	}
	if err := reg(g); err != nil {
		panic(err)
	}
}

// The function makes the router it returns. Which of the two is mounted is not
// followed, so neither route is documented, rather than both without /sub.
func subA() chi.Router { g := chi.NewRouter(); g.Get("/sub-a", h); return g }
func subB() chi.Router { g := chi.NewRouter(); g.Get("/sub-b", h); return g }

func returned(r chi.Router) {
	sub := subA
	if on() {
		sub = subB
	}
	r.Mount("/sub", sub())
}

func authA(next http.Handler) http.Handler { return next }
func authB(next http.Handler) http.Handler { return next }

// The variable holds a middleware. Whichever it is, the handler it wraps is
// the one the route runs.
func middleware(r chi.Router) {
	mk := authA
	if on() {
		mk = authB
	}
	r.Method("GET", "/mw-direct", authA(http.HandlerFunc(search)))
	r.Method("GET", "/mw-var", mk(http.HandlerFunc(search)))
	r.Method("GET", "/mw-nested", authA(mk(http.HandlerFunc(search))))
}

// The variable holds a registration method, and the if picks the router too.
func otherRouters(r chi.Router) {
	a := chi.NewRouter()
	b := chi.NewRouter()
	add := a.Get
	if on() {
		add = b.Get
	}
	add("/other", h)
	r.Mount("/ra", a)
	r.Mount("/rb", b)
}

// The variable holds the registration method itself.
func verbs(r *chi.Mux) {
	add := r.Get
	if on() {
		add = r.Post
	}
	add("/verb", authFn(search))
}

func authFn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { next(w, r) }
}

func main() {
	r := chi.NewRouter()
	reg := public
	if os.Getenv("ADMIN") != "" {
		reg = private
	}
	reg(r)
	r.Route("/return", leavesByReturn)
	r.Route("/panic", leavesByPanic)
	r.Route("/overwritten", overwritten)
	mountedAfter(r)
	mountedAfterForwarding(r)
	mountedAfterWithArgs(r)
	r.Route("/checked", checked)
	returned(r)
	middleware(r)
	verbs(r)
	otherRouters(r)
	http.ListenAndServe(":8080", r)
}
