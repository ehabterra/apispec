package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func logged(n http.Handler) http.Handler       { return n }
func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }

func ret(r chi.Router) chi.Router { return r.With(logged) }

func held(r chi.Router, p string) {
	q := ret(r)
	q.Get(p, h)
}

func inline(r chi.Router, p string) { ret(r).Get(p, h) }

func main() {
	r := chi.NewRouter()
	held(r, "/held/a")
	held(r, "/held/b")
	inline(r, "/inline/a")
	inline(r, "/inline/b")
	http.ListenAndServe(":0", r)
}
