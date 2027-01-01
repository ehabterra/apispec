// Package main reassigns a middleware variable between fiber registrations: a
// per-route one, a Group and a Use.
package main

import (
	jwtware "github.com/gofiber/contrib/jwt"
	"github.com/gofiber/fiber/v2"
	"os"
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

// A callback of Route and a function literal read the variable of the function
// around them.
func inClosure(app *fiber.App) {
	mw := jwtAuth()
	app.Route("/rt", func(router fiber.Router) { router.Get("/route-jwt", mw, h) })
	func() { app.Get("/closure-jwt", mw, h) }()
	open := rateLimit()
	app.Route("/rt2", func(router fiber.Router) { router.Get("/route-open", open, h) })
	func() { app.Get("/closure-open", open, h) }()
}

// Use may take the path first. A path in a variable with more than one value is
// not a middleware, so it is not reported as one that could not be read.
func usePath(app *fiber.App, base string) {
	path := "/hook"
	if base != "" {
		path = base + path
	}
	app.Use(path, rateLimit())
	app.Get("/hook", h)

	paths := []string{"/list"}
	if base != "" {
		paths = []string{base + "/list"}
	}
	app.Use(paths, rateLimit())
	app.Get("/list", h)
}

func main() {
	app := fiber.New()
	routes(app, os.Getenv("AUTH") != "")
	usePath(app, "")
	inClosure(app)
	_ = app.Listen(":8080")
}
