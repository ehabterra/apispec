// Package main declares a router group with a plain `var` (#767): `var g =
// r.Group("/a")` is the same write as `g := r.Group("/a")`, so a function, a
// method and a closure must place their routes under /a. Every `var` shape has
// a `:=` twin, so a gap shows as a missing prefix. A name that another
// variable of the function shares (a shadowing block, a reassigned or returned
// variable) is not read, and those programs keep what they documented before.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func H(c *gin.Context) { c.Status(204) }

func cond() bool { return len(http.MethodGet) > 0 }

func jwtAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = jwt.Parse(c.GetHeader("Authorization"), func(t *jwt.Token) (interface{}, error) { return nil, nil })
		c.Next()
	}
}

// --- functions ----------------------------------------------------------------

func short(r *gin.RouterGroup)   { g := r.Group("/short"); g.GET("/x", H) }
func untyped(r *gin.RouterGroup) { var g = r.Group("/untyped"); g.GET("/x", H) }
func typed(r *gin.RouterGroup) {
	var g *gin.RouterGroup = r.Group("/typed")
	g.GET("/x", H)
	g.GET("/y", H)
}

// Several names, each with its own call.
func parallel(r *gin.RouterGroup) {
	var a, b = r.Group("/pa"), r.Group("/pb")
	a.GET("/x", H)
	b.GET("/x", H)
}

func parallelShort(r *gin.RouterGroup) {
	a, b := r.Group("/sa"), r.Group("/sb")
	a.GET("/x", H)
	b.GET("/x", H)
}

func twoVals(r *gin.RouterGroup) (*gin.RouterGroup, error) { return r.Group("/tv"), nil }

// One call, two results.
func withErr(r *gin.RouterGroup) {
	var g, err = twoVals(r)
	_ = err
	g.GET("/vx", H)
}

func withErrShort(r *gin.RouterGroup) {
	g, err := twoVals(r)
	_ = err
	g.GET("/sx", H)
}

// A middleware held in a variable.
func guardedVar(r *gin.RouterGroup) {
	var a = jwtAuth()
	g := r.Group("/vguard", a)
	g.GET("/x", H)
}

func guardedShort(r *gin.RouterGroup) {
	a := jwtAuth()
	g := r.Group("/sguard", a)
	g.GET("/x", H)
}

func guardedGroupVar(r *gin.RouterGroup) {
	var g = r.Group("/vgg", jwtAuth())
	g.GET("/x", H)
	r.GET("/vgg-open", H)
}

func guardedGroupShort(r *gin.RouterGroup) {
	g := r.Group("/sgg", jwtAuth())
	g.GET("/x", H)
	r.GET("/sgg-open", H)
}

// --- methods ------------------------------------------------------------------

type S struct{}

func (S) mshort(r *gin.RouterGroup)   { g := r.Group("/mshort"); g.GET("/x", H) }
func (S) muntyped(r *gin.RouterGroup) { var g = r.Group("/muntyped"); g.GET("/x", H) }
func (s *S) ptyped(r *gin.RouterGroup) {
	var g *gin.RouterGroup = r.Group("/ptyped")
	g.GET("/x", H)
}

// --- closures -----------------------------------------------------------------

func closures(r *gin.RouterGroup) {
	func() {
		var g = r.Group("/cvar")
		g.GET("/cvar-x", H)
	}()
	func() {
		g := r.Group("/cshort")
		g.GET("/cshort-x", H)
	}()
	reg := func() {
		var g = r.Group("/cvar2")
		g.GET("/cvar2-x", H)
	}
	reg()
}

// The same name written again on a branch: one variable, both prefixes.
func reused(r *gin.RouterGroup) {
	var g = r.Group("/re1")
	g.GET("/x", H)
	if cond() {
		g = r.Group("/re2")
	}
	g.GET("/y", H)
}

func reusedShort(r *gin.RouterGroup) {
	g := r.Group("/se1")
	g.GET("/x", H)
	if cond() {
		g = r.Group("/se2")
	}
	g.GET("/y", H)
}

// --- the name is shared: not read, documented as before --------------------------
//
// These are change-detectors for the limit. The tracker binds a router name
// per function, not per variable, so a name two variables share cannot be
// told apart; the `var` is left as it was, and so is the program.

// A shadowing block.
func shadow(r *gin.RouterGroup) {
	var g = r.Group("/outer")
	{
		var g = r.Group("/inner")
		g.GET("/x", H)
	}
	g.GET("/y", H)
}

// A name the parameter has.
func param(r *gin.RouterGroup) {
	{
		var r = r.Group("/prm")
		r.GET("/x", H)
	}
	r.GET("/y", H)
}

// A variable the function returns: its caller binds the result to its own name.
func returned(r *gin.RouterGroup) *gin.RouterGroup {
	var g = r.Group("/ret")
	return g
}

func returnedShort(r *gin.RouterGroup) *gin.RouterGroup {
	g := r.Group("/rets")
	return g
}

func useReturned(r *gin.RouterGroup) {
	{
		r := returned(r)
		r.GET("/x", H)
	}
	r.GET("/b", H)
}

func useReturnedShort(r *gin.RouterGroup) {
	{
		r := returnedShort(r)
		r.GET("/x", H)
	}
	r.GET("/rsb", H)
}

// A variable the returned value is built from: the same rule one step removed.
func wrapG(g *gin.RouterGroup) *gin.RouterGroup { return g.Group("/W") }

func viaCall(r *gin.RouterGroup) *gin.RouterGroup {
	var g = r.Group("/vc")
	x := wrapG(g)
	return x
}

func viaGroup(r *gin.RouterGroup) *gin.RouterGroup {
	var g = r.Group("/vg")
	x := g.Group("/S")
	return x
}

func viaPair(r *gin.RouterGroup) (*gin.RouterGroup, error) {
	var g = r.Group("/vp")
	x, err := wrapPair(g)
	return x, err
}

func wrapPair(g *gin.RouterGroup) (*gin.RouterGroup, error) { return g.Group("/P"), nil }

func useVia(r *gin.RouterGroup) {
	{
		r := viaCall(r)
		r.GET("/vcx", H)
	}
	{
		r := viaGroup(r)
		r.GET("/vgx", H)
	}
	{
		r, _ := viaPair(r)
		r.GET("/vpx", H)
	}
	r.GET("/viab", H)
}

// A flow into an error carries no router: the group is read, so its routes get
// the prefix, whether the error is checked or returned.
func regA(g *gin.RouterGroup) error { g.GET("/ea-x", H); return nil }
func regB(g *gin.RouterGroup) error { g.GET("/eb-x", H); return nil }

func errChecked(r *gin.RouterGroup) error {
	var g = r.Group("/ea")
	g.GET("/ea-d", H)
	if err := regA(g); err != nil {
		return err
	}
	return nil
}

func errReturned(r *gin.RouterGroup) error {
	var g = r.Group("/eb")
	g.GET("/eb-d", H)
	return regB(g)
}

// A nil in both the return and a call of the group is no value they share.
func orH(h gin.HandlerFunc) gin.HandlerFunc { return H }

func nilReturned(r *gin.RouterGroup) error {
	var g = r.Group("/nr")
	g.GET("/x", orH(nil))
	return nil
}

// A store through a type assertion puts the group into the returned value.
type holder struct{ G *gin.RouterGroup }

func viaAssert(r *gin.RouterGroup) any {
	var g = r.Group("/as")
	var out any = &holder{}
	out.(*holder).G = g
	return out
}

func useViaAssert(r *gin.RouterGroup) {
	{
		r := viaAssert(r).(*holder).G
		r.GET("/as-x", H)
	}
	r.GET("/as-b", H)
}

// A return inside a function literal is not one of the function.
func literalReturn(r *gin.RouterGroup) {
	var g = r.Group("/lr")
	self := func() *gin.RouterGroup { return g }
	_ = self
	g.GET("/x", H)
}

// A variable that comes back through a literal is one the function returns.
func viaLiteral(r *gin.RouterGroup) *gin.RouterGroup {
	var g = r.Group("/vl")
	self := func() *gin.RouterGroup { return g }
	return self()
}

func useViaLiteral(r *gin.RouterGroup) {
	{
		r := viaLiteral(r)
		r.GET("/vl-x", H)
	}
	r.GET("/vl-b", H)
}

// Returning the router does not return the group: the group keeps its prefix.
func newA() *gin.Engine {
	r := gin.New()
	var g = r.Group("/na")
	g.GET("/x", H)
	return r
}

func newB() http.Handler {
	r := gin.New()
	var g = r.Group("/nb")
	g.GET("/x", H)
	return r
}

func newC() (*gin.Engine, error) {
	r := gin.New()
	var g = r.Group("/nc")
	g.GET("/x", H)
	return r, nil
}

func main() {
	e := gin.New()
	root := e.Group("")
	v := root.Group("/v")
	short(v)
	untyped(v)
	typed(v)
	parallel(v)
	parallelShort(v)
	withErr(v)
	withErrShort(v)
	guardedVar(v)
	guardedShort(v)
	guardedGroupVar(v)
	guardedGroupShort(v)
	S{}.mshort(v)
	S{}.muntyped(v)
	(&S{}).ptyped(v)
	closures(v)
	shadow(v)
	reused(v)
	reusedShort(v)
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
	_ = e.Run()
}
