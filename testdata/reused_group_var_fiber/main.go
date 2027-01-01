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
	"log"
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

// The group is chosen under an if: made from the old one, twice over, and with
// no prefix of its own (#1071).
func chosen(r *fiber.App) {
	g := r.Group("/chosen")
	if cond() {
		g = g.Group("/admin")
	}
	g.Get("/x", h)
	if cond() {
		g = g.Group("/deep")
	}
	s := g.Group("/s")
	s.Get("/y", h)
}

func forward(rg fiber.Router) { register(rg) }

// A helper is handed a group chosen under an if, directly and through another
// helper. A route only one of the groups has stays with it, and a group the
// variable holds later is not one of them (#1071).
func passedChosen(r *fiber.App) {
	g := r.Group("/pick1")
	if cond() {
		g = r.Group("/pick2")
		g.Get("/only", h)
	}
	register(g)
	g = r.Group("/pick3")
	g.Get("/x", h)

	n := r.Group("/in")
	if cond() {
		n = n.Group("/sub")
	}
	register(n)

	f := r.Group("/fwd1")
	if cond() {
		f = r.Group("/fwd2")
	}
	forward(f)
}

// Every way to the call moves the group, so no run serves a route on the first
// one: an else, an else-if chain that ends in one, a switch with a default, and
// an arm that returns. A switch without a default may leave it as it was.
func everyArm(r *fiber.App) {
	g := r.Group("/every")
	if cond() {
		g = g.Group("/v2")
	} else {
		g = g.Group("/v1")
	}
	g.Get("/x", h)

	c := r.Group("/chain")
	if cond() {
		c = c.Group("/a")
	} else if cond() {
		c = c.Group("/b")
	} else {
		c = c.Group("/c")
	}
	register(c)

	s := r.Group("/switch")
	switch os.Getenv("Y") {
	case "a":
		s = s.Group("/a")
	default:
		s = s.Group("/b")
	}
	s.Get("/x", h)

	p := r.Group("/part")
	switch os.Getenv("Y") {
	case "a":
		p = p.Group("/a")
	case "b":
		p = p.Group("/b")
	}
	p.Get("/x", h)

	q := r.Group("/quit")
	if cond() {
		q = q.Group("/on")
	} else {
		return
	}
	q.Get("/x", h)
}

// A `break` ahead of an arm's last statement gets to the call before the arm can
// return or fall through, so the first group is served too. An arm that ends the
// program never gets there (#1071).
func leavesEarly(r *fiber.App) {
	g := r.Group("/brk")
	switch {
	case cond():
		if cond() {
			break
		}
		return
	default:
		g = r.Group("/brknew")
	}
	g.Get("/x", h)

	f := r.Group("/fall")
	switch {
	case cond():
		if cond() {
			break
		}
		fallthrough
	default:
		f = r.Group("/fallnew")
	}
	f.Get("/x", h)

	e := r.Group("/fatal")
	if cond() {
		e = e.Group("/on")
	} else {
		log.Fatal("no")
	}
	e.Get("/x", h)
}

// A `goto` over the conditional leaves the variable on its first group (#1071).
func jumpsOver(r *fiber.App) {
	g := r.Group("/jump")
	if cond() {
		goto routes
	}
	if cond() {
		g = r.Group("/jumpa")
	} else {
		g = r.Group("/jumpb")
	}
routes:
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
	chosen(r)
	passedChosen(r)
	everyArm(r)
	leavesEarly(r)
	jumpsOver(r)
	// The variable is reassigned in main itself, the entry function.
	g := r.Group("/m4a")
	g.Get("/x", h)
	g = r.Group("/m4b")
	g.Get("/y", h)
	_ = r.Listen(":8080")
}
