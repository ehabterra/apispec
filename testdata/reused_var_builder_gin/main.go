// Fixture for #1053 (regression): variables that nothing routes on but that are
// written more than once. A query builder rebuilt step by step reads its
// parameters from the request in every step; each must stay documented, through
// nested helpers too, and so must a string builder, a request replaced with
// WithContext, a context extended with WithValue, and a response built in steps.
package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type DB struct{}

func (d *DB) Model(v any) *DB              { return d }
func (d *DB) Where(q string, a ...any) *DB { return d }
func (d *DB) Order(q string) *DB           { return d }
func (d *DB) Find(v any) *DB               { return d }

type User struct {
	Name string `json:"name"`
}

type Page struct {
	Items []User `json:"items"`
	Total int    `json:"total"`
}

var db = &DB{}

func byActive(c *gin.Context, q *DB) *DB {
	if c.Query("active") != "" {
		q = q.Where("active = ?", c.Query("active"))
	}
	return q
}

func byName(c *gin.Context, q *DB) *DB {
	q = q.Where("name = ?", c.Query("name"))
	q = q.Order(c.Query("sort"))
	return q
}

func search(c *gin.Context) []User {
	var us []User
	q := db.Model(&User{})
	q = byActive(c, q)
	q = byName(c, q)
	q.Find(&us)
	return us
}

func listUsers(c *gin.Context) { c.JSON(http.StatusOK, search(c)) }

// One function, the builder reassigned inline.
func listInline(c *gin.Context) {
	var us []User
	q := db.Model(&User{})
	if c.Query("a") != "" {
		q = q.Where("a = ?", c.Query("a"))
	}
	q = q.Where("b = ?", c.Query("b"))
	q.Find(&us)
	c.JSON(http.StatusOK, us)
}

// The shape that lost its second parameter: one helper, the builder written in
// an if and again after it, the handler only forwarding the result.
func searchTwice(c *gin.Context) []User {
	var us []User
	q := db.Model(&User{})
	if c.Query("active") != "" {
		q = q.Where("active = ?", c.Query("active"))
	}
	q = q.Where("name = ?", c.Query("name"))
	q.Find(&us)
	return us
}

func listTwice(c *gin.Context) { c.JSON(http.StatusOK, searchTwice(c)) }

func listBuilder(c *gin.Context) {
	var sb strings.Builder
	sb.WriteString(c.Query("first"))
	sb = strings.Builder{}
	sb.WriteString(c.Query("second"))
	c.String(http.StatusOK, sb.String())
}

func listContext(c *gin.Context) {
	ctx := c.Request.Context()
	ctx = context.WithValue(ctx, "trace", c.Query("trace"))
	ctx = context.WithValue(ctx, "tenant", c.Query("tenant"))
	_ = ctx
	c.Status(http.StatusNoContent)
}

func listRequest(c *gin.Context) {
	req := c.Request
	req = req.WithContext(context.Background())
	req = req.WithContext(context.WithValue(req.Context(), "k", c.Query("k")))
	_ = req
	c.Status(http.StatusNoContent)
}

func listPage(c *gin.Context) {
	var page Page
	page.Items = []User{{Name: c.Query("who")}}
	page.Total = len(page.Items)
	c.JSON(http.StatusOK, page)
}

func main() {
	r := gin.New()
	r.GET("/users", listUsers)
	r.GET("/inline", listInline)
	r.GET("/twice", listTwice)
	r.GET("/builder", listBuilder)
	r.GET("/context", listContext)
	r.GET("/request", listRequest)
	r.GET("/page", listPage)
	_ = r.Run()
}
