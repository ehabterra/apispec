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
	_ = http.ListenAndServe(":8080", r)
}
