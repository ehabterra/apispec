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

func main() {
	r := gin.New()
	called(r.Group("/ctl"))

	apply(r.Group("/a"), viaInline)

	g := r.Group("/b")
	apply(g, viaVar)

	(&App{g: r.Group("/s"), f: viaField}).Run()

	withG(r.Group("/w"), func(x *gin.RouterGroup) { apply(x, viaLit) })

	r.GET("/top", h)
	_ = r.Run()
}
