// Fixture for #1086: what a call in a function literal does NOT read through a
// parameter it captures. The values a handler reads (the body, the status, a
// query or header name) are documented as on v0.5.21; only the router a literal
// mounts is bound through the call into its defining function.
package main

import "github.com/gin-gonic/gin"

type Item struct {
	N string `json:"n"`
}

type Wrong struct {
	W int `json:"w"`
}

func each(f func()) { f() }
func use(string)    {}

// helper: the handler declares its own `p`; the path was computed from the
// helper's p outside it, so the route is /loc/a and never /loc/local.
func helper(r *gin.Engine, p string) {
	path := "/loc" + p
	each(func() {
		r.GET(path, func(c *gin.Context) {
			p := "/local"
			use(p)
			c.JSON(200, Item{})
		})
	})
}

func change(p *any) { *p = Item{} }

// A parameter whose address is taken before the handler encodes it holds
// whatever change() left, not the caller's argument: the body is not Wrong,
// with or without a callback.
func viaCallback(r *gin.Engine, path string, v any) {
	change(&v)
	each(func() {
		r.GET(path, func(c *gin.Context) { c.JSON(200, v) })
	})
}

func direct(r *gin.Engine, path string, v any) {
	change(&v)
	r.GET(path, func(c *gin.Context) { c.JSON(200, v) })
}

func main() {
	r := gin.New()
	helper(r, "/a")
	viaCallback(r, "/ad", Wrong{})
	direct(r, "/di", Wrong{})
	_ = r.Run(":1")
}
