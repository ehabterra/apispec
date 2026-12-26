// Package main guards fiber routes with middleware written as function literals
// (#997).
package main

import (
	"log"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
)

func parse(token string) error {
	_, err := jwt.Parse(token, func(*jwt.Token) (any, error) { return []byte("k"), nil })
	return err
}

func check(c *fiber.Ctx) error {
	if parse(c.Get("Authorization")) != nil {
		return c.SendStatus(401)
	}
	return c.Next()
}

func h(c *fiber.Ctx) error { return nil }

func guard() fiber.Handler {
	return func(c *fiber.Ctx) error { return check(c) }
}

func inline(app *fiber.App) {
	app.Get("/inline", func(c *fiber.Ctx) error { return check(c) }, h)
	app.Get("/inline-log", func(c *fiber.Ctx) error {
		log.Print(c.Path())
		return c.Next()
	}, h)
	app.Get("/inline-sibling", h)
}

func variable(app *fiber.App) {
	mw := func(c *fiber.Ctx) error { return check(c) }
	app.Get("/variable", mw, h)
}

func returned(app *fiber.App) {
	mw := guard()
	app.Get("/returned", mw, h)
}

func use(app *fiber.App) {
	g := app.Group("/use")
	g.Use(func(c *fiber.Ctx) error { return check(c) })
	g.Get("/x", h)
}

func group(app *fiber.App) {
	g := app.Group("/group", func(c *fiber.Ctx) error { return check(c) })
	g.Get("/x", h)
}

func main() {
	app := fiber.New()
	inline(app)
	variable(app)
	returned(app)
	use(app)
	group(app)
	_ = app.Listen(":0")
}
