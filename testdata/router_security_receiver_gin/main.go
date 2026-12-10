// Package main pins router-scope middleware (`Use`) to the gin router it is
// called on, for groups and engines passed into one registering function.
package main

import (
	"os"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// auth validates a JWT, so the bearerAuth preset maps it to a scheme.
func auth() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = jwt.Parse(c.GetHeader("Authorization"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		c.Next()
	}
}

func h(c *gin.Context) { c.Status(204) }

// Groups carries two groups in fields: a composite-literal field has no
// producer, so its registrations stay flat under the helper that makes them.
type Groups struct {
	Public *gin.RouterGroup
	Admin  *gin.RouterGroup
}

// Shape A: Use straight on the admin group.
func registerA(pub, admin *gin.RouterGroup) {
	admin.Use(auth())
	pub.GET("/a/pub", h)
	admin.GET("/a/adm", h)
}

// Shape B: Use through a local alias of the admin group.
func registerB(pub, admin *gin.RouterGroup) {
	local := admin
	local.Use(auth())
	pub.GET("/b/pub", h)
	admin.GET("/b/adm", h)
}

// Shape C: as A, with the groups held in struct fields at the caller.
func registerC(pub, admin *gin.RouterGroup) {
	admin.Use(auth())
	pub.GET("/c/pub", h)
	admin.GET("/c/adm", h)
}

// Shape D: as B, with the groups held in struct fields at the caller.
func registerD(pub, admin *gin.RouterGroup) {
	local := admin
	local.Use(auth())
	pub.GET("/d/pub", h)
	admin.GET("/d/adm", h)
}

// Shape F: a group derived from the Use receiver keeps its middleware; the
// unrelated sibling group does not get it.
func registerF(pub, admin *gin.RouterGroup) {
	admin.Use(auth())
	v1 := admin.Group("/v1")
	v1.GET("/f/sub", h)
	pub.GET("/f/pub", h)
}

// Shape H: two engines passed in, each served on its own.
func registerH(pub, admin *gin.Engine) {
	local := admin
	local.Use(auth())
	pub.GET("/h/pub", h)
	admin.GET("/h/adm", h)
}

// Shape M: the parameter is reassigned to a group derived from it after the
// copy, so the copy still holds the group the caller passed: its route is
// neither under /new nor guarded by the derived group's Use.
func registerM(g *gin.RouterGroup) {
	local := g
	g = g.Group("/new")
	g.Use(auth())
	g.GET("/m/new", h)
	local.GET("/m/loc", h)
}

func shapes(r *gin.Engine) {
	pa, aa := r.Group("/pa"), r.Group("/aa")
	registerA(pa, aa)

	pb, ab := r.Group("/pb"), r.Group("/ab")
	registerB(pb, ab)

	gc := Groups{Public: r.Group("/pc"), Admin: r.Group("/ac")}
	registerC(gc.Public, gc.Admin)

	gd := Groups{Public: r.Group("/pd"), Admin: r.Group("/ad")}
	registerD(gd.Public, gd.Admin)

	pf, af := r.Group("/pf"), r.Group("/af")
	registerF(pf, af)

	registerM(r.Group("/am"))
}

// Shape E: two engines in one function, no groups, served separately.
func shapeE() {
	pub := gin.New()
	admin := gin.New()
	admin.Use(auth())
	pub.GET("/e/pub", h)
	admin.GET("/e/adm", h)
	go func() { _ = pub.Run(":8085") }()
	_ = admin.Run(":8086")
}

func shapeH() {
	pub, admin := gin.New(), gin.New()
	registerH(pub, admin)
	go func() { _ = pub.Run(":8087") }()
	_ = admin.Run(":8088")
}

// Engines holds two engines its producer registers on through a method.
type Engines struct {
	Site    *gin.Engine
	Console *gin.Engine
}

// Shape I: the method reaches the fields through a copy of its receiver; the
// console engine's Use guards console's route only.
func (p *Engines) setup() {
	x := p
	x.Console.Use(auth())
	x.Site.GET("/i/pub", h)
	x.Console.GET("/i/adm", h)
}

func shapeI() {
	p := &Engines{Site: gin.New(), Console: gin.New()}
	p.setup()
	go func() { _ = p.Site.Run(":8089") }()
	_ = p.Console.Run(":8090")
}

// Pair holds two engines too, but its field names are the ones Groups sets
// from r.Group(...) above.
type Pair struct {
	Public *gin.Engine
	Admin  *gin.Engine
}

// Shape R: as I. Writes to a field are found by the field's name, whatever
// type they write, and Groups' Public and Admin are set from a method call,
// which may hand back a router held elsewhere — so these fields stay
// undecided and the Use reaches both routes.
func (p *Pair) setup() {
	p.Admin.Use(auth())
	p.Public.GET("/r/pub", h)
	p.Admin.GET("/r/adm", h)
}

func shapeR() {
	p := &Pair{Public: gin.New(), Admin: gin.New()}
	p.setup()
	go func() { _ = p.Public.Run(":8092") }()
	_ = p.Admin.Run(":8093")
}

// Shared's fields are both set to one engine.
type Shared struct {
	Left  *gin.Engine
	Right *gin.Engine
}

// Shape P: both fields hold the same engine, so the Use guards both routes.
func (s *Shared) setup() {
	s.Right.Use(auth())
	s.Left.GET("/p/pub", h)
	s.Right.GET("/p/adm", h)
}

func shapeP() {
	e := gin.New()
	s := &Shared{Left: e, Right: e}
	s.setup()
	_ = e.Run(":8091")
}

func main() {
	if os.Getenv("E") != "" {
		shapeE()
	}
	if os.Getenv("H") != "" {
		shapeH()
	}
	if os.Getenv("I") != "" {
		shapeI()
	}
	if os.Getenv("P") != "" {
		shapeP()
	}
	if os.Getenv("R") != "" {
		shapeR()
	}
	r := gin.New()
	shapes(r)
	_ = r.Run(":8080")
}
