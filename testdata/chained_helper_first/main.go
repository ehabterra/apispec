// Fixture for #1184: the first call of a chain is a helper that returns a
// group, and the chain goes on with a library call. The group made inside the
// helper (and its guard) is part of the value.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Item struct {
	Name string `json:"name"`
}

func h(c *gin.Context) { c.JSON(http.StatusOK, Item{}) }

func auth() gin.HandlerFunc { return func(c *gin.Context) { c.Next() } }

func guarded(r *gin.Engine) *gin.RouterGroup { return r.Group("/v1", auth()) }

func plain(r *gin.Engine) *gin.RouterGroup { return r.Group("/o") }

// returned: /v1/q/a, guarded
func returned(r *gin.Engine) *gin.RouterGroup {
	g := guarded(r).Group("/q")
	return g
}

// not returned: /v1/n/a, guarded
func kept(r *gin.Engine) {
	g := guarded(r).Group("/n")
	g.GET("/a", h)
}

// returned, the helper's group is open: /o/q/b
func returnedOpen(r *gin.Engine) *gin.RouterGroup {
	g := plain(r).Group("/q")
	return g
}

func inner(p *gin.RouterGroup) *gin.RouterGroup { return p.Group("/w") }

// two callers with different prefixes
func shared(p *gin.RouterGroup) *gin.RouterGroup {
	g := inner(p).Group("/s")
	return g
}

func main() {
	r := gin.New()
	returned(r).GET("/a", h)           // /v1/q/a
	kept(r)                            // /v1/n/a
	returnedOpen(r).GET("/b", h)       // /o/q/b
	shared(r.Group("/m")).GET("/a", h) // /m/w/s/a
	shared(r.Group("/n")).GET("/b", h) // /n/w/s/b
	r.GET("/open", h)
	_ = r.Run()
}
