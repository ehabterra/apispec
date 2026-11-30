// Issue #687 on echo: unresolved Group prefix.
package main

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

type Config struct{ base string }

func (c *Config) BaseUri(res string) string { return c.base + res }

func h(c echo.Context) error { return c.NoContent(http.StatusOK) }

func main() {
	e := echo.New()
	conf := &Config{}

	a := e.Group(conf.BaseUri("/a"))
	a.GET("/item/:path", h)

	b := e.Group("/e/:path")
	b.GET(conf.BaseUri("/x"), h)

	f := e.Group(conf.BaseUri("/f"))
	f2 := f.Group("/:path")
	f2.GET("/y", h)

	c1 := e.Group(conf.BaseUri("/c"))
	c2 := c1.Group(conf.BaseUri("/inner"))
	c2.GET("/leaf", h)

	g1 := e.Group(conf.BaseUri("/g"))
	g2 := g1.Group(conf.BaseUri("/g2"))
	g3 := g2.Group(conf.BaseUri("/g3"))
	g3.GET("/deep", h)

	v1 := e.Group("/v1")
	v2 := v1.Group("/v1")
	v2.GET("/twice", h)

	w1 := e.Group("/api/v1")
	w2 := w1.Group("/v1")
	w2.GET("/tail", h)

	_ = e.Start(":8080")
}
