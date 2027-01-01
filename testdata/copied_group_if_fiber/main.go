package main

import (
	"os"

	"github.com/gofiber/fiber/v2"

	"github.com/ehabterra/apispec/testdata/copied_group_if_fiber/config"
	"github.com/ehabterra/apispec/testdata/copied_group_if_fiber/rest"
)

func ok(c *fiber.Ctx) error { return c.SendString("ok") }
func mw(c *fiber.Ctx) error { return c.Next() }

// Not known before the program runs.
var (
	mode  = os.Getenv("MODE") != ""
	other = os.Getenv("OTHER") != ""
)

func build() *fiber.App {
	app := fiber.New()
	app.Get("/health", ok)

	// A router that is the app, or a group of it when a base path is set.
	var api fiber.Router = app
	if config.BasePath != "" {
		api = app.Group(config.BasePath)
	}
	rest.InitDevices(api)
	api.Get("/direct", ok)
	// A group made from the replaced router follows both.
	sub := api.Group("/sub", mw)
	sub.Get("/inner", ok)

	// An unconditional replacement is one path.
	var u fiber.Router = app
	u = app.Group("/only")
	u.Get("/x", ok)

	// A replacement that is always taken is one path.
	var t fiber.Router = app
	if true {
		t = app.Group("/taken")
	}
	t.Get("/tx", ok)

	// Two independent ifs: every combination is served.
	var two fiber.Router = app
	if mode {
		two = two.Group("/a")
	}
	if other {
		two = two.Group("/b")
	}
	two.Get("/c", ok)
	return app
}

func main() {
	config.BasePath = os.Getenv("BASE")
	_ = build().Listen(":3000")
}
