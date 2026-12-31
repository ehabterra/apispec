package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

func ok(c *gin.Context) { c.Status(204) }
func bearer(c *gin.Context) {
	h := c.GetHeader("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "no"})
		return
	}
	c.Set("tok", h[7:])
	c.Next()
}
func cookie() gin.HandlerFunc {
	return func(c *gin.Context) {
		v, err := c.Cookie("sid")
		if err != nil || v == "" {
			c.AbortWithStatus(401)
			return
		}
		c.Next()
	}
}
func basic(c *gin.Context) {
	u, p, has := c.Request.BasicAuth()
	if !has || u != "a" || p != "b" {
		c.Header("WWW-Authenticate", "Basic")
		c.AbortWithStatus(http.StatusUnauthorized)
		return
	}
}
func query(c *gin.Context) {
	if c.Query("key") != "good" {
		c.JSON(401, gin.H{"error": "no"})
		c.Abort()
		return
	}
	c.Next()
}
func dflt(c *gin.Context) {
	if c.DefaultQuery("key", "good") != "good" {
		c.AbortWithStatus(401)
		return
	}
	c.Next()
}
func ctxUser(c *gin.Context) {
	if _, has := c.Get("user"); !has && c.Param("x") == "y" {
		c.AbortWithStatus(401)
		return
	}
	c.Next()
}
func ownHeader(c *gin.Context) {
	c.Header("X-Key", "guest")
	if c.Writer.Header().Get("X-Key") == "" {
		c.AbortWithStatus(401)
		return
	}
	c.Next()
}

func main() {
	r := gin.New()
	r.GET("/yes/bearer", bearer, ok)
	r.Group("/yes", cookie()).GET("/cookie", ok)
	g := r.Group("/yes")
	g.Use(basic)
	g.GET("/basic", ok)
	r.GET("/yes/query", query, ok)
	r.GET("/no/default", dflt, ok)
	r.GET("/no/ctx", ctxUser, ok)
	r.GET("/no/ownHeader", ownHeader, ok)
	if len(os.Args) > 1 {
		for _, rt := range r.Routes() {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", rt.Path, nil))
			fmt.Println(rt.Path, w.Code)
		}
		return
	}
	_ = r.Run()
}
