package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Router struct{ chiRouter *chi.Mux }

// Middlewares and the handler share one variadic ...any, as in gitea.
func (r *Router) Get(pattern string, h ...any) {
	r.chiRouter.Get(pattern, h[len(h)-1].(func(http.ResponseWriter, *http.Request)))
}

// gitea's other shape: the registrar forwards its own chain one call deeper,
// inside the route its call opens.
func (r *Router) Post(pattern string, h ...any) { r.Methods("POST", pattern, h...) }

func (r *Router) Methods(method, pattern string, h ...any) {
	r.chiRouter.Method(method, pattern, http.HandlerFunc(h[len(h)-1].(func(http.ResponseWriter, *http.Request))))
}

func (r *Router) Combo(pattern string, h ...any) *Combo { return &Combo{r: r, pattern: pattern, h: h} }

type Combo struct {
	r       *Router
	pattern string
	h       []any
}

// gitea's shape: stored middlewares merged with the handler.
func (c *Combo) Get(h ...any) *Combo { c.r.Get(c.pattern, append(c.h, h...)...); return c }

// Control: the variadic forwarded untouched.
func (c *Combo) GetNoMW(h ...any) *Combo { c.r.Get(c.pattern, h...); return c }

// One trailing element appended without a spread: it is the last element.
func (c *Combo) GetOne(h any) *Combo { c.r.Get(c.pattern, append(c.h, h)...); return c }

// Negative: the variadic appended WITHOUT a spread is one element, the []any
// slice itself — no handler inside it is the last element.
func (c *Combo) GetNoSpread(h ...any) *Combo { c.r.Get(c.pattern, append(c.h, h)...); return c }

// A parameter named like the handler the caller passes: the spread element is
// the caller's viaShadow, never the wrapper's parameter of that name.
func (c *Combo) GetShadow(viaShadow any, h ...any) *Combo {
	c.r.Get(c.pattern, append(c.h, h...)...)
	return c
}

type User struct {
	Name string `json:"name"`
}
type Repo struct {
	ID int `json:"id"`
}
type Org struct {
	Login string `json:"login"`
}
type Team struct {
	Slug string `json:"slug"`
}
type Key struct {
	Fingerprint string `json:"fingerprint"`
}
type Email struct {
	Address string `json:"address"`
}
type Star struct {
	Count int `json:"count"`
}
type Hook struct {
	URL string `json:"url"`
}
type Note struct {
	Text string `json:"text"`
}

func direct(w http.ResponseWriter, _ *http.Request)      { json.NewEncoder(w).Encode(User{}) }
func viaCombo(w http.ResponseWriter, _ *http.Request)    { json.NewEncoder(w).Encode(Repo{}) }
func viaNoMW(w http.ResponseWriter, _ *http.Request)     { json.NewEncoder(w).Encode(Repo{}) }
func viaOne(w http.ResponseWriter, _ *http.Request)      { json.NewEncoder(w).Encode(Org{}) }
func viaNoSpread(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(Team{}) }
func viaChain(w http.ResponseWriter, _ *http.Request)    { json.NewEncoder(w).Encode(Key{}) }
func viaTwo(w http.ResponseWriter, _ *http.Request)      { json.NewEncoder(w).Encode(Email{}) }
func viaShadow(w http.ResponseWriter, _ *http.Request)   { json.NewEncoder(w).Encode(Star{}) }
func viaPost(w http.ResponseWriter, _ *http.Request)     { json.NewEncoder(w).Encode(Note{}) }
func mw(w http.ResponseWriter, _ *http.Request)          {}

func main() {
	r := &Router{chiRouter: chi.NewRouter()}
	r.Get("/direct", mw, direct)
	r.Post("/post", mw, viaPost)
	r.Combo("/combo", mw).Get(viaCombo)
	r.Combo("/nomw").GetNoMW(viaNoMW)
	// Several elements: the handler is the LAST one, never the middleware the
	// parameter's first binding names.
	r.Combo("/chain", mw).Get(mw, viaChain)
	r.Combo("/nomw2").GetNoMW(mw, viaTwo)
	// A closure held in a local, passed through the merged chain.
	hook := func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(Hook{}) }
	r.Combo("/hook", mw).Get(hook)
	r.Combo("/one", mw).GetOne(viaOne)
	r.Combo("/shadow", mw).GetShadow(direct, viaShadow)
	r.Combo("/nospread", mw).GetNoSpread(viaNoSpread)
	// Negative: no handler passed — only the stored middleware is in the slice.
	r.Combo("/empty", mw).Get()
	http.ListenAndServe(":8080", r.chiRouter)
}
