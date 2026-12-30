// Package main has middleware that refuses with 401/403 through a function of a
// library whose body is not analysed (#1234), next to middleware that is not auth.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"log"
	"net/http"

	"example.com/respond"
)

// denied is the project's own constant: its VALUE is what counts.
const denied = 401

const base = 401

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

func libConv(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Fail(c, int(401), "no")
		return
	}
	c.Next()
}

func libArith(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Fail(c, 200+201, "no")
		return
	}
	c.Next()
}

func libHex(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Fail(c, 0x191, "no")
		return
	}
	c.Next()
}

func libOctal(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Fail(c, 0401, "no")
		return
	}
	c.Next()
}

func libDiff(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Fail(c, base-401, "no")
		return
	}
	c.Next()
}

func libEncoder(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		respond.Enc(json.NewEncoder(&bytes.Buffer{}), http.StatusUnauthorized)
		return
	}
	c.Next()
}

// The status and the writer are both passed, to a call that takes neither as such.
func libSprint(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		_ = fmt.Sprint(c, http.StatusUnauthorized)
		return
	}
	c.Next()
}

func libFprintf(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		fmt.Fprintf(c.Writer, "%d", http.StatusUnauthorized)
		return
	}
	c.Next()
}

func libSprintNum(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		_ = fmt.Sprint(c, 401)
		return
	}
	c.Next()
}

func libInt64(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		_ = fmt.Sprint(c, int64(http.StatusUnauthorized))
		return
	}
	c.Next()
}

func libNested(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		_ = fmt.Sprint(fmt.Sprint(c, http.StatusOK), http.StatusUnauthorized)
		return
	}
	c.Next()
}

func libFprint(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		_, _ = fmt.Fprint(c.Writer, 401)
		return
	}
	c.Next()
}

// An outer expression that starts with the constant is not the constant.
func libSum(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		n := len(c.Request.URL.Path)
		respond.Fail(c, base+n, "no")
		return
	}
	c.Next()
}

func libTimes(c *gin.Context) {
	if c.Request.URL.Path == "/never" {
		n := len(c.Request.URL.Path)
		respond.Fail(c, base*n, "no")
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
	libConvG := r.Group("/libConv")
	libConvG.Use(libConv)
	libConvG.GET("/x", h)
	libArithG := r.Group("/libArith")
	libArithG.Use(libArith)
	libArithG.GET("/x", h)
	libHexG := r.Group("/libHex")
	libHexG.Use(libHex)
	libHexG.GET("/x", h)
	libOctalG := r.Group("/libOctal")
	libOctalG.Use(libOctal)
	libOctalG.GET("/x", h)
	libDiffG := r.Group("/libDiff")
	libDiffG.Use(libDiff)
	libDiffG.GET("/x", h)
	libEncoderG := r.Group("/libEncoder")
	libEncoderG.Use(libEncoder)
	libEncoderG.GET("/x", h)
	libSprintG := r.Group("/libSprint")
	libSprintG.Use(libSprint)
	libSprintG.GET("/x", h)
	libFprintfG := r.Group("/libFprintf")
	libFprintfG.Use(libFprintf)
	libFprintfG.GET("/x", h)
	libSprintNumG := r.Group("/libSprintNum")
	libSprintNumG.Use(libSprintNum)
	libSprintNumG.GET("/x", h)
	libInt64G := r.Group("/libInt64")
	libInt64G.Use(libInt64)
	libInt64G.GET("/x", h)
	libNestedG := r.Group("/libNested")
	libNestedG.Use(libNested)
	libNestedG.GET("/x", h)
	libFprintG := r.Group("/libFprint")
	libFprintG.Use(libFprint)
	libFprintG.GET("/x", h)
	libSumG := r.Group("/libSum")
	libSumG.Use(libSum)
	libSumG.GET("/x", h)
	libTimesG := r.Group("/libTimes")
	libTimesG.Use(libTimes)
	libTimesG.GET("/x", h)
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
