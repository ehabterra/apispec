// Fixture for issue #636 on echo: a helper forwarding its group parameter to
// another registering helper binds each caller's routes under that caller's
// own group. The gin form is testdata/forwarded_param_binding.
package main

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

func h(c echo.Context) error { return c.NoContent(http.StatusOK) }

func IdReg(g *echo.Group, p string)        { g.GET(p, h) }
func WrapReg(parent *echo.Group, p string) { IdReg(parent, p) }
func OuterReg(top *echo.Group, p string)   { WrapReg(top, p) }

func LocalFwd(p *echo.Group) *echo.Group { return p.Group("/lf") }
func OuterP(p *echo.Group) *echo.Group   { return LocalFwd(p) }

func main() {
	e := echo.New()

	a := e.Group("/ra")
	WrapReg(a, "/one")
	b := e.Group("/rb")
	WrapReg(b, "/two")
	WrapReg(e.Group("/rc"), "/three")
	WrapReg(a, "/again")

	oa := e.Group("/oa")
	OuterReg(oa, "/four")
	ob := e.Group("/ob")
	OuterReg(ob, "/five")

	pub := OuterP(e.Group("/opub"))
	pub.GET("/pub", h)
	adm := OuterP(e.Group("/oadm"))
	adm.GET("/adm", h)

	e.Logger.Fatal(e.Start(":8080"))
}
