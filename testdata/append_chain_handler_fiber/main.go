// Fixture: append_chain_handler_gin's helpers on fiber, whose verb calls take
// the handler last as well (issue #868).
package main

import (
	"net/http"

	"github.com/gofiber/fiber/v2"
)

type In struct {
	Name string `json:"name"`
}

type Item struct {
	ID int `json:"id"`
}

// create makes an item.
func create(c *fiber.Ctx) error {
	var in In
	if err := c.BodyParser(&in); err != nil {
		return err
	}
	return c.Status(http.StatusOK).JSON(Item{})
}

// auth is the middleware.
func auth(c *fiber.Ctx) error { return c.Next() }

type router struct{ app *fiber.App }

func (r *router) single(p string, h fiber.Handler, ms ...fiber.Handler) {
	hs := append(ms, h)
	r.app.Post(p, hs...)
}

func (r *router) both(p string, h fiber.Handler, ms ...fiber.Handler) {
	hs := append(ms, h)
	r.app.Post(p, hs...)
	r.app.Put(p, hs...)
}

func plain(app *fiber.App, p string, h fiber.Handler, ms ...fiber.Handler) {
	hs := append(ms, h)
	app.Post(p, hs...)
}

func main() {
	app := fiber.New()
	r := &router{app: app}
	r.single("/single", create, auth)
	r.single("/single/alone", create)
	r.both("/both", create, auth)
	plain(app, "/plain", create, auth)
	_ = app.Listen(":8080")
}
