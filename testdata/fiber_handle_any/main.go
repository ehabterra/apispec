// Fixture: fiber's verb-as-argument and every-verb registrations (issue #766).
//
// Add(method, path, handlers...) carries its verb as the first argument; All
// serves every verb, so it documents the handler-name verb or the default and
// a handler switching on the request method splits per verb. See
// generator/testdata_handle_any_test.go.
package main

import (
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/basicauth"
)

// MethodPropfind is a WebDAV verb: no OpenAPI path item can hold it.
const MethodPropfind = "PROPFIND"

// MethodRemove is a project constant naming a standard verb.
const MethodRemove = "DELETE"

type Entry struct {
	Name string `json:"name"`
}

type Pong struct {
	OK bool `json:"ok"`
}

func list(c *fiber.Ctx) error { return c.Status(http.StatusOK).JSON([]Entry{}) }

func props(c *fiber.Ctx) error { return c.SendStatus(http.StatusMultiStatus) }

func remove(c *fiber.Ctx) error { return c.SendStatus(http.StatusNoContent) }

func ping(c *fiber.Ctx) error { return c.JSON(Pong{OK: true}) }

func authMW(c *fiber.Ctx) error { return c.Next() }

func secret(c *fiber.Ctx) error { return c.JSON(Entry{}) }

// items serves two verbs by dispatching on the request method.
func items(c *fiber.Ctx) error {
	switch c.Method() {
	case http.MethodGet:
		return c.JSON([]Entry{})
	case http.MethodPut:
		return c.JSON(Entry{})
	default:
		return c.SendStatus(http.StatusMethodNotAllowed)
	}
}

func main() {
	app := fiber.New()

	dav := app.Group("/dav")
	dav.Add(http.MethodGet, "/*", list)
	dav.Add(MethodPropfind, "/*", props)
	dav.Add(MethodRemove, "/*", authMW, remove)

	app.All("/ping", ping)
	api := app.Group("/api")
	api.All("/items", items)

	// Per-route auth: the middleware sits between the path and the final
	// handler on Add (after the verb) and All.
	guard := basicauth.New(basicauth.Config{Users: map[string]string{"admin": "secret"}})
	app.Add(http.MethodPost, "/vault", guard, secret)
	app.All("/private", guard, secret)

	app.Get("/health", ping)

	_ = app.Listen(":8080")
}
