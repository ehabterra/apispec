// Routes registered by a function held in a local variable (issue #999).
//
//	reg := func(g *gin.RouterGroup) { g.GET("/local", h) }
//	reg(r.Group("/g"))
//
// The same function declared at package level was documented; this one was
// dropped without a word. Each registration below is one shape of the call.
package main

import (
	"os"

	"github.com/gin-gonic/gin"
)

type Item struct {
	Name string `json:"name"`
}

func h(c *gin.Context) { c.JSON(200, Item{}) }

func named(g *gin.RouterGroup) { g.GET("/named", h) }

// The issue's own shape, beside the package-level control.
func literal(r *gin.Engine) {
	reg := func(g *gin.RouterGroup) { g.GET("/local", h) }
	reg(r.Group("/g"))
	named(r.Group("/g"))
}

// One literal called for two groups, each held in a variable: every call binds
// its own prefix.
func calledTwice(r *gin.Engine) {
	reg := func(g *gin.RouterGroup) { g.GET("/twice", h) }
	a := r.Group("/a")
	b := r.Group("/b")
	reg(a)
	reg(b)
}

// No argument: the literal captures the router, so only the link from the call
// to the literal's body is needed.
func captured(r *gin.Engine) {
	reg := func() { r.GET("/captured", h) }
	reg()
}

// Reassigned on a straight line: the last one written is the one called.
func reassigned(r *gin.Engine) {
	reg := func(g *gin.RouterGroup) { g.GET("/first", h) }
	reg = func(g *gin.RouterGroup) { g.GET("/second", h) }
	reg(r.Group("/re"))
}

// Called before and after the reassignment: each call has its own literal.
func calledBetween(r *gin.Engine) {
	reg := func(g *gin.RouterGroup) { g.GET("/before", h) }
	reg(r.Group("/one"))
	reg = func(g *gin.RouterGroup) { g.GET("/after", h) }
	reg(r.Group("/two"))
}

// Reassigned on a branch: which literal runs is runtime state, so neither is
// documented (golden rule #7).
func ambiguous(r *gin.Engine) {
	reg := func(g *gin.RouterGroup) { g.GET("/plain", h) }
	if os.Getenv("ALT") != "" {
		reg = func(g *gin.RouterGroup) { g.GET("/alt", h) }
	}
	reg(r.Group("/amb"))
}

// Declared first and assigned later, and parenthesised.
func declared(r *gin.Engine) {
	var reg func(*gin.RouterGroup)
	reg = func(g *gin.RouterGroup) { g.GET("/declared", h) }
	(reg)(r.Group("/d"))
}

// The variable holds a declared function, not a literal.
func holdsNamed(r *gin.Engine) {
	reg := named
	reg(r.Group("/held"))
}

// A group opened inside the literal nests under the one passed in.
func nested(r *gin.Engine) {
	reg := func(g *gin.RouterGroup) {
		v1 := g.Group("/v1")
		v1.GET("/deep", h)
	}
	reg(r.Group("/nest"))
}

// The literal hands its parameter on to a declared function.
func forwards(r *gin.Engine) {
	reg := func(g *gin.RouterGroup) { named(g) }
	reg(r.Group("/fwd"))
}

// A copy of the variable holds the same literal.
func copied(r *gin.Engine) {
	reg := func(g *gin.RouterGroup) { g.GET("/copied", h) }
	again := reg
	again(r.Group("/copy"))
}

// Called from inside another literal.
func fromClosure(r *gin.Engine) {
	reg := func(g *gin.RouterGroup) { g.GET("/inner", h) }
	all := func(g *gin.RouterGroup) { reg(g) }
	all(r.Group("/outer"))
}

// The literal called where it is written.
func immediate(r *gin.Engine) {
	func(g *gin.RouterGroup) { g.GET("/immediate", h) }(r.Group("/iife"))
}

// The name shadows a package-level function: the local is the one called.
func shadows(r *gin.Engine) {
	named := func(g *gin.RouterGroup) { g.GET("/shadow", h) }
	named(r.Group("/s"))
}

// The local names a middleware-style factory: its call is an argument of the
// registration, and what it returns is the handler.
func factory(r *gin.Engine) {
	mk := func() gin.HandlerFunc { return func(c *gin.Context) { c.JSON(201, Item{}) } }
	r.GET("/factory", mk())
}

// A method value keeps the router it was taken from (review of #1027).
func methodValue(r *gin.Engine) {
	g := r.Group("/mv")
	get := g.GET
	get("/get", h)
}

// At the call the receiver's name is another router: the call is left as
// before rather than documented under the wrong group.
func methodValueShadowed(r *gin.Engine) {
	g := r.Group("/v1")
	get := g.GET
	func(g *gin.RouterGroup) {
		get("/x", h)
	}(r.Group("/v2"))
}

// A method value of a router made at the call keeps that router.
func methodValueMade(r *gin.Engine) {
	get := r.Group("/made").GET
	get("/here", h)
}

type app struct{ g *gin.RouterGroup }

// A field can be replaced before the call, so the method value is left as
// before rather than documented without its group.
func methodValueField(r *gin.Engine) {
	a := &app{}
	a.g = r.Group("/fld")
	get := a.g.GET
	get("/field", h)
}

// F is a registration function a pointer method can replace.
type F func(*gin.RouterGroup)

func regA(g *gin.RouterGroup) { g.GET("/a", h) }
func regB(g *gin.RouterGroup) { g.GET("/b", h) }

// Reset replaces the function through its receiver's address.
func (f *F) Reset() { *f = regB }

// `f.Reset()` takes f's address, so which function f holds at the call is
// runtime state: neither is documented.
func pointerReset(r *gin.Engine) {
	var f F = regA
	f.Reset()
	f(r.Group("/ptr"))
}

// The receiver holds another group by the time the method value is called.
func methodValueReassigned(r *gin.Engine) {
	g := r.Group("/old")
	get := g.GET
	g = r.Group("/new")
	get("/moved", h)
}

// The literal registers on the group its function was given: the routes belong
// under that group, and never beside it without prefix or middleware.
func onParameter(g *gin.RouterGroup) {
	reg := func(path string, handler gin.HandlerFunc) { g.GET(path, handler) }
	reg("/p1", h)
	reg("/p2", h)
}

// The same with a path of the literal's own.
func onParameterFixed(g *gin.RouterGroup) {
	reg := func() { g.GET("/fixed", h) }
	reg()
}

func main() {
	r := gin.New()
	literal(r)
	calledTwice(r)
	captured(r)
	reassigned(r)
	calledBetween(r)
	ambiguous(r)
	declared(r)
	holdsNamed(r)
	nested(r)
	forwards(r)
	copied(r)
	fromClosure(r)
	immediate(r)
	shadows(r)
	factory(r)
	methodValue(r)
	methodValueShadowed(r)
	methodValueMade(r)
	methodValueField(r)
	pointerReset(r)
	methodValueReassigned(r)
	onParameter(r.Group("/param"))
	onParameterFixed(r.Group("/param"))

	inMain := func(g *gin.RouterGroup) { g.GET("/direct", h) }
	inMain(r.Group("/main"))
	_ = r.Run()
}
