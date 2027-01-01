package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
)

func ok(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }

type auth struct{ key string }

func (a *auth) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Key") != a.key {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func basic(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u, _, has := r.BasicAuth(); has && u == "a" {
			next(w, r)
			return
		}
		w.Header().Set("WWW-Authenticate", "Basic")
		w.WriteHeader(http.StatusUnauthorized)
	}
}

func main() {
	a := &auth{"good"}
	m := http.NewServeMux()
	m.Handle("GET /yes/key", a.Require(http.HandlerFunc(ok)))
	m.HandleFunc("GET /yes2/basic", basic(ok))
	m.HandleFunc("GET /no/open", ok)
	if len(os.Args) > 1 {
		for _, p := range []string{"/yes/key", "/yes2/basic", "/no/open"} {
			w := httptest.NewRecorder()
			m.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
			fmt.Println(p, w.Code)
		}
		return
	}
	http.ListenAndServe(":0", m)
}
