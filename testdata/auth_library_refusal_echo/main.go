// Package main has middleware that refuses with 401/403 through a function of a
// library whose body is not analysed (#1234), next to middleware that is not auth.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/labstack/echo/v4"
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

func h(c echo.Context) error { return c.NoContent(200) }

func ownHandler(c echo.Context) error { return respond.Fail(c, http.StatusUnauthorized, "no") }

func libAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = respond.Fail(c, http.StatusUnauthorized, "no")
			return nil
		}
		return next(c)
	}
}

func libNumber(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = respond.Fail(c, 401, "no")
			return nil
		}
		return next(c)
	}
}

func libConv(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = respond.Fail(c, int(401), "no")
			return nil
		}
		return next(c)
	}
}

func libArith(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = respond.Fail(c, 200+201, "no")
			return nil
		}
		return next(c)
	}
}

func libHex(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = respond.Fail(c, 0x191, "no")
			return nil
		}
		return next(c)
	}
}

func libOctal(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = respond.Fail(c, 0401, "no")
			return nil
		}
		return next(c)
	}
}

func libDiff(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = respond.Fail(c, base-401, "no")
			return nil
		}
		return next(c)
	}
}

func libEncoder(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			respond.Enc(json.NewEncoder(&bytes.Buffer{}), http.StatusUnauthorized)
			return nil
		}
		return next(c)
	}
}

// The status and the writer are both passed, to a call that takes neither as such.
func libSprint(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = fmt.Sprint(c, http.StatusUnauthorized)
			return nil
		}
		return next(c)
	}
}

func libFprintf(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			fmt.Fprintf(c.Response(), "%d", http.StatusUnauthorized)
			return nil
		}
		return next(c)
	}
}

func libSprintNum(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = fmt.Sprint(c, 401)
			return nil
		}
		return next(c)
	}
}

func libInt64(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = fmt.Sprint(c, int64(http.StatusUnauthorized))
			return nil
		}
		return next(c)
	}
}

func libNested(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = fmt.Sprint(fmt.Sprint(c, http.StatusOK), http.StatusUnauthorized)
			return nil
		}
		return next(c)
	}
}

func libFprint(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_, _ = fmt.Fprint(c.Response(), 401)
			return nil
		}
		return next(c)
	}
}

// An outer expression that starts with the constant is not the constant.
func libSum(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			n := len(c.Request().URL.Path)
			_ = respond.Fail(c, base+n, "no")
			return nil
		}
		return next(c)
	}
}

func libTimes(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			n := len(c.Request().URL.Path)
			_ = respond.Fail(c, base*n, "no")
			return nil
		}
		return next(c)
	}
}

// A role check: 403 is not "not authenticated", so it stays quiet.
func libForbidden(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = respond.Fail(c, 403, "no")
			return nil
		}
		return next(c)
	}
}

func libOwnConst(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = respond.Fail(c, denied, "no")
			return nil
		}
		return next(c)
	}
}

func libNote(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			respond.Note(http.StatusUnauthorized, "no")
			return nil
		}
		return next(c)
	}
}

func libServerError(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = respond.Fail(c, http.StatusInternalServerError, "boom")
			return nil
		}
		return next(c)
	}
}

func libVariable(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			code := 401
			_ = respond.Fail(c, code, "no")
			return nil
		}
		return next(c)
	}
}

func libSameName(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			_ = respond.Fail(c, StatusUnauthorized, "no")
			return nil
		}
		return next(c)
	}
}

func libLog(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.Path == "/never" {
			log.Printf("refused %d", http.StatusUnauthorized)
			return nil
		}
		return next(c)
	}
}

func main() {
	e := echo.New()
	libAuthG := e.Group("/libAuth")
	libAuthG.Use(libAuth)
	libAuthG.GET("/x", h)
	libNumberG := e.Group("/libNumber")
	libNumberG.Use(libNumber)
	libNumberG.GET("/x", h)
	libConvG := e.Group("/libConv")
	libConvG.Use(libConv)
	libConvG.GET("/x", h)
	libArithG := e.Group("/libArith")
	libArithG.Use(libArith)
	libArithG.GET("/x", h)
	libHexG := e.Group("/libHex")
	libHexG.Use(libHex)
	libHexG.GET("/x", h)
	libOctalG := e.Group("/libOctal")
	libOctalG.Use(libOctal)
	libOctalG.GET("/x", h)
	libDiffG := e.Group("/libDiff")
	libDiffG.Use(libDiff)
	libDiffG.GET("/x", h)
	libEncoderG := e.Group("/libEncoder")
	libEncoderG.Use(libEncoder)
	libEncoderG.GET("/x", h)
	libSprintG := e.Group("/libSprint")
	libSprintG.Use(libSprint)
	libSprintG.GET("/x", h)
	libFprintfG := e.Group("/libFprintf")
	libFprintfG.Use(libFprintf)
	libFprintfG.GET("/x", h)
	libSprintNumG := e.Group("/libSprintNum")
	libSprintNumG.Use(libSprintNum)
	libSprintNumG.GET("/x", h)
	libInt64G := e.Group("/libInt64")
	libInt64G.Use(libInt64)
	libInt64G.GET("/x", h)
	libNestedG := e.Group("/libNested")
	libNestedG.Use(libNested)
	libNestedG.GET("/x", h)
	libFprintG := e.Group("/libFprint")
	libFprintG.Use(libFprint)
	libFprintG.GET("/x", h)
	libSumG := e.Group("/libSum")
	libSumG.Use(libSum)
	libSumG.GET("/x", h)
	libTimesG := e.Group("/libTimes")
	libTimesG.Use(libTimes)
	libTimesG.GET("/x", h)
	libForbiddenG := e.Group("/libForbidden")
	libForbiddenG.Use(libForbidden)
	libForbiddenG.GET("/x", h)
	libOwnConstG := e.Group("/libOwnConst")
	libOwnConstG.Use(libOwnConst)
	libOwnConstG.GET("/x", h)
	libNoteG := e.Group("/libNote")
	libNoteG.Use(libNote)
	libNoteG.GET("/x", h)
	libServerErrorG := e.Group("/libServerError")
	libServerErrorG.Use(libServerError)
	libServerErrorG.GET("/x", h)
	libVariableG := e.Group("/libVariable")
	libVariableG.Use(libVariable)
	libVariableG.GET("/x", h)
	libSameNameG := e.Group("/libSameName")
	libSameNameG.Use(libSameName)
	libSameNameG.GET("/x", h)
	libLogG := e.Group("/libLog")
	libLogG.Use(libLog)
	libLogG.GET("/x", h)
	e.GET("/handler", ownHandler)
	_ = e.Start(":8080")
}
