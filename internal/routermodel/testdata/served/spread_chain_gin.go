package main

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

type T struct{ A string }

func mw(c *gin.Context)     {}
func auth(c *gin.Context)   {}
func create(c *gin.Context) { c.JSON(201, T{}) }
func list(c *gin.Context)   { c.JSON(200, []T{}) }
func last(c *gin.Context)   { c.JSON(202, T{}) }

type R struct {
	e  *gin.Engine
	ms []gin.HandlerFunc
}

func (r *R) post(p string, ms ...gin.HandlerFunc) {
	hs := append(r.ms, ms...)
	r.e.POST(p, hs...)
}

func (r *R) copied(p string, ms ...gin.HandlerFunc) {
	hs := make([]gin.HandlerFunc, 0, 8)
	hs = append(hs, r.ms...)
	hs = append(hs, ms...)
	r.e.PUT(p, hs...)
}

func direct(e *gin.Engine, p string, ms ...gin.HandlerFunc) { e.GET(p, ms...) }

func withLast(e *gin.Engine, p string, ms ...gin.HandlerFunc) {
	e.DELETE(p, append(ms, last)...)
}

func slice(e *gin.Engine, p string, hs []gin.HandlerFunc) { e.PATCH(p, hs...) }

func main() {
	e := gin.New()
	r := &R{e: e, ms: []gin.HandlerFunc{mw, last}}
	r.post("/alone")
	r.post("/create", create)
	r.post("/two", auth, create)
	r.post("/alone2")
	r.copied("/calone")
	r.copied("/ccreate", create)
	direct(e, "/list", list)
	direct(e, "/alist", auth, list)
	withLast(e, "/l1")
	withLast(e, "/l2", auth)
	slice(e, "/s1", []gin.HandlerFunc{auth, create})
	hs := []gin.HandlerFunc{auth}
	hs = append(hs, list)
	slice(e, "/s2", hs)
	e.GET("/plain", auth, list)
	if os.Getenv("P") != "" {
		for _, x := range e.Routes() {
			println("RT", x.Method, x.Path)
		}
		return
	}
	http.ListenAndServe(":0", e)
}
