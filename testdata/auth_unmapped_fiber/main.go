// Package main uses auth middleware that has no securityMappings entry, in
// several credential and wiring forms, next to middleware that is not auth (#1202).
package main

import (
	"time"

	"github.com/gofiber/fiber/v2"
)

// Ctx is a project type that shares its name with fiber's.
type Ctx struct{ data map[string]string }

func (c *Ctx) Get(k string) string { return c.data[k] }

func h(c *fiber.Ctx) error { return c.SendStatus(200) }

// Auth: each of these must be reported.

func headerAuth(c *fiber.Ctx) error {
	if c.Get("Authorization") == "" {
		return c.SendStatus(401)
	}
	return c.Next()
}

func cookieAuth(c *fiber.Ctx) error {
	if c.Cookies("session") == "" {
		return c.Next()
	}
	return c.Next()
}

func queryAuth(c *fiber.Ctx) error {
	if c.Query("api_key") == "" {
		return c.Next()
	}
	return c.Next()
}

func statusAuth(c *fiber.Ctx) error {
	if c.Params("id") == "" {
		return c.SendStatus(401)
	}
	return c.Next()
}

func jsonAuth(c *fiber.Ctx) error {
	if c.Params("id") == "" {
		return c.Status(401).JSON(fiber.Map{"error": "unauthorized"})
	}
	return c.Next()
}

func requireKey() fiber.Handler {
	return func(c *fiber.Ctx) error {
		if c.Get("X-Api-Key") == "" {
			return c.SendStatus(401)
		}
		return c.Next()
	}
}

func groupAuth(c *fiber.Ctx) error {
	if c.Get("Authorization") == "" {
		return c.SendStatus(401)
	}
	return c.Next()
}

func routeAuth(c *fiber.Ctx) error {
	if c.Get("Authorization") == "" {
		return c.SendStatus(401)
	}
	return c.Next()
}

// Mapped: has an entry in the test's securityMappings, so it is not reported.
func mappedAuth(c *fiber.Ctx) error {
	if c.Get("Authorization") == "" {
		return c.SendStatus(401)
	}
	return c.Next()
}

// Not auth: each of these must stay quiet.

func logger(c *fiber.Ctx) error {
	start := time.Now()
	err := c.Next()
	_ = time.Since(start)
	return err
}

func requestID(c *fiber.Ctx) error {
	if c.Get("X-Request-Id") == "" {
		c.Set("X-Request-Id", "generated")
	}
	return c.Next()
}

func rateLimit(c *fiber.Ctx) error {
	if c.IP() == "" {
		return c.SendStatus(429)
	}
	return c.Next()
}

func roleCheck(c *fiber.Ctx) error {
	if c.Params("role") != "admin" {
		return c.SendStatus(403)
	}
	return c.Next()
}

func cors(c *fiber.Ctx) error {
	c.Set("Access-Control-Allow-Origin", "*")
	return c.Next()
}

func sameName(c *fiber.Ctx) error {
	var ctx Ctx
	if ctx.Get("Authorization") == "" {
		return c.Next()
	}
	return c.Next()
}

func traceHeader(c *fiber.Ctx) error {
	if c.Get("X-Trace") != "" || c.Query("page") != "" {
		return c.Next()
	}
	return c.Next()
}

func main() {
	app := fiber.New()

	app.Use(logger, requestID, cors)

	use := app.Group("/use")
	use.Use(headerAuth)
	use.Get("/x", h)

	cookie := app.Group("/cookie")
	cookie.Use(cookieAuth)
	cookie.Get("/x", h)

	query := app.Group("/query")
	query.Use(queryAuth)
	query.Get("/x", h)

	status := app.Group("/status")
	status.Use(statusAuth)
	status.Get("/x", h)

	js := app.Group("/json")
	js.Use(jsonAuth)
	js.Get("/x", h)

	factory := app.Group("/factory")
	factory.Use(requireKey())
	factory.Get("/x", h)

	byGroup := app.Group("/group", groupAuth)
	byGroup.Get("/x", h)

	app.Get("/route", routeAuth, h)

	mapped := app.Group("/mapped")
	mapped.Use(mappedAuth)
	mapped.Get("/x", h)

	quiet := app.Group("/quiet")
	quiet.Use(rateLimit, roleCheck, sameName, traceHeader)
	quiet.Get("/x", h)

	_ = app.Listen(":0")
}
