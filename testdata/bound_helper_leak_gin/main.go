package main

import (
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
)

func list(c *gin.Context)  { c.JSON(http.StatusOK, []string{}) }
func other(c *gin.Context) { c.JSON(http.StatusOK, map[string]string{}) }
func both(c *gin.Context)  { c.Status(http.StatusNoContent) }

// RegA and RegB each register on the group they were handed.
func RegA(g *gin.RouterGroup) { g.GET("/list", list) }
func RegB(g *gin.RouterGroup) { g.GET("/other", other) }

// RegBoth is handed a group by both mount helpers.
func RegBoth(g *gin.RouterGroup) { g.GET("/both", both) }

func mountA(r *gin.Engine) {
	g := r.Group("/a")
	RegA(g)
	RegBoth(g)
}

func mountB(r *gin.Engine) {
	g := r.Group("/b")
	RegB(g)
	RegBoth(g)
}

// mountInline builds the group in the argument list.
func mountInline(r *gin.Engine) {
	RegA(r.Group("/c"))
}

// api is a producer two callers share: each invocation makes its own /api
// group beneath the parent it was handed.
func api(parent *gin.RouterGroup) *gin.RouterGroup { return parent.Group("/api") }

// query is a producer two handlers share; only tagged hands its value on.
func query(c *gin.Context) url.Values {
	q := c.Request.URL.Query()
	return q
}

func readTag(values url.Values) string { return values.Get("tag") }

func tagged(c *gin.Context) {
	v := query(c)
	c.String(http.StatusOK, readTag(v))
}

func untagged(c *gin.Context) {
	v := query(c)
	c.String(http.StatusOK, v.Encode())
}

func main() {
	r := gin.New()
	mountA(r)
	mountB(r)
	mountInline(r)
	pub := api(r.Group("/pub"))
	RegA(pub)
	adm := api(r.Group("/adm"))
	RegB(adm)
	r.GET("/tagged", tagged)
	r.GET("/untagged", untagged)
	_ = r.Run()
}
