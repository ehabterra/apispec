// Package main has middleware that refuses with 401/403 through a function of a
// library whose body is not analysed (#1234), next to middleware that is not auth.
package main

import (
	"github.com/gin-gonic/gin"
	"log"
	"net/http"

	"example.com/respond"
)

// denied is the project's own constant: its VALUE is what counts.
const denied = 401

// StatusUnauthorized shares its name with net/http's and is not 401: a name that
// looks like a status is not evidence, the value is.
const StatusUnauthorized = 200

func h(c *gin.Context) { c.Status(200) }

func ownHandler(c *gin.Context) { respond.Fail(c, http.StatusUnauthorized, "no") }

func libAuth(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Fail(c, http.StatusUnauthorized, "no")
		return
	}
	c.Next()
}

func libNumber(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Fail(c, 401, "no")
		return
	}
	c.Next()
}

// A role check: 403 is not "not authenticated", so it stays quiet.
func libForbidden(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Fail(c, 403, "no")
		return
	}
	c.Next()
}

func libOwnConst(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Fail(c, denied, "no")
		return
	}
	c.Next()
}

func libNote(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Note(http.StatusUnauthorized, "no")
		return
	}
	c.Next()
}

func libServerError(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Fail(c, http.StatusInternalServerError, "boom")
		return
	}
	c.Next()
}

func libVariable(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		code := 401
		respond.Fail(c, code, "no")
		return
	}
	c.Next()
}

func libSameName(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Fail(c, StatusUnauthorized, "no")
		return
	}
	c.Next()
}

func libLog(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		log.Printf("refused %d", http.StatusUnauthorized)
		return
	}
	c.Next()
}

func main() {
	r := gin.New()
	libAuthG := r.Group("/libAuth")
	libAuthG.Use(libAuth)
	libAuthG.GET("/x", h)
	libNumberG := r.Group("/libNumber")
	libNumberG.Use(libNumber)
	libNumberG.GET("/x", h)
	libForbiddenG := r.Group("/libForbidden")
	libForbiddenG.Use(libForbidden)
	libForbiddenG.GET("/x", h)
	libOwnConstG := r.Group("/libOwnConst")
	libOwnConstG.Use(libOwnConst)
	libOwnConstG.GET("/x", h)
	libNoteG := r.Group("/libNote")
	libNoteG.Use(libNote)
	libNoteG.GET("/x", h)
	libServerErrorG := r.Group("/libServerError")
	libServerErrorG.Use(libServerError)
	libServerErrorG.GET("/x", h)
	libVariableG := r.Group("/libVariable")
	libVariableG.Use(libVariable)
	libVariableG.GET("/x", h)
	libSameNameG := r.Group("/libSameName")
	libSameNameG.Use(libSameName)
	libSameNameG.GET("/x", h)
	libLogG := r.Group("/libLog")
	libLogG.Use(libLog)
	libLogG.GET("/x", h)
	r.GET("/handler", ownHandler)
	_ = r.Run(":8080")
}
