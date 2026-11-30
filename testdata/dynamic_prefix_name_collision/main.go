// Reproduction of issue #687 — a group prefix that cannot be resolved becomes
// the placeholder {path}, which collided with a route's own `path` param.
package main

import "github.com/gin-gonic/gin"

type Config struct{ base string }

// BaseUri is evaluated at runtime, so the group prefix is unresolvable.
func (c *Config) BaseUri(res string) string { return c.base + res }

func h(c *gin.Context) {}

func main() {
	r := gin.New()
	conf := &Config{}

	// (a) route catch-all named like the placeholder
	a := r.Group(conf.BaseUri("/a"))
	a.GET("/folders/import/*path", h)

	// (b) route :path param
	b := r.Group(conf.BaseUri("/b"))
	b.GET("/items/:path", h)

	// (c) two nested unresolved groups: the mount re-visit guard treats the inner
	// `{path}` as a re-visit, so they collapse to one segment (unchanged from main)
	c1 := r.Group(conf.BaseUri("/c"))
	c2 := c1.Group(conf.BaseUri("/inner"))
	c2.GET("/leaf", h)

	// (d) control: different param name
	d := r.Group(conf.BaseUri("/d"))
	d.GET("/things/:id", h)

	// (e) real :path in the prefix, unresolved route path
	e := r.Group("/e/:path")
	e.GET(conf.BaseUri("/x"), h)

	// (f) unresolved outer group, real :path in the inner group
	f := r.Group(conf.BaseUri("/f"))
	f2 := f.Group("/:path")
	f2.GET("/y", h)

	_ = r.Run()
}
