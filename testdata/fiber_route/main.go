// Package main covers fiber's Route(prefix, fn, name...): the callback's router
// is mounted at the prefix (issue #998).
package main

import "github.com/gofiber/fiber/v2"

func h(c *fiber.Ctx) error { return c.SendString("ok") }

// registerNamed is passed to Route as a named function rather than a literal.
func registerNamed(r fiber.Router) {
	r.Get("/named", h)
}

func main() {
	app := fiber.New()

	app.Route("/api", func(r fiber.Router) {
		r.Get("/x", h)
		r.Route("/nested", func(n fiber.Router) {
			n.Post("/deep", h)
		})
		r.Group("/sub").Get("/g", h)
	}, "api.")

	v1 := app.Group("/v1")
	v1.Route("/users", func(r fiber.Router) {
		r.Get("/list", h)
	})

	app.Route("/fn", registerNamed)

	app.Group("/grp").Get("/y", h)

	app.Get("/root", h)

	_ = app.Listen(":3000")
}
