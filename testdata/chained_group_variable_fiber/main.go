// Fixture for #1184: a group chained in one statement and kept in a variable.
package main

import "github.com/gofiber/fiber/v2"

func h(c *fiber.Ctx) error { return c.JSON(map[string]string{}) }

func f(app *fiber.App) {
	g := app.Group("/p1").Group("/q1")
	g.Get("/a", h)
	app.Group("/p2").Group("/q2").Get("/a", h)
	x := app.Group("/p3").Group("/q3").Group("/s3")
	x.Get("/a", h)
}

func main() {
	app := fiber.New()
	f(app)
	m := app.Group("/pm").Group("/qm")
	m.Get("/a", h)
	_ = app.Listen(":1")
}
