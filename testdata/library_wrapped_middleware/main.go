package main

import (
	"net/http"

	"example.com/lib"
)

type items struct{}

func (items) ServeHTTP(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusAccepted) }

type logged struct{ next http.Handler }

func (l logged) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusTeapot)
	l.next.ServeHTTP(w, r)
}

func newItems() (http.Handler, error) { return items{}, nil }

func newLogged(next http.Handler) (http.Handler, error) { return logged{next: next}, nil }

func main() {
	mux := http.NewServeMux()

	mux.Handle("GET /plain", lib.Must(newItems()))
	mux.Handle("GET /wrapper", lib.Must(newLogged(items{})))

	pick := func(options lib.Options) http.Handler { return http.NotFoundHandler() }
	mux.Handle("GET /local-func", pick(lib.Options{Handler: items{}}))

	http.ListenAndServe(":0", mux)
}
