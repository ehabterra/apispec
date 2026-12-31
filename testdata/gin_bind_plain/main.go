// Package main reads plain text bodies. binding.Plain copies the body as it is,
// so a []byte is text here, and not base64 as in JSON.
package main

import (
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

func main() {
	r := gin.Default()
	r.POST("/bytes", func(c *gin.Context) { var in []byte; _ = c.ShouldBindPlain(&in) })
	r.POST("/bytes-with", func(c *gin.Context) { var in []byte; _ = c.ShouldBindWith(&in, binding.Plain) })
	r.POST("/string", func(c *gin.Context) { var in string; _ = c.ShouldBindWith(&in, binding.Plain) })
	_ = r.Run()
}
