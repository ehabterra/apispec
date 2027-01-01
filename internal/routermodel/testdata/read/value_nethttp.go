package main

import (
	"net/http"
	"os"
)

func h(w http.ResponseWriter, r *http.Request) {}

// the router is a value, not a pointer, in a variable, a field and a global
var global http.ServeMux

type app struct {
	mux   http.ServeMux
	inner struct{ mux http.ServeMux }
	extra []http.ServeMux
}

func (a *app) routes() {
	a.mux.HandleFunc("GET /field", h)
	a.inner.mux.HandleFunc("GET /inner", h)
	a.mux.Handle("/in/", http.StripPrefix("/in", &a.inner.mux))
}

type logged struct {
	next http.Handler
	name string
}

func (l logged) ServeHTTP(w http.ResponseWriter, r *http.Request) { l.next.ServeHTTP(w, r) }

type chain []func(http.Handler) http.Handler

func (c chain) then(x http.Handler) http.Handler {
	for i := len(c) - 1; i >= 0; i-- {
		x = c[i](x)
	}
	return x
}

func auth(n http.Handler) http.Handler { return logged{n, "auth"} }
func gzip(n http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.ServeHTTP(w, r) })
}

func main() {
	var local http.ServeMux
	local.HandleFunc("GET /local", h)
	global.HandleFunc("GET /global", h)
	var a app
	a.routes()
	local.Handle("/", &a.mux)
	local.Handle("/g/", http.StripPrefix("/g", &global))
	p := &local
	(*p).HandleFunc("POST /pointer", h)
	http.HandleFunc("GET /default", h)
	local.Handle("GET /wrapped", chain{auth, gzip}.then(http.HandlerFunc(h)))
	srv := &http.Server{Addr: os.Getenv("ADDR"), Handler: chain{gzip, auth}.then(&local)}
	go http.ListenAndServe(":1", nil)
	srv.ListenAndServe()
}
