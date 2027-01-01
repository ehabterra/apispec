package main

import (
	"os"

	"github.com/gofiber/fiber/v2"
)

func h(c *fiber.Ctx) error     { return nil }
func auth(c *fiber.Ctx) error  { return c.Next() }
func audit(c *fiber.Ctx) error { return c.Next() }

func main() {
	app := fiber.New()
	app.Get("/early", h)
	app.Use("/api/admin", auth)
	app.Use("/users/:id", audit)
	app.Get("/api/admin/x", h)
	app.Get("/api/adminx", h)
	app.Get("/api", h)
	app.Get("/users/:id/posts", h)
	app.Get("/users/:uid", h)
	app.Get("/users/me", h)
	app.Get("/:any/x", h)
	if os.Getenv("A") != "" {
		app.Use("/cond", auth)
	}
	app.Get("/cond/x", h)
	app.Use("*", audit)
	app.Get("/late", h)
	sub := fiber.New()
	sub.Get("/s", h)
	app.Mount("/m", sub)
	app.Route("/r", func(r fiber.Router) { r.Get("/one", h) }, "r.")
	app.Listen(":0")
}
