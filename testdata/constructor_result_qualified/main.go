// Package main reproduces issue #908: a type returned by a constructor was
// recorded as written in the signature (`*listResponse`), with no package, so
// the mapper keyed a second component on the bare name next to the qualified
// one a composite literal produces.
package main

import (
	"encoding/json"
	"net/http"
	"time"

	"example.com/naming/other"
)

type item struct {
	Name string `json:"name"`
}

type listResponse struct {
	Items []item `json:"items"`
}

func newListResponse() *listResponse { return &listResponse{} }

func List(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(newListResponse())
}

func Lit(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(listResponse{})
}

// A method constructor returns the same type.
type svc struct{}

func (svc) newResp() listResponse { return listResponse{} }

func Method(w http.ResponseWriter, r *http.Request) {
	var s svc
	json.NewEncoder(w).Encode(s.newResp())
}

// Another package declares its own listResponse; this route must document
// that one, never the main package's.
func Other(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(other.NewListResponse())
}

func OtherPage(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(other.NewPage())
}

// Negative cases: builtin and stdlib results stay unqualified.
func names() []string     { return nil }
func bag() map[string]any { return nil }
func now() time.Time      { return time.Now() }
func Names(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(names())
}

func Bag(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(bag())
}

func Now(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(now())
}

func OtherStamp(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(other.Stamp())
}

func items() []item { return nil }

// A composite result whose element is local must qualify the element.
func Items(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(items())
}

// A generic constructor keeps the honest type.
type box[T any] struct {
	Value T `json:"value"`
}

func newBox[T any](v T) box[T] { return box[T]{Value: v} }

func Box(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(newBox(item{}))
}

// An interface-returning helper keeps the interface type, never a guessed
// concrete one.
type shape interface{ Name() string }

type circle struct {
	Radius float64 `json:"radius"`
}

func (circle) Name() string { return "circle" }

func newShape() shape { return circle{} }

func Shape(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(newShape())
}

// A generic method's result is the instantiated type, not T.
type holder[T any] struct{ v T }

func (h holder[T]) get() T { return h.v }

func Held(w http.ResponseWriter, r *http.Request) {
	b := holder[item]{}
	json.NewEncoder(w).Encode(b.get())
}

func main() {
	http.HandleFunc("GET /items", List)
	http.HandleFunc("GET /items/lit", Lit)
	http.HandleFunc("GET /items/method", Method)
	http.HandleFunc("GET /other", Other)
	http.HandleFunc("GET /other/page", OtherPage)
	http.HandleFunc("GET /other/stamp", OtherStamp)
	http.HandleFunc("GET /names", Names)
	http.HandleFunc("GET /bag", Bag)
	http.HandleFunc("GET /now", Now)
	http.HandleFunc("GET /list", Items)
	http.HandleFunc("GET /box", Box)
	http.HandleFunc("GET /shape", Shape)
	http.HandleFunc("GET /held", Held)
	http.ListenAndServe(":8080", nil)
}
