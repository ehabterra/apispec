// Fixture: gin's verb-as-argument and every-verb registrations (issue #766).
//
// Handle(method, path, handlers...) carries its verb as the first argument:
// a stdlib constant, a project constant, a helper parameter, or a verb
// OpenAPI cannot hold (PROPFIND). Any(path, handlers...) serves every verb,
// so it documents the handler-name verb or the default, and a handler that
// switches on c.Request.Method splits per verb. See
// generator/testdata_gin_handle_any_test.go.
package main

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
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

func list(c *gin.Context) { c.JSON(http.StatusOK, []Entry{}) }

func props(c *gin.Context) { c.Status(http.StatusMultiStatus) }

func remove(c *gin.Context) { c.Status(http.StatusNoContent) }

func upload(c *gin.Context) { c.JSON(http.StatusCreated, Entry{}) }

func ping(c *gin.Context) { c.JSON(http.StatusOK, Pong{OK: true}) }

func status(c *gin.Context) { c.JSON(http.StatusOK, Pong{OK: true}) }

func authMW(c *gin.Context) { c.Next() }

func secret(c *gin.Context) { c.JSON(http.StatusOK, Entry{}) }

var accounts = gin.Accounts{"admin": "secret"}

// items serves two verbs by dispatching on the request method.
func items(c *gin.Context) {
	switch c.Request.Method {
	case http.MethodGet:
		c.JSON(http.StatusOK, []Entry{})
	case http.MethodPut:
		c.JSON(http.StatusOK, Entry{})
	default:
		c.Status(http.StatusMethodNotAllowed)
	}
}

// getOrders is named for GET but serves GET and PUT by dispatching on the
// request method. Any sends it every verb, so the name is a guess the switch
// overrides: it splits like items.
func getOrders(c *gin.Context) {
	switch c.Request.Method {
	case http.MethodGet:
		c.JSON(http.StatusOK, []Entry{})
	case http.MethodPut:
		c.JSON(http.StatusAccepted, Entry{})
	default:
		c.Status(http.StatusMethodNotAllowed)
	}
}

// register forwards the caller's verb to Handle.
func register(g *gin.RouterGroup, method, path string, h gin.HandlerFunc) {
	g.Handle(method, path, h)
}

func main() {
	r := gin.Default()

	dav := r.Group("/dav")
	dav.Handle(http.MethodGet, "/*path", list)
	dav.Handle(MethodPropfind, "/*path", props)
	dav.Handle(MethodRemove, "/*path", authMW, remove)

	files := r.Group("/files")
	register(files, http.MethodPut, "/:name", upload)
	register(files, MethodPropfind, "/:name", props)

	r.Any("/ping", ping)

	api := r.Group("/api")
	api.Any("/status", status)
	api.Any("/items", items)
	api.Any("/orders", getOrders)

	// Per-route auth on the verb-argument and every-verb registrations: the
	// middleware sits between the path (after the verb for Handle) and the
	// final handler.
	r.Handle(http.MethodPost, "/vault", gin.BasicAuth(accounts), secret)
	r.Any("/private", gin.BasicAuth(accounts), secret)

	// Match: one handler for a list of verbs. PROPFIND is dropped from a mixed
	// list; a list of only PROPFIND documents nothing; an unknown list
	// documents nothing.
	r.Match([]string{http.MethodGet, http.MethodPost}, "/both", status)
	r.Match([]string{http.MethodGet, MethodPropfind}, "/mixed", status)
	r.Match([]string{"GET", "GET"}, "/dupes", status)
	r.Match([]string{MethodPropfind}, "/dav-only", props)
	r.Match([]string{os.Getenv("M")}, "/dynamic", status)
	methods := []string{http.MethodPut, http.MethodPost}
	r.Match(methods, "/held", status)
	r.Match(pkgMethods, "/pkgheld", status)
	r.Match([]string{http.MethodGet, http.MethodPut}, "/guarded", gin.BasicAuth(accounts), secret)

	r.GET("/health", ping)

	_ = r.Run()
}
