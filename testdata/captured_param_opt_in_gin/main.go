// Package main passes a router group on to functions that register routes in a
// literal on their group parameter (#1133). Only a function every use of which
// is a call that binds its parameter is placed under the group it is called
// with; one that is also used as a value runs on whatever router its holder
// passes it, which no call says.
package main

import "github.com/gin-gonic/gin"

func h(c *gin.Context) { c.Status(204) }

func apply(g *gin.RouterGroup, f func(*gin.RouterGroup)) { f(g) }

func withG(g *gin.RouterGroup, f func(*gin.RouterGroup)) { f(g) }

// called is only ever called, with its group.
func called(g *gin.RouterGroup) {
	reg := func() { g.GET("/called", h) }
	reg()
}

func viaInline(g *gin.RouterGroup) {
	reg := func() { g.GET("/inline", h) }
	reg()
}

func viaVar(g *gin.RouterGroup) {
	reg := func() { g.GET("/var", h) }
	reg()
}

func viaField(g *gin.RouterGroup) {
	reg := func() { g.GET("/field", h) }
	reg()
}

func viaLit(g *gin.RouterGroup) {
	reg := func() { g.GET("/lit", h) }
	reg()
}

type App struct {
	g *gin.RouterGroup
	f func(*gin.RouterGroup)
}

func (a *App) Run() { a.f(a.g) }

// Route is this program's own helper: it shares a name with chi's method only.
func Route(g *gin.RouterGroup, f func(*gin.RouterGroup)) { f(g) }

// also hands g on, so a call of another method may be chained on it.
func also(g *gin.RouterGroup, f func(*gin.RouterGroup)) *gin.RouterGroup { f(g); return g }

func helper(g *gin.RouterGroup) {
	reg := func() { g.GET("/helper", h) }
	reg()
}

func chained(g *gin.RouterGroup) {
	reg := func() { g.GET("/chained", h) }
	reg()
}

// outer is used as a value, so the router it hands inner is not known either.
func outer(g *gin.RouterGroup) { inner(g) }

func inner(g *gin.RouterGroup) {
	reg := func() { g.GET("/inner", h) }
	reg()
}

func leaf(g *gin.RouterGroup) {
	reg := func() { g.GET("/leaf", h) }
	reg()
}

// Module's Install is called through the interface, which binds no parameter.
type Module interface{ Install(g *gin.RouterGroup) }

type Users struct{}

func (Users) Install(g *gin.RouterGroup) {
	reg := func() { g.GET("/iface", h) }
	reg()
}

// Page is generic: the value use names Page[int], the declaration Page[T].
type Page[T any] struct{}

func (*Page[T]) Setup(g *gin.RouterGroup) {
	reg := func() { g.GET("/generic", h) }
	reg()
}

// Setup hands on a router read from a field, directly and through a copy.
func (a *App) Setup() {
	fromField(a.g)
	g := a.g
	fromCopy(g)
}

func fromField(g *gin.RouterGroup) {
	reg := func() { g.GET("/fromfield", h) }
	reg()
}

func fromCopy(g *gin.RouterGroup) {
	reg := func() { g.GET("/fromcopy", h) }
	reg()
}

func embedded(g *gin.RouterGroup) {
	reg := func() { g.GET("/embedded", h) }
	reg()
}

func main() {
	r := gin.New()
	called(r.Group("/ctl"))

	apply(r.Group("/a"), viaInline)

	g := r.Group("/b")
	apply(g, viaVar)

	(&App{g: r.Group("/s"), f: viaField}).Run()

	withG(r.Group("/w"), func(x *gin.RouterGroup) { apply(x, viaLit) })

	Route(g, helper)
	apply(g, outer)
	withG(g, func(x *gin.RouterGroup) { leaf(x) })
	var m Module = Users{}
	m.Install(g)
	page := &Page[int]{}
	apply(g, page.Setup)
	(&App{g: g}).Setup()
	also(g, chained).Group("/z").GET("/z", h)
	embedded(&r.RouterGroup)

	r.GET("/top", h)
	_ = r.Run()
}
