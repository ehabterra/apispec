// Package main reuses one variable for more than one route group (#1053): a
// route registered on the variable is documented under the group the variable
// held at the registration, not the one it holds last. Cases, each with its own
// prefix: a plain reuse (/plain1, /plain2), a reuse carried round a loop (the
// registration in the body sees each group in turn: documented under both), a
// reuse in one branch only (both), a nested group made from a reused variable,
// the group kept in a field, a := that shadows it in an inner block, a group
// made from the variable's own (/ext/admin), a condition that changes no path,
// and a helper handed the variable twice.
package main

import (
	"os"

	"github.com/gofiber/fiber/v2"
)

func cond() bool { return os.Getenv("X") != "" }

func h(c *fiber.Ctx) error { return c.SendString("ok") }

type app struct{ g fiber.Router }

func plain(r *fiber.App) {
	g := r.Group("/plain1")
	g.Get("/x", h)
	g = r.Group("/plain2")
	g.Get("/y", h)
}

func loop(r *fiber.App) {
	g := r.Group("/loop1")
	for i := 0; i < 2; i++ {
		g.Get("/in", h)
		g = r.Group("/loop2")
	}
	g.Get("/out", h)
}

func branch(r *fiber.App) {
	g := r.Group("/branch1")
	if cond() {
		g = r.Group("/branch2")
	}
	g.Get("/x", h)
}

func nested(r *fiber.App) {
	g := r.Group("/nested1")
	s := g.Group("/s")
	s.Get("/x", h)
	g = r.Group("/nested2")
	t := g.Group("/t")
	t.Get("/y", h)
}

func field(r *fiber.App) {
	a := &app{}
	a.g = r.Group("/field1")
	a.g.Get("/x", h)
	a.g = r.Group("/field2")
	a.g.Get("/y", h)
}

func shadow(r *fiber.App) {
	g := r.Group("/shadow1")
	g.Get("/x", h)
	{
		g := r.Group("/shadow2")
		g.Get("/y", h)
	}
	g.Get("/z", h)
}

// The new group is made from the one the variable holds.
func extend(r *fiber.App) {
	g := r.Group("/ext")
	g.Get("/x", h)
	g = g.Group("/admin")
	g.Get("/y", h)
}

// Both groups answer at one prefix, so what the condition picks changes no path.
func same(r *fiber.App) {
	g := r.Group("/same")
	if cond() {
		g = r.Group("/same")
	}
	g.Get("/x", h)
	s := g.Group("/s")
	s.Get("/y", h)
}

// The router itself is one of two.
func either() {
	var r *fiber.App
	if cond() {
		r = fiber.New()
	} else {
		r = fiber.New()
	}
	r.Get("/either/x", h)
}

func register(rg fiber.Router) { rg.Get("/r", h) }

// A helper is handed the group the variable holds at each call.
func passed(r *fiber.App) {
	g := r.Group("/passed1")
	register(g)
	g = r.Group("/passed2")
	register(g)
	g = r.Group("/passed3")
	g.Get("/x", h)
}

func main() {
	r := fiber.New()
	plain(r)
	loop(r)
	branch(r)
	nested(r)
	field(r)
	shadow(r)
	extend(r)
	same(r)
	either()
	passed(r)
	// The variable is reassigned in main itself, the entry function.
	g := r.Group("/m4a")
	g.Get("/x", h)
	g = r.Group("/m4b")
	g.Get("/y", h)
	_ = r.Listen(":8080")
}
