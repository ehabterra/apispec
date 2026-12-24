// Routes registered by the methods of a generic type (issue #869). plain does
// the same without a type parameter, and both document the same operations.
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type In struct {
	Name string `json:"name"`
}

type Item struct {
	ID int `json:"id"`
}

func create(c *gin.Context) {
	var in In
	if err := c.ShouldBindJSON(&in); err != nil {
		c.Status(http.StatusBadRequest)
		return
	}
	c.JSON(http.StatusOK, Item{})
}

func show(c *gin.Context) { c.JSON(http.StatusOK, Item{}) }

// generic is a module of routes over a stored type.
type generic[T any] struct {
	e     *gin.Engine
	store []T
}

func (m *generic[T]) one(p string, h gin.HandlerFunc) { m.e.POST(p, h) }
func (m *generic[T]) own()                            { m.e.POST("/generic/own", create) }

// nested registers through another method.
func (m *generic[T]) nested() { m.one("/generic/nested", create) }

// other names its type parameter differently.
func (m *generic[S]) other() { m.e.GET("/generic/other", show) }

func (m generic[T]) byValue(r gin.IRoutes) { m.e.GET("/generic/by-value", show) }

// methods registers the type's own handlers.
func (m *generic[T]) methods() {
	m.e.GET("/generic/method-value", m.show)
	m.e.GET("/generic/factory", m.build())
	m.e.PUT("/generic/literal", func(c *gin.Context) { m.reply(c) })
}

// show returns the stored item.
func (m *generic[T]) show(c *gin.Context) { m.reply(c) }

func (m *generic[T]) build() gin.HandlerFunc {
	return func(c *gin.Context) { m.reply(c) }
}

func (m *generic[T]) reply(c *gin.Context) { c.JSON(http.StatusAccepted, Item{}) }

// plain is generic without the type parameter.
type plain struct {
	e     *gin.Engine
	store []int
}

func (m *plain) one(p string, h gin.HandlerFunc) { m.e.POST(p, h) }
func (m *plain) own()                            { m.e.POST("/plain/own", create) }

// nested registers through another method.
func (m *plain) nested() { m.one("/plain/nested", create) }

// other names its type parameter differently.
func (m *plain) other() { m.e.GET("/plain/other", show) }

func (m plain) byValue(r gin.IRoutes) { m.e.GET("/plain/by-value", show) }

// methods registers the type's own handlers.
func (m *plain) methods() {
	m.e.GET("/plain/method-value", m.show)
	m.e.GET("/plain/factory", m.build())
	m.e.PUT("/plain/literal", func(c *gin.Context) { m.reply(c) })
}

// show returns the stored item.
func (m *plain) show(c *gin.Context) { m.reply(c) }

func (m *plain) build() gin.HandlerFunc {
	return func(c *gin.Context) { m.reply(c) }
}

func (m *plain) reply(c *gin.Context) { c.JSON(http.StatusAccepted, Item{}) }

// pair has two type parameters.
type pair[K comparable, V any] struct {
	e *gin.Engine
	m map[K]V
}

func (p *pair[K, V]) register() { p.e.DELETE("/pair", show) }

func newGeneric[T any](e *gin.Engine) *generic[T] { return &generic[T]{e: e} }

func main() {
	e := gin.New()

	g := &generic[int]{e: e}
	g.one("/generic/one", create)
	g.own()
	g.nested()
	g.other()
	g.byValue(e)
	g.methods()

	p := &plain{e: e}
	p.one("/plain/one", create)
	p.own()
	p.nested()
	p.other()
	p.byValue(e)
	p.methods()

	// Another instantiation, made by a constructor.
	made := newGeneric[In](e)
	made.one("/made/one", create)

	(&pair[string, []Item]{e: e}).register()
	_ = e.Run()
}
