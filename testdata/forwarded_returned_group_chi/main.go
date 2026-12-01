// Fixture for issue #680 on chi: a helper mounting and returning a subrouter
// on a parameter its caller was itself handed. The prefix reaches the
// caller's routes through the helper's Mount, which the forwarded binding
// moves under each caller's router:
//
//	/pub/api/list     mountPub(pub): a variable forwarded
//	/adm/api/other    mountAdm(adm): the same helper, the other caller's router
//	/o/api/deep       outer forwards to mountDeep: two forwarding levels
//	/ta/api/two       mountTwo called with two routers: each Mount copy
//	/tb/api/two         names its own invocation, so each route is prefixed
//	/ctl/api/list     control: forwarding without a returned router
//	/x/api/list       control: the helper called from main
//
// Change detector:
//
//	/s1, /s2          mountS1 and mountS2 hand the same router to the helper:
//	                  the Mount moved under it belongs to both call sites, so
//	                  it carries neither's routes, which stay unprefixed
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }

func RegA(g chi.Router) { g.Get("/list", h) }
func RegB(g chi.Router) { g.Get("/other", h) }

func api(parent chi.Router) chi.Router {
	s := chi.NewRouter()
	parent.Mount("/api", s)
	return s
}

func mountPub(pub chi.Router) { g := api(pub); RegA(g) }
func mountAdm(adm chi.Router) { g := api(adm); RegB(g) }

// Two forwarding levels above the helper call.
func mountDeep(d chi.Router) { g := api(d); g.Get("/deep", h) }
func outer(o chi.Router)     { mountDeep(o) }

// Two forwarding functions handing the same router to the helper.
func mountS1(p chi.Router) { g := api(p); g.Get("/s1", h) }
func mountS2(p chi.Router) { g := api(p); g.Get("/s2", h) }

// One forwarding function called with two different routers.
func mountTwo(p chi.Router) { g := api(p); g.Get("/two", h) }

// Controls: forwarding without a returned router, and the helper called
// from the caller's own scope.
func mountCtl(ctl chi.Router) {
	s := chi.NewRouter()
	ctl.Mount("/api", s)
	RegA(s)
}

func main() {
	r := chi.NewRouter()

	pub := chi.NewRouter()
	r.Mount("/pub", pub)
	mountPub(pub)
	adm := chi.NewRouter()
	r.Mount("/adm", adm)
	mountAdm(adm)

	o := chi.NewRouter()
	r.Mount("/o", o)
	outer(o)

	sh := chi.NewRouter()
	r.Mount("/sh", sh)
	mountS1(sh)
	mountS2(sh)

	ta := chi.NewRouter()
	r.Mount("/ta", ta)
	mountTwo(ta)
	tb := chi.NewRouter()
	r.Mount("/tb", tb)
	mountTwo(tb)

	ctl := chi.NewRouter()
	r.Mount("/ctl", ctl)
	mountCtl(ctl)

	x := chi.NewRouter()
	r.Mount("/x", x)
	g := api(x)
	RegA(g)

	_ = http.ListenAndServe(":8080", r)
}
