// Two routers that mount each other through one helper.
//
// The helper writes r.Mount once, so both mounts carry the same call edge
// and each mount is a different node. Treating only the edge as a re-visit
// used to stop the walk. After a re-visit became the joined node, each hop
// joined again, the path grew, and the walk did not end. A nested mount
// through the same helper still has to keep both prefixes.
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func mount(r chi.Router, path string, sub chi.Router) { r.Mount(path, sub) }

func users() chi.Router {
	r := chi.NewRouter()
	r.Get("/users", h)
	return r
}

func main() {
	root := chi.NewRouter()

	v := chi.NewRouter()
	mount(v, "/v", users())
	mount(root, "/nest", v)

	a := chi.NewRouter()
	b := chi.NewRouter()
	a.Get("/a", h)
	b.Get("/b", h)
	mount(a, "/x", b)
	mount(b, "/y", a)
	root.Mount("/root", a)

	http.ListenAndServe(":8080", root)
}
