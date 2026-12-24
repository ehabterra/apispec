// gin's Any, written directly, in a function and in a method (issue #873).
package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Item struct {
	ID int `json:"id"`
}

func item(c *gin.Context)       { c.JSON(http.StatusOK, Item{}) }
func createItem(c *gin.Context) { c.JSON(http.StatusOK, Item{}) }
func deleteItem(c *gin.Context) { c.Status(http.StatusNoContent) }

type server struct{ e *gin.Engine }

func (s *server) every(p string, h gin.HandlerFunc) { s.e.Any(p, h) }

func every(e *gin.Engine, p string, h gin.HandlerFunc) { e.Any(p, h) }

func main() {
	e := gin.New()
	s := &server{e}

	e.Any("/direct/item", item)
	e.Any("/direct/create", createItem)
	e.Any("/direct/delete", deleteItem)

	every(e, "/function/item", item)
	every(e, "/function/create", createItem)
	every(e, "/function/delete", deleteItem)

	s.every("/method/item", item)
	s.every("/method/create", createItem)
	s.every("/method/delete", deleteItem)
	_ = e.Run()
}
