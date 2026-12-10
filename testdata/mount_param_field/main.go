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
//	/loc/l      the helper mounts a field of its OWN local, which no caller
//	            passed in: it links the local's producer (issue #716) and never
//	            a caller's argument (/fv/l, /a1/l, ...)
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
//	/api/apub   two fields mounted at the SAME prefix (on two servers), both
//	/api/aadm   registered through one shared call (`rs.SetupAPI()`): each
//	            field walks that call for itself
//	/cpub/cp    the helper is handed a FIELD of its caller's parameter
//	/cadm/ca    (`MountBothC(r, c.Rs)`): the field chain is carried through
//	            the hop, so each mount still narrows to Rs.Public / Rs.Admin
//	/public/wb  a project wrapper on the whole value registers on BOTH fields
//	/admin/wb   (`rs.Get(p, h)`): the route is served under each mount
//	/admin/wadm POST: a wrapper registering on one field only (`rs.Post`): it
//	            belongs to that field's mount, never the sibling's (/public/wadm)
//	/ver1/v1p   a router bound from a multi-value call (`v1, v2 :=
//	/ver2/v2p   BuildVersions()`, `_, late := BuildLate()`): each name takes
//	/late/latep its own result, so each mount narrows to the routers of the
//	            local returned in that slot, never another's (/ver2/v1p)
//
// Fields of main's own locals (issue #716), linked to the local's producer
// call in main:
//
//	/mainloc/ml  the issue's shape: `ml := MainLocal(); Mount(.., ml.ChiRouter)`
//	/ta/tw       one constructor, two locals: each mount links its own call,
//	/tb/tw       and takes the registrations main makes on that local only
//	/ta/twa      (/ta/twb, /tb/twa must not appear); /twadm is on the Admin
//	/tb/twb      field nothing mounts and stays at the root
//	/lpublic/wb  wrappers on the whole value: /wb on both fields, /wadm on
//	/ladmin/wb   Admin only (/lpublic/wadm must not appear)
//	/ladmin/wadm
//	/lv2/v2p     the local takes the second result (/lv2/v1p must not appear)
//	/alias/ml    the mounted local is a plain copy of the producer's local
//	/helper/ml   a helper main hands the field to registers on it
//	/helper/hreg
//	/first       negative: the local is assigned twice, so it has no single
//	/second      producer and nothing is linked (/reassigned/... absent)
//	/same/sa     one constructor, two locals mounted at ONE prefix on two
//	/same/sb     routers, registering one helper down: each invocation keeps
//	             its own route
//	/repold      negative: main replaces the mounted field, so the mount
//	/repnew      serves the replacement and Build's route is not linked
//	             (/replaced/repold absent)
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

// BuildRoutersCopy registers through a plain copy of the value it returns.
func BuildRoutersCopy() *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	out := rs
	out.Public.Get("/cppub", getItem)
	out.Admin.Get("/cpadm", getItem)
	return out
}

// BuildRoutersCopyBack registers on the value and returns a copy of it.
func BuildRoutersCopyBack() *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	out := rs
	rs.Public.Get("/cbpub", getItem)
	rs.Admin.Get("/cbadm", getItem)
	return out
}

// MountBothV mounts each field of a Routers value.
func MountBothV(r chi.Router, rs Routers) {
	r.Mount("/vpublic", rs.Public)
	r.Mount("/vadmin", rs.Admin)
}

// BuildRoutersCopyDiverged copies a Routers VALUE, then replaces a field on
// the source: the copy it returns still holds the first Admin router, so only
// /dvold is served under /vadmin; /dvnew is registered on a router nothing
// mounts.
func BuildRoutersCopyDiverged() Routers {
	rs := Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	out := rs
	rs.Admin = chi.NewRouter()
	rs.Admin.Get("/dvnew", getItem)
	out.Admin.Get("/dvold", getItem)
	return out
}

// BuildRoutersCopyDivergedOut is the mirror: the copy's field is replaced, so
// the source's registration (/dvsrc) is not on the returned Admin router.
func BuildRoutersCopyDivergedOut() Routers {
	rs := Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	out := rs
	out.Admin = chi.NewRouter()
	rs.Admin.Get("/dvsrc", getItem)
	out.Admin.Get("/dvown", getItem)
	return out
}

func BuildRoutersLocal() *Routers {
	pub := chi.NewRouter()
	pub.Get("/ipub", getItem)
	return &Routers{Public: pub, Admin: chi.NewRouter()}
}

// Get registers one route on both fields.
func (rs *Routers) Get(p string, h http.HandlerFunc) {
	rs.Public.Get(p, h)
	rs.Admin.Get(p, h)
}

// Post registers on the admin field only.
func (rs *Routers) Post(p string, h http.HandlerFunc) { rs.Admin.Post(p, h) }

func BuildRoutersWrap() *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	rs.Get("/wb", getItem)
	rs.Post("/wadm", getItem)
	return rs
}

// MountServers mounts each field at the SAME prefix, on two different servers
// (a public and an internal listener).
func MountServers(pub, adm chi.Router, rs *Routers) {
	pub.Mount("/api", rs.Public)
	adm.Mount("/api", rs.Admin)
}

// SetupAPI registers on both fields through one shared call.
func (rs *Routers) SetupAPI() {
	rs.Public.Get("/apub", getItem)
	rs.Admin.Get("/aadm", getItem)
}

func BuildRoutersAPI() *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	rs.SetupAPI()
	return rs
}

// Config carries the routers one field further down.
type Config struct{ Rs *Routers }

// MountConfig hands a FIELD of its parameter to the helper that mounts.
func MountConfig(r chi.Router, c *Config) { MountBothC(r, c.Rs) }

func MountBothC(r chi.Router, rs *Routers) {
	r.Mount("/cpub", rs.Public)
	r.Mount("/cadm", rs.Admin)
}

func BuildConfig() *Config {
	c := &Config{Rs: &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}}
	c.Rs.Public.Get("/cp", getItem)
	c.Rs.Admin.Get("/ca", getItem)
	return c
}

// BuildVersions returns two values; each caller variable takes its own slot.
func BuildVersions() (*Routers, *Routers) {
	v1 := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	v1.Public.Get("/v1p", getItem)
	v2 := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	v2.Public.Get("/v2p", getItem)
	return v1, v2
}

// BuildLate returns the routers in its second slot.
func BuildLate() (error, *Routers) {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	rs.Public.Get("/latep", getItem)
	return nil, rs
}

func MountPublicAt(r chi.Router, p string, rs *Routers) { r.Mount(p, rs.Public) }

// MainLocal builds the value main holds in a local and mounts a field of.
func MainLocal() *Router {
	m := &Router{ChiRouter: chi.NewRouter()}
	m.ChiRouter.Get("/ml", getItem)
	return m
}

// BuildTwin is called twice: each local mounts its own Public field.
func BuildTwin() *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	rs.Public.Get("/tw", getItem)
	rs.Admin.Get("/twadm", getItem)
	return rs
}

func BuildFirst() *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	rs.Public.Get("/first", getItem)
	return rs
}

func BuildSecond() *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	rs.Public.Get("/second", getItem)
	return rs
}

// BuildVia registers its path one helper down, so the route node is the same
// in every invocation and only the BuildVia call tells them apart.
func BuildVia(p string) *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	setupVia(rs, p)
	return rs
}

func setupVia(rs *Routers, p string) { rs.Public.Get(p, getItem) }

func BuildRepOld() *Routers {
	rs := &Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	rs.Public.Get("/repold", getItem)
	return rs
}

func NewRepRouter() *chi.Mux {
	m := chi.NewRouter()
	m.Get("/repnew", getItem)
	return m
}

// RegisterOn registers on a router it is handed.
func RegisterOn(r chi.Router) { r.Get("/hreg", getItem) }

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
	MountBoth(r.ChiRouter, BuildRoutersWrap())
	MountBoth(r.ChiRouter, BuildRoutersCopy())
	MountBoth(r.ChiRouter, BuildRoutersCopyBack())
	MountBothV(r.ChiRouter, BuildRoutersCopyDiverged())
	MountBothV(r.ChiRouter, BuildRoutersCopyDivergedOut())

	pubSrv, admSrv := chi.NewRouter(), chi.NewRouter()
	api := BuildRoutersAPI()
	MountServers(pubSrv, admSrv, api)
	go func() { _ = http.ListenAndServe(":8081", admSrv) }()
	go func() { _ = http.ListenAndServe(":8082", pubSrv) }()

	MountConfig(r.ChiRouter, BuildConfig())

	v1, v2 := BuildVersions()
	MountPublicAt(r.ChiRouter, "/ver1", v1)
	MountPublicAt(r.ChiRouter, "/ver2", v2)
	_, late := BuildLate()
	MountPublicAt(r.ChiRouter, "/late", late)

	// Fields of locals of main itself (issue #716).
	ml := MainLocal()
	r.ChiRouter.Mount("/mainloc", ml.ChiRouter)

	ta, tb := BuildTwin(), BuildTwin()
	ta.Public.Get("/twa", getItem)
	tb.Public.Get("/twb", getItem)
	r.ChiRouter.Mount("/ta", ta.Public)
	r.ChiRouter.Mount("/tb", tb.Public)

	wl := BuildRoutersWrap()
	r.ChiRouter.Mount("/lpublic", wl.Public)
	r.ChiRouter.Mount("/ladmin", wl.Admin)

	_, tv2 := BuildVersions()
	r.ChiRouter.Mount("/lv2", tv2.Public)

	alias := MainLocal()
	same := alias
	r.ChiRouter.Mount("/alias", same.ChiRouter)

	ra := BuildFirst()
	ra = BuildSecond()
	r.ChiRouter.Mount("/reassigned", ra.Public)

	hl := MainLocal()
	RegisterOn(hl.ChiRouter)
	r.ChiRouter.Mount("/helper", hl.ChiRouter)

	sa, sb := BuildVia("/sa"), BuildVia("/sb")
	left, right := chi.NewRouter(), chi.NewRouter()
	left.Mount("/same", sa.Public)
	right.Mount("/same", sb.Public)
	go func() { _ = http.ListenAndServe(":8081", left) }()
	go func() { _ = http.ListenAndServe(":8082", right) }()

	rp := BuildRepOld()
	rp.Public = NewRepRouter()
	r.ChiRouter.Mount("/replaced", rp.Public)

	_ = http.ListenAndServe(":8080", r.ChiRouter)
}
