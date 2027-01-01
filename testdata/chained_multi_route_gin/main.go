// Fixture for #1184: several routes on one chained group kept in a variable,
// with different verbs.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Item struct {
	Name string `json:"name"`
}

func h(c *gin.Context) { c.JSON(http.StatusOK, Item{}) }

// GET /a/q/x and POST /a/q/y
func inFunc(r *gin.Engine) {
	g := r.Group("/a").Group("/q")
	g.GET("/x", h)
	g.POST("/y", h)
	g.PUT("/z", h)
}

func leaf(g *gin.RouterGroup) {
	g.GET("/x", h)
	g.DELETE("/y", h)
}

// passed to a helper: GET /c/q/x and DELETE /c/q/y
func passed(r *gin.Engine) {
	g := r.Group("/c").Group("/q")
	leaf(g)
}

// reassigned: GET /e/q/x, then POST /e2/q/y
func reassigned(r *gin.Engine) {
	g := r.Group("/e").Group("/q")
	g.GET("/x", h)
	g = r.Group("/e2").Group("/q")
	g.POST("/y", h)
}

// an alias: GET /f/q/x and POST /f/q/y
func alias(r *gin.Engine) {
	y := r.Group("/f").Group("/q")
	z := y
	y.GET("/x", h)
	z.POST("/y", h)
}

func main() {
	r := gin.New()
	inFunc(r)
	passed(r)
	reassigned(r)
	alias(r)
	r.POST("/sib", h)

	// the same in main
	g := r.Group("/g").Group("/q")
	g.GET("/x", h)
	g.POST("/y", h)
	_ = r.Run()
}
