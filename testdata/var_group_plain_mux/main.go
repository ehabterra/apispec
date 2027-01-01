// Package main declares a router group with a plain `var` (#767): `var g =
// r.PathPrefix("/a").Subrouter()` is the same write as the `:=` form, so a
// function, a method and a closure must place their routes under /a. Every
// `var` shape has a `:=` twin. A name that another variable of the function
// shares is not read, and those programs keep what they documented before.
package main

import (
	"net/http"

	"github.com/gorilla/mux"
)

func H(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }

func cond() bool { return len(http.MethodGet) > 0 }

func get(r *mux.Router, p string) { r.HandleFunc(p, H).Methods("GET") }

// --- functions ----------------------------------------------------------------

func short(r *mux.Router) { g := r.PathPrefix("/short").Subrouter(); get(g, "/x") }
func untyped(r *mux.Router) {
	var g = r.PathPrefix("/untyped").Subrouter()
	g.HandleFunc("/x", H).Methods("GET")
}
func typed(r *mux.Router) {
	var g *mux.Router = r.PathPrefix("/typed").Subrouter()
	g.HandleFunc("/x", H).Methods("GET")
	g.HandleFunc("/y", H).Methods("GET")
}

func shortDirect(r *mux.Router) {
	g := r.PathPrefix("/sdirect").Subrouter()
	g.HandleFunc("/x", H).Methods("GET")
}

func parallel(r *mux.Router) {
	var a, b = r.PathPrefix("/pa").Subrouter(), r.PathPrefix("/pb").Subrouter()
	a.HandleFunc("/x", H).Methods("GET")
	b.HandleFunc("/x", H).Methods("GET")
}

func parallelShort(r *mux.Router) {
	a, b := r.PathPrefix("/sa").Subrouter(), r.PathPrefix("/sb").Subrouter()
	a.HandleFunc("/x", H).Methods("GET")
	b.HandleFunc("/x", H).Methods("GET")
}

func twoVals(r *mux.Router) (*mux.Router, error) { return r.PathPrefix("/tv").Subrouter(), nil }

// One call, two results.
func withErr(r *mux.Router) {
	var g, err = twoVals(r)
	_ = err
	g.HandleFunc("/vx", H).Methods("GET")
}

func withErrShort(r *mux.Router) {
	g, err := twoVals(r)
	_ = err
	g.HandleFunc("/sx", H).Methods("GET")
}

// --- methods ------------------------------------------------------------------

type S struct{}

func (S) mshort(r *mux.Router) {
	g := r.PathPrefix("/mshort").Subrouter()
	g.HandleFunc("/x", H).Methods("GET")
}
func (S) muntyped(r *mux.Router) {
	var g = r.PathPrefix("/muntyped").Subrouter()
	g.HandleFunc("/x", H).Methods("GET")
}
func (s *S) ptyped(r *mux.Router) {
	var g *mux.Router = r.PathPrefix("/ptyped").Subrouter()
	g.HandleFunc("/x", H).Methods("GET")
}

// --- closures -----------------------------------------------------------------

func closures(r *mux.Router) {
	func() {
		var g = r.PathPrefix("/cvar").Subrouter()
		g.HandleFunc("/cvar-x", H).Methods("GET")
	}()
	func() {
		g := r.PathPrefix("/cshort").Subrouter()
		g.HandleFunc("/cshort-x", H).Methods("GET")
	}()
}

// The same name written again on a branch: one variable, both prefixes.
func reused(r *mux.Router) {
	var g = r.PathPrefix("/re1").Subrouter()
	g.HandleFunc("/x", H).Methods("GET")
	if cond() {
		g = r.PathPrefix("/re2").Subrouter()
	}
	g.HandleFunc("/y", H).Methods("GET")
}

func reusedShort(r *mux.Router) {
	g := r.PathPrefix("/se1").Subrouter()
	g.HandleFunc("/x", H).Methods("GET")
	if cond() {
		g = r.PathPrefix("/se2").Subrouter()
	}
	g.HandleFunc("/y", H).Methods("GET")
}

// --- the name is shared: not read, documented as before --------------------------
//
// Change-detectors for the limit. The tracker binds a router name per
// function, not per variable, so a name two variables share cannot be told
// apart; the `var` is left as it was, and so is the program.

func shadow(r *mux.Router) {
	var g = r.PathPrefix("/outer").Subrouter()
	{
		var g = r.PathPrefix("/inner").Subrouter()
		g.HandleFunc("/x", H).Methods("GET")
	}
	g.HandleFunc("/y", H).Methods("GET")
}

func shadowShort(r *mux.Router) {
	g := r.PathPrefix("/souter").Subrouter()
	{
		g := r.PathPrefix("/sinner").Subrouter()
		g.HandleFunc("/sx", H).Methods("GET")
	}
	g.HandleFunc("/sy", H).Methods("GET")
}

func param(r *mux.Router) {
	{
		var r = r.PathPrefix("/prm").Subrouter()
		r.HandleFunc("/x", H).Methods("GET")
	}
	r.HandleFunc("/y", H).Methods("GET")
}

// A variable the function returns: its caller binds the result to its own name.
func returned(r *mux.Router) *mux.Router {
	var g = r.PathPrefix("/ret").Subrouter()
	return g
}

func returnedShort(r *mux.Router) *mux.Router {
	g := r.PathPrefix("/rets").Subrouter()
	return g
}

func useReturned(r *mux.Router) {
	{
		r := returned(r)
		r.HandleFunc("/x", H).Methods("GET")
	}
	r.HandleFunc("/b", H).Methods("GET")
}

func useReturnedShort(r *mux.Router) {
	{
		r := returnedShort(r)
		r.HandleFunc("/sx2", H).Methods("GET")
	}
	r.HandleFunc("/rsb", H).Methods("GET")
}

// A variable the returned value is built from: the same rule one step removed.
func wrapM(g *mux.Router) *mux.Router { return g.PathPrefix("/W").Subrouter() }

func viaCall(r *mux.Router) *mux.Router {
	var g = r.PathPrefix("/vc").Subrouter()
	x := wrapM(g)
	return x
}

func viaGroup(r *mux.Router) *mux.Router {
	var g = r.PathPrefix("/vg").Subrouter()
	x := g.PathPrefix("/S").Subrouter()
	return x
}

func viaPair(r *mux.Router) (*mux.Router, error) {
	var g = r.PathPrefix("/vp").Subrouter()
	x, err := wrapPair(g)
	return x, err
}

func wrapPair(g *mux.Router) (*mux.Router, error) { return g.PathPrefix("/P").Subrouter(), nil }

func useVia(r *mux.Router) {
	{
		r := viaCall(r)
		r.HandleFunc("/vcx", H).Methods("GET")
	}
	{
		r := viaGroup(r)
		r.HandleFunc("/vgx", H).Methods("GET")
	}
	{
		r, _ := viaPair(r)
		r.HandleFunc("/vpx", H).Methods("GET")
	}
	r.HandleFunc("/viab", H).Methods("GET")
}

// A flow into an error carries no router: the group is read, so its routes get
// the prefix, whether the error is checked or returned.
func regA(g *mux.Router) error { g.HandleFunc("/ea-x", H).Methods("GET"); return nil }
func regB(g *mux.Router) error { g.HandleFunc("/eb-x", H).Methods("GET"); return nil }

func errChecked(r *mux.Router) error {
	var g = r.PathPrefix("/ea").Subrouter()
	g.HandleFunc("/ea-d", H).Methods("GET")
	if err := regA(g); err != nil {
		return err
	}
	return nil
}

func errReturned(r *mux.Router) error {
	var g = r.PathPrefix("/eb").Subrouter()
	g.HandleFunc("/eb-d", H).Methods("GET")
	return regB(g)
}

// A nil in both the return and a call of the group is no value they share.
func orH(h http.HandlerFunc) http.HandlerFunc { return H }

func nilReturned(r *mux.Router) error {
	var g = r.PathPrefix("/nr").Subrouter()
	g.HandleFunc("/x", orH(nil)).Methods("GET")
	return nil
}

// A store through a type assertion puts the group into the returned value.
type holder struct{ G *mux.Router }

func viaAssert(r *mux.Router) any {
	var g = r.PathPrefix("/as").Subrouter()
	var out any = &holder{}
	out.(*holder).G = g
	return out
}

func useViaAssert(r *mux.Router) {
	{
		r := viaAssert(r).(*holder).G
		r.HandleFunc("/as-x", H).Methods("GET")
	}
	r.HandleFunc("/as-b", H).Methods("GET")
}

// A return inside a function literal is not one of the function.
func literalReturn(r *mux.Router) {
	var g = r.PathPrefix("/lr").Subrouter()
	self := func() *mux.Router { return g }
	_ = self
	g.HandleFunc("/x", H).Methods("GET")
}

// A variable that comes back through a literal is one the function returns.
func viaLiteral(r *mux.Router) *mux.Router {
	var g = r.PathPrefix("/vl").Subrouter()
	self := func() *mux.Router { return g }
	return self()
}

func useViaLiteral(r *mux.Router) {
	{
		r := viaLiteral(r)
		r.HandleFunc("/vl-x", H).Methods("GET")
	}
	r.HandleFunc("/vl-b", H).Methods("GET")
}

// Returning the router does not return the group: the group keeps its prefix.
func newA() *mux.Router {
	r := mux.NewRouter()
	var g = r.PathPrefix("/na").Subrouter()
	g.HandleFunc("/x", H).Methods("GET")
	return r
}

func newB() http.Handler {
	r := mux.NewRouter()
	var g = r.PathPrefix("/nb").Subrouter()
	g.HandleFunc("/x", H).Methods("GET")
	return r
}

func newC() (*mux.Router, error) {
	r := mux.NewRouter()
	var g = r.PathPrefix("/nc").Subrouter()
	g.HandleFunc("/x", H).Methods("GET")
	return r, nil
}

func main() {
	root := mux.NewRouter()
	v := root.PathPrefix("/v").Subrouter()
	short(v)
	untyped(v)
	typed(v)
	shortDirect(v)
	parallel(v)
	parallelShort(v)
	withErr(v)
	withErrShort(v)
	S{}.mshort(v)
	S{}.muntyped(v)
	(&S{}).ptyped(v)
	closures(v)
	reused(v)
	reusedShort(v)
	shadow(v)
	shadowShort(v)
	param(v)
	useReturned(v)
	useReturnedShort(v)
	useVia(v)
	_ = errChecked(v)
	_ = errReturned(v)
	_ = nilReturned(v)
	literalReturn(v)
	useViaLiteral(v)
	useViaAssert(v)
	_ = newA()
	_ = newB()
	_, _ = newC()
	_ = http.ListenAndServe(":8080", root)
}
