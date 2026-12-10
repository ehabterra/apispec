// Fixture for issue #680: a helper returning `parent.Group("/api")`, called
// with a parameter its caller was itself handed, places the routes registered
// on its result under both the helper's and the caller's prefix:
//
//	/pub/api/list     mountPub(pub): the issue's program, a variable forwarded
//	/adm/api/other    mountAdm(adm): the same helper, the other caller's group
//	/inl/api/il       mountIn(r.Group("/inl")): an inline group forwarded
//	/o/api/deep       outer forwards to mountDeep: two forwarding levels
//	/sh/api/s1        mountS1 and mountS2 hand the same group to the helper:
//	/sh/api/s2          one /sh/api group, both routes under it
//	/ctl/api/list     control: forwarding without a returned group
//	/x/api/list       control: the helper called from main
//
// Issue #702, a forwarding function with several callers:
//
//	/ta/api/two       mountTwo(r.Group("/ta")) and mountTwo(r.Group("/tb")):
//	/tb/api/two         the local assigned from api(p) is placed once per
//	                    invocation of mountTwo, each under its own caller's group
//	/va/api/vtwo      the same, called with variables
//	/vb/api/vtwo
//	/oa/api/odeep     outerTwo, called twice, forwards to mountODeep: the
//	/ob/api/odeep       invocation that disagrees is one level further up
//	/ca/api/chain     mountChain, called twice, chains the GET on api(p)
//	/cb/api/chain       without a variable
//	/same/api/once    mountSame called twice with one group: one route
package main

import "github.com/gin-gonic/gin"

func h(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) }

func RegA(g *gin.RouterGroup) { g.GET("/list", h) }
func RegB(g *gin.RouterGroup) { g.GET("/other", h) }

// One helper for every shape below.
func api(parent *gin.RouterGroup) *gin.RouterGroup { return parent.Group("/api") }

// The issue's program: two callers through one helper, each forwarding the
// group it was handed.
func mountPub(pub *gin.RouterGroup) { g := api(pub); RegA(g) }
func mountAdm(adm *gin.RouterGroup) { g := api(adm); RegB(g) }

// The same, called with a group built inline in the argument list.
func mountIn(in *gin.RouterGroup) { g := api(in); g.GET("/il", h) }

// Two forwarding levels above the helper call.
func mountDeep(d *gin.RouterGroup) { g := api(d); g.GET("/deep", h) }
func outer(o *gin.RouterGroup)     { mountDeep(o) }

// Two forwarding functions handing the same group to the helper.
func mountS1(p *gin.RouterGroup) { g := api(p); g.GET("/s1", h) }
func mountS2(p *gin.RouterGroup) { g := api(p); g.GET("/s2", h) }

// One forwarding function called with two different groups.
func mountTwo(p *gin.RouterGroup) { g := api(p); g.GET("/two", h) }

// Issue #702: one forwarding function, several callers.
func mountVar(p *gin.RouterGroup)   { g := api(p); g.GET("/vtwo", h) }
func mountODeep(d *gin.RouterGroup) { g := api(d); g.GET("/odeep", h) }
func outerTwo(o *gin.RouterGroup)   { mountODeep(o) }
func mountSame(p *gin.RouterGroup)  { g := api(p); g.GET("/once", h) }
func mountChain(p *gin.RouterGroup) { api(p).GET("/chain", h) }

// The control the issue names: forwarding without a returned group.
func mountCtl(ctl *gin.RouterGroup) { RegA(ctl.Group("/api")) }

func main() {
	r := gin.New()

	pub := r.Group("/pub")
	mountPub(pub)
	adm := r.Group("/adm")
	mountAdm(adm)

	mountIn(r.Group("/inl"))

	mountCtl(r.Group("/ctl"))

	outer(r.Group("/o"))

	sh := r.Group("/sh")
	mountS1(sh)
	mountS2(sh)

	mountTwo(r.Group("/ta"))
	mountTwo(r.Group("/tb"))

	va := r.Group("/va")
	mountVar(va)
	vb := r.Group("/vb")
	mountVar(vb)

	outerTwo(r.Group("/oa"))
	outerTwo(r.Group("/ob"))

	mountChain(r.Group("/ca"))
	mountChain(r.Group("/cb"))

	same := r.Group("/same")
	mountSame(same)
	mountSame(same)

	// Direct, from the caller's own scope.
	x := api(r.Group("/x"))
	RegA(x)

	_ = r.Run()
}
