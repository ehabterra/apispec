package server

import "github.com/gin-gonic/gin"

// RegisterLocal reads the package vars from a different file and function than
// the one that assigned them.
func RegisterLocal() {
	API.GET("/same", OK)
	Ambig.GET("/ambig", OK)
	Twice.GET("/twice", OK)
	Inited.GET("/inited", OK)
}

// Shadow's API is its own local, whatever the package var holds.
func Shadow() {
	API := Engine.Group("/local")
	API.GET("/shadow", OK)
}

// PassLocal hands the package var, read bare, to a helper — and to one that
// forwards it to another, as it does a local beside it.
func PassLocal() {
	mountOn(API)
	forward(API)
	loc := Engine.Group("/loc")
	forward(loc)
}

func forward(g *gin.RouterGroup) { registerForwarded(g) }

func registerForwarded(g *gin.RouterGroup) { g.GET("/forwarded", OK) }

func mountOn(g *gin.RouterGroup) { g.GET("/helped-local", OK) }
