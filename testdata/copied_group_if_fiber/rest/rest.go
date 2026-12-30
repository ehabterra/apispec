package rest

import "github.com/gofiber/fiber/v2"

// InitDevices registers on whichever router it is handed.
func InitDevices(r fiber.Router) {
	r.Get("/devices", list)
	r.Post("/devices", list)
}

func list(c *fiber.Ctx) error { return c.SendString("ok") }
