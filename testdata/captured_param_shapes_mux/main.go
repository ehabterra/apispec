// Fixture for #1086: a call in a function literal reads parameters of the
// function that defines it. The nine shapes are right on v0.5.21 or become
// right here; regL (a path computed from a parameter outside the literal) and
// regLS (the same, with a literal whose own parameter shares the name) must
// never lose a route.
package main

import (
	"encoding/json"
	"net/http"

	"github.com/gorilla/mux"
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

func reg1(r *mux.Router, path string, code int, v any) {
	each(func() {
		r.HandleFunc(path, func(w http.ResponseWriter, q *http.Request) { w.WriteHeader(code); json.NewEncoder(w).Encode(v) }).Methods("GET")
	})
}
func reg2(r *mux.Router, path, name string) {
	each(func() {
		r.HandleFunc(path, func(w http.ResponseWriter, q *http.Request) {
			_ = q.URL.Query().Get(name)
			json.NewEncoder(w).Encode(Item{})
		}).Methods("GET")
	})
}

type S struct {
	r   *mux.Router
	pre string
}

func (s *S) reg3(path string, v any) {
	each(func() {
		s.r.HandleFunc(s.pre+path, func(w http.ResponseWriter, q *http.Request) { w.WriteHeader(201); json.NewEncoder(w).Encode(v) }).Methods("GET")
	})
}
func regT[T any](r *mux.Router, path string, v T) {
	each(func() {
		r.HandleFunc(path, func(w http.ResponseWriter, q *http.Request) { json.NewEncoder(w).Encode(v) }).Methods("GET")
	})
}
func regL(r *mux.Router, p string) {
	path := "/loc" + p
	each(func() { r.HandleFunc(path, h).Methods("GET") })
}
func regV(r *mux.Router, p string, v Other) {
	val := v
	each(func() {
		r.HandleFunc(p, func(w http.ResponseWriter, q *http.Request) { json.NewEncoder(w).Encode(val) }).Methods("GET")
	})
}
func regG(r *mux.Router, pre, p string) {
	each(func() { g := r.PathPrefix(pre).Subrouter(); g.HandleFunc(p, h).Methods("GET") })
}
func regS(r *mux.Router, p string, code int) {
	each(func() {
		r.HandleFunc(p, func(w http.ResponseWriter, q *http.Request) { w.WriteHeader(code) }).Methods("GET")
	})
}
func regH(r *mux.Router, p, hd string) {
	each(func() {
		r.HandleFunc(p, func(w http.ResponseWriter, q *http.Request) { _ = q.Header.Get(hd); json.NewEncoder(w).Encode(Item{}) }).Methods("GET")
	})
}
func regLS(r *mux.Router, p string) {
	path := "/shl" + p
	eachStr(func(p string) { r.HandleFunc(path, h).Methods("GET") })
}

func main() {
	r := mux.NewRouter()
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
