// Fixture for issue #636: a helper that forwards its router parameter to
// another registering helper must bind each caller's routes under that
// caller's own group, not under whichever caller the call graph lists first.
package main

import "github.com/gin-gonic/gin"

func h(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) }

// IdReg registers on the group it is handed, at the path it is handed.
func IdReg(g *gin.RouterGroup, p string) { g.GET(p, h) }

// WrapReg forwards both parameters one level down.
func WrapReg(parent *gin.RouterGroup, p string) { IdReg(parent, p) }

// OuterReg forwards two levels down: OuterReg → WrapReg → IdReg.
func OuterReg(top *gin.RouterGroup, p string) { WrapReg(top, p) }

// LitReg registers a literal path on the group it is handed.
func LitReg(g *gin.RouterGroup) { g.GET("/lit", h) }

// FwdLit forwards its group to LitReg.
func FwdLit(g *gin.RouterGroup) { LitReg(g) }

// BothLit forwards its group to two registering helpers: two bindings of one
// forwarded parameter. Declared ahead of LocalFwd so the first is resolved
// while LocalFwd's binding is still pending.
func T1(g *gin.RouterGroup)      { g.GET("/t1", h) }
func T2(g *gin.RouterGroup)      { g.GET("/t2", h) }
func BothLit(g *gin.RouterGroup) { T1(g); T2(g) }

// Suffixed builds a subgroup under the group it is handed; called once, so
// its Group node belongs to that one invocation.
func Suffixed(g *gin.RouterGroup, s string) *gin.RouterGroup { return g.Group(s) }

// SoloInner / SoloWrap: a forwarding helper with exactly one caller — the
// shape a first-call-site trace already gets right.
func SoloInner(g *gin.RouterGroup) { g.GET("/solo", h) }
func SoloWrap(g *gin.RouterGroup)  { SoloInner(g) }

// LocalFwd builds a subgroup under the group it is handed.
func LocalFwd(p *gin.RouterGroup) *gin.RouterGroup { return p.Group("/lf") }

// OuterP forwards its group to LocalFwd and returns the subgroup.
func OuterP(p *gin.RouterGroup) *gin.RouterGroup { return LocalFwd(p) }

// SwapFwd reassigns its parameter on one path before forwarding it: the
// group SwapInner registers on is sa or sb, so neither is the prefix.
func SwapInner(g *gin.RouterGroup) { g.GET("/swapin", h) }
func SwapFwd(g, other *gin.RouterGroup, swap bool) {
	if swap {
		g = other
	}
	SwapInner(g)
}

// PartFwd is called once with a group variable and once with a struct field,
// which no binding places: the first caller's route takes its prefix, and the
// second must not borrow it. Two more callers pass placed groups, so each of
// the four invocations reaches the same PartInner call site in PartFwd.
type deps struct{ g *gin.RouterGroup }

func PartInner(g *gin.RouterGroup, p string) { g.GET(p, h) }
func PartFwd(g *gin.RouterGroup, p string)   { PartInner(g, p) }

func main() {
	r := gin.New()

	// One level of forwarding, two callers, groups held in variables.
	a := r.Group("/ra")
	WrapReg(a, "/one")
	b := r.Group("/rb")
	WrapReg(b, "/two")

	// One group handed to the forwarding helpers several times: each call
	// keeps its own path.
	sm := r.Group("/sm")
	WrapReg(sm, "/x")
	WrapReg(sm, "/y")
	OuterReg(sm, "/z")

	// The same helper with the group built inline in the argument list.
	WrapReg(r.Group("/rc"), "/three")

	// Two levels of forwarding, two callers.
	oa := r.Group("/oa")
	OuterReg(oa, "/four")
	ob := r.Group("/ob")
	OuterReg(ob, "/five")

	// Literal path, forwarded group, two callers (var and inline).
	la := r.Group("/la")
	FwdLit(la)
	FwdLit(r.Group("/lb"))

	// A forwarding helper called once keeps its prefix.
	solo := r.Group("/solo")
	SoloWrap(solo)

	// A forwarded group returned as a subgroup, two callers.
	opub := r.Group("/opub")
	pub := OuterP(opub)
	pub.GET("/pub", h)
	oadm := r.Group("/oadm")
	adm := OuterP(oadm)
	adm.GET("/adm", h)
	// The same subgroups handed to a helper that forwards them twice: both
	// bindings wait on OuterP's, and both must land under each caller.
	BothLit(pub)
	BothLit(adm)

	// A forwarded group a helper returned, beside a sibling group built
	// directly on the same parent: neither nests under the other.
	mk := r.Group("/mk")
	sx := Suffixed(mk, "/sx")
	FwdLit(sx)
	sy := mk.Group("/sy")
	FwdLit(sy)

	// Negative: a reassigned forwarded parameter.
	sa := r.Group("/sa")
	sb := r.Group("/sb")
	SwapFwd(sa, sb, false)

	// Partial: one caller's value cannot be placed.
	pa := r.Group("/pa")
	PartFwd(pa, "/p1")
	d := deps{g: r.Group("/pd")}
	PartFwd(d.g, "/p2")
	qa := r.Group("/qa")
	PartFwd(qa, "/q1")
	qb := r.Group("/qb")
	PartFwd(qb, "/q2")

	_ = r.Run()
}
