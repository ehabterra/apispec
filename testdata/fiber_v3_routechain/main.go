// RouteChain on a group and inside Route, a chain of RouteChain calls in one
// statement, and a nested RouteChain held in a variable (issue #1123).
package main

import "github.com/gofiber/fiber/v3"

func list(c fiber.Ctx) error   { return c.JSON([]string{"a"}) }
func create(c fiber.Ctx) error { return c.SendStatus(201) }
func guard(c fiber.Ctx) error  { return c.Next() }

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

	aliasChain := app.RouteChain("/alias")
	alias := aliasChain
	alias.Get(list)

	api.RouteChain("").Get(list)
	app.RouteChain("").Get(list)

	app.RouteChain(runtimePath()).Get(list)
	api.RouteChain(runtimePath()).Post(create)

	app.Group("").Group("/x").Get("/", list)
	app.Group("/api").Group("").RouteChain("/nested").Get(list)

	app.Get("/plain", guard, list)
	app.RouteChain("/direct").Get(guard, list)
	app.RouteChain("/add").Add([]string{"GET", "PUT"}, guard, list)
	app.RouteChain("/open").Get(list).Delete(guard, list)
	app.RouteChain("/allguard").All(guard).Get(list)

	app.Listen(":3000")
}

func runtimePath() string { return "/runtime" }
