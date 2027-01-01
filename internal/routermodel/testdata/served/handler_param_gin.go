package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context) { c.Status(204) }

func sub() *gin.Engine { r := gin.New(); r.GET("/users", h); return r }

func mountH(r *gin.Engine, p string, s http.Handler) {
	r.Any(p+"/*any", gin.WrapH(http.StripPrefix(p, s)))
}

func mountE(r *gin.Engine, p string, s *gin.Engine) {
	r.Any(p+"/*any", gin.WrapH(http.StripPrefix(p, s)))
}

func main() {
	r := gin.New()
	mountH(r, "/h", sub())
	mountE(r, "/e", sub())
	http.ListenAndServe(":0", r)
}
