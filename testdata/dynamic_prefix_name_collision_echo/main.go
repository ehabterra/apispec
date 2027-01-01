// Issue #687 on echo: unresolved Group prefix.
package main

import (
	"net/http"
	"os"

	"github.com/labstack/echo/v4"
)

type Config struct{ base string }

// path names the placeholder, so it clashes with the routes' own param.
func (c *Config) path(res string) string { return c.base + res }

func h(c echo.Context) error { return c.NoContent(http.StatusOK) }

func main() {
	e := echo.New()
	conf := &Config{base: os.Getenv("path")}

	a := e.Group(conf.path("/a"))
	a.GET("/item/:path", h)

	b := e.Group("/e/:path")
	b.GET(conf.path("/x"), h)

	f := e.Group(conf.path("/f"))
	f2 := f.Group("/:path")
	f2.GET("/y", h)

	c1 := e.Group(conf.path("/c"))
	c2 := c1.Group(conf.path("/inner"))
	c2.GET("/leaf", h)

	g1 := e.Group(conf.path("/g"))
	g2 := g1.Group(conf.path("/g2"))
	g3 := g2.Group(conf.path("/g3"))
	g3.GET("/deep", h)

	v1 := e.Group("/v1")
	v2 := v1.Group("/v1")
	v2.GET("/twice", h)

	w1 := e.Group("/api/v1")
	w2 := w1.Group("/v1")
	w2.GET("/tail", h)

	_ = e.Start(":8080")
}
