// Fixture for #1086: a call in a function literal reads parameters of the
// function that defines it. The nine shapes are right on v0.5.21 or become
// right here; regL (a path computed from a parameter outside the literal) and
// regLS (the same, with a literal whose own parameter shares the name) must
// never lose a route.
package main

import (
	"github.com/gin-gonic/gin"
)

type Item struct {
	N string `json:"n"`
}
type Other struct {
	O int `json:"o"`
}

func each(f func())          { f() }
func eachStr(f func(string)) { f("") }

func h(c *gin.Context) {}

func hq(c *gin.Context) { _ = c.Query("zz") }
func reg1(r *gin.Engine, path string, code int, v any) {
	each(func() { r.GET(path, func(c *gin.Context) { c.JSON(code, v) }) })
}
func reg2(r *gin.Engine, path, name string) {
	each(func() { r.GET(path, func(c *gin.Context) { _ = c.Query(name); c.JSON(200, Item{}) }) })
}

type S struct {
	r   *gin.Engine
	pre string
}

func (s *S) reg3(path string, v any) {
	each(func() { s.r.GET(s.pre+path, func(c *gin.Context) { c.JSON(201, v) }) })
}
func regT[T any](r *gin.Engine, path string, v T) {
	each(func() { r.GET(path, func(c *gin.Context) { c.JSON(200, v) }) })
}
func regL(r *gin.Engine, p string) { path := "/loc" + p; each(func() { r.GET(path, h) }) }
func regV(r *gin.Engine, p string, v Other) {
	val := v
	each(func() { r.GET(p, func(c *gin.Context) { c.JSON(200, val) }) })
}
func regG(r *gin.Engine, pre, p string) { each(func() { g := r.Group(pre); g.GET(p, h) }) }
func regS(r *gin.Engine, p string, code int) {
	each(func() { r.GET(p, func(c *gin.Context) { c.Status(code) }) })
}
func regH(r *gin.Engine, p, hd string) {
	each(func() { r.GET(p, func(c *gin.Context) { _ = c.GetHeader(hd); c.JSON(200, Item{}) }) })
}
func regLS(r *gin.Engine, p string) { path := "/shl" + p; eachStr(func(p string) { r.GET(path, h) }) }

func main() {
	r := gin.New()
	reg1(r, "/r1", 202, Other{})
	reg2(r, "/r2", "qn")
	(&S{r: r, pre: "/pre"}).reg3("/r3", Other{})
	regT(r, "/rt", Other{})
	regL(r, "/a")
	regV(r, "/rv", Other{})
	regG(r, "/grp", "/in")
	regS(r, "/rs", 204)
	regH(r, "/rh", "X-Hd")
	regLS(r, "/b")
	_ = r.Run(":1")
}
