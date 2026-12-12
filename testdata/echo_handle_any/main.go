// Fixture: echo's verb-as-argument and every-verb registrations (issue #766).
//
// Add(method, path, h, mw...) carries its verb as the first argument; Any
// serves every verb, so it documents the handler-name verb or the default and
// a handler switching on the request method splits per verb. Match takes its
// verbs as a []string literal. See generator/testdata_handle_any_test.go.
package main

import (
	"net/http"
	"os"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// MethodPropfind is a WebDAV verb: no OpenAPI path item can hold it.
const MethodPropfind = "PROPFIND"

// pkgMethods is a package-level verb list, which is not read statically.
var pkgMethods = []string{"PUT", "POST"}

// MethodRemove is a project constant naming a standard verb.
const MethodRemove = "DELETE"

type Entry struct {
	Name string `json:"name"`
}

type Pong struct {
	OK bool `json:"ok"`
}

func list(c echo.Context) error { return c.JSON(http.StatusOK, []Entry{}) }

func props(c echo.Context) error { return c.NoContent(http.StatusMultiStatus) }

func remove(c echo.Context) error { return c.NoContent(http.StatusNoContent) }

func ping(c echo.Context) error { return c.JSON(http.StatusOK, Pong{OK: true}) }

func both(c echo.Context) error { return c.JSON(http.StatusOK, Entry{}) }

func secret(c echo.Context) error { return c.JSON(http.StatusOK, Entry{}) }

func check(user, pass string, c echo.Context) (bool, error) { return user == pass, nil }

// items serves two verbs by dispatching on the request method.
func items(c echo.Context) error {
	switch c.Request().Method {
	case http.MethodGet:
		return c.JSON(http.StatusOK, []Entry{})
	case http.MethodPut:
		return c.JSON(http.StatusOK, Entry{})
	default:
		return c.NoContent(http.StatusMethodNotAllowed)
	}
}

func loadVerbs() []string { return []string{os.Getenv("VERBS")} }

// Methods is a named slice type: a slice by declaration, not by spelling.
type Methods []string

func loadNamed() Methods { return Methods{os.Getenv("VERBS")} }

// register receives its verb list from the caller, so the list is the
// caller's variable and not anything this function holds under that name.
func register(e *echo.Echo, verbs []string) {
	e.Match(verbs, "/helped", both)
}

const idxZero = 0

func main() {
	e := echo.New()

	dav := e.Group("/dav")
	dav.Add(http.MethodGet, "/*", list)
	dav.Add(MethodPropfind, "/*", props)
	dav.Add(MethodRemove, "/*", remove)

	e.Any("/ping", ping)
	api := e.Group("/api")
	api.Any("/items", items)

	e.Match([]string{http.MethodGet, http.MethodPost}, "/both", both)
	// Mixed servable and unservable: GET only. Duplicates: one operation.
	e.Match([]string{http.MethodGet, MethodPropfind}, "/mixed", both)
	e.Match([]string{"GET", "GET"}, "/dupes", both)
	e.Match([]string{MethodRemove, "PUT"}, "/consts", both)
	// Only unservable verbs: no operation.
	e.Match([]string{MethodPropfind}, "/dav-only", props)
	// Not statically known: no operation, never a guessed verb.
	e.Match([]string{os.Getenv("M")}, "/dynamic", both)
	e.Match(loadVerbs(), "/loaded", both)
	// A list held in a variable resolves through its one assignment; a package
	// variable and a reassigned one are not read, so they document nothing.
	methods := []string{http.MethodPut, http.MethodPost}
	e.Match(methods, "/held", both)
	e.Match(pkgMethods, "/pkgheld", both)
	moving := []string{http.MethodGet}
	moving = loadVerbs()
	e.Match(moving, "/moving", both)
	// Parenthesised, keyed (index order, not source order) and mixed lists.
	e.Match(([]string{http.MethodGet}), "/paren", both)
	e.Match([]string{1: "PUT", 0: "GET"}, "/keyed", both)
	e.Match([]string{"POST", 2: "PUT"}, "/mixedkeys", both)
	e.Match([]string{0x1: "PUT", 0x0: "GET"}, "/hexkeys", both)
	// A key that is not an integer literal leaves the order unknown.
	e.Match([]string{idxZero: "GET"}, "/constkey", both)
	// An element written after the initializer is not the initializer.
	written := []string{http.MethodGet}
	written[0] = http.MethodPut
	e.Match(written, "/written", both)
	// A list passed through a helper is the caller's literal.
	helped := []string{http.MethodPatch, http.MethodDelete}
	register(e, helped)
	// A named slice type resolves like a slice; an unreadable one documents
	// nothing rather than the default verb.
	named := Methods{http.MethodPut}
	e.Match(named, "/named", both)
	e.Match(loadNamed(), "/namedloaded", both)
	// Route middleware follows the handler.
	e.Match([]string{http.MethodGet, http.MethodPut}, "/guarded", secret, middleware.BasicAuth(check))

	// Per-route auth: echo takes route middleware after the handler — from
	// argument 3 on Add (verb, path, handler) and argument 2 on Any.
	e.Add(http.MethodPost, "/vault", secret, middleware.BasicAuth(check))
	e.Any("/private", secret, middleware.BasicAuth(check))

	e.GET("/health", ping)

	_ = e.Start(":8080")
}
