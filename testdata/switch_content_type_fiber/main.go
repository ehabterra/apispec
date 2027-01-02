// Package main sets the Content-Type in the arms of a switch and then writes a
// status: the types go out under that status, and under no other (issue #1323).
package main

import (
	"net/http"

	"github.com/gofiber/fiber/v2"
)

func send(c *fiber.Ctx) error {
	switch c.Query("f") {
	case "csv":
		c.Set("Content-Type", "text/csv")
	default:
		c.Set("Content-Type", "application/xml")
	}
	return c.Status(http.StatusCreated).Send([]byte("x"))
}

func main() {
	app := fiber.New()
	app.Get("/status", send)
	app.Listen(":8080")
}
