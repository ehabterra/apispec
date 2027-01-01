// Package main reads a middleware variable inside nested functions: chi's Route
// and Group callbacks, closures in closures, closures in methods, a literal
// stored first. Where the variable is read decides what it holds.
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
)

func jwtAuth() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = jwt.Parse("", func(t *jwt.Token) (interface{}, error) { return nil, nil })
		})
	}
}
func rate() func(http.Handler) http.Handler    { return func(n http.Handler) http.Handler { return n } }
func h(w http.ResponseWriter, r *http.Request) {}

type S struct{}

func basic(r chi.Router) {
	mw := jwtAuth()
	r.Route("/route", func(r chi.Router) { r.Use(mw); r.Get("/jwt", h) })
	r.Group(func(r chi.Router) { r.Use(mw); r.Get("/group-jwt", h) })
	r.Group(func(r chi.Router) { r.With(mw).Get("/gwith-jwt", h); r.Get("/gwith-open", h) })
	r.Route("/n1", func(r chi.Router) {
		r.Route("/n2", func(r chi.Router) { r.Use(mw); r.Get("/jwt", h) })
		r.Get("/open", h)
	})
	r.Get("/basic-open", h)
}
func (S) method(r chi.Router) {
	mw := jwtAuth()
	r.Route("/m", func(r chi.Router) { r.Use(mw); r.Get("/jwt", h) })
	var v = jwtAuth()
	r.Route("/mv", func(r chi.Router) { r.Use(v); r.Get("/jwt", h) })
}
func aboveOnly(r chi.Router) {
	mw := rate()
	mw = jwtAuth()
	r.Route("/above", func(r chi.Router) { r.Use(mw); r.Get("/jwt", h) })
}
func below(r chi.Router) {
	mw := jwtAuth()
	r.Route("/b1", func(r chi.Router) { r.Use(mw); r.Get("/unknown", h) })
	mw = rate()
	r.Route("/b2", func(r chi.Router) { r.Use(mw); r.Get("/open", h) })
}
func own(r chi.Router) {
	mw := jwtAuth()
	r.Route("/own", func(r chi.Router) { mw := rate(); r.Use(mw); r.Get("/open", h) })
	r.Route("/own2", func(r chi.Router) { r.Use(mw); r.Get("/jwt", h) })
	_ = mw
}
func ownOnly(r chi.Router) {
	r.Route("/ownonly", func(r chi.Router) { mw := jwtAuth(); r.Use(mw); r.Get("/jwt", h) })
	r.Route("/ownseq", func(r chi.Router) {
		mw := jwtAuth()
		r.With(mw).Get("/jwt", h)
		mw = rate()
		r.With(mw).Get("/open", h)
	})
}
func inWrite(r chi.Router) {
	mw := rate()
	r.Route("/inw", func(r chi.Router) { mw = jwtAuth(); r.Use(mw); r.Get("/jwt", h) })
	r.With(mw).Get("/inw-after-unknown", h)
}
func declParam(r chi.Router, mw func(http.Handler) http.Handler) {
	r.Route("/dp", func(r chi.Router) { r.Use(mw); r.Get("/unknown", h) })
}
func stored(r chi.Router) {
	mw := jwtAuth()
	f := func(r chi.Router) { r.Use(mw); r.Get("/jwt", h) }
	r.Route("/stored", f)
}
func branch(r chi.Router, on bool) {
	mw := rate()
	if on {
		mw = jwtAuth()
	}
	r.Route("/br", func(r chi.Router) { r.Use(mw); r.Get("/unknown", h) })
}
func loop(r chi.Router) {
	for range []int{1} {
		mw := jwtAuth()
		r.Group(func(r chi.Router) { r.Use(mw); r.Get("/loop-jwt", h) })
	}
}

// Nothing shadows the parameter, so a write settles it inside the callback too.
func shadowParam(r chi.Router, mw func(http.Handler) http.Handler) {
	mw = jwtAuth()
	r.Route("/declparam-set-jwt", func(r chi.Router) { r.Use(mw); r.Get("/x", h) })
}

// A method receiver of a function type is the declaration's variable: written
// before use, it holds that value in the method. In a closure it is in doubt,
// since nothing recorded says whether a literal's own parameter shadows it.
type MW func(http.Handler) http.Handler

func (mw MW) routes(r chi.Router) {
	mw = jwtAuth()
	r.With(mw).Get("/recv-jwt", h)
	func() { r.With(mw).Get("/recv-closure-jwt", h) }()
	func(mw MW) { r.With(mw).Get("/recv-litparam-open", h) }(rate())
}

func main() {
	r := chi.NewRouter()
	basic(r)
	MW(rate()).routes(r)
	S{}.method(r)
	aboveOnly(r)
	below(r)
	own(r)
	ownOnly(r)
	inWrite(r)
	declParam(r, jwtAuth())
	shadowParam(r, rate())
	stored(r)
	branch(r, os.Getenv("ON") != "")
	loop(r)
	_ = http.ListenAndServe(":1", r)
}
