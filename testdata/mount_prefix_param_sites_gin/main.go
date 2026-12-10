// Fixture for issue #697 on gin: a helper making a group at its own prefix
// PARAMETER on the group it is handed, called from more than one site.
//
//	/sh/a/own, /sh/b/own   apiAt(sh, "/a"), apiAt(sh, "/b"): each call
//	                       site's Group binds its own prefix; there is no
//	                       /sh/{at}/own
//	/v/sa/owna             subAt and subBaseAt share the parameter name
//	/v/sb/ownb               `prefix` and both group on v: neither reads the
//	/v/sc/owna               other's call
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context) { c.Status(http.StatusOK) }

func apiAt(parent *gin.RouterGroup, at string) *gin.RouterGroup {
	g := parent.Group(at)
	g.GET("/own", h)
	return g
}

func subAt(parent *gin.RouterGroup, prefix string) *gin.RouterGroup {
	g := parent.Group(prefix)
	g.GET("/owna", h)
	return g
}

func subBaseAt(parent *gin.RouterGroup, prefix string) *gin.RouterGroup {
	g := parent.Group(prefix)
	g.GET("/ownb", h)
	return g
}

func main() {
	r := gin.New()
	sh := r.Group("/sh")
	apiAt(sh, "/a")
	apiAt(sh, "/b")

	v := r.Group("/v")
	subAt(v, "/sa")
	subBaseAt(v, "/sb")
	subAt(v, "/sc")

	_ = r.Run()
}
