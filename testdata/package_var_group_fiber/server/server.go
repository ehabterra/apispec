// Package server holds the app and the groups other packages register on.
package server

import "github.com/gofiber/fiber/v2"

type Item struct {
	ID string `json:"id"`
}

func OK(c *fiber.Ctx) error { return c.JSON(Item{}) }

var (
	Engine = fiber.New()
	API    fiber.Router
	Ambig  fiber.Router
)

func Setup() { API = Engine.Group("/api") }

func SetupA() { Ambig = Engine.Group("/a") }

func SetupB() { Ambig = Engine.Group("/b") }
