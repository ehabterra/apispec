// Package main pins how a router variable that is written many times, or from
// itself, is resolved (issue #1169): once per declaration, so the work is linear
// in the writes, and every candidate stays available to the report.
//
//	A  r = r.With(...) twice, in a loop, ten times
//	B  two variables written from each other
//	C  a copy kept for one write, an alias of an undecided router
//	D  a mount whose routes carry the middleware with another one beside it
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
)

func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = jwt.Parse(r.Header.Get("Authorization"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		next.ServeHTTP(w, r)
	})
}

func admin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Admin") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

func twice() {
	var r chi.Router = chi.NewRouter()
	r = r.With(auth)
	r = r.With(admin)
	r.Get("/a_twice", h)
}

func loop(r chi.Router, n int) {
	var a chi.Router = r
	for i := 0; i < n; i++ {
		a = a.With(auth)
	}
	a.Get("/a_loop", h)
}

func tenWrites(r chi.Router) {
	var a chi.Router = r.With(auth)
	a = a.With(admin)
	a = a.With(auth)
	a = a.With(admin)
	a = a.With(auth)
	a = a.With(admin)
	a = a.With(auth)
	a = a.With(admin)
	a = a.With(auth)
	a = a.With(admin)
	a.Get("/a_ten", h)
}

func each(r chi.Router) {
	a := r.With(auth)
	b := a.With(admin)
	for i := 0; i < 3; i++ {
		a = b.With(auth)
		b = a.With(admin)
	}
	b.Get("/b_each", h)
}

func copies(r chi.Router, on bool) {
	guarded := r.With(auth)
	a := guarded
	if on {
		a = r
	}
	a.Get("/c_copy", h)
}

func viaAlias(r chi.Router, on bool) {
	a := r
	if on {
		a = r.With(auth)
	}
	var b chi.Router = r
	b = a
	b.Get("/c_alias", h)
}

func main() {
	r := chi.NewRouter()
	twice()
	loop(r, 3)
	tenWrites(r)
	each(r)
	copies(r, true)
	viaAlias(r, true)

	// D: the callback's routes already carry auth, and admin as well.
	a := r.With(auth)
	a.Group(func(s chi.Router) {
		s.Use(auth, admin)
		s.Get("/d_both", h)
	})
	_ = http.ListenAndServe(":8080", r)
}
