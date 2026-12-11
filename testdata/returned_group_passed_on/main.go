// Fixture for issue #760: a group a helper makes at its prefix parameter and
// returns, called from several sites, with one site's result passed on to a
// function that registers on it.
//
//	/gt/c/own, /gt/d/own,    dirAt called from four sites; only the
//	/dt/c/own, /dt/d/own,      `gc := dirAt(gt, "/c")` result is passed to
//	/gt/c/regmore              reg, so its route sits under that site's group
//	                           only — not /gt/d, /dt/c or /dt/d
//	/ht/c/own, /ht/d/own,    hopAt's result reaches the registering function
//	/ht/c/hopmore              through two hops, reg2 -> regHop
//	/bt/c/own, /bt/d/own,    bothAt's results from two of its four sites are
//	/et/c/own, /et/d/own,      passed to regBoth: exactly those two document
//	/bt/c/bothmore,            its route
//	/et/d/bothmore
//	/it/c/own, /it/d/own,    inlAt's result passed to regInl inline, with no
//	/it/c/inlmore              variable in between
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context) { c.Status(http.StatusOK) }

func dirAt(parent *gin.RouterGroup, at string) *gin.RouterGroup {
	g := parent.Group(at)
	g.GET("/own", h)
	return g
}

func reg(g *gin.RouterGroup) {
	g.GET("/regmore", h)
}

func hopAt(parent *gin.RouterGroup, at string) *gin.RouterGroup {
	g := parent.Group(at)
	g.GET("/own", h)
	return g
}

func reg2(g *gin.RouterGroup) {
	regHop(g)
}

func regHop(g *gin.RouterGroup) {
	g.GET("/hopmore", h)
}

func bothAt(parent *gin.RouterGroup, at string) *gin.RouterGroup {
	g := parent.Group(at)
	g.GET("/own", h)
	return g
}

func regBoth(g *gin.RouterGroup) {
	g.GET("/bothmore", h)
}

func inlAt(parent *gin.RouterGroup, at string) *gin.RouterGroup {
	g := parent.Group(at)
	g.GET("/own", h)
	return g
}

func regInl(g *gin.RouterGroup) {
	g.GET("/inlmore", h)
}

func main() {
	r := gin.New()

	gt := r.Group("/gt")
	gc := dirAt(gt, "/c")
	reg(gc)
	dirAt(gt, "/d")
	dt := r.Group("/dt")
	dirAt(dt, "/c")
	dirAt(dt, "/d")

	ht := r.Group("/ht")
	hc := hopAt(ht, "/c")
	reg2(hc)
	hopAt(ht, "/d")

	bt := r.Group("/bt")
	bc := bothAt(bt, "/c")
	regBoth(bc)
	bothAt(bt, "/d")
	et := r.Group("/et")
	bothAt(et, "/c")
	ed := bothAt(et, "/d")
	regBoth(ed)

	it := r.Group("/it")
	regInl(inlAt(it, "/c"))
	inlAt(it, "/d")

	_ = r.Run(":8080")
}
