// fiber's registrations return the router, so one expression can register
// several routes (issue #871).
package main

import "github.com/gofiber/fiber/v2"

type Item struct {
	ID int `json:"id"`
}

type Order struct {
	Total int `json:"total"`
}

type In struct {
	Name string `json:"name"`
}

func get(c *fiber.Ctx) error { return c.JSON(Item{}) }
func del(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusNoContent) }
func orders(c *fiber.Ctx) error {
	return c.Status(fiber.StatusAccepted).JSON(Order{})
}

func create(c *fiber.Ctx) error {
	var in In
	if err := c.BodyParser(&in); err != nil {
		return c.SendStatus(fiber.StatusBadRequest)
	}
	return c.Status(fiber.StatusCreated).JSON(Item{})
}

func guard(c *fiber.Ctx) error { return c.Next() }

// register chains on a router it is handed.
func register(r fiber.Router) {
	r.Get("/x", get).Delete("/y", del)
}

func main() {
	e := fiber.New()
	e.Get("/two/x", get).Delete("/two/y", del)
	e.Get("/same", get).Delete("/same", del)
	e.Get("/three/a", get).Post("/three/b", create).Put("/three/c", orders)
	e.Get("/plain", get)

	// A call that registers nothing sits between two that do.
	e.Get("/used/x", get).Use(guard).Delete("/used/y", del)
	e.Add("PATCH", "/add/x", orders).Get("/add/y", get)

	// A group is a prefix for what is chained on it, a route is not.
	e.Group("/group").Get("/x", get).Delete("/y", del)
	g := e.Group("/var")
	g.Get("/x", get).Delete("/y", del)
	register(e.Group("/helper"))

	// The second call is made on the first one's result, held in a variable.
	held := e.Group("/held").Get("/a", get)
	held.Post("/b", create)
	v1 := e.Group("/v1")
	ch := v1.Get("/a", get)
	ch.Post("/b", create)

	// Every group of a chain is a prefix, in an argument list too.
	e.Group("/one").Group("/two").Get("/x", get).Get("/y", get).Get("/z", get)
	register(e.Group("/passed").Group("/on"))
	_ = e.Listen(":8080")
}
