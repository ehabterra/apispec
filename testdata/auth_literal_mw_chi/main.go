// Package main guards chi routes with middleware written as function literals
// (#997).
package main

import (
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
)

func parse(token string) error {
	_, err := jwt.Parse(token, func(*jwt.Token) (any, error) { return []byte("k"), nil })
	return err
}

func check(w http.ResponseWriter, r *http.Request) bool {
	if parse(r.Header.Get("Authorization")) != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return false
	}
	return true
}

func h(w http.ResponseWriter, r *http.Request) {}

func guard() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !check(w, r) {
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func inline(r chi.Router) {
	r.With(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !check(w, r) {
				return
			}
			next.ServeHTTP(w, r)
		})
	}).Get("/inline", h)
	r.With(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			log.Print(r.URL.Path)
			next.ServeHTTP(w, r)
		})
	}).Get("/inline-log", h)
	r.Get("/inline-sibling", h)
}

func variable(r chi.Router) {
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !check(w, r) {
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	r.With(mw).Get("/variable", h)
}

func returned(r chi.Router) {
	mw := guard()
	r.With(mw).Get("/returned", h)
}

func use(r chi.Router) {
	r.Route("/use", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !check(w, r) {
					return
				}
				next.ServeHTTP(w, r)
			})
		})
		r.Get("/x", h)
	})
}

func group(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !check(w, r) {
					return
				}
				next.ServeHTTP(w, r)
			})
		})
		r.Get("/group/x", h)
	})
}

func main() {
	r := chi.NewRouter()
	inline(r)
	variable(r)
	returned(r)
	use(r)
	group(r)
	_ = http.ListenAndServe(":0", r)
}
