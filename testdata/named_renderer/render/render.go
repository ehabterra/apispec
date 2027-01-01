// Package render has helpers that take the request before the body.
package render

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

type builder struct {
	w    http.ResponseWriter
	kind string
	body io.Reader
}

func (b *builder) write() {
	b.w.Header().Set("Content-Type", b.kind)
	_, _ = io.Copy(b.w, b.body)
}

// The name says more here than the copy: that this is HTML.
func HTML(w http.ResponseWriter, r *http.Request, page string) {
	slog.Info("page", slog.String("path", r.URL.Path))
	(&builder{w, "text/html; charset=utf-8", strings.NewReader(page)}).write()
}

func JSON(w http.ResponseWriter, r *http.Request, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	(&builder{w, "application/json", strings.NewReader(string(b))}).write()
}

// There is no body to take from the call.
func XML(w http.ResponseWriter, r *http.Request) {
	slog.Info("none", slog.String("path", r.URL.Path))
	w.WriteHeader(http.StatusNoContent)
}
