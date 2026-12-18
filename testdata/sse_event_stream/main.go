// Server-Sent Events on net/http (issue #374).
//
// A handler that declares `Content-Type: text/event-stream` and writes the
// event frames itself already documents the stream through the declared media
// type; this fixture pins that, and the shapes that must NOT be read as SSE.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)
	for i := 0; i < 3; i++ {
		fmt.Fprintf(w, "data: %d\n\n", i)
		flusher.Flush()
	}
}

// The same stream, opened in a helper the handler calls.
func helperEvents(w http.ResponseWriter, r *http.Request) {
	streamTo(w)
}

func streamTo(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, "data: hello\n\n")
	w.(http.Flusher).Flush()
}

// Negative: a Flusher loop with no Content-Type is a chunked text stream, not
// an event stream; flushing says nothing about the media type.
func flushOnly(w http.ResponseWriter, r *http.Request) {
	flusher, _ := w.(http.Flusher)
	for i := 0; i < 3; i++ {
		_, _ = w.Write([]byte("tick\n"))
		flusher.Flush()
	}
}

func items(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode([]Item{{ID: 1, Name: "a"}})
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /events", events)
	mux.HandleFunc("GET /helper", helperEvents)
	mux.HandleFunc("GET /flush", flushOnly)
	mux.HandleFunc("GET /items", items)
	_ = http.ListenAndServe(":8080", mux)
}
