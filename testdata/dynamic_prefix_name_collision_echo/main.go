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

	_ = e.Start(":8080")
}
