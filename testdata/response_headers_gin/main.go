// Package main sets response headers from gin handlers (issue #363), through
// gin's own c.Header and through the writer's header map; see
// testdata/response_headers for the shapes.
package main

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Error struct {
	Message string `json:"message"`
}

func list(c *gin.Context) {
	items := []Item{{ID: 1, Name: "a"}}
	c.Header("X-Total-Count", strconv.Itoa(len(items)))
	c.Writer.Header().Set("Link", "</items?page=2>; rel=\"next\"")
	c.JSON(http.StatusOK, items)
}

func create(c *gin.Context) {
	c.Header("X-Request-Id", "req-1")
	var in Item
	if err := c.ShouldBindJSON(&in); err != nil {
		c.JSON(http.StatusBadRequest, Error{Message: err.Error()})
		return
	}
	if in.Name == "" {
		c.Header("Retry-After", "30")
		c.Status(http.StatusTooManyRequests)
		return
	}
	c.Header(c.Request.Method+"-Echo", "1")
	c.Header("Location", "/items/1")
	c.JSON(http.StatusCreated, in)
}

func main() {
	r := gin.New()
	r.GET("/items", list)
	r.POST("/items", create)
	_ = r.Run(":8080")
}
