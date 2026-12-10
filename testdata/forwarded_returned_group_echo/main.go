// Fixture for issue #680 on echo: a helper returning `parent.Group("/api")`,
// called with a parameter its caller was itself handed:
//
//	/pub/api/list     mountPub(pub): a variable forwarded
//	/adm/api/other    mountAdm(adm): the same helper, the other caller's group
//	/inl/api/il       mountIn(e.Group("/inl")): an inline group forwarded
//
// Issue #702, a forwarding function with several callers:
//
//	/ta/api/two       mountTwo(e.Group("/ta")) and mountTwo(e.Group("/tb")):
//	/tb/api/two         each invocation's route under its own caller's group
//	/va/api/vtwo      the same, called with variables
//	/vb/api/vtwo
//	/same/api/once    mountSame called twice with one group: one route
//
// A path parameter named like echo's Group parameter (prefix) is read from
// the enclosing function's own invocation, never from Group's binding (/api):
//
//	/na/api/nx        mountName called with ("/na", "/nx") and ("/nb", "/ny")
//	/nb/api/ny
//	/ka/api/kx        mountNameChain, the same chained on api(p)
//	/kb/api/ky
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

func mountTwo(p *echo.Group)  { g := api(p); g.GET("/two", h) }
func mountVar(p *echo.Group)  { g := api(p); g.GET("/vtwo", h) }
func mountSame(p *echo.Group) { g := api(p); g.GET("/once", h) }

func mountName(p *echo.Group, prefix string)      { g := api(p); g.GET(prefix, h) }
func mountNameChain(p *echo.Group, prefix string) { api(p).GET(prefix, h) }

func main() {
	e := echo.New()

	pub := e.Group("/pub")
	mountPub(pub)
	adm := e.Group("/adm")
	mountAdm(adm)

	mountIn(e.Group("/inl"))

	mountTwo(e.Group("/ta"))
	mountTwo(e.Group("/tb"))

	va := e.Group("/va")
	mountVar(va)
	vb := e.Group("/vb")
	mountVar(vb)

	same := e.Group("/same")
	mountSame(same)
	mountSame(same)

	mountName(e.Group("/na"), "/nx")
	mountName(e.Group("/nb"), "/ny")
	mountNameChain(e.Group("/ka"), "/kx")
	mountNameChain(e.Group("/kb"), "/ky")

	e.Logger.Fatal(e.Start(":8080"))
}
