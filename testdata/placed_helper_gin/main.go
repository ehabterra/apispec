// A helper that puts the handlers it stored in front of the ones of its caller. A
// call without any leads into the helper, where no call says which handler it is.
package main

import "github.com/gin-gonic/gin"

type In struct {
	A string `json:"a"`
}
type Item struct {
	B string `json:"b"`
}
type router struct {
	e  *gin.Engine
	ms []gin.HandlerFunc
}

func auth(c *gin.Context) { c.Next() }

// create makes an item.
func create(c *gin.Context) {
	var in In
	if err := c.ShouldBindJSON(&in); err != nil {
		c.Status(400)
		return
	}
	c.JSON(200, Item{in.A})
}

// list lists.
func list(c *gin.Context) { c.JSON(200, []Item{}) }

func (r *router) fieldHeld(p string, ms ...gin.HandlerFunc) {
	hs := append(r.ms, ms...)
	r.e.POST(p, hs...)
}

func (r *router) deeper(p string, ms ...gin.HandlerFunc) { r.fieldHeld("/deep"+p, ms...) }

func main() {
	e := gin.New()
	r := &router{e: e, ms: []gin.HandlerFunc{auth}}
	r.fieldHeld("/held/alone")
	r.fieldHeld("/held/create", create)
	r.fieldHeld("/held/list", list)
	r.deeper("/alone")
	r.deeper("/create", create)
	hs := []gin.HandlerFunc{auth, list}
	r.deeper("/spread", hs...)
	for _, p := range []string{"/one", "/two"} {
		r.fieldHeld(p, create)
	}
	e.Run()
}
