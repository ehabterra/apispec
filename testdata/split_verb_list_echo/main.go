// Issue #1242 on echo, whose Match takes the verbs as one list argument and
// whose Add takes a single one.
package main

import (
	"net/http"
	"os"
	"strings"

	"github.com/labstack/echo/v4"
)

func h(c echo.Context) error { return c.NoContent(http.StatusOK) }

type server struct{ e *echo.Echo }

// match hands echo the whole list.
func (s *server) match(verbs, path string, h echo.HandlerFunc) {
	s.e.Match(strings.Split(verbs, ","), path, h)
}

// pipes does so at another separator.
func (s *server) pipes(verbs, path string, h echo.HandlerFunc) {
	s.e.Match(strings.Split(verbs, "|"), path, h)
}

// add registers the verbs one by one.
func (s *server) add(verbs, path string, h echo.HandlerFunc) {
	for _, m := range strings.Split(verbs, ",") {
		s.e.Add(strings.TrimSpace(m), path, h)
	}
}

// either splits several verbs and hands one on as it is.
func (s *server) either(verbs, path string, h echo.HandlerFunc) {
	if strings.Contains(verbs, "|") {
		for _, m := range strings.Split(verbs, "|") {
			s.e.Add(m, path, h)
		}
	} else {
		s.e.Add(verbs, path, h)
	}
}

func main() {
	s := &server{e: echo.New()}
	s.match("PUT,DELETE", "/match", h)
	s.pipes("PUT|DELETE", "/pipes", h)
	s.add("GET, PUT", "/add", h)
	s.either("PUT|PATCH", "/either", h)
	s.either("GET", "/either-one", h)

	// No verb a path item can hold: no operation, and nothing to report.
	s.match("PROPFIND", "/dav", h)

	// Unknown verbs: reported.
	s.match(os.Getenv("VERBS"), "/unknown", h)
	_ = s.e.Start(":8080")
}
