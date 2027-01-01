package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context)  {}
func mw(c *gin.Context) {}

type controller interface {
	Prefix() string
	Register(gin.IRouter)
}

type base struct{ prefix string }

func (b base) Prefix() string          { return b.prefix }
func (b *base) Register(r gin.IRouter) { r.GET("/base", h) }

type users struct {
	*base
	mws []gin.HandlerFunc
}

func (u users) Register(r gin.IRouter) {
	u.base.Register(r)
	g := r.Group("", u.mws...)
	{
		g.POST("/", append(u.mws, h)...)
		g.GET("/:id", h)
	}
}

type app struct {
	*gin.Engine
	controllers map[string]controller
	order       []string
}

func (a *app) use(name string, c controller) *app {
	if _, dup := a.controllers[name]; dup {
		return a
	}
	a.controllers[name] = c
	a.order = append(a.order, name)
	return a
}

func (a *app) build(version string) *gin.RouterGroup {
	api := a.Group("/api")
	if version != "" {
		api = api.Group("/" + version)
	}
	for _, n := range a.order {
		c := a.controllers[n]
		c.Register(api.Group(c.Prefix()))
	}
	return api
}

type verbs func(string, ...gin.HandlerFunc) gin.IRoutes

func both(p string, vs ...verbs) {
	for _, v := range vs {
		v(p, h)
	}
}

func crud(g *gin.RouterGroup, skip map[string]bool) {
	for _, x := range []struct {
		name, verb, path string
	}{{"list", "GET", ""}, {"create", "POST", ""}, {"get", "GET", "/:id"}, {"drop", "DELETE", "/:id"}} {
		if skip[x.name] {
			continue
		}
		g.Handle(x.verb, x.path, h)
	}
}

func main() {
	a := &app{Engine: gin.New(), controllers: map[string]controller{}}
	a.use("users", users{&base{"/users"}, []gin.HandlerFunc{mw}}).
		use("items", &base{"/items"}).
		use("users", &base{"/twice"})
	api := a.build("v1")
	both("/both", a.GET, api.PUT, a.Group("/g").DELETE)
	crud(a.Group("/crud"), nil)
	crud(a.Group("/ro"), map[string]bool{"create": true, "drop": true})
	a.build("")

	old := a.Engine
	a.Engine = gin.New()
	old.GET("/old-engine", h)

	var r gin.IRoutes = old
	r = r.Use(mw)
	r.GET("/iroutes", h)
	r.(*gin.Engine).GET("/asserted", h)
	old.StaticFS("/static", http.Dir("."))
	old.StaticFile("/one.txt", "main.go")
	old.NoRoute(h)
	for _, x := range old.Routes() {
		println("RT", x.Method, x.Path)
	}
	old.Run("256.0.0.1:0")
}
