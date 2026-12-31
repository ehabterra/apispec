// Fixture for #1086: a call in a function literal reads parameters of the
// function that defines it. The nine shapes are right on v0.5.21 or become
// right here; regL (a path computed from a parameter outside the literal) and
// regLS (the same, with a literal whose own parameter shares the name) must
// never lose a route.
package main

import (
	"github.com/gofiber/fiber/v2"
)

type Item struct {
	N string `json:"n"`
}
type Other struct {
	O int `json:"o"`
}

func each(f func())          { f() }
func eachStr(f func(string)) { f("") }

func h(c *fiber.Ctx) error { return nil }

func reg1(r *fiber.App, path string, code int, v any) {
	each(func() { r.Get(path, func(c *fiber.Ctx) error { return c.Status(code).JSON(v) }) })
}
func reg2(r *fiber.App, path, name string) {
	each(func() { r.Get(path, func(c *fiber.Ctx) error { _ = c.Query(name); return c.JSON(Item{}) }) })
}

type S struct {
	r   *fiber.App
	pre string
}

func (s *S) reg3(path string, v any) {
	each(func() { s.r.Get(s.pre+path, func(c *fiber.Ctx) error { return c.Status(201).JSON(v) }) })
}
func regT[T any](r *fiber.App, path string, v T) {
	each(func() { r.Get(path, func(c *fiber.Ctx) error { return c.JSON(v) }) })
}
func regL(r *fiber.App, p string) { path := "/loc" + p; each(func() { r.Get(path, h) }) }
func regV(r *fiber.App, p string, v Other) {
	val := v
	each(func() { r.Get(p, func(c *fiber.Ctx) error { return c.JSON(val) }) })
}
func regG(r *fiber.App, pre, p string) { each(func() { g := r.Group(pre); g.Get(p, h) }) }
func regS(r *fiber.App, p string, code int) {
	each(func() { r.Get(p, func(c *fiber.Ctx) error { return c.SendStatus(code) }) })
}
func regH(r *fiber.App, p, hd string) {
	each(func() { r.Get(p, func(c *fiber.Ctx) error { _ = c.Get(hd); return c.JSON(Item{}) }) })
}
func regLS(r *fiber.App, p string) { path := "/shl" + p; eachStr(func(p string) { r.Get(path, h) }) }

func main() {
	r := fiber.New()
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
	_ = r.Listen(":1")
}
