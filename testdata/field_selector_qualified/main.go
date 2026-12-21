// Package main reproduces issue #906: a body type read through a struct field
// selector was recorded with its own package trimmed (`Article`), so the
// mapper keyed a second component on the bare name next to the qualified one
// a composite literal produces.
package main

import (
	"encoding/json"
	"net/http"
	"time"

	"example.com/sel/other"
)

type Article struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

type inner struct {
	Body Article
}

type cached struct {
	Status int
	Body   Article
	Ptr    *Article
	List   []Article
	Inner  inner

	Stamp time.Time
	Names []string
	Bag   map[string]any
	Raw   json.RawMessage
}

type wrap[T any] struct {
	Val T
}

var cache = map[string]cached{}

func direct(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(Article{})
}

// The field reached through a var.
func fromField(w http.ResponseWriter, r *http.Request) {
	res := cache[r.URL.Path]
	json.NewEncoder(w).Encode(res.Body)
}

// The same field reached inline, with no var to key on.
func fromIndex(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(cache[r.URL.Path].Body)
}

func fromPtr(w http.ResponseWriter, r *http.Request) {
	res := cache[r.URL.Path]
	json.NewEncoder(w).Encode(res.Ptr)
}

func fromList(w http.ResponseWriter, r *http.Request) {
	res := cache[r.URL.Path]
	json.NewEncoder(w).Encode(res.List)
}

func fromNested(w http.ResponseWriter, r *http.Request) {
	res := cache[r.URL.Path]
	json.NewEncoder(w).Encode(res.Inner.Body)
}

// Another package's Holder carries that package's own Article.
func fromOther(w http.ResponseWriter, r *http.Request) {
	h := other.Get()
	json.NewEncoder(w).Encode(h.Body)
}

// Negative cases: stdlib and builtin field types are not qualified with the
// local package.
func stamp(w http.ResponseWriter, r *http.Request) {
	res := cache[r.URL.Path]
	json.NewEncoder(w).Encode(res.Stamp)
}

func names(w http.ResponseWriter, r *http.Request) {
	res := cache[r.URL.Path]
	json.NewEncoder(w).Encode(res.Names)
}

func bag(w http.ResponseWriter, r *http.Request) {
	res := cache[r.URL.Path]
	json.NewEncoder(w).Encode(res.Bag)
}

func raw(w http.ResponseWriter, r *http.Request) {
	res := cache[r.URL.Path]
	json.NewEncoder(w).Encode(res.Raw)
}

// A field typed by a type parameter, read on an instantiation.
func generic(w http.ResponseWriter, r *http.Request) {
	v := wrap[Article]{}
	json.NewEncoder(w).Encode(v.Val)
}

// A method value passed as a handler keeps resolving to its method.
type svc struct{}

func (svc) Serve(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(Article{})
}

func main() {
	var s svc
	http.HandleFunc("GET /direct", direct)
	http.HandleFunc("GET /from-field", fromField)
	http.HandleFunc("GET /from-index", fromIndex)
	http.HandleFunc("GET /from-ptr", fromPtr)
	http.HandleFunc("GET /from-list", fromList)
	http.HandleFunc("GET /from-nested", fromNested)
	http.HandleFunc("GET /from-other", fromOther)
	http.HandleFunc("GET /stamp", stamp)
	http.HandleFunc("GET /names", names)
	http.HandleFunc("GET /bag", bag)
	http.HandleFunc("GET /raw", raw)
	http.HandleFunc("GET /generic", generic)
	http.HandleFunc("GET /method", s.Serve)
	http.ListenAndServe(":8080", nil)
}
