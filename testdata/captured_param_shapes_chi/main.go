// Fixture for #1086: a call in a function literal reads parameters of the
// function that defines it. The nine shapes are right on v0.5.21 or become
// right here; regL (a path computed from a parameter outside the literal) and
// regLS (the same, with a literal whose own parameter shares the name) must
// never lose a route.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Item struct {
	N string `json:"n"`
}
type Other struct {
	O int `json:"o"`
}

func each(f func())          { f() }
func eachStr(f func(string)) { f("") }

func h(w http.ResponseWriter, q *http.Request) {}

func reg1(r chi.Router, path string, code int, v any) {
	each(func() {
		r.Get(path, func(w http.ResponseWriter, q *http.Request) { w.WriteHeader(code); json.NewEncoder(w).Encode(v) })
	})
}
func reg2(r chi.Router, path, name string) {
	each(func() {
		r.Get(path, func(w http.ResponseWriter, q *http.Request) {
			_ = q.URL.Query().Get(name)
			json.NewEncoder(w).Encode(Item{})
		})
	})
}

type S struct {
	r   chi.Router
	pre string
}

func (s *S) reg3(path string, v any) {
	each(func() {
		s.r.Get(s.pre+path, func(w http.ResponseWriter, q *http.Request) { w.WriteHeader(201); json.NewEncoder(w).Encode(v) })
	})
}
func regT[T any](r chi.Router, path string, v T) {
	each(func() { r.Get(path, func(w http.ResponseWriter, q *http.Request) { json.NewEncoder(w).Encode(v) }) })
}
func regL(r chi.Router, p string) { path := "/loc" + p; each(func() { r.Get(path, h) }) }
func regV(r chi.Router, p string, v Other) {
	val := v
	each(func() { r.Get(p, func(w http.ResponseWriter, q *http.Request) { json.NewEncoder(w).Encode(val) }) })
}
func regG(r chi.Router, pre, p string) {
	each(func() { r.Route(pre, func(g chi.Router) { g.Get(p, h) }) })
}
func regS(r chi.Router, p string, code int) {
	each(func() { r.Get(p, func(w http.ResponseWriter, q *http.Request) { w.WriteHeader(code) }) })
}
func regH(r chi.Router, p, hd string) {
	each(func() {
		r.Get(p, func(w http.ResponseWriter, q *http.Request) { _ = q.Header.Get(hd); json.NewEncoder(w).Encode(Item{}) })
	})
}
func regLS(r chi.Router, p string) { path := "/shl" + p; eachStr(func(p string) { r.Get(path, h) }) }

func main() {
	r := chi.NewRouter()
	reg1(r, "/r1", 202, Other{})
	reg2(r, "/r2", "qn")
	(&S{r: r, pre: "/pre"}).reg3("/r3", Other{})
	regT(r, "/rt", Other{})
	regL(r, "/a")
	regV(r, "/rv", Other{})
	regG(r, "/grp", "/in")
	regS(r, "/rs", 204)
	regH(r, "/rh", "X-Hd")
	regLS(r, "/b")
	_ = http.ListenAndServe(":1", r)
}
