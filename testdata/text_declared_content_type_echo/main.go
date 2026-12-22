package main

import "github.com/labstack/echo/v4"

func main() {
	e := echo.New()
	// Nothing declared: c.String sends text/plain.
	e.GET("/undeclared", func(c echo.Context) error { return c.String(200, "x") })
	// c.String sets text/plain only when no Content-Type is set yet, so the
	// declared one is what goes out.
	e.GET("/json", func(c echo.Context) error {
		c.Response().Header().Set("Content-Type", "application/json")
		return c.String(200, "{}")
	})
	e.GET("/csv", func(c echo.Context) error {
		c.Response().Header().Set("Content-Type", "text/csv")
		return c.String(200, "a,b")
	})
	e.GET("/runtime", func(c echo.Context) error {
		c.Response().Header().Set("Content-Type", c.QueryParam("type"))
		return c.String(200, "x")
	})
	_ = e.Start(":8080")
}
