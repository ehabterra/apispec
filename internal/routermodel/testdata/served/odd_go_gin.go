package main

import (
	"net/http"
	"os"
	"path"
	"strconv"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context) {}

type route struct {
	method, path string
	handler      gin.HandlerFunc
}

type server struct {
	http.Handler
	engine *gin.Engine
	groups map[string]*gin.RouterGroup
}

func newServer(opts ...func(*server)) *server {
	s := &server{engine: gin.New(), groups: map[string]*gin.RouterGroup{}}
	s.Handler = s.engine
	for _, o := range opts {
		o(s)
	}
	return s
}

func withGroup(p string) func(*server) {
	return func(s *server) { s.groups[p] = s.engine.Group(path.Join("/g", p)) }
}

func (s *server) add(rs ...route) *server {
	for _, r := range rs {
		s.engine.Handle(r.method, r.path, r.handler)
	}
	return s
}

func as[T any](v any) (out T, ok bool) { out, ok = v.(T); return }

type node struct {
	path string
	kids []*node
}

func (n *node) mount(g *gin.RouterGroup) {
	g.GET(n.path, h)
	for _, k := range n.kids {
		k.mount(g.Group(n.path))
	}
}

func main() {
	s := newServer(withGroup("a"), withGroup("b"))
	for _, k := range []string{"a", "b"} {
		if g, ok := s.groups[k]; ok {
			g.GET("/in", h)
		}
	}
	if _, ok := s.groups["c"]; !ok {
		s.engine.GET("/no-c", h)
	}
	s.add(route{"GET", "/t/1", h}, route{path: "/t/2", method: http.MethodPut, handler: h})

	var any_ any = s.engine
	if e, ok := as[*gin.Engine](any_); ok {
		e.GET("/typed", h)
	}
	if ir, ok := any_.(gin.IRouter); ok {
		ir.Group("/ir").DELETE("/x", h)
	}
	rs := [...]route{{"GET", "/arr/1", h}, {"POST", "/arr/2", h}}
	for i := len(rs) - 1; i >= 0; i-- {
		s.add(rs[i])
	}
	(&node{"/root", []*node{{"/kid", nil}, {"/kid2", nil}}}).mount(&s.engine.RouterGroup)

	n, _ := strconv.Atoi("3")
	_ = n
	s.engine.Match([]string{"GET", "PATCH"}, "/match", h)
	s.engine.Any("/any", h)
	cp := *s
	cp.engine.GET("/copy", h)
	func(e gin.IRoutes) { e.GET("/chain/1", h).POST("/chain/2", h) }(s.engine.Use(h))

	if len(os.Args) < 5 {
		for _, r := range s.engine.Routes() {
			println("RT", r.Method, r.Path)
		}
		return
	}
	http.ListenAndServe(":0", s)
}
