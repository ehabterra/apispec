// Fixture for issue #675: a registration helper reached through a forwarding
// helper from several call sites documents every invocation's route. Each
// invocation reaches the same inner call site with no mount in between, so
// the route walk has to tell them apart by the call that supplied the
// forwarded arguments.
package main

import "github.com/gin-gonic/gin"

func h(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) }

// deps carries a group in a struct field, which no binding places (#676):
// its routes are documented without the group's prefix.
type deps struct{ g *gin.RouterGroup }

// One forwarding level, both callers passing the same unplaced field.
func UInner(g *gin.RouterGroup, p string) { g.GET(p, h) }
func UFwd(g *gin.RouterGroup, p string)   { UInner(g, p) }

// Two forwarding levels: TFwd2 → TFwd → TInner, placed and unplaced callers.
func TInner(g *gin.RouterGroup, p string) { g.GET(p, h) }
func TFwd(g *gin.RouterGroup, p string)   { TInner(g, p) }
func TFwd2(g *gin.RouterGroup, p string)  { TFwd(g, p) }

// The same forwarding helper called from two different functions.
func CInner(g *gin.RouterGroup, p string) { g.GET(p, h) }
func CFwd(g *gin.RouterGroup, p string)   { CInner(g, p) }
func wireA(r *gin.Engine)                 { ca := r.Group("/ca"); CFwd(ca, "/c1") }
func wireB(r *gin.Engine)                 { cb := r.Group("/cb"); CFwd(cb, "/c2") }
func wireC(d deps)                        { CFwd(d.g, "/c3") }
func wireD(d deps)                        { CFwd(d.g, "/c4") }

// A forwarded group prefix: each invocation builds its own subgroup.
func GInner(g *gin.RouterGroup, p string) { sub := g.Group(p); sub.GET("/x", h) }
func GFwd(g *gin.RouterGroup, p string)   { GInner(g, p) }

// Identical arguments twice: one route, documented once.
func SInner(g *gin.RouterGroup, p string) { g.GET(p, h) }
func SFwd(g *gin.RouterGroup, p string)   { SInner(g, p) }

// Mixed arguments: a forwarding call that also passes its own path. MTop
// forwards its group to both MFwd calls, which differ only in the literal,
// so the frame above them alone does not tell the two apart.
func MInner(g *gin.RouterGroup, p string) { g.GET(p, h) }
func MFwd(g *gin.RouterGroup, p string)   { MInner(g, p) }
func MTop(g *gin.RouterGroup)             { MFwd(g, "/m1"); MFwd(g, "/m2") }

// Mixed arguments at two levels: each level adds its own literal to what it
// forwards, so a route is decided by both calls. The registration reads the
// forwarded values inside an expression rather than as bare parameters.
func NInner(g *gin.RouterGroup, p, q string) { g.GET(p+q, h) }
func NMid(g *gin.RouterGroup, p string)      { NInner(g, p, "/n1"); NInner(g, p, "/n2") }
func NTop(g *gin.RouterGroup)                { NMid(g, "/na"); NMid(g, "/nb") }

// Forward-only calls that pick different parameters of one frame: both BFwd
// calls forward only, so they share BTop's frame, and differ only in which of
// its arguments they pass on.
func BInner(g *gin.RouterGroup, p string)  { g.GET(p, h) }
func BFwd(g *gin.RouterGroup, p string)    { BInner(g, p) }
func BTop(g *gin.RouterGroup, a, b string) { BFwd(g, a); BFwd(g, b) }

// The same choice made above a call that forwards and adds.
func OInner(g *gin.RouterGroup, p, q string) { g.GET(p+q, h) }
func OFwd(g *gin.RouterGroup, p string)      { OInner(g, p, "/z") }
func OTop(g *gin.RouterGroup, a, b string)   { OFwd(g, a); OFwd(g, b) }

// A forwarding chain deeper than the frame keeps: D1..D9 each forward the
// group and add a value of their own, so the DFwd calls sit nine
// forward-and-add calls below main and differ only in their own literal.
func DInner(g *gin.RouterGroup, p string) { g.GET(p, h) }
func DFwd(g *gin.RouterGroup, p string)   { DInner(g, p) }
func D9(g *gin.RouterGroup, _ string)     { DFwd(g, "/d1"); DFwd(g, "/d2") }
func D8(g *gin.RouterGroup, _ string)     { D9(g, "9") }
func D7(g *gin.RouterGroup, _ string)     { D8(g, "8") }
func D6(g *gin.RouterGroup, _ string)     { D7(g, "7") }
func D5(g *gin.RouterGroup, _ string)     { D6(g, "6") }
func D4(g *gin.RouterGroup, _ string)     { D5(g, "5") }
func D3(g *gin.RouterGroup, _ string)     { D4(g, "4") }
func D2(g *gin.RouterGroup, _ string)     { D3(g, "3") }
func D1(g *gin.RouterGroup, _ string)     { D2(g, "2") }

func main() {
	r := gin.New()

	e := deps{g: r.Group("/ud")}
	UFwd(e.g, "/u1")
	UFwd(e.g, "/u2")

	ta := r.Group("/ta")
	TFwd2(ta, "/t1")
	tb := r.Group("/tb")
	TFwd2(tb, "/t2")
	f := deps{g: r.Group("/td")}
	TFwd2(f.g, "/t3")
	TFwd2(f.g, "/t4")

	wireA(r)
	wireB(r)
	k := deps{g: r.Group("/cd")}
	wireC(k)
	wireD(k)

	gm := r.Group("/gm")
	GFwd(gm, "/g1")
	GFwd(gm, "/g2")
	GFwd(e.g, "/g3")
	GFwd(e.g, "/g4")

	// Unplaced groups only: a placed caller's /ma/m1 would subsume a bare
	// /m1 (dropSubsumedMountPrefixes), hiding whether it was walked at all.
	MTop(k.g)
	NTop(e.g)
	BTop(e.g, "/b1", "/b2")
	OTop(e.g, "/o1", "/o2")
	// The same argument picked twice: one route.
	BTop(e.g, "/b3", "/b3")
	D1(e.g, "1")

	ss := r.Group("/ss")
	SFwd(ss, "/s")
	SFwd(ss, "/s")

	_ = r.Run()
}
