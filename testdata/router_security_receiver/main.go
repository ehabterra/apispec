// Package main pins router-scope middleware (`Use`) to the router it is called
// on (issue #718). Every shape registers routes on two routers from one
// function, so "same caller" cannot tell them apart: only the Use receiver can.
//
//	A  admin.Use in the helper; routers built and mounted by the caller
//	B  the same through `local := admin; local.Use(auth)`
//	C  as A, the routers held in struct fields at the caller: no producer
//	   link (#676), so routes stay flat under the helper and unprefixed
//	D  as B, with struct fields
//	E  two routers in one function, no mounts
//	F  routers derived from the Use receiver (Route closure, With) keep it
//	G  a local written twice: not followed; nothing nests it (both open)
//	I  a method reaching its fields through a copy of its receiver
//	J  as G, flat: the Use still reaches both siblings, as before
//	K  one struct-held router read into two locals: the same router
//	N  as I, flat: two fields of one value, nothing mounts them
//	O  as N, one field set to the other elsewhere: may be one router
//	P  as N, both fields made from one router: one router
//	Q  Use on a copy of the holder that is written twice: not pinned
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
)

// auth validates a JWT, so the bearerAuth preset maps it to a scheme.
func auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = jwt.Parse(r.Header.Get("Authorization"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		next.ServeHTTP(w, r)
	})
}

func h(w http.ResponseWriter, r *http.Request) {}

// Routers carries two routers in fields: a composite-literal field has no
// producer, so its registrations stay flat under the helper that makes them.
type Routers struct {
	Public *chi.Mux
	Admin  *chi.Mux
}

// Shape A: Use straight on the admin parameter.
func registerA(pub, admin *chi.Mux) {
	admin.Use(auth)
	pub.Get("/a/pub", h)
	admin.Get("/a/adm", h)
}

// Shape B: Use through a local alias of the admin parameter.
func registerB(pub, admin *chi.Mux) {
	local := admin
	local.Use(auth)
	pub.Get("/b/pub", h)
	admin.Get("/b/adm", h)
}

// Shape C: as A, with the routers held in struct fields at the caller.
func registerC(pub, admin *chi.Mux) {
	admin.Use(auth)
	pub.Get("/c/pub", h)
	admin.Get("/c/adm", h)
}

// Shape D: as B, with the routers held in struct fields at the caller.
func registerD(pub, admin *chi.Mux) {
	local := admin
	local.Use(auth)
	pub.Get("/d/pub", h)
	admin.Get("/d/adm", h)
}

// Shape F: routers derived from the Use receiver keep its middleware; the
// unrelated sibling router does not get it.
func registerF(pub, admin *chi.Mux) {
	admin.Use(auth)
	admin.Route("/f/v1", func(r chi.Router) {
		r.Get("/sub", h)
	})
	g := admin.With()
	g.Get("/f/with", h)
	pub.Get("/f/pub", h)
}

// Shape G: a local written twice is not one router; the alias must not be
// followed, and neither route is claimed for it.
func registerG(pub, admin *chi.Mux, flip bool) {
	local := admin
	if flip {
		local = pub
	}
	local.Use(auth)
	pub.Get("/g/pub", h)
	admin.Get("/g/adm", h)
}

// Shape J: as G, flat under the helper (struct-field arguments), so the Use
// and both routes are siblings. The local may hold either router, so the Use
// keeps reaching both, as before: nothing pins it to one.
func registerJ(pub, admin *chi.Mux, flip bool) {
	local := admin
	if flip {
		local = pub
	}
	local.Use(auth)
	pub.Get("/j/pub", h)
	admin.Get("/j/adm", h)
}

func shapeA() {
	root := chi.NewRouter()
	pub, admin := chi.NewRouter(), chi.NewRouter()
	registerA(pub, admin)
	root.Mount("/public", pub)
	root.Mount("/admin", admin)
	_ = http.ListenAndServe(":8081", root)
}

func shapeB() {
	root := chi.NewRouter()
	pub, admin := chi.NewRouter(), chi.NewRouter()
	registerB(pub, admin)
	root.Mount("/public", pub)
	root.Mount("/admin", admin)
	_ = http.ListenAndServe(":8082", root)
}

func shapeC() {
	root := chi.NewRouter()
	rs := Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	registerC(rs.Public, rs.Admin)
	root.Mount("/public", rs.Public)
	root.Mount("/admin", rs.Admin)
	_ = http.ListenAndServe(":8083", root)
}

func shapeD() {
	root := chi.NewRouter()
	rs := Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	registerD(rs.Public, rs.Admin)
	root.Mount("/public", rs.Public)
	root.Mount("/admin", rs.Admin)
	_ = http.ListenAndServe(":8084", root)
}

// Shape E: two routers in one function, no mounts, served separately.
func shapeE() {
	pub := chi.NewRouter()
	admin := chi.NewRouter()
	admin.Use(auth)
	pub.Get("/e/pub", h)
	admin.Get("/e/adm", h)
	go func() { _ = http.ListenAndServe(":8085", pub) }()
	_ = http.ListenAndServe(":8086", admin)
}

func shapeF() {
	root := chi.NewRouter()
	pub, admin := chi.NewRouter(), chi.NewRouter()
	registerF(pub, admin)
	root.Mount("/public", pub)
	root.Mount("/admin", admin)
	_ = http.ListenAndServe(":8087", root)
}

func shapeJ(flip bool) {
	root := chi.NewRouter()
	rs := Routers{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	registerJ(rs.Public, rs.Admin, flip)
	root.Mount("/public", rs.Public)
	root.Mount("/admin", rs.Admin)
	_ = http.ListenAndServe(":8090", root)
}

func shapeG(flip bool) {
	root := chi.NewRouter()
	pub, admin := chi.NewRouter(), chi.NewRouter()
	registerG(pub, admin, flip)
	root.Mount("/public", pub)
	root.Mount("/admin", admin)
	_ = http.ListenAndServe(":8088", root)
}

// Pair holds two routers its producer registers on through a method.
type Pair struct {
	Public *chi.Mux
	Admin  *chi.Mux
}

// Shape I: the method reaches the fields through a copy of its receiver; each
// field's mount takes only that field's routes, and the admin field's Use only
// admin's.
func (p *Pair) setup() {
	x := p
	x.Admin.Use(auth)
	x.Public.Get("/i/pub", h)
	x.Admin.Get("/i/adm", h)
}

func buildPair() *Pair {
	p := &Pair{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	p.setup()
	return p
}

func mountPair(r chi.Router, p *Pair) {
	r.Mount("/public", p.Public)
	r.Mount("/admin", p.Admin)
}

func shapeI() {
	root := chi.NewRouter()
	mountPair(root, buildPair())
	_ = http.ListenAndServe(":8089", root)
}

// App holds the router its methods register on.
type App struct{ Router *chi.Mux }

// Shape K: two locals read the same field. Each is written once, but neither
// write makes the router, so the two names may hold one router — and here do:
// the Use guards the route.
func (a *App) routes() {
	r := a.Router
	r.Use(auth)
	api := a.Router
	api.Get("/k/s", h)
}

func shapeK() {
	app := &App{Router: chi.NewRouter()}
	app.routes()
	_ = http.ListenAndServe(":8091", app.Router)
}

// Shape L: a helper hands back the router it was given. A call's result is
// not known to be a new router, so `api` may be admin itself — and here is:
// the Use guards the route.
func same(r chi.Router) chi.Router { return r }

func registerL(admin *chi.Mux) {
	admin.Use(auth)
	api := same(admin)
	api.Get("/l/s", h)
}

func shapeL() {
	root := chi.NewRouter()
	b := chi.NewRouter()
	registerL(b)
	root.Mount("/b", b)
	_ = http.ListenAndServe(":8092", root)
}

// Flat holds two routers its method registers on, each served on its own.
type Flat struct {
	Open    *chi.Mux
	Guarded *chi.Mux
}

// Shape N: two fields of one value hold two routers, so the Use on one
// guards its routes only, with nothing mounting either.
func (f *Flat) setup() {
	f.Guarded.Use(auth)
	f.Open.Get("/n/pub", h)
	f.Guarded.Get("/n/adm", h)
}

func shapeN() {
	f := &Flat{Open: chi.NewRouter(), Guarded: chi.NewRouter()}
	f.setup()
	go func() { _ = http.ListenAndServe(":8093", f.Open) }()
	_ = http.ListenAndServe(":8094", f.Guarded)
}

// Twin's fields are made apart, but link sets one to the other.
type Twin struct {
	Front *chi.Mux
	Back  *chi.Mux
}

func link(t *Twin) { t.Front = t.Back }

// Shape O: a field written anywhere from another router may hold the Use's
// router, so the Use still reaches both.
func (t *Twin) setup() {
	t.Back.Use(auth)
	t.Front.Get("/o/pub", h)
	t.Back.Get("/o/adm", h)
}

func shapeO() {
	t := &Twin{Front: chi.NewRouter(), Back: chi.NewRouter()}
	link(t)
	t.setup()
	_ = http.ListenAndServe(":8095", t.Back)
}

// Shared's fields are both made from one router.
type Shared struct {
	Left  *chi.Mux
	Right *chi.Mux
}

// Shape P: both fields hold the same router, so the Use guards both routes.
func (s *Shared) setup() {
	s.Right.Use(auth)
	s.Left.Get("/p/pub", h)
	s.Right.Get("/p/adm", h)
}

func shapeP() {
	r := chi.NewRouter()
	s := &Shared{Left: r, Right: r}
	s.setup()
	_ = http.ListenAndServe(":8096", r)
}

// Shape Q: the Use is on a copy of p that may hold other instead, so it may be
// either value's admin router; nothing confines it to p's.
func registerQ(p, other *Pair, flip bool) {
	q := p
	if flip {
		q = other
	}
	q.Admin.Use(auth)
	p.Public.Get("/q/pub", h)
	p.Admin.Get("/q/adm", h)
}

func shapeQ(flip bool) {
	p := &Pair{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	o := &Pair{Public: chi.NewRouter(), Admin: chi.NewRouter()}
	registerQ(p, o, flip)
	go func() { _ = http.ListenAndServe(":8097", p.Public) }()
	_ = http.ListenAndServe(":8098", p.Admin)
}

// Halves holds two routers; Server takes them in by embedding it.
type Halves struct {
	Up   *chi.Mux
	Down *chi.Mux
}

// Server promotes Up and Down from the embedded Halves.
type Server struct{ Halves }

// Shape S: the literal that makes the server keys the embedded Halves, not
// Up and Down, and the Halves handed in holds one router in both. A promoted
// field is not read off the literal, so the Use guards both routes.
func (s *Server) setup() {
	s.Down.Use(auth)
	s.Up.Get("/s/pub", h)
	s.Down.Get("/s/adm", h)
}

func newServer(hs Halves) *Server {
	s := &Server{Halves: hs}
	s.setup()
	return s
}

func shapeS() {
	r := chi.NewRouter()
	_ = newServer(Halves{Up: r, Down: r})
	_ = http.ListenAndServe(":8099", r)
}

// Wrapped forwards every router method to the router it embeds.
type Wrapped struct{ chi.Router }

// Boxes holds two wrappers.
type Boxes struct {
	Lo *Wrapped
	Hi *Wrapped
}

// Shape T: two wrappers are two values, but both forward to one router, so the
// Use guards both routes.
func (b *Boxes) setup() {
	b.Hi.Use(auth)
	b.Lo.Get("/t/pub", h)
	b.Hi.Get("/t/adm", h)
}

func shapeT() {
	r := chi.NewRouter()
	b := &Boxes{Lo: &Wrapped{Router: r}, Hi: &Wrapped{Router: r}}
	b.setup()
	_ = http.ListenAndServe(":8100", r)
}

// Duo holds two routers made by pickU.
type Duo struct {
	West *chi.Mux
	East *chi.Mux
}

var (
	sharedU  = chi.NewRouter()
	useFresh = len(http.MethodGet) > 3
)

// pickU makes a router on one path and hands back sharedU on the other,
// through a bare return of its named result.
func pickU() (r *chi.Mux) {
	r = sharedU
	if useFresh {
		return chi.NewRouter()
	}
	return
}

// Shape U: both fields may hold sharedU, so the Use guards both routes.
func (d *Duo) setup() {
	d.East.Use(auth)
	d.West.Get("/u/pub", h)
	d.East.Get("/u/adm", h)
}

func shapeU() {
	d := &Duo{West: pickU(), East: pickU()}
	d.setup()
	_ = http.ListenAndServe(":8101", sharedU)
}

// Slots holds two routers, replaced wholesale after they are made.
type Slots struct {
	North *chi.Mux
	South *chi.Mux
}

// Shape V: the value is overwritten with one holding a single router in both
// fields, so the Use guards both routes.
func (s *Slots) setup() {
	s.South.Use(auth)
	s.North.Get("/v/pub", h)
	s.South.Get("/v/adm", h)
}

func shapeV() {
	r := chi.NewRouter()
	s := &Slots{North: chi.NewRouter(), South: chi.NewRouter()}
	*s = Slots{r, r}
	s.setup()
	_ = http.ListenAndServe(":8102", r)
}

// Cells holds two routers, replaced wholesale by a helper's result.
type Cells struct {
	Inner *chi.Mux
	Outer *chi.Mux
}

func sameCells(r *chi.Mux) Cells { return Cells{Inner: r, Outer: r} }

// Shape W: as V, with the replacement made by a call.
func (c *Cells) setup() {
	c.Outer.Use(auth)
	c.Inner.Get("/w/pub", h)
	c.Outer.Get("/w/adm", h)
}

func shapeW() {
	r := chi.NewRouter()
	c := &Cells{Inner: chi.NewRouter(), Outer: chi.NewRouter()}
	*c = sameCells(r)
	c.setup()
	_ = http.ListenAndServe(":8103", r)
}

// Crates holds two wrappers, each around a router of its own.
type Crates struct {
	Fore *Wrapped
	Aft  *Wrapped
}

// Shape X: as T, with each wrapper around a router it makes, so the Use guards
// its own field's routes only.
func (c *Crates) setup() {
	c.Aft.Use(auth)
	c.Fore.Get("/x/pub", h)
	c.Aft.Get("/x/adm", h)
}

func shapeX() {
	c := &Crates{Fore: &Wrapped{Router: chi.NewRouter()}, Aft: &Wrapped{Router: chi.NewRouter()}}
	c.setup()
	go func() { _ = http.ListenAndServe(":8104", c.Fore) }()
	_ = http.ListenAndServe(":8105", c.Aft)
}

func main() {
	go shapeA()
	go shapeB()
	go shapeC()
	go shapeD()
	go shapeE()
	go shapeF()
	go shapeG(len(http.MethodGet) > 3)
	go shapeI()
	go shapeJ(len(http.MethodGet) > 3)
	go shapeK()
	go shapeL()
	go shapeN()
	go shapeO()
	go shapeP()
	go shapeQ(len(http.MethodGet) > 3)
	go shapeS()
	go shapeT()
	go shapeU()
	go shapeV()
	go shapeW()
	go shapeX()
	select {}
}
