package main

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context) {}

type guard struct{ role string }

func (g guard) check(c *gin.Context)      {}
func (g *guard) handler() gin.HandlerFunc { return func(c *gin.Context) { g.check(c) } }
func need(role string) gin.HandlerFunc    { return (&guard{role}).handler() }
func (g guard) wrap(x gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) { g.check(c); x(c) }
}

type spec struct {
	paths []string
	mws   []gin.HandlerFunc
	kids  map[string]*spec
	fill  func(*gin.RouterGroup) error
}

func (s *spec) apply(g *gin.RouterGroup) error {
	if s == nil {
		return errors.New("no spec")
	}
	g = g.Group("/", s.mws...)
	for _, p := range s.paths {
		g.GET(p, h)
	}
	if s.fill != nil {
		if err := s.fill(g); err != nil {
			return err
		}
	}
	for name, k := range s.kids {
		if err := k.apply(g.Group(name)); err != nil {
			return err
		}
	}
	return nil
}

type either struct {
	a, b *gin.RouterGroup
}

func (e either) pick(first bool) *gin.RouterGroup {
	if first {
		return e.a
	}
	return e.b
}

func first(gs ...*gin.RouterGroup) *gin.RouterGroup {
	for _, g := range gs {
		if g != nil {
			return g
		}
	}
	return nil
}

func main() {
	e := gin.New()
	s := &spec{
		paths: []string{"/", "/top"}, mws: []gin.HandlerFunc{need("user")},
		kids: map[string]*spec{
			"/a": {paths: []string{"/a1"}, mws: []gin.HandlerFunc{need("a"), guard{"b"}.check}},
			"/f": {fill: func(g *gin.RouterGroup) error { g.POST("/filled", guard{"x"}.wrap(h)); return nil }},
		},
	}
	if err := s.apply(e.Group("/spec")); err != nil {
		panic(err)
	}
	x := either{e.Group("/pa"), e.Group("/pb", need("b"))}
	x.pick(true).GET("/x", h)
	x.pick(false).GET("/x", h)
	x.pick(len(os.Args) > 1).GET("/either", h)
	first(nil, x.b, x.a).GET("/first", h)

	base := os.Getenv("BASE")
	b := e.Group(base)
	b.GET("/based", h)
	b.Group(strings.TrimSuffix(base, "/")).GET("/twice", h)

	var g *gin.RouterGroup
	switch os.Getenv("MODE") {
	case "a":
		g = e.Group("/ma")
	case "b":
		g = e.Group("/mb", need("b"))
	default:
		g = e.Group("/md")
	}
	g.GET("/mode", h)
	if os.Getenv("X") != "" {
		g = g.Group("/deeper")
	}
	g.GET("/after", h)

	hs := gin.HandlersChain{need("one")}
	hs = append(hs, h)
	e.GET("/chain", hs...)
	e.Handle("PUT", "/wrapped", gin.WrapF(func(w http.ResponseWriter, r *http.Request) {}))
	e.Run()
}
