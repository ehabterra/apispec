// Fixture: the fiber form of a router a helper builds and returns, with the
// caller registering on it (issues #633, #639):
//
//	/sub/x            Sub mounts the app it returns on its parent
//	/inl/y            Inline does the same, registered on the call inline
//	/tw/t1, /tw/t2    Twice is called twice on one app with one prefix: each
//	                  call's route under its own invocation's Mount
//	/grp/gx           Grp returns a group of its parameter
//	/grp/gy           ... registered on inline
//	/base/own         SubBase mounts an app a factory with a body built ...
//	/base/xb          ... and the caller's route on it carries the prefix too
//	/notmounted       Other mounts a different app than the one it returns
package main

import "github.com/gofiber/fiber/v2"

func h(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) }

func Sub(parent *fiber.App) *fiber.App {
	s := fiber.New()
	parent.Mount("/sub", s)
	return s
}

func Inline(parent *fiber.App) *fiber.App {
	s := fiber.New()
	parent.Mount("/inl", s)
	return s
}

func Twice(parent *fiber.App) *fiber.App {
	s := fiber.New()
	parent.Mount("/tw", s)
	return s
}

func Grp(parent *fiber.App) fiber.Router {
	g := parent.Group("/grp")
	return g
}

func base() *fiber.App {
	b := fiber.New()
	b.Get("/own", h)
	return b
}

func SubBase(parent *fiber.App) *fiber.App {
	s := base()
	parent.Mount("/base", s)
	return s
}

func Other(parent *fiber.App) *fiber.App {
	s := fiber.New()
	o := fiber.New()
	parent.Mount("/other", o)
	return s
}

func main() {
	app := fiber.New()

	s := Sub(app)
	s.Get("/x", h)

	Inline(app).Get("/y", h)

	t1 := Twice(app)
	t1.Get("/t1", h)
	t2 := Twice(app)
	t2.Get("/t2", h)

	g := Grp(app)
	g.Get("/gx", h)
	Grp(app).Get("/gy", h)

	sb := SubBase(app)
	sb.Get("/xb", h)

	o := Other(app)
	o.Get("/notmounted", h)

	_ = app.Listen(":8080")
}
