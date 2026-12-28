// Package main reads headers a proxy sets, through a helper shared by several
// handlers (the shape of gitea's getRequestScheme), beside headers that are the
// API's own. The proxy ones are left out of the parameters by default
// (framework.ignoredHeaders); the rest are documented.
package main

import (
	"github.com/gofiber/fiber/v2"
)

// requestScheme is read by every handler that builds an absolute URL.
func requestScheme(c *fiber.Ctx) string {
	if proto := c.Get("X-Forwarded-Proto"); proto != "" {
		return proto
	}
	if ssl := c.Get("X-Forwarded-Ssl"); ssl == "on" {
		return "https"
	}
	if s := c.Get("x-url-scheme"); s != "" {
		return s
	}
	if c.Get("Front-End-Https") == "on" {
		return "https"
	}
	return "http"
}

func self(c *fiber.Ctx) error {
	_ = requestScheme(c)
	_ = c.Get("X-Real-IP")
	_ = c.Get("X-Request-Id")
	_ = c.Get("X-Tenant-Trace")
	return c.SendString("ok")
}

func plain(c *fiber.Ctx) error {
	_ = c.Get("X-Request-Id")
	return c.SendString("ok")
}

func main() {
	r := fiber.New()
	r.Get("/self", self)
	r.Get("/plain", plain)
	_ = r.Listen(":8080")
}
