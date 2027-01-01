package main

import (
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/basicauth"
	"os"
)

func ok(c *fiber.Ctx) error { return c.SendString("ok") }

// Not known before the program runs.
var on = os.Getenv("ON") != ""

func helped(g fiber.Router) {
	g.Get("/helped", ok)
}

func openHelped(g fiber.Router) {
	g.Get("/open-helped", ok)
}

func main() {
	// The app is guarded, and so is every path a copy of it is served at.
	app := fiber.New()
	app.Use(basicauth.New(basicauth.Config{Users: map[string]string{"user": "pass"}}))
	var api fiber.Router = app
	if on {
		api = app.Group("/base")
	}
	helped(api)
	api.Get("/direct", ok)

	// Only the replacement is guarded: the copy stays open, with a helper too.
	other := fiber.New()
	pub := other.Group("/pub")
	g := pub
	if on {
		g = pub.Group("/priv", basicauth.New(basicauth.Config{Users: map[string]string{"user": "pass"}}))
	}
	openHelped(g)
	g.Get("/x", ok)

	_ = app.Listen(":3000")
	_ = other.Listen(":3001")
}
