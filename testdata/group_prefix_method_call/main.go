package main

import (
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ehabterra/apispec/testdata/group_prefix_method_call/api"
	"github.com/ehabterra/apispec/testdata/group_prefix_method_call/config"
	"github.com/ehabterra/apispec/testdata/group_prefix_method_call/handlers"
)

// APIv1 is assigned where the server starts and read where routes are
// registered: the group reaches its routes through a package-level variable.
var APIv1 *gin.RouterGroup

func registerRoutes() {
	handlers.GetAlbum(APIv1)
}

// mountAPI receives the prefix already built by its caller.
func mountAPI(r *gin.Engine, base string) {
	g := r.Group(base)
	g.GET("/h", helper)
}

// Local is the same-package shape of config.Config.BaseUri.
type Local struct{ u *url.URL }

func (l *Local) BaseUri(res string) string {
	if l.u == nil {
		return res
	}
	return strings.TrimRight(l.u.EscapedPath(), "/") + res
}

func list(c *gin.Context)   { c.JSON(200, []string{}) }
func static(c *gin.Context) { c.String(200, "ok") }
func local(c *gin.Context)  { c.String(200, "ok") }
func viaVar(c *gin.Context) { c.String(200, "ok") }
func pick(c *gin.Context)   { c.String(200, "ok") }
func pfx(c *gin.Context)    { c.String(200, "ok") }
func dyn(c *gin.Context)    { c.String(200, "ok") }
func helper(c *gin.Context) { c.String(200, "ok") }
func cat(c *gin.Context)    { c.String(200, "ok") }
func fixed(c *gin.Context)  { c.String(200, "ok") }
func paren(c *gin.Context)  { c.String(200, "ok") }
func old(c *gin.Context)    { c.String(200, "ok") }
func esc(c *gin.Context)    { c.String(200, "ok") }
func meth(c *gin.Context)   { c.String(200, "ok") }
func cp(c *gin.Context)     { c.String(200, "ok") }
func shd(c *gin.Context)    { c.String(200, "ok") }
func rng(c *gin.Context)    { c.String(200, "ok") }

func main() {
	r := gin.New()
	conf := config.New()

	// Cross-package method, argument a const from a third package.
	v1 := r.Group(conf.BaseUri(api.ApiUri))
	v1.GET("/l", list)

	// The same call with the result assigned to a variable first.
	staticBase := conf.BaseUri(api.StaticUri)
	st := r.Group(staticBase)
	st.GET("/s", static)

	// Same-package method, literal argument.
	lc := &Local{}
	lg := r.Group(lc.BaseUri("/local"))
	lg.GET("/x", local)

	// The call written straight into a route registration's path.
	r.GET(conf.BaseUri("/direct"), viaVar)

	// The call passed to a helper that groups on its parameter.
	mountAPI(r, conf.BaseUri("/helper"))

	// The call as one operand of a concatenation.
	r.GET(conf.BaseUri(api.ApiUri)+"/cat", cat)

	// Negative: two different returns, neither the parameter.
	pg := r.Group(conf.Pick("/ignored"))
	pg.GET("/p", pick)

	// Negative: a runtime value unrelated to the parameter.
	fg := r.Group(conf.Prefix("/ignored"))
	fg.GET("/f", pfx)

	// Negative: every return prepends a runtime value.
	dg := r.Group(conf.OnlyDyn("/only"))
	dg.GET("/d", dyn)

	// Negative: the prefix is a constant, a segment of the API.
	xg := r.Group(conf.Fixed("/fixed"))
	xg.GET("/c", fixed)

	// Negative: the same constant prefix, in parentheses.
	qg := r.Group(conf.Paren("/paren"))
	qg.GET("/q", paren)

	// Negative: the parameter's address escapes, so it may be rewritten.
	eg := r.Group(conf.Escaped("/escaped"))
	eg.GET("/e", esc)

	// Negative: a pointer method takes the parameter's address implicitly.
	mg := r.Group(conf.Method("/method"))
	mg.GET("/m", meth)

	// Negative: 47 converts to "/", not to "47".
	rg := r.Group(conf.Rune(47))
	rg.GET("/r", cp)

	// Negative: a local declared in one branch shadows the parameter.
	sg := r.Group(conf.Shadow("/shadow"))
	sg.GET("/sh", shd)

	// Negative: a range variable shadows the parameter.
	ng := r.Group(conf.Ranged("/ranged"))
	ng.GET("/rg", rng)

	// The call's argument is read where the call is made: sp is written again
	// after ob took its value, and the group is under the value ob holds.
	sp := "/old"
	ob := conf.BaseUri(sp)
	sp = "/new"
	_ = sp
	og := r.Group(ob)
	og.GET("/o", old)

	// Package-level group, registered on from another function and package.
	APIv1 = r.Group(conf.BaseUri(api.PkgUri))
	registerRoutes()

	r.Run()
}
