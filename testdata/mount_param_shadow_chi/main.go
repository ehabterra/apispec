// Fixture: a helper that mounts a router declares a local named like its router
// parameter (issue #877).
//
//	func (a *app) mount(p string, sub chi.Router) {
//		if sub := other(); sub != nil {
//			a.r.Mount(p, sub)
//		}
//	}
//
// The local is another router, so the one the caller passed is not mounted and
// its routes stay at the root, as those of any router nothing mounts do. A
// local made from the parameter still is the caller's router.
//
//	/method/local, /func/local, /nested/local   another router is mounted
//	/m, /f, /n                                  the callers' routers, not mounted
//	/copy/c, /assert/a, /again/g, /chain/d      made from the parameter: mounted
//	/made/w, /var/v, /with/t, /type/x           the same
//	/literal/i, /pointer/o, /stored/s           what the local holds is not known: mounted
//	/kept/k, /deferred/j                        the caller stored it, a call returns it: mounted
//	/inside/u, /within/q                        the parameter is mounted inside the local
//	/field/fields, /cycle/y                     another router, but not certain: mounted
//	/either/e, /either/local, /default/z        may be the parameter: mounted
package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func h(http.ResponseWriter, *http.Request) {}

func methodRoutes() chi.Router { r := chi.NewRouter(); r.Get("/m", h); return r }
func funcRoutes() chi.Router   { r := chi.NewRouter(); r.Get("/f", h); return r }
func nestedRoutes() chi.Router { r := chi.NewRouter(); r.Get("/n", h); return r }
func copyRoutes() chi.Router   { r := chi.NewRouter(); r.Get("/c", h); return r }
func assertRoutes() chi.Router { r := chi.NewRouter(); r.Get("/a", h); return r }
func againRoutes() chi.Router  { r := chi.NewRouter(); r.Get("/g", h); return r }
func chainRoutes() chi.Router  { r := chi.NewRouter(); r.Get("/d", h); return r }
func madeRoutes() chi.Router   { r := chi.NewRouter(); r.Get("/w", h); return r }
func varRoutes() chi.Router    { r := chi.NewRouter(); r.Get("/v", h); return r }
func withRoutes() chi.Router   { r := chi.NewRouter(); r.Get("/t", h); return r }
func typeRoutes() chi.Router   { r := chi.NewRouter(); r.Get("/x", h); return r }
func eitherRoutes() chi.Router { r := chi.NewRouter(); r.Get("/e", h); return r }
func nilRoutes() chi.Router    { r := chi.NewRouter(); r.Get("/z", h); return r }
func litRoutes() chi.Router    { r := chi.NewRouter(); r.Get("/i", h); return r }
func ptrRoutes() chi.Router    { r := chi.NewRouter(); r.Get("/o", h); return r }
func storedRoutes() chi.Router { r := chi.NewRouter(); r.Get("/s", h); return r }
func keptRoutes() chi.Router   { r := chi.NewRouter(); r.Get("/k", h); return r }
func deferRoutes() chi.Router  { r := chi.NewRouter(); r.Get("/j", h); return r }
func insideRoutes() chi.Router { r := chi.NewRouter(); r.Get("/u", h); return r }
func withinRoutes() chi.Router { r := chi.NewRouter(); r.Get("/q", h); return r }
func spare() chi.Router        { r := chi.NewRouter(); r.Get("/spare", h); return r }
func cycleRoutes() chi.Router  { r := chi.NewRouter(); r.Get("/y", h); return r }
func other() chi.Router        { r := chi.NewRouter(); r.Get("/local", h); return r }

type holder struct{ Routes chi.Router }

func fieldRoutes() *holder {
	v := &holder{Routes: chi.NewRouter()}
	v.Routes.Get("/fields", h)
	return v
}

type app struct{ r chi.Router }

func (a *app) mountMethod(p string, sub chi.Router) {
	if sub := other(); sub != nil {
		a.r.Mount(p, sub)
	}
}

func mountFunc(r chi.Router, p string, sub chi.Router) {
	if sub := other(); sub != nil {
		r.Mount(p, sub)
	}
}

func mount(r chi.Router, p string, sub chi.Router) { r.Mount(p, sub) }

// mountNested hands its local to a helper whose parameter has the same name.
func mountNested(r chi.Router, p string, sub chi.Router) {
	if sub := other(); sub != nil {
		mount(r, p, sub)
	}
}

// mountField mounts a field of a local named like the parameter.
func mountField(r chi.Router, p string, v *holder) {
	if v := (&holder{Routes: other()}); v != nil {
		r.Mount(p, v.Routes)
	}
}

func (a *app) mountCopy(p string, sub chi.Router) {
	if sub := sub; sub != nil {
		a.r.Mount(p, sub)
	}
}

func (a *app) mountAssert(p string, sub http.Handler) {
	if sub, ok := sub.(chi.Router); ok {
		a.r.Mount(p, sub)
	}
}

// mountAgain copies the parameter and then the copy, back to the first name.
func (a *app) mountAgain(p string, sub chi.Router) {
	c := sub
	{
		sub := c
		a.r.Mount(p, sub)
	}
}

// mountChain goes through two locals before it is back at the first name.
func (a *app) mountChain(p string, sub chi.Router) {
	c := sub
	d := c
	{
		sub := d
		a.r.Mount(p, sub)
	}
}

// mountMade copies a value made from the parameter back to the first name.
func (a *app) mountMade(p string, sub chi.Router) {
	c := sub.With()
	{
		sub := c
		a.r.Mount(p, sub)
	}
}

// mountVar copies the parameter with a var declaration.
func (a *app) mountVar(p string, sub chi.Router) {
	var c = sub
	{
		sub := c
		a.r.Mount(p, sub)
	}
}

// mountWith makes the local from a copy of the parameter.
func (a *app) mountWith(p string, sub chi.Router) {
	c := sub
	{
		sub := c.With()
		a.r.Mount(p, sub)
	}
}

// mountType asserts the type of a copy of the parameter.
func (a *app) mountType(p string, sub chi.Router) {
	c := sub
	if sub, ok := c.(*chi.Mux); ok {
		a.r.Mount(p, sub)
	}
}

// mountEither may mount another router: both are documented.
func (a *app) mountEither(p string, sub chi.Router) {
	{
		sub := sub
		if sub == nil {
			sub = other()
		}
		a.r.Mount(p, sub)
	}
}

// mountDefault does the same through a copy. The caller's router keeps its
// prefix; the other one is not followed to the mount, and stays at the root.
func (a *app) mountDefault(p string, sub chi.Router) {
	c := sub
	if c == nil {
		c = spare()
	}
	{
		sub := c
		a.r.Mount(p, sub)
	}
}

// mountLiteral gets the parameter back from a function literal.
func (a *app) mountLiteral(p string, sub chi.Router) {
	f := func() chi.Router { return sub }
	{
		sub := f()
		a.r.Mount(p, sub)
	}
}

// mountPointer writes the local through its address.
func (a *app) mountPointer(p string, sub chi.Router) {
	c := sub
	{
		var sub chi.Router
		q := &sub
		*q = c
		a.r.Mount(p, sub)
	}
}

var stored chi.Router

func getStored() chi.Router { return stored }

// mountStored gets the parameter back from a package variable.
func (a *app) mountStored(p string, sub chi.Router) {
	stored = sub
	{
		sub := getStored()
		a.r.Mount(p, sub)
	}
}

// kept is where main stores a router it also passes.
var kept chi.Router

type slot int

func firstSlot() slot { return 0 }

func (slot) router() chi.Router { return kept }

// mountKept gets the caller's router from a method that returns the stored one.
func (a *app) mountKept(p string, sub chi.Router) {
	if sub := firstSlot().router(); sub != nil {
		a.r.Mount(p, sub)
	}
}

// replaced returns the stored router: the deferred function sets the result.
func replaced() (out chi.Router) {
	defer func() { out = kept }()
	return chi.NewRouter()
}

// mountDeferred gets the caller's router from a deferred write to a result.
func (a *app) mountDeferred(p string, sub chi.Router) {
	if sub := replaced(); sub != nil {
		a.r.Mount(p, sub)
	}
}

// mountInside mounts the parameter in a new router, which the local copies.
func (a *app) mountInside(p string, sub chi.Router) {
	c := chi.NewRouter()
	c.Mount("/", sub)
	{
		sub := c
		a.r.Mount(p, sub)
	}
}

// mountWithin hands the parameter to a helper that mounts it in the local.
func (a *app) mountWithin(p string, sub chi.Router) {
	c := sub
	{
		sub := chi.NewRouter()
		mount(sub, "/", c)
		a.r.Mount(p, sub)
	}
}

// mountCycle copies two locals from each other, and neither from the parameter.
func (a *app) mountCycle(p string, sub chi.Router) {
	var c = other()
	d := c
	c = d
	{
		sub := d
		a.r.Mount(p, sub)
	}
}

func main() {
	r := chi.NewRouter()
	a := &app{r}
	a.mountMethod("/method", methodRoutes())
	mountFunc(r, "/func", funcRoutes())
	mountNested(r, "/nested", nestedRoutes())
	mountField(r, "/field", fieldRoutes())
	a.mountCopy("/copy", copyRoutes())
	a.mountAssert("/assert", assertRoutes())
	a.mountAgain("/again", againRoutes())
	a.mountChain("/chain", chainRoutes())
	a.mountMade("/made", madeRoutes())
	a.mountVar("/var", varRoutes())
	a.mountWith("/with", withRoutes())
	a.mountType("/type", typeRoutes())
	a.mountEither("/either", eitherRoutes())
	a.mountDefault("/default", nilRoutes())
	a.mountLiteral("/literal", litRoutes())
	a.mountPointer("/pointer", ptrRoutes())
	a.mountStored("/stored", storedRoutes())
	kept = keptRoutes()
	a.mountKept("/kept", kept)
	kept = deferRoutes()
	a.mountDeferred("/deferred", kept)
	a.mountInside("/inside", insideRoutes())
	a.mountWithin("/within", withinRoutes())
	a.mountCycle("/cycle", cycleRoutes())
	_ = http.ListenAndServe(":8080", r)
}
