// Fixture for #1086: a helper mounts a router it is handed inside a Group
// callback, with the prefix it is handed. The ordinary shape of a server that
// mounts several APIs: one MountRouter method called with different prefixes,
// routers that embed http.Handler and build it in New.
package main

import (
	"net/http"
	"os"
	"path"

	"github.com/go-chi/chi/v5"
)

type options struct{ BasePath string }

var opts options

// serverOptions is read at run time (a flag or a file), so its value is not known statically.
func serverOptions() *options { return &opts }

func init() { opts.BasePath = os.Getenv("BASE_PATH") }

func ok(w http.ResponseWriter, r *http.Request) {}

// Router is an API that embeds the handler it builds.
type Router struct {
	http.Handler
	name string
}

func New(name string) *Router {
	r := &Router{name: name}
	r.Handler = r.routes()
	return r
}

func (api *Router) routes() http.Handler {
	r := chi.NewRouter()
	r.Get("/ping", ok)
	r.Group(func(r chi.Router) {
		r.Post("/items", ok)
	})
	return r
}

// stray is a router the shadowing helper is handed but never mounts.
func stray() http.Handler {
	r := chi.NewRouter()
	r.Get("/stray", ok)
	return r
}

type Server struct{ router chi.Router }

// NewServer builds the router in a method, as a constructor with its own steps does.
func NewServer() *Server {
	s := &Server{}
	s.initRoutes()
	return s
}

func (s *Server) initRoutes() {
	s.router = chi.NewRouter()
	s.router.Get("/ready", ok)
}

// CreateServer is what a dependency-injection generator writes.
func CreateServer() *Server { return NewServer() }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.router.ServeHTTP(w, r) }

// MountRouter reassigns the prefix it is given, then mounts inside a Group callback.
func (s *Server) MountRouter(description, urlPath string, sub http.Handler) {
	urlPath = path.Join(serverOptions().BasePath, urlPath)
	s.router.Group(func(r chi.Router) {
		r.Mount(urlPath, sub)
	})
}

// MountPlain passes the prefix on unchanged.
func (s *Server) MountPlain(urlPath string, sub http.Handler) {
	s.router.Group(func(r chi.Router) {
		r.Mount(urlPath, sub)
	})
}

// mountOn takes the router as a parameter instead of a field.
func mountOn(router chi.Router, urlPath string, sub http.Handler) {
	router.Group(func(r chi.Router) {
		r.Mount(urlPath, sub)
	})
}

// MountDirect has no callback: the control.
func (s *Server) MountDirect(urlPath string, sub http.Handler) {
	s.router.Mount(urlPath, sub)
}

func each(subs []http.Handler, f func(sub http.Handler)) {
	for _, s := range subs {
		f(s)
	}
}

// mountEach: the callback's own parameter shares the name of the helper's. The
// router it mounts is the callback's argument, never the helper's, so the
// helper's call site must not bind it.
func (s *Server) mountEach(prefix string, sub http.Handler, subs []http.Handler) {
	each(subs, func(sub http.Handler) {
		s.router.Mount(prefix, sub)
	})
}

func startServer() func() error {
	return func() error {
		s := CreateServer()
		s.MountRouter("one", "/one", New("one"))
		s.MountRouter("two", "/two", New("two"))
		s.MountPlain("/plain", New("plain"))
		mountOn(s.router, "/param", New("param"))
		s.MountDirect("/direct", New("direct"))
		s.mountEach("/each", stray(), []http.Handler{New("each")})
		return http.ListenAndServe(":8080", s)
	}
}

func main() {
	_ = startServer()()
}
