// Fixture for #1184 and #1070: a group chained in one statement and kept in a
// variable. Every route is served at the path in its comment.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Item struct {
	Name string `json:"name"`
}

func h(c *gin.Context) { c.JSON(http.StatusOK, Item{}) }

func pfx() string { return "/dyn" }

func two(r *gin.Engine) {
	g := r.Group("/p1").Group("/q1")
	g.GET("/a", h) // /p1/q1/a
}

func three(r *gin.Engine) {
	g := r.Group("/p2").Group("/q2").Group("/s2")
	g.GET("/a", h) // /p2/q2/s2/a
}

func leaf(x *gin.RouterGroup) {
	x.GET("/a", h) // /p4/q4/a
}

func passed(r *gin.Engine) {
	g := r.Group("/p4").Group("/q4")
	leaf(g)
}

type srv struct{ r *gin.Engine }

func (s *srv) routes() {
	x := s.r.Group("/p5").Group("/q5")
	x.GET("/a", h) // /p5/q5/a
}

func build() *gin.Engine {
	r := gin.New()
	x := r.Group("/p6").Group("/q6")
	x.GET("/a", h) // /p6/q6/a
	return r
}

func twice(r *gin.Engine) {
	x := r.Group("/p7").Group("/q7")
	x.GET("/a", h) // /p7/q7/a
	x = r.Group("/p8").Group("/q8")
	x.GET("/b", h) // /p8/q8/b
}

func pair(r *gin.Engine) {
	x := r.Group("/p9").Group("/q9")
	y := r.Group("/p10").Group("/q10")
	x.GET("/a", h) // /p9/q9/a
	y.GET("/b", h) // /p10/q10/b
}

func dynamic(r *gin.Engine) {
	x := r.Group(pfx()).Group("/q11")
	x.GET("/a", h) // /dyn/q11/a
}

func wrap(g *gin.RouterGroup) *gin.RouterGroup { return g }

// the first call is a function of the project, as for helper-first chains (#1215)
// /p15/q15/a is served
func wrapped(r *gin.Engine) {
	x := wrap(r.Group("/p15")).Group("/q15")
	x.GET("/a", h)
}

func inline(r *gin.Engine) {
	r.Group("/p12").Group("/q12").GET("/a", h) // /p12/q12/a
}

func split(r *gin.Engine) {
	b := r.Group("/p13")
	s := b.Group("/q13")
	s.GET("/a", h) // /p13/q13/a
}

// the chained variable is returned, one caller and two callers
func retTwo(r *gin.Engine) *gin.RouterGroup {
	g := r.Group("/p16").Group("/q16")
	return g
}

func retNested(r *gin.RouterGroup) *gin.RouterGroup {
	g := r.Group("/p17").Group("/q17")
	return g
}

// one link, returned: right before and after the fix
func retOne(r *gin.Engine) *gin.RouterGroup {
	g := r.Group("/p20")
	return g
}

// the last call of the chain is the project's own method: its return is the value
type app struct{ r *gin.Engine }

func newApp(r *gin.Engine) *app { return &app{r} }

func (a *app) v1() *gin.RouterGroup { return a.r.Group("/v18") }

func ownRet(r *gin.Engine) *gin.RouterGroup {
	g := newApp(r).v1()
	return g
}

// the same without the chain: right before and after the fix
type app2 struct{}

func (a *app2) v1(r *gin.Engine) *gin.RouterGroup { return r.Group("/v19") }

func ownCtl(r *gin.Engine) *gin.RouterGroup {
	a := &app2{}
	g := a.v1(r)
	return g
}

func ping(x *gin.RouterGroup, n int) {
	if n > 0 {
		pong(x, n-1)
	}
	x.GET("/a", h) // /p14/q14/a
}

func pong(x *gin.RouterGroup, n int) {
	ping(x, n)
}

func cyclic(r *gin.Engine) {
	g := r.Group("/p14").Group("/q14")
	ping(g, 3)
}

func main() {
	r := gin.New()
	m := r.Group("/pm").Group("/qm")
	m.GET("/a", h) // /pm/qm/a
	two(r)
	three(r)
	passed(r)
	(&srv{r}).routes()
	twice(r)
	pair(r)
	dynamic(r)
	inline(r)
	wrapped(r)
	split(r)
	cyclic(r)
	retTwo(r).GET("/a", h) // /p16/q16/a
	n := retNested(r.Group("/m"))
	n.GET("/a", h) // /m/p17/q17/a
	o := retNested(r.Group("/n"))
	o.GET("/b", h)         // /n/p17/q17/b
	retOne(r).GET("/a", h) // /p20/a
	ownRet(r).GET("/a", h) // /v18/a
	ownCtl(r).GET("/a", h) // /v19/a
	_ = http.ListenAndServe(":8081", build())
	_ = r.Run()
}
