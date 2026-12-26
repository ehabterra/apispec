// Package main reads a different body in each arm of a verb switch in a gin
// handler registered with Any (issue #834).
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type CreateReq struct {
	N string `json:"n"`
}

type UpdateReq struct {
	M string `json:"m"`
}

func items(c *gin.Context) {
	switch c.Request.Method {
	case http.MethodPost:
		var q CreateReq
		_ = c.ShouldBindJSON(&q)
		c.Status(http.StatusCreated)
	case http.MethodPut:
		var q UpdateReq
		_ = c.ShouldBindJSON(&q)
		c.Status(http.StatusOK)
	}
}

// ahead binds before it looks at the verb.
func ahead(c *gin.Context) {
	var q CreateReq
	_ = c.ShouldBindJSON(&q)
	switch c.Request.Method {
	case http.MethodPost:
		c.Status(http.StatusCreated)
	case http.MethodPut:
		c.Status(http.StatusOK)
	}
}

func main() {
	r := gin.Default()
	r.Any("/items", items)
	r.Any("/ahead", ahead)
	r.PUT("/explicit", items)
	r.POST("/explicit", items)
	_ = r.Run()
}
