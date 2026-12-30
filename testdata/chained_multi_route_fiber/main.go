// Fixture for #1184: several routes on one chained group kept in a variable,
// with different verbs.
package main

import "github.com/gofiber/fiber/v2"

func h(c *fiber.Ctx) error { return c.JSON(map[string]string{}) }

func inFunc(app *fiber.App) {
	g := app.Group("/a").Group("/q")
	g.Get("/x", h)
	g.Post("/y", h)
	g.Put("/z", h)
}

func leaf(g fiber.Router) {
	g.Get("/x", h)
	g.Delete("/y", h)
}

func passed(app *fiber.App) {
	g := app.Group("/c").Group("/q")
	leaf(g)
}

func reassigned(app *fiber.App) {
	g := app.Group("/e").Group("/q")
	g.Get("/x", h)
	g = app.Group("/e2").Group("/q")
	g.Post("/y", h)
}

func main() {
	app := fiber.New()
	inFunc(app)
	passed(app)
	reassigned(app)
	app.Post("/sib", h)

	g := app.Group("/g").Group("/q")
	g.Get("/x", h)
	g.Post("/y", h)
	_ = app.Listen(":1")
}
