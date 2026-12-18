// Server-Sent Events on fiber (issue #374).
//
// fiber streams through fasthttp: the handler declares the media type with
// c.Set and hands fasthttp a writer callback, which runs after the handler
// returns.
package main

import (
	"bufio"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/valyala/fasthttp"
)

type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func events(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Context().SetBodyStreamWriter(fasthttp.StreamWriter(func(w *bufio.Writer) {
		for i := 0; i < 3; i++ {
			fmt.Fprintf(w, "data: %d\n\n", i)
			_ = w.Flush()
		}
	}))
	return nil
}

// Negative: a stream writer with no Content-Type is not an event stream.
func plainStream(c *fiber.Ctx) error {
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		fmt.Fprint(w, "tick\n")
		_ = w.Flush()
	})
	return nil
}

func items(c *fiber.Ctx) error {
	return c.JSON([]Item{{ID: 1, Name: "a"}})
}

func main() {
	app := fiber.New()
	app.Get("/events", events)
	app.Get("/plain", plainStream)
	app.Get("/items", items)
	_ = app.Listen(":8080")
}
