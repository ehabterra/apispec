// Package main has middleware that refuses with 401/403 through a function of a
// library whose body is not analysed (#1234), next to middleware that is not auth.
package main

import (
	"github.com/labstack/echo/v4"
	"log"
	"net/http"

	"example.com/respond"
)

// denied is the project's own constant: its VALUE is what counts.
const denied = 401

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
