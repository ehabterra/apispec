// Fixture for issue #680 on echo: a helper returning `parent.Group("/api")`,
// called with a parameter its caller was itself handed:
//
//	/pub/api/list     mountPub(pub): a variable forwarded
//	/adm/api/other    mountAdm(adm): the same helper, the other caller's group
//	/inl/api/il       mountIn(e.Group("/inl")): an inline group forwarded
package main

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

func h(c echo.Context) error { return c.JSON(http.StatusOK, map[string]bool{"ok": true}) }

func RegA(g *echo.Group) { g.GET("/list", h) }
func RegB(g *echo.Group) { g.GET("/other", h) }

func api(parent *echo.Group) *echo.Group { return parent.Group("/api") }

func mountPub(pub *echo.Group) { g := api(pub); RegA(g) }
func mountAdm(adm *echo.Group) { g := api(adm); RegB(g) }
func mountIn(in *echo.Group)   { g := api(in); g.GET("/il", h) }

func main() {
	e := echo.New()

	pub := e.Group("/pub")
	mountPub(pub)
	adm := e.Group("/adm")
	mountAdm(adm)

	mountIn(e.Group("/inl"))

	e.Logger.Fatal(e.Start(":8080"))
}
