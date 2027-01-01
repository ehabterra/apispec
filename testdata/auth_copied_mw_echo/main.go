// Package main copies a middleware variable before echo uses it: per route, in
// a Group's arguments and on a group's Use. A copy is what its source held where
// it was made (#996). Each case is a function of its own with an open sibling.
package main

import (
	"os"

	"auth-copied-mw-echo/auth"

	"github.com/labstack/echo/v4"
)

func h(c echo.Context) error { return c.String(200, "ok") }

func cond() bool { return os.Getenv("X") != "" }

// --- resolved ---------------------------------------------------------------

func copies(e *echo.Echo) {
	src := auth.Bearer()
	e.GET("/direct", h, src)
	cp := src
	e.GET("/copy", h, cp)
	cp2 := cp
	e.GET("/copy2", h, cp2)
	var vc = src
	e.GET("/copy-var", h, vc)
	var vt echo.MiddlewareFunc = src
	e.GET("/copy-typed", h, vt)
	conv := echo.MiddlewareFunc(src)
	e.GET("/copy-conv", h, conv)
	e.GET("/copies-open", h)
}

func openCopy(e *echo.Echo) {
	open := auth.Log()
	oc := open
	e.GET("/copy-open", h, oc)
	e.GET("/open-open", h, open)
}

func snapshot(e *echo.Echo) {
	re := auth.Bearer()
	before := re
	re = auth.Log()
	e.GET("/snap-guarded", h, before)
	e.GET("/snap-open", h, re)
	e.GET("/snap-sibling", h)
}

func swap(e *echo.Echo) {
	a, b := auth.Bearer(), auth.Log()
	a, b = b, a
	e.GET("/swap-open", h, a)
	e.GET("/swap-guarded", h, b)
}

func inLiteral(e *echo.Echo) {
	src := auth.Bearer()
	func() {
		in := src
		e.GET("/lit-copy", h, in)
	}()
	e.GET("/lit-sibling", h)
}

func sameSecurity(e *echo.Echo) {
	b := auth.Bearer()
	if cond() {
		b = auth.Bearer2()
	}
	cp := b
	e.GET("/same", h, cp)
	e.GET("/same-sibling", h)
}

func groupArg(e *echo.Echo) {
	src := auth.Bearer()
	cp := src
	g := e.Group("/grp", cp)
	g.GET("/x", h)
	e.GET("/grp-sibling", h)
}

func useCopy(e *echo.Echo) {
	src := auth.Bearer()
	cp := src
	g := e.Group("/use")
	g.Use(cp)
	g.GET("/x", h)
	e.GET("/use-sibling", h)
}

func paramCopy(e *echo.Echo, p echo.MiddlewareFunc) {
	e.GET("/param-direct", h, p)
	m := p
	e.GET("/param-copy", h, m)
	e.GET("/param-sibling", h)
}

func rangePerRoute(e *echo.Echo) {
	src := auth.Bearer()
	for _, m := range []echo.MiddlewareFunc{auth.Log(), src} {
		e.GET("/range-lit", h, m)
	}
	list := []echo.MiddlewareFunc{auth.Log(), src}
	for _, m := range list {
		e.GET("/range-var", h, m)
	}
	logs := []echo.MiddlewareFunc{auth.Log(), auth.Log2()}
	for _, m := range logs {
		e.GET("/range-open", h, m)
	}
	e.GET("/range-sibling", h)
}

func useRange(e *echo.Echo) {
	src := auth.Bearer()
	list := []echo.MiddlewareFunc{auth.Log(), src}
	g := e.Group("/guse")
	for _, m := range list {
		g.Use(m)
	}
	g.GET("/all", h)
	e.GET("/guse-sibling", h)
}

func useRangeOpen(e *echo.Echo) {
	g := e.Group("/guse-open")
	for _, m := range []echo.MiddlewareFunc{auth.Log(), auth.Log2()} {
		g.Use(m) // @guse-open
	}
	g.GET("/all", h)
}

// --- cannot be read: reported ------------------------------------------------

func branch(e *echo.Echo) {
	src := auth.Bearer()
	br := auth.Log()
	if cond() {
		br = src
	}
	cp := br
	e.GET("/u-branch", h, cp)
	e.GET("/u-branch-sibling", h)
}

func useConditional(e *echo.Echo) {
	list := []echo.MiddlewareFunc{auth.Log(), auth.Bearer()}
	g := e.Group("/u-cond")
	for _, m := range list {
		if cond() {
			g.Use(m) // @u-cond
		}
	}
	g.GET("/x", h)
	e.GET("/u-cond-sibling", h)
}

func heldList(e *echo.Echo, list []echo.MiddlewareFunc) {
	for _, m := range list {
		e.GET("/u-held", h, m)
	}
	e.GET("/u-held-sibling", h)
}

func index(e *echo.Echo) {
	list := []echo.MiddlewareFunc{auth.Bearer()}
	ix := list[0]
	e.GET("/u-index", h, ix)
	e.GET("/u-index-sibling", h)
}

func cycle(e *echo.Echo) {
	a, b := auth.Log(), auth.Log()
	for i := 0; i < 2; i++ {
		a = b
		b = a
	}
	e.GET("/u-cycle", h, a)
	e.GET("/u-cycle-sibling", h)
}

// --- used as they are: unchanged ----------------------------------------------

type deps struct{ mw echo.MiddlewareFunc }

var pkgMW = auth.Bearer()

func direct(e *echo.Echo) {
	d := deps{mw: auth.Bearer()}
	e.GET("/field-direct", h, d.mw)
	dm := d.mw
	e.GET("/field-copy", h, dm)
	e.GET("/pkgvar", h, pkgMW)
	pk := pkgMW
	e.GET("/pkgvar-copy", h, pk)
	e.GET("/direct-sibling", h)
}

func main() {
	e := echo.New()
	copies(e)
	openCopy(e)
	snapshot(e)
	swap(e)
	inLiteral(e)
	sameSecurity(e)
	groupArg(e)
	useCopy(e)
	paramCopy(e, auth.Bearer())
	rangePerRoute(e)
	useRange(e)
	useRangeOpen(e)
	branch(e)
	useConditional(e)
	heldList(e, nil)
	index(e)
	cycle(e)
	direct(e)
	_ = e.Start(":8080")
}
