// Package main registers routes inside function literals on a group the literal
// captures from outside (#1061). The write that reaches the literal's call
// decides the group, not the one that reaches its declaration.
package main

import (
	"os"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func jwtAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		_, _ = jwt.Parse(c.GetHeader("Authorization"), func(t *jwt.Token) (interface{}, error) {
			return nil, nil
		})
		c.Next()
	}
}

func h(c *gin.Context) { c.String(200, "ok") }

var pkgGroup *gin.RouterGroup

func with(f func()) { f() }

// local: a literal called on the spot in a function that owns the group.
func local(r *gin.Engine) {
	g := r.Group("/loc")
	func() { g.GET("/x", h) }()
	g.GET("/direct", h)
}

// param: the group is a parameter of the function around the literal.
func param(g *gin.RouterGroup) {
	func() { g.GET("/x", h) }()
}

func main() {
	r := gin.New()
	on := os.Getenv("A") != ""

	// The router itself is no group: its routes keep their own path.
	func() { r.GET("/root", h) }()

	// On the spot, in main.
	g := r.Group("/main")
	func() { g.GET("/x", h) }()
	g.GET("/direct", h)

	local(r)
	param(r.Group("/par"))

	pkgGroup = r.Group("/pkg")
	func() { pkgGroup.GET("/x", h) }()

	// Stored first, called later.
	st := r.Group("/stored")
	add := func() { st.GET("/x", h) }
	add()

	// Reassigned after a stored literal is written and before it runs: the write
	// that reaches the call decides, and nothing says which that is. Not
	// documented, and not under /re1.
	re := r.Group("/re1")
	later := func() { re.GET("/stale", h) }
	re = r.Group("/re2")
	later()

	// The same for a literal that is deferred: it runs at the end.
	df := r.Group("/df1")
	defer func() { df.GET("/stale", h) }()
	df = r.Group("/df2")

	// The new value is another variable, not a call: still another group.
	cp := r.Group("/cp1")
	cp2 := r.Group("/cp2")
	defer func() { cp.GET("/copied", h) }()
	cp = cp2

	// A stored literal nothing calls registers nothing.
	dead := r.Group("/dead")
	_ = func() { dead.GET("/never", h) }

	// Reassigned under an if: either may reach the call.
	c := r.Group("/cond")
	if on {
		c = r.Group("/cond2")
	}
	func() { c.GET("/x", h) }()

	// Reassigned in a loop.
	lp := r.Group("/loop")
	for i := 0; i < 2; i++ {
		lp = lp.Group("/n")
		func() { lp.GET("/x", h) }()
	}

	// Handed to a function that runs it.
	w := r.Group("/with")
	with(func() { w.GET("/x", h) })

	// Nested literals.
	n := r.Group("/nest")
	func() {
		func() { n.GET("/x", h) }()
	}()

	// The captured group's guard comes along, and stays inside it.
	sec := r.Group("/sec")
	sec.Use(jwtAuth())
	func() { sec.GET("/guarded", h) }()
	sec.GET("/direct", h)
	open := r.Group("/open")
	func() { open.GET("/free", h) }()
}
