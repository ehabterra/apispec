// Package main reassigns a middleware variable between fiber registrations: a
// per-route one, a Group and a Use.
package main

import (
	jwtware "github.com/gofiber/contrib/jwt"
	"github.com/gofiber/fiber/v2"
)

func rateLimit() fiber.Handler { return func(c *fiber.Ctx) error { return c.Next() } }

func jwtAuth() fiber.Handler {
	return jwtware.New(jwtware.Config{SigningKey: jwtware.SigningKey{Key: []byte("secret")}})
}

func h(c *fiber.Ctx) error { return c.SendString("ok") }

func routes(app *fiber.App, auth bool) {
	mw := jwtAuth()
	app.Get("/protected", mw, h)
	mw = rateLimit()
	app.Get("/open", mw, h)

	gm := jwtAuth()
	a := app.Group("/grp1", gm)
	a.Get("/x", h)
	gm = rateLimit()
	b := app.Group("/grp2", gm)
	b.Get("/x", h)

	um := jwtAuth()
	c := app.Group("/use1")
	c.Use(um)
	c.Get("/x", h)
	um = rateLimit()
	d := app.Group("/use2")
	d.Use(um)
	d.Get("/x", h)

	bm := rateLimit()
	if auth {
		bm = jwtAuth()
	}
	app.Get("/undecided", bm, h)
}

func main() {
	app := fiber.New()
	routes(app, false)
	_ = app.Listen(":8080")
}
