package ownheader

import "net/http"

// Header has its own Get, taking the credential name as a parameter.
type Header http.Header

func (h Header) Get(k string) string { return http.Header(h).Get(k) }

// OwnHeaderAuth reads the Authorization header through the wrapper type.
func OwnHeaderAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if Header(r.Header).Get("Authorization") == "" {
			http.Error(w, "no", 403)
			return
		}
		next.ServeHTTP(w, r)
	})
}
