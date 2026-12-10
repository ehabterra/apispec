// Fixture: the fiber form of mount_param_field (issue #631). A helper mounts a
// FIELD of a parameter — a service struct holding its own *fiber.App — so the
// prefix has to be linked from the helper's Mount back to the caller's
// argument, as for chi.
//
//	/fv/a      MountField, inline call argument
//	/fv/b      MountField, variable argument
//	/s1/c      MountFieldAt, path and field from parameters, first caller
//	/s2/d      second caller, a different service — neither borrows the other's
//	/le/e      main mounts a field of its own local (issue #716)
package main

import "github.com/gofiber/fiber/v2"

type Item struct {
	ID int `json:"id"`
}

// Service owns a fiber sub-app.
type Service struct {
	App *fiber.App
}

func getItem(c *fiber.Ctx) error { return c.JSON(Item{}) }

func ServiceA() *Service { s := &Service{App: fiber.New()}; s.App.Get("/a", getItem); return s }
func ServiceB() *Service { s := &Service{App: fiber.New()}; s.App.Get("/b", getItem); return s }
func ServiceC() *Service { s := &Service{App: fiber.New()}; s.App.Get("/c", getItem); return s }
func ServiceD() *Service { s := &Service{App: fiber.New()}; s.App.Get("/d", getItem); return s }
func ServiceE() *Service { s := &Service{App: fiber.New()}; s.App.Get("/e", getItem); return s }

func MountField(app *fiber.App, s *Service) { app.Mount("/fv", s.App) }

func MountFieldAt(app *fiber.App, p string, s *Service) { app.Mount(p, s.App) }

func main() {
	app := fiber.New()

	MountField(app, ServiceA())
	b := ServiceB()
	MountField(app, b)

	MountFieldAt(app, "/s1", ServiceC())
	MountFieldAt(app, "/s2", ServiceD())

	le := ServiceE()
	app.Mount("/le", le.App)

	_ = app.Listen(":8080")
}
