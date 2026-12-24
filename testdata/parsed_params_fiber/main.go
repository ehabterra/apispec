package main

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
)

// show answers a bad id and page with an error status (issue #911).
func show(c *fiber.Ctx) error {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	page, err := strconv.Atoi(c.Query("page", "1"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid page")
	}
	return c.JSON(fiber.Map{"id": id, "page": page})
}

// loose answers 200 to a bad id, so the id is any text.
func loose(c *fiber.Ctx) error {
	id, err := strconv.Atoi(c.Params("id"))
	if err != nil {
		return c.JSON(fiber.Map{})
	}
	return c.JSON(fiber.Map{"id": id})
}

func main() {
	app := fiber.New()
	app.Get("/items/:id", show)
	app.Get("/loose/:id", loose)
	_ = app.Listen(":8080")
}
