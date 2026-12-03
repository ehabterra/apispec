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
	select {}
}
