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

// mountAlias hands its group on through an alias; mountParamAlias aliases the
// group it was handed.
func mountAlias(r *gin.Engine) {
	g := r.Group("/ma")
	alias := g
	RegB(alias)
}

func mountParamAlias(g *gin.RouterGroup) {
	alias := g
	RegA(alias)
}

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

// aliased hands its value on through an alias.
func aliased(c *gin.Context) {
	v := query(c)
	w := v
	c.String(http.StatusOK, readTag(w))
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
	al := r.Group("/al")
	alias := al
	RegA(alias)
	mountAlias(r)
	mountParamAlias(r.Group("/pa"))
	r.GET("/tagged", tagged)
	r.GET("/aliased", aliased)
	r.GET("/untagged", untagged)
	_ = r.Run()
}
