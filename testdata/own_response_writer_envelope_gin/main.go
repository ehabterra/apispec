package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Item struct{ ID int }
type Env struct {
	Data any
	Msg  string
}

// Ctx is the project's own context.
type Ctx struct{ *gin.Context }

func (c *Ctx) JSON(code int, v any)                { c.Context.JSON(code, Env{Data: v}) }
func (c *Ctx) IndentedJSON(code int, v any)        { c.Context.IndentedJSON(code, v) }
func (c *Ctx) String(code int, f string, v ...any) { c.Context.String(code, f, v...) }
func (c *Ctx) AbortWithStatusJSON(code int, msg any) {
	c.Context.AbortWithStatusJSON(code, gin.H{"error": msg})
}

type R struct{ g *gin.Context }

func (r R) JSON(code int, v any) { r.g.JSON(code, Env{Data: v}) }
func (r R) XML(code int, v any)  { r.g.JSON(code, v) }

type Resp interface{ JSON(code int, v any) }

func env(c *gin.Context)    { (&Ctx{c}).JSON(201, Item{}) }
func plain(c *gin.Context)  { (&Ctx{c}).IndentedJSON(201, Item{}) }
func str(c *gin.Context)    { (&Ctx{c}).String(202, "hi") }
func abort(c *gin.Context)  { (&Ctx{c}).AbortWithStatusJSON(400, "bad") }
func envR(c *gin.Context)   { R{c}.JSON(201, Item{}) }
func xml(c *gin.Context)    { R{c}.XML(201, Item{}) }
func iface(c *gin.Context)  { var r Resp = R{c}; r.JSON(201, Item{}) }
func direct(c *gin.Context) { c.JSON(201, Item{}) }

func main() {
	r := gin.New()
	r.GET("/env", env)
	r.GET("/plain", plain)
	r.GET("/str", str)
	r.GET("/abort", abort)
	r.GET("/envr", envR)
	r.GET("/xml", xml)
	r.GET("/iface", iface)
	r.GET("/direct", direct)
	http.ListenAndServe(":1", r)
}
