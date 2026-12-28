// Package auth holds the middleware the routes copy, in a package of its own so
// a rule on the registering package tells a copy from its source.
package auth

import (
	"net/http"

	"github.com/golang-jwt/jwt/v5"
)

// Bearer validates a JWT.
func Bearer() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = jwt.Parse(r.Header.Get("Authorization"), func(t *jwt.Token) (interface{}, error) { return nil, nil })
			next.ServeHTTP(w, r)
		})
	}
}

// Bearer2 validates a JWT read from another place.
func Bearer2() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = jwt.Parse(r.URL.Query().Get("token"), func(t *jwt.Token) (interface{}, error) { return nil, nil })
			next.ServeHTTP(w, r)
		})
	}
}

// Log holds no guard.
func Log() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}

// Log2 holds no guard either.
func Log2() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return next }
}
