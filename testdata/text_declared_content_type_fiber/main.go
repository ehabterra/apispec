package main

import "github.com/gofiber/fiber/v2"

// Item is a JSON body.
type Item struct {
	Name string `json:"name"`
}

func main() {
	app := fiber.New()
	// Nothing declared: fasthttp's default is text/plain.
	app.Get("/undeclared", func(c *fiber.Ctx) error { return c.SendString("x") })
	// c.SendString sets only the body, so the declared Content-Type stands.
	app.Get("/json", func(c *fiber.Ctx) error {
		c.Set("Content-Type", "application/json")
		return c.SendString("{}")
	})
	app.Get("/csv", func(c *fiber.Ctx) error {
		c.Set("Content-Type", "text/csv")
		return c.SendString("a,b")
	})
	// fasthttp's own setter.
	app.Get("/set-content-type", func(c *fiber.Ctx) error {
		c.Context().SetContentType("text/csv")
		return c.SendString("a,b")
	})
	app.Get("/response-header", func(c *fiber.Ctx) error {
		c.Response().Header.SetContentType("application/json")
		return c.SendString("{}")
	})
	// c.Type takes a file extension, not a media type.
	app.Get("/type-json", func(c *fiber.Ctx) error {
		c.Type("json")
		return c.SendString("{}")
	})
	app.Get("/type-csv", func(c *fiber.Ctx) error {
		c.Type("csv")
		return c.SendString("a,b")
	})
	// An extension the table does not know, or one decided at runtime, is a
	// declaration whose media type is not guessed.
	app.Get("/type-unknown", func(c *fiber.Ctx) error {
		c.Type("zzz")
		return c.SendString("x")
	})
	app.Get("/type-runtime", func(c *fiber.Ctx) error {
		c.Type(c.Query("ext"))
		return c.SendString("x")
	})
	// Raw bytes under an unknown declaration: the status is real, the media
	// type is not guessed.
	app.Get("/type-unknown-bytes", func(c *fiber.Ctx) error {
		c.Type("zzz")
		return c.Send([]byte("x"))
	})
	app.Get("/type-runtime-bytes", func(c *fiber.Ctx) error {
		c.Type(c.Query("ext"))
		return c.Send([]byte("x"))
	})
	// A serializer body describes itself and must not adopt an unknown
	// declaration.
	app.Get("/type-runtime-json", func(c *fiber.Ctx) error {
		c.Type(c.Query("ext"))
		return c.JSON(Item{Name: "x"})
	})
	_ = app.Listen(":3000")
}
