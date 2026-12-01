// Fixture: a helper mounts a FIELD of a router parameter (issue #631).
//
//	func MountField(r chi.Router, e *Router) { r.Mount("/fv", e.ChiRouter) }
//	MountField(root, FnRoutes())
//
// The sub-router's routes are registered below the CALL SITE's argument
// (FnRoutes()), while the Mount node sits in the helper's body, so the prefix
// cannot reach them by tree containment. #275 linked the two for a mount of the
// bare parameter (`r.Mount("/api", server)`); a field of the parameter is part
// of the very value the caller passed, so it links the same way.
//
// Shapes:
//
//	/api/p/p    MountPair's first Mount: path AND sub-router forwarded from the
//	            method's parameters, so the call is a forwarding mount (#611)
//	/extra/x    MountPair's second Mount: fixed path, field of a parameter
//	/fv/xv      MountField, a plain func, inline call argument
//	/fv/xv2     MountField again, a variable argument (golden rule 11)
//	/a1/y1      MountFieldAt: path and field both from parameters, two callers
//	/a2/y2      with different sub-routers — neither may borrow the other's
//	/q1/z1      MountFieldAt with variables from ONE parallel assignment
//	/q2/z2      (`q1, q2 := …`): each name links its own producer only
//	/hop/h      MountHop forwards its parameter into MountFieldAt: two hops
//	/l          negative: the helper mounts a field of its OWN local, which no
//	            caller passed in, so it must never pick up a caller's argument.
//	            It belongs at /loc/l; a field of a local is not linked to the
//	            local's producer (a separate gap, also without any helper), so
//	            the route stays at the root for now
//	/orphan     negative: a wrapper router registered on but never mounted
//	/public/pub one parameter carrying TWO routers, each mounted at its own
//	/admin/adm  prefix: a field mount takes only the routes registered on that
//	            field, never its sibling's (/public/adm, /admin/pub)
//	/public/pv  the same with a variable argument
//	/admin/av
//	/public/spub the producer registers on both fields inside a method called
//	/admin/sadm  on the value (`rs.Setup()`): followed through the receiver
//	/ipub       negative: the field holds a router registered through an
//	            intermediate local (`pub.Get(...)`, then `Public: pub`), which
//	            does not narrow to the field, so nothing is linked and the
//	            route keeps its own path rather than a guessed prefix
package main

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Router wraps chi behind an exported field.
type Router struct {
	ChiRouter *chi.Mux
}

func NewRouter() *Router { return &Router{ChiRouter: chi.NewRouter()} }

func (r *Router) Get(pattern string, h http.HandlerFunc) { r.ChiRouter.Get(pattern, h) }

// MountPair mounts one sub-router at a forwarded path and a second one at a
// fixed path of its own.
func (r *Router) MountPair(p string, sub, extra *Router) {
	r.ChiRouter.Mount(p, sub.ChiRouter)
	r.ChiRouter.Mount("/extra", extra.ChiRouter)
}

// MountField is a plain function mounting a field of its parameter.
func MountField(r chi.Router, e *Router) { r.Mount("/fv", e.ChiRouter) }

// MountFieldAt takes the path as a parameter too.
func MountFieldAt(r chi.Router, p string, e *Router) { r.Mount(p, e.ChiRouter) }

// MountHop forwards its parameter one helper further.
func MountHop(r chi.Router, e *Router) { MountFieldAt(r, "/hop", e) }

// MountLocal mounts a field of a router it builds itself.
func MountLocal(r chi.Router, _ *Router) {
	loc := LocalRoutes()
	r.Mount("/loc", loc.ChiRouter)
}

// Routers carries two routers in one value.
type Routers struct{ Public, Admin *chi.Mux }

// MountBoth mounts each field of one parameter at its own prefix.
func MountBoth(r chi.Router, rs *Routers) {
	r.Mount("/public", rs.Public)
	r.Mount("/admin", rs.Admin)
}

func BuildRouters() *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	rs.Public.Get("/pub", getItem)
	rs.Admin.Get("/adm", getItem)
	return rs
}

func BuildRoutersV() *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	rs.Public.Get("/pv", getItem)
	rs.Admin.Get("/av", getItem)
	return rs
}

// Setup registers on both fields through the receiver.
func (rs *Routers) Setup() {
	rs.Public.Get("/spub", getItem)
	rs.Admin.Get("/sadm", getItem)
}

func BuildRoutersSetup() *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	rs.Setup()
	return rs
}

func BuildRoutersLocal() *Routers {
	pub := chi.NewRouter()
	pub.Get("/ipub", getItem)
	return &Routers{Public: pub, Admin: chi.NewRouter()}
}

type Item struct {
	ID string `json:"id"`
}

func getItem(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(Item{}) }

func PairRoutes() *Router   { m := NewRouter(); m.Get("/p", getItem); return m }
func ExtraRoutes() *Router  { m := NewRouter(); m.Get("/x", getItem); return m }
func FnRoutes() *Router     { m := NewRouter(); m.Get("/xv", getItem); return m }
func FnRoutes2() *Router    { m := NewRouter(); m.Get("/xv2", getItem); return m }
func AtRoutes1() *Router    { m := NewRouter(); m.Get("/y1", getItem); return m }
func AtRoutes2() *Router    { m := NewRouter(); m.Get("/y2", getItem); return m }
func ParRoutes1() *Router   { m := NewRouter(); m.Get("/z1", getItem); return m }
func ParRoutes2() *Router   { m := NewRouter(); m.Get("/z2", getItem); return m }
func HopRoutes() *Router    { m := NewRouter(); m.Get("/h", getItem); return m }
func LocalRoutes() *Router  { m := NewRouter(); m.Get("/l", getItem); return m }
func UnusedRoutes() *Router { m := NewRouter(); m.Get("/orphan", getItem); return m }

func main() {
	r := NewRouter()

	r.MountPair("/api/p", PairRoutes(), ExtraRoutes())

	MountField(r.ChiRouter, FnRoutes())
	fn2 := FnRoutes2()
	MountField(r.ChiRouter, fn2)

	MountFieldAt(r.ChiRouter, "/a1", AtRoutes1())
	MountFieldAt(r.ChiRouter, "/a2", AtRoutes2())

	q1, q2 := ParRoutes1(), ParRoutes2()
	MountFieldAt(r.ChiRouter, "/q1", q1)
	MountFieldAt(r.ChiRouter, "/q2", q2)

	MountHop(r.ChiRouter, HopRoutes())

	MountLocal(r.ChiRouter, UnusedRoutes())

	MountBoth(r.ChiRouter, BuildRouters())
	rsv := BuildRoutersV()
	MountBoth(r.ChiRouter, rsv)
	MountBoth(r.ChiRouter, BuildRoutersSetup())
	MountBoth(r.ChiRouter, BuildRoutersLocal())

	_ = http.ListenAndServe(":8080", r.ChiRouter)
}
