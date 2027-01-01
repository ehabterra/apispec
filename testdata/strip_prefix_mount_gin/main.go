// Package main mounts routers under a gin engine through http.StripPrefix, the
// way gin's own Any serves another handler for every verb.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func list(c *gin.Context)                          { c.JSON(http.StatusOK, []string{}) }
func show(c *gin.Context)                          { c.JSON(http.StatusOK, "") }
func plain(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }
func logged(next http.Handler) http.Handler        { return next }
func docs(_ *gin.Engine) gin.HandlerFunc           { return show }
func registerItems(r *gin.Engine)                  { r.GET("/items", list) }
func registerOrders(r *gin.Engine)                 { r.POST("/orders", show) }

func users() *gin.Engine {
	r := gin.New()
	r.GET("/users", list)
	return r
}

// orders fills its router through a function variable, one call further down.
func orders() *gin.Engine {
	r := gin.New()
	fill(r)
	return r
}

func fill(r *gin.Engine) {
	register := registerOrders
	register(r)
}

// app keeps its router in a map, where it is not found.
type app struct{ routers map[string]*gin.Engine }

func mount(root *gin.Engine, prefix string, sub *gin.Engine) {
	root.Any(prefix+"/*p", gin.WrapH(http.StripPrefix(prefix, sub)))
}

func nested(sub *gin.Engine) *gin.Engine {
	r := gin.New()
	r.Any("/v/*p", gin.WrapH(http.StripPrefix("/v", sub)))
	return r
}

func main() {
	root := gin.New()

	root.Any("/inline/*p", gin.WrapH(http.StripPrefix("/inline", users())))

	items := gin.New()
	registerItems(items)
	root.Any("/var/*p", gin.WrapH(http.StripPrefix("/var", items)))

	handler := http.StripPrefix("/deep", logged(orders()))
	root.Any("/deep/*p", gin.WrapH(handler))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /plain", plain)
	root.Any("/std/*p", gin.WrapH(http.StripPrefix("/std", mux)))

	api := root.Group("/api")
	api.Any("/v1/*p", gin.WrapH(http.StripPrefix("/api/v1", users())))

	// Not mounts: a file server, a handler made from the router, and a router
	// that is not found. They stay the routes they are.
	root.Any("/files/*p", gin.WrapH(http.StripPrefix("/files", http.FileServer(http.Dir(".")))))
	root.Any("/docs", docs(root))
	a := &app{routers: map[string]*gin.Engine{}}
	root.Any("/lost/*p", gin.WrapH(http.StripPrefix("/lost", a.routers["x"])))

	// One helper, two routers: the one that is not found stays its route.
	mount(root, "/first", users())
	mount(root, "/unknown", a.routers["y"])

	// One path of the router alone, and not a mount: /one/orders is not served.
	root.Any("/one/users", gin.WrapH(http.StripPrefix("/one", users())))

	// A catch-all name that is not a plain word.
	root.Any("/named/*file-path", gin.WrapH(http.StripPrefix("/named", users())))

	// The helper's one mount, reached under two prefixes. The router of the
	// second is not found, so there the call stays its route.
	mount(root, "/outer", nested(users()))
	mount(root, "/outer2", nested(a.routers["z"]))

	_ = root.Run()
}
