// Package main reads headers a proxy sets, through a helper shared by several
// handlers (the shape of gitea's getRequestScheme), beside headers that are the
// API's own. The proxy ones are left out of the parameters by default
// (framework.ignoredHeaders); the rest are documented.
package main

import (
	"github.com/labstack/echo/v4"
)

// requestScheme is read by every handler that builds an absolute URL.
func requestScheme(c echo.Context) string {
	if proto := c.Request().Header.Get("X-Forwarded-Proto"); proto != "" {
		return proto
	}
	if ssl := c.Request().Header.Get("X-Forwarded-Ssl"); ssl == "on" {
		return "https"
	}
	if s := c.Request().Header.Get("x-url-scheme"); s != "" {
		return s
	}
	if c.Request().Header.Get("Front-End-Https") == "on" {
		return "https"
	}
	return "http"
}

func self(c echo.Context) error {
	_ = requestScheme(c)
	_ = c.Request().Header.Get("X-Real-IP")
	_ = c.Request().Header.Get("X-Request-Id")
	_ = c.Request().Header.Get("X-Tenant-Trace")
	return c.String(200, "ok")
}

func plain(c echo.Context) error {
	_ = c.Request().Header.Get("X-Request-Id")
	return c.String(200, "ok")
}

func main() {
	r := echo.New()
	r.GET("/self", self)
	r.GET("/plain", plain)
	_ = r.Start(":8080")
}
