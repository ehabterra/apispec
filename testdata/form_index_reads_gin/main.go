package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func values(c *gin.Context, k string) []string {
	return c.Request.Form[k]
}

func search(c *gin.Context) {
	_ = values(c, "helper")
	_ = c.Request.Form["form"]
	_ = c.Request.URL.Query()["query"]
	_ = c.Request.PostForm["posted"]
	_ = c.Request.FormValue("accessor")
	c.Status(http.StatusNoContent)
}

func submit(c *gin.Context) {
	_ = c.Request.PostForm["posted"]
	c.Status(http.StatusNoContent)
}

func main() {
	r := gin.New()
	r.GET("/search", search)
	r.POST("/submit", submit)
	_ = r.Run(":8080")
}
