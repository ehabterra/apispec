// Package main reassigns a middleware variable between chi `With` routes.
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
			_, _ = jwt.Parse(r.Header.Get("Authorization"), func(t *jwt.Token) (interface{}, error) {
				return nil, nil
			})
			next.ServeHTTP(w, r)
		})
	}
}

func rateLimit() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

func h(w http.ResponseWriter, r *http.Request) {}

func routes(r chi.Router, auth bool) {
	mw := jwtAuth()
	r.With(mw).Get("/protected", h)
	mw = rateLimit()
	r.With(mw).Get("/open", h)

	mw2 := rateLimit()
	r.With(mw2).Get("/open2", h)
	mw2 = jwtAuth()
	r.With(mw2).Get("/late-protected", h)

	mw3 := rateLimit()
	if auth {
		mw3 = jwtAuth()
	}
	r.With(mw3).Get("/undecided", h)
}

func main() {
	r := chi.NewRouter()
	routes(r, os.Getenv("AUTH") != "")
	_ = http.ListenAndServe(":8080", r)
}
