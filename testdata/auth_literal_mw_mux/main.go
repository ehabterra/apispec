// Package main guards gorilla/mux routes with middleware written as function literals
// (#997).
package main

import (
	"log"
	"net/http"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/mux"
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

func use(r *mux.Router) {
	s := r.PathPrefix("/use").Subrouter()
	s.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !check(w, r) {
				return
			}
			next.ServeHTTP(w, r)
		})
	})
	s.HandleFunc("/x", h).Methods("GET")
	o := r.PathPrefix("/use-log").Subrouter()
	o.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			log.Print(r.URL.Path)
			next.ServeHTTP(w, r)
		})
	})
	o.HandleFunc("/x", h).Methods("GET")
}

func conv(r *mux.Router) {
	s := r.PathPrefix("/conv").Subrouter()
	s.Use(mux.MiddlewareFunc(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !check(w, r) {
				return
			}
			next.ServeHTTP(w, r)
		})
	}))
	s.HandleFunc("/x", h).Methods("GET")
}

func variable(r *mux.Router) {
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !check(w, r) {
				return
			}
			next.ServeHTTP(w, r)
		})
	}
	s := r.PathPrefix("/variable").Subrouter()
	s.Use(mw)
	s.HandleFunc("/x", h).Methods("GET")
	r.Handle("/wrapped", mw(http.HandlerFunc(h))).Methods("GET")
}

func returned(r *mux.Router) {
	s := r.PathPrefix("/returned").Subrouter()
	mw := guard()
	s.Use(mw)
	s.HandleFunc("/x", h).Methods("GET")
}

func main() {
	r := mux.NewRouter()
	use(r)
	conv(r)
	variable(r)
	returned(r)
	r.HandleFunc("/open", h).Methods("GET")
	_ = http.ListenAndServe(":0", r)
}
