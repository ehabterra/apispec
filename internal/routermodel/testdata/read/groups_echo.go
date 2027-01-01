package main

import (
	"net/http"
	"os"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

func h(c echo.Context) error { return nil }

func auth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error { return next(c) }
}

func role(name string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error { return next(c) }
	}
}

type module struct {
	prefix string
	mws    []echo.MiddlewareFunc
	routes func(*echo.Group)
}

func (m *module) on(e *echo.Echo) {
	m.routes(e.Group(m.prefix, m.mws...))
}

func main() {
	e := echo.New()
	e.GET("/before", h)
	e.Use(middleware.Recover())
	e.GET("/after", h, auth, role("a"))
	mods := []*module{
		{"/a", nil, func(g *echo.Group) { g.GET("", h); g.GET("/x", h) }},
		{"/b", []echo.MiddlewareFunc{auth}, func(g *echo.Group) {
			g.POST("/y", h)
			g.Use(role("late"))
			g.PUT("/z", h)
			g.Group("/in", role("in")).DELETE("/w", h)
		}},
	}
	for _, m := range mods {
		m.on(e)
	}
	e.Match([]string{"GET", "POST"}, "/match", h)
	e.Any("/any", h)
	e.Add(strings.ToUpper("patch"), "/add", h)
	e.Static("/static", "assets")
	e.File("/file", "index.html")
	var mws []echo.MiddlewareFunc
	if os.Getenv("AUTH") != "" {
		mws = append(mws, auth)
	}
	e.GET("/cond", h, mws...)
	g := e.Group("")
	g.GET("/empty", h)
	e.GET("/wrap", echo.WrapHandler(http.NotFoundHandler()))
	e.GET("/gone", echo.NotFoundHandler)
	for _, r := range e.Routes() {
		println("RT", r.Method, r.Path)
	}
	e.Start("256.0.0.1:0")
}
