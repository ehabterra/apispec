// Routes registered by a function held in a local variable (issue #999).
//
//	reg := func(g *echo.Group) { g.GET("/local", h) }
//	reg(r.Group("/g"))
//
// The same function declared at package level was documented; this one was
// dropped without a word. Each registration below is one shape of the call.
package main

import (
	"os"

	"github.com/labstack/echo/v4"
)

type Item struct {
	Name string `json:"name"`
}

func h(c echo.Context) error { return c.JSON(200, Item{}) }

func named(g *echo.Group) { g.GET("/named", h) }

// The issue's own shape, beside the package-level control.
func literal(r *echo.Echo) {
	reg := func(g *echo.Group) { g.GET("/local", h) }
	reg(r.Group("/g"))
	named(r.Group("/g"))
}

// One literal called for two groups, each held in a variable: every call binds
// its own prefix.
func calledTwice(r *echo.Echo) {
	reg := func(g *echo.Group) { g.GET("/twice", h) }
	a := r.Group("/a")
	b := r.Group("/b")
	reg(a)
	reg(b)
}

// No argument: the literal captures the router, so only the link from the call
// to the literal's body is needed.
func captured(r *echo.Echo) {
	reg := func() { r.GET("/captured", h) }
	reg()
}

// Reassigned on a straight line: the last one written is the one called.
func reassigned(r *echo.Echo) {
	reg := func(g *echo.Group) { g.GET("/first", h) }
	reg = func(g *echo.Group) { g.GET("/second", h) }
	reg(r.Group("/re"))
}

// Called before and after the reassignment: each call has its own literal.
func calledBetween(r *echo.Echo) {
	reg := func(g *echo.Group) { g.GET("/before", h) }
	reg(r.Group("/one"))
	reg = func(g *echo.Group) { g.GET("/after", h) }
	reg(r.Group("/two"))
}

// Reassigned on a branch: which literal runs is runtime state, so neither is
// documented (golden rule #7).
func ambiguous(r *echo.Echo) {
	reg := func(g *echo.Group) { g.GET("/plain", h) }
	if os.Getenv("ALT") != "" {
		reg = func(g *echo.Group) { g.GET("/alt", h) }
	}
	reg(r.Group("/amb"))
}

// Declared first and assigned later, and parenthesised.
func declared(r *echo.Echo) {
	var reg func(*echo.Group)
	reg = func(g *echo.Group) { g.GET("/declared", h) }
	(reg)(r.Group("/d"))
}

// The variable holds a declared function, not a literal.
func holdsNamed(r *echo.Echo) {
	reg := named
	reg(r.Group("/held"))
}

// A group opened inside the literal nests under the one passed in.
func nested(r *echo.Echo) {
	reg := func(g *echo.Group) {
		v1 := g.Group("/v1")
		v1.GET("/deep", h)
	}
	reg(r.Group("/nest"))
}

// The literal hands its parameter on to a declared function.
func forwards(r *echo.Echo) {
	reg := func(g *echo.Group) { named(g) }
	reg(r.Group("/fwd"))
}

// A copy of the variable holds the same literal.
func copied(r *echo.Echo) {
	reg := func(g *echo.Group) { g.GET("/copied", h) }
	again := reg
	again(r.Group("/copy"))
}

// Called from inside another literal.
func fromClosure(r *echo.Echo) {
	reg := func(g *echo.Group) { g.GET("/inner", h) }
	all := func(g *echo.Group) { reg(g) }
	all(r.Group("/outer"))
}

// The literal called where it is written.
func immediate(r *echo.Echo) {
	func(g *echo.Group) { g.GET("/immediate", h) }(r.Group("/iife"))
}

// The name shadows a package-level function: the local is the one called.
func shadows(r *echo.Echo) {
	named := func(g *echo.Group) { g.GET("/shadow", h) }
	named(r.Group("/s"))
}

// The local names a middleware-style factory: its call is an argument of the
// registration, and what it returns is the handler.
func factory(r *echo.Echo) {
	mk := func() echo.HandlerFunc { return func(c echo.Context) error { return c.JSON(201, Item{}) } }
	r.GET("/factory", mk())
}

func main() {
	r := echo.New()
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

	inMain := func(g *echo.Group) { g.GET("/direct", h) }
	inMain(r.Group("/main"))
	_ = r.Start(":8080")
}
