// Package main guards net/http routes with middleware written as function literals
// (#997).
package main

import (
	"log"
	"net/http"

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

func variable(m *http.ServeMux) {
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !check(w, r) {
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	m.Handle("/variable", mw(http.HandlerFunc(h)))
	quiet := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			log.Print(r.URL.Path)
			next.ServeHTTP(w, r)
		})
	}
	m.Handle("/variable-log", quiet(http.HandlerFunc(h)))
}

func inline(m *http.ServeMux) {
	m.Handle("/inline", func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !check(w, r) {
				return
			}
			next.ServeHTTP(w, r)
		})
	}(http.HandlerFunc(h)))
	m.Handle("/inline-log", func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			log.Print(r.URL.Path)
			next.ServeHTTP(w, r)
		})
	}(http.HandlerFunc(h)))
}

func returned(m *http.ServeMux) {
	mw := guard()
	m.Handle("/returned", mw(http.HandlerFunc(h)))
}

func main() {
	m := http.NewServeMux()
	inline(m)
	variable(m)
	returned(m)
	m.Handle("/open", http.HandlerFunc(h))
	_ = http.ListenAndServe(":0", m)
}
