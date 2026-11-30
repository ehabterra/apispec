// Package server holds the engine and the groups other packages register on.
package server

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Item struct {
	ID string `json:"id"`
}

func OK(c *gin.Context) { c.JSON(http.StatusOK, Item{}) }

var (
	Engine = gin.New()
	API    *gin.RouterGroup
	Ambig  *gin.RouterGroup
)

func Setup() {
	API = Engine.Group("/api")
	API.GET("/inline", OK)
}

func SetupA() { Ambig = Engine.Group("/a") }

func SetupB() { Ambig = Engine.Group("/b") }

// Twice is reassigned within one function, Inited reassigned after its
// declaration gave it a group: each holds two groups, as Ambig does.
var (
	Twice  *gin.RouterGroup
	Inited = Engine.Group("/declared")
)

func SetupTwice() {
	Twice = Engine.Group("/t1")
	Twice = Engine.Group("/t2")
}

func SetupInited() { Inited = Engine.Group("/reassigned") }
