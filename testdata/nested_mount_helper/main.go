// A mount helper called for two levels (issue #1248).
//
// mount writes r.Mount once. Both calls run that one call, so the inner
// prefix was taken for a second visit of the outer mount and dropped:
// /a/v/users was documented as /a/users and /v/users.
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

	// The reported case: the helper mounts users under /v, then that router under /a.
	v := chi.NewRouter()
	mount(v, "/v", users())
	mount(root, "/a", v)

	// The same mounts written at the call site. This path was already right.
	inlineUsers := users()
	inline := chi.NewRouter()
	inline.Mount("/v", inlineUsers)
	root.Mount("/inline", inline)

	// One call of the helper still keeps its prefix.
	mount(root, "/once", users())

	// Three levels through the same helper.
	deepInner := chi.NewRouter()
	mount(deepInner, "/c", users())
	deep := chi.NewRouter()
	mount(deep, "/b", deepInner)
	mount(root, "/deep", deep)

	http.ListenAndServe(":8080", root)
}
