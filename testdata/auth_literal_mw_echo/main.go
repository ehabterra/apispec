// Package main guards echo routes with middleware written as function literals
// (#997).
package main

import (
	"log"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
)

func parse(token string) error {
	_, err := jwt.Parse(token, func(*jwt.Token) (any, error) { return []byte("k"), nil })
	return err
}

func check(c echo.Context) error { return parse(c.Request().Header.Get("Authorization")) }

func h(c echo.Context) error { return nil }

func guard() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if err := check(c); err != nil {
				return err
			}
			return next(c)
		}
	}
}

func inline(e *echo.Echo) {
	e.GET("/inline", h, func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if err := check(c); err != nil {
				return err
			}
			return next(c)
		}
	})
	e.GET("/inline-log", h, func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			log.Print(c.Path())
			return next(c)
		}
	})
	e.GET("/inline-sibling", h)
}

func variable(e *echo.Echo) {
	mw := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if err := check(c); err != nil {
				return err
			}
			return next(c)
		}
	}
	e.GET("/variable", h, mw)
}

func returned(e *echo.Echo) {
	mw := guard()
	e.GET("/returned", h, mw)
}

func use(e *echo.Echo) {
	g := e.Group("/use")
	g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if err := check(c); err != nil {
				return err
			}
			return next(c)
		}
	})
	g.GET("/x", h)
}

func group(e *echo.Echo) {
	g := e.Group("/group", func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if err := check(c); err != nil {
				return err
			}
			return next(c)
		}
	})
	g.GET("/x", h)
}

func main() {
	e := echo.New()
	inline(e)
	variable(e)
	returned(e)
	use(e)
	group(e)
	_ = e.Start(":0")
}
