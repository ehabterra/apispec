// RouteChain on a group and inside Route, a chain of RouteChain calls in one
// statement, and a nested RouteChain held in a variable (issue #1123).
package main

import "github.com/gofiber/fiber/v3"

func list(c fiber.Ctx) error   { return c.JSON([]string{"a"}) }
func create(c fiber.Ctx) error { return c.SendStatus(201) }

func main() {
	app := fiber.New()
	api := app.Group("/api")
	api.RouteChain("/events").Get(list).Post(create)
	app.Route("/admin", func(r fiber.Router) {
		r.RouteChain("/users").Get(list).Post(create)
	})

	app.RouteChain("/a").Get(list).
		RouteChain("/b").Get(list).Post(create).
		RouteChain("/c").Put(create)

	ch := app.RouteChain("/held").Get(list)
	in := ch.RouteChain("/in")
	in.Get(list)

	app.Listen(":3000")
}
