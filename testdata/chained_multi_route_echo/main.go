// Fixture for #1184: several routes on one chained group kept in a variable,
// with different verbs.
package main

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

func h(c echo.Context) error { return c.JSON(http.StatusOK, map[string]string{}) }

func inFunc(e *echo.Echo) {
	g := e.Group("/a").Group("/q")
	g.GET("/x", h)
	g.POST("/y", h)
	g.PUT("/z", h)
}

func leaf(g *echo.Group) {
	g.GET("/x", h)
	g.DELETE("/y", h)
}

func passed(e *echo.Echo) {
	g := e.Group("/c").Group("/q")
	leaf(g)
}

func reassigned(e *echo.Echo) {
	g := e.Group("/e").Group("/q")
	g.GET("/x", h)
	g = e.Group("/e2").Group("/q")
	g.POST("/y", h)
}

func main() {
	e := echo.New()
	inFunc(e)
	passed(e)
	reassigned(e)
	e.POST("/sib", h)

	g := e.Group("/g").Group("/q")
	g.GET("/x", h)
	g.POST("/y", h)
	_ = e.Start(":1")
}
