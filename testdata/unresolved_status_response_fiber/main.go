// The unreadable status write of issue #828, on fiber: `c.Status` chains, so
// the same call heads a bare status and a rendered body.
package main

import (
	"io"
	"net/http"

	"github.com/gofiber/fiber/v2"
)

type ErrorResp struct {
	Message string `json:"message"`
}

type Item struct {
	ID string `json:"id"`
}

func proxy(c *fiber.Ctx) error {
	resp, err := http.Get("http://upstream")
	if err != nil {
		return c.Status(fiber.StatusBadGateway).JSON(ErrorResp{})
	}
	c.Status(resp.StatusCode)
	_, err = io.Copy(c.Response().BodyWriter(), resp.Body)
	return err
}

func declared(c *fiber.Ctx) error {
	resp, _ := http.Get("http://upstream")
	c.Set("Content-Type", "text/csv")
	c.Status(resp.StatusCode)
	_, err := io.Copy(c.Response().BodyWriter(), resp.Body)
	return err
}

// sendStatus sends the status alone.
func sendStatus(c *fiber.Ctx) error {
	resp, _ := http.Get("http://upstream")
	return c.SendStatus(resp.StatusCode)
}

// chained writes the body the status was set for in one expression.
func chained(c *fiber.Ctx) error {
	resp, _ := http.Get("http://upstream")
	return c.Status(resp.StatusCode).JSON(Item{})
}

func typed(c *fiber.Ctx) error {
	resp, _ := http.Get("http://upstream")
	c.Status(resp.StatusCode)
	return c.JSON(Item{})
}

func main() {
	app := fiber.New()
	app.Get("/proxy", proxy)
	app.Get("/declared", declared)
	app.Get("/send-status", sendStatus)
	app.Get("/chained", chained)
	app.Get("/typed", typed)
	_ = app.Listen(":8080")
}
