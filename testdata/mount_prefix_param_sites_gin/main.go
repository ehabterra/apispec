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
//	/u/m/own, /u/n/own     twoAt reached through two forwarding levels,
//	/u/m/more, /u/n/more     viaOut -> viaIn, the outer invoked twice: each
//	                         invocation's Group binds the prefix viaOut was
//	                         passed, and viaIn's routes on the returned group
//	                         sit under it
//	/k/ka/own, /k/ka/more  keepAt reached through viaKeep, invoked with a
//	/k/{kp}/own,             literal and with a value read at runtime: the
//	/k/{kp}/more             placeholder stays, once
//	/w/wa/own, /w/wb/own   twinAt reached through viaTwin, which passes its
//	/w/wa/more, /w/wb/more   group twice: each invocation still binds its
//	                         own prefix
//	/x/mc/own, /x/md/own,  mixAt called directly between two invocations of
//	/x/me/own,               viaMix: every copy sits under /x with its own
//	/x/mc/more,              prefix; there is no /x/{mx}/own and no
//	/x/me/more               unprefixed /md/own (issue #753)
package main

import (
	"net/http"
	"os"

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

func twoAt(parent *gin.RouterGroup, at string) *gin.RouterGroup {
	g := parent.Group(at)
	g.GET("/own", h)
	return g
}

func viaIn(q *gin.RouterGroup, in string) {
	g := twoAt(q, in)
	g.GET("/more", h)
}

func viaOut(p *gin.RouterGroup, out string) { viaIn(p, out) }

func keepAt(parent *gin.RouterGroup, kp string) *gin.RouterGroup {
	g := parent.Group(kp)
	g.GET("/own", h)
	return g
}

func viaKeep(p *gin.RouterGroup, v string) {
	g := keepAt(p, v)
	g.GET("/more", h)
}

func twinAt(parent, other *gin.RouterGroup, at string) *gin.RouterGroup {
	_ = other
	g := parent.Group(at)
	g.GET("/own", h)
	return g
}

func viaTwin(p *gin.RouterGroup, x string) {
	g := twinAt(p, p, x)
	g.GET("/more", h)
}

func mixAt(parent *gin.RouterGroup, mx string) *gin.RouterGroup {
	g := parent.Group(mx)
	g.GET("/own", h)
	return g
}

func viaMix(p *gin.RouterGroup, x string) {
	g := mixAt(p, x)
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

	u := r.Group("/u")
	viaOut(u, "/m")
	viaOut(u, "/n")

	k := r.Group("/k")
	viaKeep(k, "/ka")
	viaKeep(k, os.Getenv("KEEP"))

	w := r.Group("/w")
	viaTwin(w, "/wa")
	viaTwin(w, "/wb")

	x := r.Group("/x")
	viaMix(x, "/mc")
	mixAt(x, "/md")
	viaMix(x, "/me")

	_ = r.Run()
}
