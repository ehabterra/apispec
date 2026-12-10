// Fixture for issue #697 on gin: a helper making a group at its own prefix
// PARAMETER on the group it is handed, called from more than one site.
//
//	/sh/a/own, /sh/b/own   apiAt(sh, "/a"), apiAt(sh, "/b"): each call
//	                       site's Group binds its own prefix; there is no
//	                       /sh/{at}/own
//	/v/sa/owna             subAt and subBaseAt share the parameter name
//	/v/sb/ownb               `prefix` and both group on v: neither reads the
//	/v/sc/owna               other's call
//	/t/c/own, /t/d/own     fwdAt reached through ONE forwarding function,
//	/t/c/more, /t/d/more     viaFwd, invoked twice on one group: each
//	                         invocation's Group binds its own prefix under
//	                         /t, and the routes viaFwd adds on the returned
//	                         group sit under it; there is no /t/{at}/own and
//	                         no unprefixed /c/own (issue #753)
//	/i/e/own, /i/e/more    viaFwd handed a group made inside its argument list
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

func fwdAt(parent *gin.RouterGroup, at string) *gin.RouterGroup {
	g := parent.Group(at)
	g.GET("/own", h)
	return g
}

func viaFwd(p *gin.RouterGroup, x string) {
	g := fwdAt(p, x)
	g.GET("/more", h)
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

	t := r.Group("/t")
	viaFwd(t, "/c")
	viaFwd(t, "/d")
	viaFwd(r.Group("/i"), "/e")

	_ = r.Run()
}
