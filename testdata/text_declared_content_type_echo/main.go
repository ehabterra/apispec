package main

import "github.com/labstack/echo/v4"

type Item struct {
	Name string `json:"name" xml:"name"`
}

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
	e.GET("/xml", func(c echo.Context) error { return c.XML(200, Item{}) })
	e.GET("/xml-declared", func(c echo.Context) error {
		c.Response().Header().Set("Content-Type", "application/atom+xml")
		return c.XML(200, Item{})
	})
	e.GET("/xml-json", func(c echo.Context) error {
		c.Response().Header().Set("Content-Type", "application/json")
		return c.XML(200, Item{})
	})
	e.GET("/html", func(c echo.Context) error { return c.HTML(200, "<p></p>") })
	e.GET("/html-declared", func(c echo.Context) error {
		c.Response().Header().Set("Content-Type", "application/xhtml+xml")
		return c.HTML(200, "<p></p>")
	})
	_ = e.Start(":8080")
}
