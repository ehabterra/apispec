// Server-Sent Events on echo (issue #374).
//
// echo has no SSE helper: a handler declares the media type on the response
// header and writes the frames through c.Response(), flushing as it goes.
package main

import (
	"fmt"
	"net/http"

	"github.com/labstack/echo/v4"
)

type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func events(c echo.Context) error {
	w := c.Response()
	w.Header().Set(echo.HeaderContentType, "text/event-stream")
	w.Header().Set(echo.HeaderCacheControl, "no-cache")
	w.WriteHeader(http.StatusOK)
	for i := 0; i < 3; i++ {
		fmt.Fprintf(w, "data: %d\n\n", i)
		w.Flush()
	}
	return nil
}

// The header named through echo's own constant and the frame written with
// Response().Write. echo.HeaderContentType is declared in echo, outside the
// analysed packages, so only its go/types value names the header; without it
// the declaration was missed and the bytes were documented as sniffed
// text/plain.
func direct(c echo.Context) error {
	c.Response().Header().Set(echo.HeaderContentType, "text/event-stream")
	_, _ = c.Response().Write([]byte("data: hello\n\n"))
	c.Response().Flush()
	return nil
}

// Negative: a Flusher loop with no Content-Type is not an event stream.
func flushOnly(c echo.Context) error {
	_, _ = c.Response().Write([]byte("tick\n"))
	c.Response().Flush()
	return nil
}

func items(c echo.Context) error {
	return c.JSON(http.StatusOK, []Item{{ID: 1, Name: "a"}})
}

func main() {
	e := echo.New()
	e.GET("/events", events)
	e.GET("/direct", direct)
	e.GET("/flush", flushOnly)
	e.GET("/items", items)
	_ = e.Start(":8080")
}
