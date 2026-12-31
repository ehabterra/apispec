// Fixture for #1184: the handler a library chain was given, kept in a variable.
package main

import (
	"encoding/json"
	"net/http"

	"example.org/lib"
)

type Item struct {
	N int `json:"n"`
}

func h(w http.ResponseWriter, r *http.Request)    { json.NewEncoder(w).Encode(Item{}) }
func sub() *http.ServeMux                         { m := http.NewServeMux(); m.HandleFunc("GET /s", h); return m }
func deny(w http.ResponseWriter, r *http.Request) { w.WriteHeader(418) }
func setup(m *http.ServeMux) {
	a := lib.New(http.HandlerFunc(h)).Build()
	m.Handle("GET /a", a)
	b := lib.New(http.HandlerFunc(h)).Name("x").Build()
	m.Handle("GET /b", b)
	c := lib.New(nil).Then(http.HandlerFunc(h))
	m.Handle("GET /c", c)
	d := lib.New(sub()).Build()
	m.Handle("/d/", http.StripPrefix("/d", d))
	g := lib.New(http.HandlerFunc(deny)).Then(http.HandlerFunc(h))
	m.Handle("GET /g", g)
	e := lib.New(http.HandlerFunc(h))
	f := e.Build()
	m.Handle("GET /e", f)
}
func main() { m := http.NewServeMux(); setup(m); http.ListenAndServe(":1", m) }
