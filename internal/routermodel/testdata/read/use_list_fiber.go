package main

import (
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
)

func h(c *fiber.Ctx) error    { return nil }
func auth(c *fiber.Ctx) error { return c.Next() }

type module func(fiber.Router)

func (m module) mount(r fiber.Router, p string) { m(r.Group(p)) }

func setup(app *fiber.App, mods map[string]module) {
	for p, m := range mods {
		m.mount(app, p)
	}
}

func main() {
	app := fiber.New(fiber.Config{AppName: "x"})
	app.Use(logger.New())
	paths := []string{"/multi/a", "/multi/b"}
	app.Use(paths, auth)
	app.Get("/multi/a/x", h)
	app.Get("/multi/c", h)
	app.Use(os.Getenv("GUARDED"), auth)
	app.Get("/perhaps", h)
	setup(app, map[string]module{
		"/m1": func(r fiber.Router) { r.Get("/", h); r.Post("/items", auth, h) },
		"/m2": func(r fiber.Router) { r.Add("PATCH", "/x", h) },
	})
	admin := app.Group("/admin", auth)
	admin.Get("/one", h).Name("one")
	admin.Route("/sub", func(r fiber.Router) { r.Delete("/:id", h) })
	for _, v := range strings.Fields("GET PUT") {
		app.Add(v, "/verbs", h)
	}
	app.All("/all", h)
	app.Static("/public", "./public")
	child := fiber.New()
	child.Use(auth)
	child.Get("/c", h)
	app.Mount("/child", child)
	admin.Mount("/deep", child)
	app.Listen(":0")
}
