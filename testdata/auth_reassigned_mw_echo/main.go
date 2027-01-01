// Package main reassigns a middleware variable between echo registrations: a
// per-route one, a Group and a Use.
package main

import (
	echojwt "github.com/labstack/echo-jwt/v4"
	"github.com/labstack/echo/v4"
	"os"
)

func rateLimit() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc { return next }
}

func h(c echo.Context) error { return c.String(200, "ok") }

func routes(e *echo.Echo, auth bool) {
	mw := echojwt.JWT([]byte("secret"))
	e.GET("/protected", h, mw)
	mw = rateLimit()
	e.GET("/open", h, mw)

	gm := echojwt.JWT([]byte("secret"))
	a := e.Group("/grp1", gm)
	a.GET("/x", h)
	gm = rateLimit()
	b := e.Group("/grp2", gm)
	b.GET("/x", h)

	um := echojwt.JWT([]byte("secret"))
	c := e.Group("/use1")
	c.Use(um)
	c.GET("/x", h)
	um = rateLimit()
	d := e.Group("/use2")
	d.Use(um)
	d.GET("/x", h)

	bm := rateLimit()
	if auth {
		bm = echojwt.JWT([]byte("secret"))
	}
	e.GET("/undecided", h, bm)
}

func inClosure(e *echo.Echo) {
	mw := echojwt.JWT([]byte("secret"))
	func() { e.GET("/closure-jwt", h, mw) }()
	open := rateLimit()
	func() { e.GET("/closure-open", h, open) }()
}

func main() {
	e := echo.New()
	routes(e, os.Getenv("AUTH") != "")
	inClosure(e)
	_ = e.Start(":8080")
}
