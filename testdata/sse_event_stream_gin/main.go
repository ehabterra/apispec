// Server-Sent Events on gin (issue #374).
//
// gin's SSE helper, c.SSEvent, renders an sse.Event, which sets
// `Content-Type: text/event-stream` itself; a handler using it declares no
// media type of its own and calls no renderer the JSON patterns know, so the
// route used to get the no-response JSON placeholder.
package main

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Event struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
}

type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func sseEvent(c *gin.Context) {
	c.SSEvent("message", Event{ID: 1, Text: "hi"})
}

// The usual shape: c.Stream calls the step closure until it returns false,
// flushing after each step, and the closure sends the events.
func streamLoop(c *gin.Context) {
	n := 0
	c.Stream(func(w io.Writer) bool {
		n++
		c.SSEvent("tick", Event{ID: n})
		return n < 3
	})
}

// The stream declared by hand on gin's own writer.
func headerSSE(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	_, _ = c.Writer.WriteString("data: hello\n\n")
	c.Writer.Flush()
}

// The event sent from a helper the handler calls.
func helperSSE(c *gin.Context) {
	streamTo(c)
}

func streamTo(c *gin.Context) {
	c.SSEvent("message", Event{ID: 2})
}

// A status set ahead of the event is the status the stream goes out under.
func acceptedSSE(c *gin.Context) {
	c.Status(http.StatusAccepted)
	c.SSEvent("message", Event{ID: 3})
}

// Negative: methods named SSEvent and Stream on a type that is not gin's.
type bus struct{}

func (bus) SSEvent(name string, message any)        {}
func (bus) Stream(step func(w io.Writer) bool) bool { return false }

func notGin(c *gin.Context) {
	var b bus
	b.SSEvent("message", Event{ID: 4})
	b.Stream(func(w io.Writer) bool { return false })
	c.JSON(http.StatusOK, Item{ID: 4})
}

// Negative: an SSE helper the handler never calls.
func neverCalled(c *gin.Context) {
	c.SSEvent("message", Event{ID: 5})
}

func uncalledHelper(c *gin.Context) {
	_ = neverCalled
	c.JSON(http.StatusOK, Item{ID: 5})
}

// Negative: a Flusher loop with no Content-Type stays a text stream.
func flushOnly(c *gin.Context) {
	_, _ = c.Writer.Write([]byte("tick\n"))
	c.Writer.Flush()
}

// WriteString sends the same bytes as Write, with no event-stream header.
func flushString(c *gin.Context) {
	_, _ = c.Writer.WriteString(("tick\n"))
	c.Writer.Flush()
}

func items(c *gin.Context) {
	c.JSON(http.StatusOK, []Item{{ID: 1, Name: "a"}})
}

func main() {
	r := gin.New()
	r.GET("/sse", sseEvent)
	r.GET("/stream", streamLoop)
	r.GET("/hdr", headerSSE)
	r.GET("/helper", helperSSE)
	r.GET("/accepted", acceptedSSE)
	r.GET("/notgin", notGin)
	r.GET("/uncalled", uncalledHelper)
	r.GET("/flush", flushOnly)
	r.GET("/ws", flushString)
	r.GET("/dyn", func(c *gin.Context) {
		s := c.Query("q")
		_, _ = c.Writer.WriteString(s)
	})
	r.GET("/items", items)
	_ = r.Run(":8080")
}
