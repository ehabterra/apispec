// Package main reassigns a middleware variable between gorilla/mux subrouter
// `Use` calls.
package main

import (
	"net/http"
	"os"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/mux"
)

func jwtAuth() mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = jwt.Parse(r.Header.Get("Authorization"), func(t *jwt.Token) (interface{}, error) {
				return nil, nil
			})
			next.ServeHTTP(w, r)
		})
	}
}

func rateLimit() mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler { return next }
}

func h(w http.ResponseWriter, r *http.Request) {}

func routes(r *mux.Router, auth bool) {
	mw := jwtAuth()
	a := r.PathPrefix("/use1").Subrouter()
	a.Use(mw)
	a.HandleFunc("/x", h).Methods("GET")
	mw = rateLimit()
	b := r.PathPrefix("/use2").Subrouter()
	b.Use(mw)
	b.HandleFunc("/x", h).Methods("GET")

	um := rateLimit()
	if auth {
		um = jwtAuth()
	}
	c := r.PathPrefix("/undecided").Subrouter()
	c.Use(um)
	c.HandleFunc("/x", h).Methods("GET")
}

func main() {
	r := mux.NewRouter()
	routes(r, os.Getenv("AUTH") != "")
	_ = http.ListenAndServe(":8080", r)
}
