// Command handler_of_registration_chi registers many routes at one call of a
// wrapper. Each route is documented with the handler its own registration
// names, or with none (issue #1319).
package main

import (
	"net/http"
	"os"
	"reflect"

	"github.com/go-chi/chi/v5"

	"github.com/ehabterra/apispec/testdata/handler_of_registration_chi/books"
	"github.com/ehabterra/apispec/testdata/handler_of_registration_chi/films"
)

type Router struct{ mux chi.Router }

func wrap(h http.HandlerFunc) ([]func(http.Handler) http.Handler, http.HandlerFunc) {
	return nil, func(w http.ResponseWriter, r *http.Request) { h(w, r) }
}

func (r *Router) Get(pattern string, h http.HandlerFunc) {
	middlewares, wrapped := wrap(h)
	r.mux.With(middlewares...).Method("GET", pattern, wrapped)
}

func getFirst(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte(r.URL.Query().Get("first_key")))
}

// getSecond is found only by following the routers.
func getSecond(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte(r.URL.Query().Get("second_key")))
}

func register(m *Router) {
	m.Get("/first", getFirst)
	m.Get("/second", getSecond)
}

func none(m *Router) {}

func walked(m *Router) {
	m.Get("/walked/first", getFirst)
}

// House takes a handler of any type, so nothing says which function a route
// runs but the registration itself.
type House struct{ mux chi.Router }

func toHandler(h any) http.HandlerFunc {
	fn := reflect.ValueOf(h)
	return func(w http.ResponseWriter, r *http.Request) {
		fn.Call([]reflect.Value{reflect.ValueOf(w), reflect.ValueOf(r)})
	}
}

func (h *House) Methods(method, pattern string, handlers ...any) {
	h.mux.With().Method(method, pattern, toHandler(handlers[len(handlers)-1]))
}

func (h *House) Get(pattern string, handlers ...any) { h.Methods("GET", pattern, handlers...) }

func (h *House) Post(pattern string, handlers ...any) { h.Methods("POST", pattern, handlers...) }

type Combo struct {
	h       *House
	pattern string
}

func (h *House) Combo(pattern string) *Combo { return &Combo{h, pattern} }

func (c *Combo) Get(handlers ...any) *Combo {
	c.h.Get(c.pattern, handlers...)
	return c
}

func (c *Combo) Post(handlers ...any) *Combo {
	c.h.Post(c.pattern, handlers...)
	return c
}

// listAlpha lists the first.
func listAlpha(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("alpha_key") }

// makeAlpha makes one of the first.
func makeAlpha(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("make_alpha_key")
	w.WriteHeader(http.StatusCreated)
}

// listBeta lists the second.
func listBeta(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("beta_key") }

// makeBeta makes one of the second.
func makeBeta(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("make_beta_key")
	w.WriteHeader(http.StatusAccepted)
}

// listGamma lists the third.
func listGamma(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("gamma_key") }

// makeGamma makes one of the third.
func makeGamma(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("make_gamma_key")
	w.WriteHeader(http.StatusNoContent)
}

type items struct{}

func (items) list(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("items_key") }

// Handle takes an http.Handler, and no function is handed to it.
func (h *House) Handle(method, pattern string, handler http.Handler) {
	h.mux.With().Method(method, pattern, handler)
}

func (h *House) Serve(pattern string, handler http.Handler) { h.Handle("GET", pattern, handler) }

func (c *Combo) Serve(handler http.Handler) *Combo {
	c.h.Serve(c.pattern, handler)
	return c
}

type serveOne struct{}

func (serveOne) ServeHTTP(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("one_key") }

type serveTwo struct{}

func (serveTwo) ServeHTTP(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("two_key") }

type pages struct{}

// show shows a page.
func (*pages) show(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("page_key") }

type posts struct{}

// show shows a post.
func (*posts) show(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("post_key") }

// Shelf is a second such wrapper, so that its shared call is read for a handler of the
// same name.
type Shelf struct{ mux chi.Router }

func (s *Shelf) Methods(method, pattern string, handlers ...any) {
	s.mux.With().Method(method, pattern, toHandler(handlers[len(handlers)-1]))
}

func (s *Shelf) Get(pattern string, handlers ...any) { s.Methods("GET", pattern, handlers...) }

type Rack struct {
	s       *Shelf
	pattern string
}

func (s *Shelf) Rack(pattern string) *Rack { return &Rack{s, pattern} }

func (r *Rack) Get(handlers ...any) *Rack {
	r.s.Get(r.pattern, handlers...)
	return r
}

func shelve(s *Shelf) {
	s.Rack("/books").Get(books.List)
	s.Rack("/films").Get(films.List)
}

// picked is chosen when the program runs, so no handler can be named for its
// route.
var picked = map[string]any{"a": listAlpha, "b": listBeta}

// listDelta lists the fourth.
func listDelta(w http.ResponseWriter, r *http.Request) { _ = r.URL.Query().Get("delta_key") }

// both serves a handler under two addresses.
func both(h *House, path string, handler any) {
	h.Get(path, handler)
	h.Get(path+".view", handler)
}

// gone answers 410 on each of its paths: one handler, whichever call named the
// path.
func gone(h *House, paths ...string) {
	for _, path := range paths {
		h.Get(path, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusGone) })
	}
}

func house(h *House) {
	pg, po := &pages{}, &posts{}
	h.Combo("/pages").Get(pg.show)
	h.Combo("/posts").Get(po.show)
	both(h, "/delta", listDelta)
	gone(h, "/old", "/older")
	gone(h, "/oldest")
	h.Combo("/serve/one").Serve(serveOne{})
	h.Combo("/serve/two").Serve(serveTwo{})
	h.Get("/picked", picked[os.Getenv("PICKED")])
	h.Combo("/chosen").Get(picked[os.Getenv("PICKED")])
	h.Combo("/alpha").Get(listAlpha).Post(makeAlpha)
	h.Combo("/beta").Get(listBeta).Post(makeBeta)
	h.Combo("/gamma").Get(listGamma).Post(makeGamma)
	h.Combo("/items").Get(items{}.list)
}

func main() {
	mux := chi.NewRouter()
	walked(&Router{mux})
	for _, reg := range []func(*Router){register, none} {
		reg(&Router{mux})
	}
	house(&House{mux})
	shelve(&Shelf{mux})
	http.ListenAndServe(":8080", mux)
}
