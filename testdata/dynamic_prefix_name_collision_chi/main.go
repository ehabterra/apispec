// Issue #687 on chi: Route reaches the mount handler twice, so the rename must
// not change the path before the re-visit guard sees it.
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

type Config struct{ base string }

func (c *Config) BaseUri(res string) string { return c.base + res }

func h(w http.ResponseWriter, r *http.Request) {}

func main() {
	r := chi.NewRouter()
	conf := &Config{}

	r.Route(conf.BaseUri("/a"), func(a chi.Router) {
		a.Get("/import/*", h)
		a.Get("/item/{path}", h)
	})
	r.Route("/e/{path}", func(e chi.Router) {
		e.Get(conf.BaseUri("/x"), h)
	})
	r.Route(conf.BaseUri("/f"), func(f chi.Router) {
		f.Route("/{path}", func(f2 chi.Router) {
			f2.Get("/y", h)
		})
	})
	// Nested unresolved prefixes are one segment each (#690).
	r.Route(conf.BaseUri("/c"), func(c chi.Router) {
		c.Route(conf.BaseUri("/inner"), func(c2 chi.Router) {
			c2.Get("/leaf", h)
		})
	})
	r.Route(conf.BaseUri("/g"), func(g chi.Router) {
		g.Route(conf.BaseUri("/g2"), func(g2 chi.Router) {
			g2.Route(conf.BaseUri("/g3"), func(g3 chi.Router) {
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
	outer.Mount(conf.BaseUri("/inner"), inner)
	r.Mount(conf.BaseUri("/outer"), outer)

	_ = http.ListenAndServe(":8080", r)
}
