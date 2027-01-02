package main

import (
	"log"
	"net/http"
	"os"
)

type Middleware func(http.Handler) http.Handler

type entry struct {
	path string
	h    http.Handler
}

// Router keeps its routes in a list and wraps each handler in its middleware.
type Router struct {
	list *[]entry
	mws  []Middleware
}

func (r *Router) Use(m ...Middleware) { r.mws = append(r.mws, m...) }

func (r *Router) Group() *Router {
	return &Router{list: r.list, mws: append([]Middleware{}, r.mws...)}
}

func (r *Router) Get(path string, h http.Handler) {
	for _, m := range r.mws {
		h = m(h)
	}
	*r.list = append(*r.list, entry{path, h})
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	for _, e := range *r.list {
		if e.path == req.URL.Path {
			e.h.ServeHTTP(w, req)
			return
		}
	}
}

// logged is a second middleware: groups copy the list they start from.
func logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Print(r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func ok(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

// A router of the program's own, with groups that copy the middleware. It never
// finished being read (issue #1342).
func main() {
	r := &Router{list: &[]entry{}}
	r.Get("/users", http.HandlerFunc(ok))
	admin := r.Group()
	admin.Use(auth)
	admin.Get("/stats", http.HandlerFunc(ok))
	audit := admin.Group()
	audit.Use(logged)
	audit.Get("/audit", http.HandlerFunc(ok))
	for _, path := range []string{"/a", "/b", "/c", "/d"} {
		audit.Get(path, http.HandlerFunc(ok))
	}
	// Which middleware these groups have is not known before the program runs.
	either := r.Group()
	if len(os.Args) > 1 {
		either.Use(auth)
	} else {
		either.Use(logged)
	}
	inner := either.Group()
	if len(os.Args) > 2 {
		inner.Use(auth)
	} else {
		inner.Use(logged)
	}
	inner.Get("/either", http.HandlerFunc(ok))
	mux := http.NewServeMux()
	mux.Handle("/", r)
	_ = http.ListenAndServe(":8080", mux)
}
