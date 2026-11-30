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

// Paren is assigned twice, once through a parenthesized target: two sites, so
// no prefix, as for Ambig.
var Paren *gin.RouterGroup

func SetupParenA() { Paren = Engine.Group("/pa") }

func SetupParenB() { (Paren) = Engine.Group("/pb") }

// Second is assigned the second result of a call made in another package.
var Second *gin.RouterGroup

// TupleInited is declared as one result of a multi-value call, then assigned
// once more: two values, as for Inited.
var _, TupleInited = pairGroups()

func pairGroups() (*gin.RouterGroup, *gin.RouterGroup) {
	return Engine.Group("/tf"), Engine.Group("/ts")
}

func SetupTupleInited() { TupleInited = Engine.Group("/tuple-reassigned") }
