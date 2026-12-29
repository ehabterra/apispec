// Package main hands a router group to a function held in a variable. The call
// binds no parameter of that function, so the group's prefix is not known in its
// body: its routes are left out rather than documented at the root. A handler
// called through a variable registers nothing and is followed.
package main

import "github.com/gin-gonic/gin"

type Out struct {
	ID string `json:"id"`
}

type Setup func(g *gin.RouterGroup)

type Module interface{ Register(g *gin.RouterGroup) }

type Users struct{}

func (Users) Register(g *gin.RouterGroup) { g.GET("/iface", h) }

type Server struct{ g *gin.RouterGroup }

func h(c *gin.Context) { c.Status(204) }

func direct(g *gin.RouterGroup)   { g.GET("/direct", h) }
func plain(g *gin.RouterGroup)    { g.GET("/plain", h) }
func first(g *gin.RouterGroup)    { g.GET("/first", h) }
func second(g *gin.RouterGroup)   { g.GET("/second", h) }
func typed(g *gin.RouterGroup)    { g.GET("/typed", h) }
func renamed(rg *gin.RouterGroup) { rg.GET("/renamed", h) }
func inner(g *gin.RouterGroup)    { g.GET("/inner", h) }
func handed(g *gin.RouterGroup)   { g.GET("/handed", h) }
func field(g *gin.RouterGroup)    { g.GET("/field", h) }

func outer(g *gin.RouterGroup) { inner(g) }

// viaModule and viaRun lead to a registration no call names.
func viaModule(g *gin.RouterGroup) {
	var m Module = Users{}
	m.Register(g)
}

func run(f func(*gin.RouterGroup), g *gin.RouterGroup) { f(g) }

func viaRun(g *gin.RouterGroup) { run(handed, g) }

func (s *Server) setup() {
	f := field
	f(s.g)
}

func write(c *gin.Context, id string) { c.JSON(200, Out{ID: id}) }

// get answers through a variable: the response is write's.
func get(c *gin.Context) {
	w := write
	w(c, "1")
}

func main() {
	r := gin.New()
	direct(r.Group("/ctl"))

	pf := plain
	pf(r.Group("/pf"))

	re := first
	re = second
	re(r.Group("/re"))

	var ty Setup = typed
	ty(r.Group("/ty"))

	rn := renamed
	g := r.Group("/rn")
	rn(g)

	ou := outer
	ou(r.Group("/ou"))

	mo := viaModule
	mo(r.Group("/mo"))

	ru := viaRun
	ru(r.Group("/ru"))

	(&Server{g: r.Group("/srv")}).setup()

	r.GET("/get", get)
	_ = r.Run()
}
