// Fixture: chi routers a helper creates and returns, with the caller
// registering on them (issues #633, #639):
//
//	/api/inside       NewAPI registers on its own router, the caller mounts it
//	/api/outside      the caller registers on the returned router, then mounts it
//	/sub/x            Sub mounts the router it returns itself
//	/in/y             the same, registered on the call inline: Inline(r).Get
//	/a/ya, /b/yb      SubAt mounts at its prefix parameter, called twice
//	/v1/s/z1          SubS mounts under a router the caller mounted at /v1 ...
//	/v2/s/z2          ... and under another one at /v2: each route under its own
//	/with/w           With mounts it through a chained receiver,
//	                  parent.With(mw).Mount — reached first beneath the other
//	                  helpers' calls, which pass the same router but do not
//	                  mount this one
//	/base/own         SubBase mounts a router a factory with a body built ...
//	/base/xb          ... and the caller's route on it carries the prefix too
//	/ba/xa, /bb/xbb   SubBaseAt does the same at its prefix parameter, called
//	                  twice: each caller's route under its own prefix only,
//	                  base's own route under both
//	/deep/xd          SubDeep mounts a router built two factories down
//	                  (deep returns base's)
//	/notmounted       Other mounts a different router than the one it returns:
//	                  the returned router is placed nowhere, so no prefix
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }

func NewAPI() chi.Router {
	m := chi.NewRouter()
	m.Get("/inside", h)
	return m
}

func Sub(parent chi.Router) chi.Router {
	s := chi.NewRouter()
	parent.Mount("/sub", s)
	return s
}

func Inline(parent chi.Router) chi.Router {
	s := chi.NewRouter()
	parent.Mount("/in", s)
	return s
}

func SubAt(parent chi.Router, prefix string) chi.Router {
	s := chi.NewRouter()
	parent.Mount(prefix, s)
	return s
}

func SubS(parent chi.Router) chi.Router {
	s := chi.NewRouter()
	parent.Mount("/s", s)
	return s
}

func mw(next http.Handler) http.Handler { return next }

func With(parent chi.Router) chi.Router {
	s := chi.NewRouter()
	parent.With(mw).Mount("/with", s)
	return s
}

func base() chi.Router {
	b := chi.NewRouter()
	b.Get("/own", h)
	return b
}

func SubBase(parent chi.Router) chi.Router {
	s := base()
	parent.Mount("/base", s)
	return s
}

func SubBaseAt(parent chi.Router, at string) chi.Router {
	s := base()
	parent.Mount(at, s)
	return s
}

func deep() chi.Router {
	return base()
}

func SubDeep(parent chi.Router) chi.Router {
	s := deep()
	parent.Mount("/deep", s)
	return s
}

func Other(parent chi.Router) chi.Router {
	s := chi.NewRouter()
	o := chi.NewRouter()
	parent.Mount("/other", o)
	return s
}

func main() {
	r := chi.NewRouter()

	api := NewAPI()
	api.Get("/outside", h)
	r.Mount("/api", api)

	s := Sub(r)
	s.Get("/x", h)

	Inline(r).Get("/y", h)

	a := SubAt(r, "/a")
	a.Get("/ya", h)
	b := SubAt(r, "/b")
	b.Get("/yb", h)

	v1 := chi.NewRouter()
	r.Mount("/v1", v1)
	v2 := chi.NewRouter()
	r.Mount("/v2", v2)
	z1 := SubS(v1)
	z1.Get("/z1", h)
	z2 := SubS(v2)
	z2.Get("/z2", h)

	w := With(r)
	w.Get("/w", h)

	sb := SubBase(r)
	sb.Get("/xb", h)

	ba := SubBaseAt(r, "/ba")
	ba.Get("/xa", h)
	bb := SubBaseAt(r, "/bb")
	bb.Get("/xbb", h)

	sd := SubDeep(r)
	sd.Get("/xd", h)

	o := Other(r)
	o.Get("/notmounted", h)

	_ = http.ListenAndServe(":8080", r)
}
