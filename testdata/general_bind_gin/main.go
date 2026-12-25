// Package main binds with gin's general binders, whose source depends on the
// verb: the query string on a GET or HEAD, the body otherwise (issue #1120).
package main

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Q struct {
	Page int `form:"page" json:"page"`
}

// OnlyQuery is bound on a GET alone, so it names no component.
type OnlyQuery struct {
	Term string `form:"term"`
}

type Payload struct {
	Name string `json:"name"`
}

func list(c *gin.Context) {
	var q OnlyQuery
	if err := c.ShouldBind(&q); err != nil {
		return
	}
	c.JSON(200, q.Term)
}

func mustList(c *gin.Context) {
	var q Q
	if err := c.Bind(&q); err != nil {
		return
	}
	c.JSON(200, q.Page)
}

// shared is registered for several verbs.
func shared(c *gin.Context) {
	var q Q
	if err := c.ShouldBind(&q); err != nil {
		return
	}
	c.JSON(200, q.Page)
}

// jsonBody names its format, so it reads the body whatever the verb.
func jsonBody(c *gin.Context) {
	var p Payload
	if err := c.ShouldBindJSON(&p); err != nil {
		return
	}
	c.JSON(200, p.Name)
}

// queryThenBody decodes the body itself, then binds the query.
func queryThenBody(c *gin.Context) {
	var p Payload
	if err := json.NewDecoder(c.Request.Body).Decode(&p); err != nil {
		return
	}
	var q Q
	if err := c.ShouldBind(&q); err != nil {
		return
	}
	c.JSON(200, p.Name)
}

// dispatch serves two verbs from one registration that names neither.
func dispatch(c *gin.Context) {
	var q Q
	switch c.Request.Method {
	case http.MethodGet:
		if err := c.ShouldBind(&q); err != nil {
			return
		}
		c.JSON(200, q.Page)
	case http.MethodPost:
		if err := c.ShouldBind(&q); err != nil {
			return
		}
		c.JSON(201, q.Page)
	}
}

func bind(c *gin.Context, v any) error {
	return c.ShouldBind(v)
}

func wrapped(c *gin.Context) {
	var q Q
	if err := bind(c, &q); err != nil {
		return
	}
	c.JSON(200, q.Page)
}

func main() {
	r := gin.Default()
	r.GET("/list", list)
	r.GET("/must", mustList)
	r.GET("/shared", shared)
	r.HEAD("/shared", shared)
	r.POST("/shared", shared)
	r.Match([]string{"GET", "POST"}, "/match", shared)
	r.Match([]string{"GET", "POST"}, "/mixed", queryThenBody)
	r.GET("/json", jsonBody)
	r.GET("/both", queryThenBody)
	r.Any("/dispatch", dispatch)
	r.GET("/wrapped", wrapped)
	r.POST("/wrapped", wrapped)
	_ = r.Run()
}
