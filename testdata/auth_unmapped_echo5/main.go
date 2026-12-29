// Package main uses auth middleware that has no securityMappings entry, in
// several credential and wiring forms, next to middleware that is not auth (#1202).
package main

import (
	"time"

	"github.com/labstack/echo/v5"
)

// Context is a project type that shares its name with echo's.
type Context struct{ data map[string]string }

func (c *Context) Get(k string) string { return c.data[k] }

func h(c *echo.Context) error { return c.NoContent(200) }

// Auth: each of these must be reported.

func headerAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.Request().Header.Get("Authorization") == "" {
			return c.NoContent(401)
		}
		return next(c)
	}
}

func cookieAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if _, err := c.Cookie("session"); err != nil {
			return next(c)
		}
		return next(c)
	}
}

func queryAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.QueryParam("api_key") == "" {
			return next(c)
		}
		return next(c)
	}
}

func statusAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.Param("id") == "" {
			return c.NoContent(401)
		}
		return next(c)
	}
}

func jsonAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.Param("id") == "" {
			return c.JSON(401, map[string]string{"error": "unauthorized"})
		}
		return next(c)
	}
}

func requireKey() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.QueryParam("api_key") == "" {
				return c.NoContent(401)
			}
			return next(c)
		}
	}
}

func groupAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.QueryParam("api_key") == "" {
			return c.NoContent(401)
		}
		return next(c)
	}
}

func routeAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.QueryParam("api_key") == "" {
			return c.NoContent(401)
		}
		return next(c)
	}
}

// Mapped: has an entry in the test's securityMappings, so it is not reported.
func mappedAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.QueryParam("api_key") == "" {
			return c.NoContent(401)
		}
		return next(c)
	}
}

// Not auth: each of these must stay quiet.

func logger(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		start := time.Now()
		defer func() { _ = time.Since(start) }()
		return next(c)
	}
}

func requestID(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.Request().Header.Get("X-Request-Id") == "" {
			c.Response().Header().Set("X-Request-Id", "generated")
		}
		return next(c)
	}
}

func rateLimit(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.RealIP() == "" {
			return c.NoContent(429)
		}
		return next(c)
	}
}

func roleCheck(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if c.Param("role") != "admin" {
			return c.NoContent(403)
		}
		return next(c)
	}
}

func cors(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		c.Response().Header().Set("Access-Control-Allow-Origin", "*")
		return next(c)
	}
}

func sameName(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var ctx Context
		if ctx.Get("Authorization") == "" {
			return next(c)
		}
		return next(c)
	}
}

func traceHeader(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		// c.Get reads a value an earlier handler stored, not the request.
		if c.Get("access_token") != nil || c.Request().Header.Get("X-Trace") != "" || c.QueryParam("page") != "" {
			return next(c)
		}
		return next(c)
	}
}

func main() {
	e := echo.New()

	e.Use(logger, requestID, cors)

	use := e.Group("/use")
	use.Use(headerAuth)
	use.GET("/x", h)

	cookie := e.Group("/cookie")
	cookie.Use(cookieAuth)
	cookie.GET("/x", h)

	query := e.Group("/query")
	query.Use(queryAuth)
	query.GET("/x", h)

	status := e.Group("/status")
	status.Use(statusAuth)
	status.GET("/x", h)

	js := e.Group("/json")
	js.Use(jsonAuth)
	js.GET("/x", h)

	factory := e.Group("/factory")
	factory.Use(requireKey())
	factory.GET("/x", h)

	byGroup := e.Group("/group", groupAuth)
	byGroup.GET("/x", h)

	e.GET("/route", h, routeAuth)

	mapped := e.Group("/mapped")
	mapped.Use(mappedAuth)
	mapped.GET("/x", h)

	quiet := e.Group("/quiet")
	quiet.Use(rateLimit, roleCheck, sameName, traceHeader)
	quiet.GET("/x", h)

	_ = e.Start(":0")
}
