// Fixture for #1184: a group chained in one statement and kept in a variable.
package main

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

func h(c echo.Context) error { return c.JSON(http.StatusOK, map[string]string{}) }

func f(e *echo.Echo) {
	g := e.Group("/p1").Group("/q1")
	g.GET("/a", h) // /p1/q1/a
	e.Group("/p2").Group("/q2").GET("/a", h)
	x := e.Group("/p3").Group("/q3").Group("/s3")
	x.GET("/a", h)
}

func main() {
	e := echo.New()
	f(e)
	m := e.Group("/pm").Group("/qm")
	m.GET("/a", h)
	_ = e.Start(":1")
}
