// Command guard_values_gin puts one guard in front of routes in ways where the
// call that does it doesn't name the guard.
package main

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

func ok(c *gin.Context) { c.Status(http.StatusNoContent) }

func auth(c *gin.Context) {
	if _, _, ok := c.Request.BasicAuth(); !ok {
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	c.Next()
}

func logged(c *gin.Context) { c.Next() }

var packaged = []gin.HandlerFunc{logged, auth}

func main() {
	r := gin.New()
	list := []gin.HandlerFunc{logged, auth}
	r.Group("/list", list...).GET("/a", ok)
	g := r.Group("/packaged")
	g.Use(packaged...)
	g.GET("/a", ok)
	r.GET("/route", append(list, ok)...)
	r.Group("/open", []gin.HandlerFunc{logged}...).GET("/a", ok)

	some := gin.HandlersChain{logged}
	if os.Getenv("GUARD") != "" {
		some = append(some, auth)
	}
	r.Group("/some", some...).GET("/a", ok)
	_ = r.Run()
}
