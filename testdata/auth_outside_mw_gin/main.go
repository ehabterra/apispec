// Package main takes middleware from outside the function: a parameter, a field,
// a package variable, a call's result, or a part or copy of one. Nothing here
// was ever read, so on the default config it is quiet and --strict passes
// (#1044 is what would read them). The /w- routes are the contrast: the same
// shapes made in the function, whose own code hides what they hold, and a guard
// beside a value from outside. Those are reported (#996).
package main

import (
	"os"

	"auth-outside-mw-gin/auth"

	"github.com/gin-gonic/gin"
)

type H = gin.HandlerFunc

func h(c *gin.Context) { c.String(200, "ok") }
func cond() bool       { return os.Getenv("X") != "" }
func opts() []H        { return []H{auth.Log()} }
func fill(l []H)       { l[0] = auth.Bearer() }

type cfg struct {
	mws []H
	by  map[string]H
}

var pkgList = []H{auth.Log()}
var pkgMap = map[string]H{"a": auth.Log()}

func f1(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-param")
	l := mws
	_ = l
	for _, m := range mws {
		g.Use(m) // @q-param
	}
	g.GET("/x", h)
	r.GET("/q-param-sib", h)
}
func f2(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-param-copy")
	l := mws
	for _, m := range l {
		g.Use(m) // @q-param-copy
	}
	g.GET("/x", h)
	r.GET("/q-param-copy-sib", h)
}
func f3(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-field")
	for _, m := range c.mws {
		g.Use(m) // @q-field
	}
	g.GET("/x", h)
	r.GET("/q-field-sib", h)
}
func f4(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-field-copy")
	l := c.mws
	for _, m := range l {
		g.Use(m) // @q-field-copy
	}
	g.GET("/x", h)
	r.GET("/q-field-copy-sib", h)
}
func f5(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-pkg")
	for _, m := range pkgList {
		g.Use(m) // @q-pkg
	}
	g.GET("/x", h)
	r.GET("/q-pkg-sib", h)
}
func f6(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-call")
	for _, m := range opts() {
		g.Use(m) // @q-call
	}
	g.GET("/x", h)
	r.GET("/q-call-sib", h)
}
func f7(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-call-copy")
	l := opts()
	for _, m := range l {
		g.Use(m) // @q-call-copy
	}
	g.GET("/x", h)
	r.GET("/q-call-copy-sib", h)
}
func f8(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-param-append")
	l := append(mws, auth.Log())
	for _, m := range l {
		g.Use(m) // @q-param-append
	}
	g.GET("/x", h)
	r.GET("/q-param-append-sib", h)
}
func f9(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-std-plus-param")
	l := []H{auth.Log()}
	l = append(l, mws...)
	for _, m := range l {
		g.Use(m) // @q-std-plus-param
	}
	g.GET("/x", h)
	r.GET("/q-std-plus-param-sib", h)
}
func f10(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-loop-param")
	l := []H{}
	for _, o := range mws {
		l = append(l, o)
	}
	for _, m := range l {
		g.Use(m) // @q-loop-param
	}
	g.GET("/x", h)
	r.GET("/q-loop-param-sib", h)
}
func f11(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-loop-log")
	l := []H{}
	for i := 0; i < 2; i++ {
		l = append(l, auth.Log())
	}
	for _, m := range l {
		g.Use(m) // @q-loop-log
	}
	g.GET("/x", h)
	r.GET("/q-loop-log-sib", h)
}
func f12(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-index-param")
	m := mws[0]
	g.Use(m) // @q-index-param
	g.GET("/x", h)
	r.GET("/q-index-param-sib", h)
}
func f13(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-map-field")
	m := c.by["a"]
	g.Use(m) // @q-map-field
	g.GET("/x", h)
	r.GET("/q-map-field-sib", h)
}
func f14(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-map-pkg")
	m := pkgMap["a"]
	g.Use(m) // @q-map-pkg
	g.GET("/x", h)
	r.GET("/q-map-pkg-sib", h)
}
func f15(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-map-field-ok")
	if m, ok := c.by["a"]; ok {
		g.Use(m) // @q-map-field-ok
	}
	g.GET("/x", h)
	r.GET("/q-map-field-ok-sib", h)
}
func f16(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-shadow-param")
	for _, m := range mws {
		m := m
		g.Use(m) // @q-shadow-param
	}
	g.GET("/x", h)
	r.GET("/q-shadow-param-sib", h)
}
func f17(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/q-reslice-param")
	for _, m := range mws[1:] {
		g.Use(m) // @q-reslice-param
	}
	g.GET("/x", h)
	r.GET("/q-reslice-param-sib", h)
}
func f18(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/w-param-guard")
	l := append(mws, auth.Bearer())
	if cond() {
		l = nil
	}
	for _, m := range l {
		g.Use(m) // @w-param-guard
	}
	g.GET("/x", h)
	r.GET("/w-param-guard-sib", h)
}
func f19(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/w-loop-guard")
	l := []H{}
	for i := 0; i < 2; i++ {
		l = append(l, auth.Bearer())
	}
	for _, m := range l {
		g.Use(m) // @w-loop-guard
	}
	g.GET("/x", h)
	r.GET("/w-loop-guard-sib", h)
}
func f20(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/w-param-plus-guard")
	l := append(mws, auth.Bearer())
	for _, m := range l {
		g.Use(m) // @w-param-plus-guard
	}
	g.GET("/x", h)
	r.GET("/w-param-plus-guard-sib", h)
}
func f21(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/w-store")
	l := []H{auth.Log()}
	l[0] = auth.Bearer()
	for _, m := range l {
		g.Use(m) // @w-store
	}
	g.GET("/x", h)
	r.GET("/w-store-sib", h)
}
func f22(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/w-fill")
	l := []H{auth.Log()}
	fill(l)
	for _, m := range l {
		g.Use(m) // @w-fill
	}
	g.GET("/x", h)
	r.GET("/w-fill-sib", h)
}
func f23(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/w-index")
	l := []H{auth.Bearer()}
	m := l[0]
	g.Use(m) // @w-index
	g.GET("/x", h)
	r.GET("/w-index-sib", h)
}
func f24(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/w-map")
	l := map[string]H{"a": auth.Bearer()}
	m := l["a"]
	g.Use(m) // @w-map
	g.GET("/x", h)
	r.GET("/w-map-sib", h)
}
func f25(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/w-reslice")
	l := []H{auth.Log(), auth.Bearer()}
	for _, m := range l[1:] {
		g.Use(m) // @w-reslice
	}
	g.GET("/x", h)
	r.GET("/w-reslice-sib", h)
}
func f26(r *gin.Engine, c cfg, mws ...H) {
	g := r.Group("/w-cycle")
	a, b := auth.Log(), auth.Log()
	for i := 0; i < 2; i++ {
		a = b
		b = a
	}
	g.Use(a) // @w-cycle
	g.GET("/x", h)
	r.GET("/w-cycle-sib", h)
}

// Logger and Recovery handed in and applied one by one: ordinary plumbing.
func setup(r *gin.Engine, mws ...gin.HandlerFunc) {
	for _, mw := range mws {
		r.Use(mw) // @setup
	}
}

func setupApp() {
	e := gin.New()
	setup(e, gin.Logger(), gin.Recovery())
	e.GET("/setup", h)
}

func main() {
	r := gin.New()
	f1(r, cfg{}, gin.Logger())
	f2(r, cfg{}, gin.Logger())
	f3(r, cfg{}, gin.Logger())
	f4(r, cfg{}, gin.Logger())
	f5(r, cfg{}, gin.Logger())
	f6(r, cfg{}, gin.Logger())
	f7(r, cfg{}, gin.Logger())
	f8(r, cfg{}, gin.Logger())
	f9(r, cfg{}, gin.Logger())
	f10(r, cfg{}, gin.Logger())
	f11(r, cfg{}, gin.Logger())
	f12(r, cfg{}, gin.Logger())
	f13(r, cfg{}, gin.Logger())
	f14(r, cfg{}, gin.Logger())
	f15(r, cfg{}, gin.Logger())
	f16(r, cfg{}, gin.Logger())
	f17(r, cfg{}, gin.Logger())
	f18(r, cfg{}, gin.Logger())
	f19(r, cfg{}, gin.Logger())
	f20(r, cfg{}, gin.Logger())
	f21(r, cfg{}, gin.Logger())
	f22(r, cfg{}, gin.Logger())
	f23(r, cfg{}, gin.Logger())
	f24(r, cfg{}, gin.Logger())
	f25(r, cfg{}, gin.Logger())
	f26(r, cfg{}, gin.Logger())
	setupApp()
	_ = r.Run()
}
