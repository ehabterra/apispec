// Fixture: house-router route wrappers whose method writes fixed text around
// the path parameter (issue #630):
//
//	func (r *Router) Join(p string, h http.HandlerFunc) { r.chi.Get(path.Join("/fixed", p), h) }
//
// A derived wrapper records only WHICH parameter feeds the path, so applying it
// would document the caller's argument alone (`/users`) and drop the fixed text.
// Such a wrapper must stay unapplied; the registration inside its body then
// stands for the route and may not be documented at the bare caller path.
//
//	Join      path.Join("/fixed", p)
//	Prefixed  "/v2" + p
//	Suffixed  p + "/"
//	Hop       full := path.Join("/hop", p); r.chi.Get(full, h)
//
// Controls that must keep deriving:
//
//	Plain     r.chi.Get(p, h)              -> /plain
//	Helper    r.chi.Get(r.pattern(p), h)   -> /helper (receiver helper)
//	Ident     r.chi.Get(fmt.Sprintf("%s", p), h) -> /ident (format adds no text)
//
// Format that adds text must still be rejected:
//
//	Fmt       r.chi.Get(fmt.Sprintf("/v3%s", p), h)
//	Concat    r.chi.Get(p+"%s", h)       (a bare "%s" outside Sprintf is text)
//
// path.Join resolves once every argument does, cleaned the way path.Join
// cleans (issue #708): Join("/a/") is /fixed/a and Join("/b/../c") is
// /fixed/c. A runtime argument — at the call site or inside the Join — leaves
// the route reported, never documented at the literal part alone, and a
// module's own function named Join is not taken for path.Join.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path"

	"github.com/go-chi/chi/v5"
)

type Item struct {
	ID int `json:"id"`
}

type Router struct {
	chi    chi.Router
	prefix string
}

func (r *Router) pattern(p string) string { return r.prefix + p }

func (r *Router) Join(p string, h http.HandlerFunc)     { r.chi.Get(path.Join("/fixed", p), h) }
func (r *Router) Prefixed(p string, h http.HandlerFunc) { r.chi.Get("/v2"+p, h) }
func (r *Router) Suffixed(p string, h http.HandlerFunc) { r.chi.Get(p+"/", h) }
func (r *Router) Hop(p string, h http.HandlerFunc) {
	full := path.Join("/hop", p)
	r.chi.Get(full, h)
}
func (r *Router) Plain(p string, h http.HandlerFunc)  { r.chi.Get(p, h) }
func (r *Router) Helper(p string, h http.HandlerFunc) { r.chi.Get(r.pattern(p), h) }

func (r *Router) Ident(p string, h http.HandlerFunc)  { r.chi.Get(fmt.Sprintf("%s", p), h) }
func (r *Router) Fmt(p string, h http.HandlerFunc)    { r.chi.Get(fmt.Sprintf("/v3%s", p), h) }
func (r *Router) Concat(p string, h http.HandlerFunc) { r.chi.Get(p+"%s", h) }

// Join is this module's own function, not path.Join: it returns its second
// argument, which the call-result rung reads as /only.
func Join(prefix, p string) string { return p }

func item(w http.ResponseWriter, req *http.Request) {
	_ = json.NewEncoder(w).Encode(Item{ID: 1})
}

func main() {
	c := chi.NewRouter()
	r := &Router{chi: c}
	r.Join("/users", item)
	r.Prefixed("/orders", item)
	r.Suffixed("/carts", item)
	r.Hop("/books", item)
	r.Plain("/plain", item)
	r.Helper("/helper", item)
	r.Ident("/ident", item)
	r.Fmt("/formatted", item)
	r.Concat("/concat", item)
	r.Join("/a/", item)
	r.Join("/b/../c", item)
	r.Join(os.Getenv("ROUTE"), item)
	c.Get(path.Join("/x", os.Getenv("ROUTE")), item)
	c.Get(Join("/neg", "/only"), item)
	_ = http.ListenAndServe(":8080", c)
}
