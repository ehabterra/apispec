package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"
)

func ok(c *fiber.Ctx) error { return c.SendStatus(204) }
func bearer(c *fiber.Ctx) error {
	h := c.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"e": "no"})
	}
	return c.Next()
}
func cookie(c *fiber.Ctx) error {
	if c.Cookies("sid") == "" {
		return fiber.ErrUnauthorized
	}
	return c.Next()
}
func key(c *fiber.Ctx) error {
	if c.Get("X-Key") != "good" {
		return fiber.NewError(fiber.StatusUnauthorized, "no")
	}
	return c.Next()
}
func dflt(c *fiber.Ctx) error {
	if c.Get("X-Key", "good") != "good" {
		return c.SendStatus(401)
	}
	return c.Next()
}
func main() {
	a := fiber.New()
	a.Get("/yes/bearer", bearer, ok)
	a.Get("/yes/cookie", cookie, ok)
	a.Get("/no/default", dflt, ok)
	a.Group("/yes/k", key).Get("/key", ok)
	if len(os.Args) > 1 {
		for _, p := range []string{"/yes/bearer", "/yes/cookie", "/no/default", "/yes/k/key"} {
			r, _ := a.Test(httptest.NewRequest("GET", p, nil))
			fmt.Println(p, r.StatusCode)
		}
		return
	}
	_ = a.Listen(":0")
}
