// Reproduction of issue #687 — a group prefix that cannot be resolved becomes
// the placeholder {path}, which collided with a route's own `path` param.
package main

import (
	"os"

	"github.com/gin-gonic/gin"
)

type Config struct{ base string }

// path is evaluated at runtime, so the group prefix is unresolvable. The
// placeholder takes its name, which is also the routes' own param.
func (c *Config) path(res string) string { return c.base + res }

func h(c *gin.Context) {}

func main() {
	r := gin.New()
	conf := &Config{base: os.Getenv("path")}

	// (a) route catch-all named like the placeholder
	a := r.Group(conf.path("/a"))
	a.GET("/folders/import/*path", h)

	// (b) route :path param
	b := r.Group(conf.path("/b"))
	b.GET("/items/:path", h)

	// (c) two nested unresolved groups: each is its own segment (issue #690)
	c1 := r.Group(conf.path("/c"))
	c2 := c1.Group(conf.path("/inner"))
	c2.GET("/leaf", h)

	// (d) control: different param name
	d := r.Group(conf.path("/d"))
	d.GET("/things/:id", h)

	// (e) real :path in the prefix, unresolved route path
	e := r.Group("/e/:path")
	e.GET(conf.path("/x"), h)

	// (f) unresolved outer group, real :path in the inner group
	f := r.Group(conf.path("/f"))
	f2 := f.Group("/:path")
	f2.GET("/y", h)

	// (g) three nested unresolved groups
	g1 := r.Group(conf.path("/g"))
	g2 := g1.Group(conf.path("/g2"))
	g3 := g2.Group(conf.path("/g3"))
	g3.GET("/deep", h)

	// (v) a literal segment repeated by a nested group is served twice
	v1 := r.Group("/v1")
	v2 := v1.Group("/v1")
	v2.GET("/twice", h)

	// (w) an inner group repeating the outer prefix's last segment
	w1 := r.Group("/api/v1")
	w2 := w1.Group("/v1")
	w2.GET("/tail", h)

	_ = r.Run()
}
