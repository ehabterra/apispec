// Package main copies a middleware variable before fiber uses it: per route, in
// a Group's arguments, on a group's Use and inside a Route callback. A copy is
// what its source held where it was made (#996). Each case is a function of its
// own with an open sibling route.
package main

import (
	"os"

	"auth-copied-mw-fiber/auth"

	"github.com/gofiber/fiber/v2"
)

func h(c *fiber.Ctx) error { return c.SendString("ok") }

func cond() bool { return os.Getenv("X") != "" }

// --- resolved ---------------------------------------------------------------

func copies(app *fiber.App) {
	src := auth.Bearer()
	app.Get("/direct", src, h)
	cp := src
	app.Get("/copy", cp, h)
	cp2 := cp
	app.Get("/copy2", cp2, h)
	var vc = src
	app.Get("/copy-var", vc, h)
	var vt fiber.Handler = src
	app.Get("/copy-typed", vt, h)
	conv := fiber.Handler(src)
	app.Get("/copy-conv", conv, h)
	app.Get("/copies-open", h)
}

func openCopy(app *fiber.App) {
	open := auth.Log()
	oc := open
	app.Get("/copy-open", oc, h)
	app.Get("/open-open", open, h)
}

func snapshot(app *fiber.App) {
	re := auth.Bearer()
	before := re
	re = auth.Log()
	app.Get("/snap-guarded", before, h)
	app.Get("/snap-open", re, h)
	app.Get("/snap-sibling", h)
}

func swap(app *fiber.App) {
	a, b := auth.Bearer(), auth.Log()
	a, b = b, a
	app.Get("/swap-open", a, h)
	app.Get("/swap-guarded", b, h)
}

func inLiteral(app *fiber.App) {
	src := auth.Bearer()
	func() {
		in := src
		app.Get("/lit-copy", in, h)
	}()
	app.Get("/lit-sibling", h)
}

func sameSecurity(app *fiber.App) {
	b := auth.Bearer()
	if cond() {
		b = auth.Bearer2()
	}
	cp := b
	app.Get("/same", cp, h)
	app.Get("/same-sibling", h)
}

func groupArg(app *fiber.App) {
	src := auth.Bearer()
	cp := src
	g := app.Group("/grp", cp)
	g.Get("/x", h)
	app.Get("/grp-sibling", h)
}

func useCopy(app *fiber.App) {
	src := auth.Bearer()
	cp := src
	g := app.Group("/use")
	g.Use(cp)
	g.Get("/x", h)
	app.Get("/use-sibling", h)
}

// A Route callback reads the variable of the function around it.
func routeCallback(app *fiber.App) {
	src := auth.Bearer()
	cp := src
	app.Route("/route", func(r fiber.Router) {
		r.Use(cp)
		r.Get("/x", h)
	})
	app.Get("/route-sibling", h)
}

func paramCopy(app *fiber.App, p fiber.Handler) {
	app.Get("/param-direct", p, h)
	m := p
	app.Get("/param-copy", m, h)
	app.Get("/param-sibling", h)
}

func rangePerRoute(app *fiber.App) {
	src := auth.Bearer()
	for _, m := range []fiber.Handler{auth.Log(), src} {
		app.Get("/range-lit", m, h)
	}
	list := []fiber.Handler{auth.Log(), src}
	for _, m := range list {
		app.Get("/range-var", m, h)
	}
	logs := []fiber.Handler{auth.Log(), auth.Log2()}
	for _, m := range logs {
		app.Get("/range-open", m, h)
	}
	app.Get("/range-sibling", h)
}

func useRange(app *fiber.App) {
	src := auth.Bearer()
	list := []fiber.Handler{auth.Log(), src}
	g := app.Group("/guse")
	for _, m := range list {
		g.Use(m)
	}
	g.Get("/all", h)
	app.Get("/guse-sibling", h)
}

func useRangeOpen(app *fiber.App) {
	g := app.Group("/guse-open")
	for _, m := range []fiber.Handler{auth.Log(), auth.Log2()} {
		g.Use(m) // @guse-open
	}
	g.Get("/all", h)
}

// --- cannot be read: reported ------------------------------------------------

func branch(app *fiber.App) {
	src := auth.Bearer()
	br := auth.Log()
	if cond() {
		br = src
	}
	cp := br
	app.Get("/u-branch", cp, h)
	app.Get("/u-branch-sibling", h)
}

func useConditional(app *fiber.App) {
	list := []fiber.Handler{auth.Log(), auth.Bearer()}
	g := app.Group("/u-cond")
	for _, m := range list {
		if cond() {
			g.Use(m) // @u-cond
		}
	}
	g.Get("/x", h)
	app.Get("/u-cond-sibling", h)
}

func heldList(app *fiber.App, list []fiber.Handler) {
	for _, m := range list {
		app.Get("/u-held", m, h)
	}
	app.Get("/u-held-sibling", h)
}

func index(app *fiber.App) {
	list := []fiber.Handler{auth.Bearer()}
	ix := list[0]
	app.Get("/u-index", ix, h)
	app.Get("/u-index-sibling", h)
}

func cycle(app *fiber.App) {
	a, b := auth.Log(), auth.Log()
	for i := 0; i < 2; i++ {
		a = b
		b = a
	}
	app.Get("/u-cycle", a, h)
	app.Get("/u-cycle-sibling", h)
}

// --- used as they are: unchanged ----------------------------------------------

type deps struct{ mw fiber.Handler }

var pkgMW = auth.Bearer()

func direct(app *fiber.App) {
	d := deps{mw: auth.Bearer()}
	app.Get("/field-direct", d.mw, h)
	dm := d.mw
	app.Get("/field-copy", dm, h)
	app.Get("/pkgvar", pkgMW, h)
	pk := pkgMW
	app.Get("/pkgvar-copy", pk, h)
	app.Get("/direct-sibling", h)
}

func main() {
	app := fiber.New()
	copies(app)
	openCopy(app)
	snapshot(app)
	swap(app)
	inLiteral(app)
	sameSecurity(app)
	groupArg(app)
	useCopy(app)
	routeCallback(app)
	paramCopy(app, auth.Bearer())
	rangePerRoute(app)
	useRange(app)
	useRangeOpen(app)
	branch(app)
	useConditional(app)
	heldList(app, nil)
	index(app)
	cycle(app)
	direct(app)
	_ = app.Listen(":8080")
}
