// Generic structs that a request is bound to, and generic types that are not
// structs: the type parameter was documented as an unknown type T.
package main

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ehabterra/apispec/testdata/generic_bound_params/other"
)

type Filter[T any] struct {
	Paging[T]
	Value T   `form:"value"`
	In    []T `form:"in"`
}

type Paging[K any] struct {
	After K   `form:"after"`
	Limit int `form:"limit"`
}

type Key[T any] struct {
	ID T `uri:"id"`
}

type Order struct {
	Total float64 `json:"total"`
}

type Pair[A, B any] struct {
	First  A `json:"first"`
	Second B `json:"second"`
}

type List[T any] []Pair[string, T]

// Tagged does not use T in its elements, and package other has an Order too.
type Tagged[T any] []Order

type Report[T any] struct {
	Tagged Tagged[T]    `json:"tagged"`
	Rows   List[T]      `json:"rows"`
	At     map[string]T `json:"at"`
}

func main() {
	r := gin.New()
	r.GET("/search", func(c *gin.Context) {
		var f Filter[int]
		_ = c.ShouldBindQuery(&f)
		c.Status(http.StatusNoContent)
	})
	r.GET("/items/:id", func(c *gin.Context) {
		var k Key[int]
		_ = c.ShouldBindUri(&k)
		c.Status(http.StatusNoContent)
	})
	r.GET("/others", func(c *gin.Context) { c.JSON(http.StatusOK, other.Order{}) })
	r.GET("/orders", func(c *gin.Context) { c.JSON(http.StatusOK, Report[Order]{}) })
	r.GET("/times", func(c *gin.Context) { c.JSON(http.StatusOK, Report[time.Time]{}) })
	_ = r.Run(":8080")
}
