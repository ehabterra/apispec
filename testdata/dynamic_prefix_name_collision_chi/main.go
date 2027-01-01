// Issue #687 on chi: Route reaches the mount handler twice, so the rename must
// not change the path before the re-visit guard sees it.
package main

import (
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
)

type Config struct{ base string }

// path names the placeholder, so it clashes with the routes' own param.
func (c *Config) path(res string) string { return c.base + res }

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	r := chi.NewRouter()
	conf := &Config{base: os.Getenv("path")}

	r.Route(conf.path("/a"), func(a chi.Router) {
		a.Get("/import/*", h)
		a.Get("/item/{path}", h)
	})
	r.Route("/e/{path}", func(e chi.Router) {
		e.Get(conf.path("/x"), h)
	})
	r.Route(conf.path("/f"), func(f chi.Router) {
		f.Route("/{path}", func(f2 chi.Router) {
			f2.Get("/y", h)
		})
	})
	// Nested unresolved prefixes are one segment each (#690).
	r.Route(conf.path("/c"), func(c chi.Router) {
		c.Route(conf.path("/inner"), func(c2 chi.Router) {
			c2.Get("/leaf", h)
		})
	})
	r.Route(conf.path("/g"), func(g chi.Router) {
		g.Route(conf.path("/g2"), func(g2 chi.Router) {
			g2.Route(conf.path("/g3"), func(g3 chi.Router) {
				g3.Get("/deep", h)
			})
		})
	})
	r.Route("/v1", func(v chi.Router) {
		v.Route("/v1", func(v2 chi.Router) {
			v2.Get("/twice", h)
		})
	})
	r.Route("/api/v1", func(w chi.Router) {
		w.Route("/v1", func(w2 chi.Router) {
			w2.Get("/tail", h)
		})
	})
	// Mount of a separately built sub-router, nested the same way.
	inner := chi.NewRouter()
	inner.Get("/mounted", h)
	outer := chi.NewRouter()
	outer.Mount(conf.path("/inner"), inner)
	r.Mount(conf.path("/outer"), outer)

	_ = http.ListenAndServe(":8080", r)
}
