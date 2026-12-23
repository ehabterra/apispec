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

// A declared media type is not replaced by the text/plain default (issue #902
// review). Each shape below declares application/json or x-ndjson first.
func declaredJSONStream(c *fiber.Ctx) error {
	c.Set("Content-Type", "application/json")
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		fmt.Fprint(w, "{}\n")
		_ = w.Flush()
	})
	return nil
}

func ctxSetContentType(c *fiber.Ctx) error {
	c.Context().SetContentType("application/x-ndjson")
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		fmt.Fprint(w, "{}\n")
		_ = w.Flush()
	})
	return nil
}

func typeExtStream(c *fiber.Ctx) error {
	c.Type("json")
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		fmt.Fprint(w, "{}\n")
		_ = w.Flush()
	})
	return nil
}

func typePNGStream(c *fiber.Ctx) error {
	c.Type("png")
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		_, _ = w.Write([]byte{0x89, 'P', 'N', 'G'})
		_ = w.Flush()
	})
	return nil
}

func setEmptyStream(c *fiber.Ctx) error {
	c.Context().SetContentType("")
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		fmt.Fprint(w, "x\n")
		_ = w.Flush()
	})
	return nil
}

// A header set after the stream is still sent: fasthttp holds the headers
// until the handler returns, the stream is written then.
func headerAfterStream(c *fiber.Ctx) error {
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		fmt.Fprint(w, "x\n")
		_ = w.Flush()
	})
	c.Set("X-Mode", "stream")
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
	app.Get("/declared", declaredJSONStream)
	app.Get("/ctxset", ctxSetContentType)
	app.Get("/typed", typeExtStream)
	app.Get("/png", typePNGStream)
	app.Get("/empty", setEmptyStream)
	app.Get("/header-after", headerAfterStream)
	_ = app.Listen(":8080")
}
