// Fixture for issue #914 on gin: the nil-body widening is decided from the
// body value's origin, not from the framework's writer call.
package main

import "github.com/gin-gonic/gin"

type Item struct {
	ID int64 `json:"id"`
}

func fetch() []Item { return []Item{{ID: 1}} }

func listNil(c *gin.Context) {
	var items []Item
	for _, it := range fetch() {
		items = append(items, it)
	}
	c.JSON(200, items)
}

func mapNil(c *gin.Context) {
	var m map[string]Item
	c.JSON(200, m)
}

func listMake(c *gin.Context) {
	items := make([]Item, 0)
	c.JSON(200, items)
}

func listFetched(c *gin.Context) {
	items := fetch()
	c.JSON(200, items)
}

// registerClosures holds two route closures that each declare their own
// value-less items: the record keys writes by name in the enclosing function,
// so the two variables cannot be told apart and neither body is widened.
func registerClosures(r *gin.Engine) {
	r.GET("/closure-fetched", func(c *gin.Context) {
		var items []Item
		items = fetch()
		c.JSON(200, items)
	})
	r.GET("/closure-nil", func(c *gin.Context) {
		var items []Item
		items = nil
		c.JSON(200, items)
	})
}

func main() {
	r := gin.Default()
	registerClosures(r)
	r.GET("/list-nil", listNil)
	r.GET("/map-nil", mapNil)
	r.GET("/list-make", listMake)
	r.GET("/list-fetched", listFetched)
	_ = r.Run()
}
