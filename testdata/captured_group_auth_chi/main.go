// Package main puts a guard on a group inside a function literal that captures
// it (#1061). The literal's `Use` guards the routes of its group wherever they
// are written, in the literal, in another, or beside it, and no route of another
// group.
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
func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	r := chi.NewRouter()
	mw := jwtAuth()
	_ = os.Args

	// The guard and the route in one literal, and a route beside the literal.
	a := chi.NewRouter()
	r.Mount("/a", a)
	func() { a.Use(mw); a.Get("/lit", h) }()
	a.Get("/outside", h)

	// The guard in one literal, the route in another.
	b := chi.NewRouter()
	r.Mount("/b", b)
	func() { b.Use(mw) }()
	func() { b.Get("/other", h) }()

	// The guard in a literal inside the literal that holds the route.
	c := chi.NewRouter()
	r.Mount("/c", c)
	func() {
		func() { c.Use(mw) }()
		c.Get("/x", h)
	}()

	// A call chained on the guard.
	d := chi.NewRouter()
	r.Mount("/d", d)
	func() { d.With(mw).Get("/x", h) }()

	// A group given another value: the guard is the first group's.
	e := chi.NewRouter()
	r.Mount("/e1", e)
	func() { e.Use(mw); e.Get("/x", h) }()
	e = chi.NewRouter()
	r.Mount("/e2", e)
	func() { e.Get("/y", h) }()

	// Another captured group in the same literal is not guarded by it.
	fa := chi.NewRouter()
	r.Mount("/fa", fa)
	fb := chi.NewRouter()
	r.Mount("/fb", fb)
	func() { fa.Use(mw); fa.Get("/ya", h); fb.Get("/x", h) }()

	// A group with no guard.
	// The literal makes only the Use: the routes are outside it.
	u := chi.NewRouter()
	r.Mount("/u", u)
	func() { u.Use(mw) }()
	u.Get("/x", h)

	o := chi.NewRouter()
	r.Mount("/o", o)
	func() { o.Get("/x", h) }()
}
