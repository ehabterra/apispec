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
//	/sh/api/s1        mountS1 and mountS2 hand the same router to the helper:
//	/sh/api/s2          the Mount moved under it runs in both call sites
//	/da/api/d1        mountD1 and mountD2 hand different routers to the
//	/db/api/d2          helper: neither's route lands under the other's
//	/su/api/u1        mountU1's router resolves; mountU2's does not, so its
//	/api/u2             route carries only the helper's own Mount prefix,
//	                    never mountU1's /su
//	/ctl/api/list     control: forwarding without a returned router
//	/x/api/list       control: the helper called from main
//	/dv/api/dv1       the helper called from main twice with the same router:
//	/dv/api/dv2         the direct form of mountS1 and mountS2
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

// Two forwarding functions handing different routers to the helper.
func mountD1(p chi.Router) { g := api(p); g.Get("/d1", h) }
func mountD2(p chi.Router) { g := api(p); g.Get("/d2", h) }

// Two forwarding functions, only one of whose routers resolves: the other is
// read out of a slice element, which names no producer.
func mountU1(p chi.Router) { g := api(p); g.Get("/u1", h) }
func mountU2(p chi.Router) { g := api(p); g.Get("/u2", h) }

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

	da := chi.NewRouter()
	r.Mount("/da", da)
	mountD1(da)
	db := chi.NewRouter()
	r.Mount("/db", db)
	mountD2(db)

	su := chi.NewRouter()
	r.Mount("/su", su)
	mountU1(su)
	routers := []chi.Router{chi.NewRouter()}
	mountU2(routers[0])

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

	dv := chi.NewRouter()
	r.Mount("/dv", dv)
	g1 := api(dv)
	g1.Get("/dv1", h)
	g2 := api(dv)
	g2.Get("/dv2", h)

	_ = http.ListenAndServe(":8080", r)
}
