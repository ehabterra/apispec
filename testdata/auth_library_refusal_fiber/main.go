// Package main has middleware that refuses with 401/403 through a function of a
// library whose body is not analysed (#1234), next to middleware that is not auth.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/gofiber/fiber/v2"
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

func h(c *fiber.Ctx) error { return c.SendStatus(200) }

func ownHandler(c *fiber.Ctx) error { return respond.Fail(c, http.StatusUnauthorized, "no") }

func libAuth(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = respond.Fail(c, http.StatusUnauthorized, "no")
		return nil
	}
	return c.Next()
}

func libNumber(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = respond.Fail(c, 401, "no")
		return nil
	}
	return c.Next()
}

func libConv(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = respond.Fail(c, int(401), "no")
		return nil
	}
	return c.Next()
}

func libArith(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = respond.Fail(c, 200+201, "no")
		return nil
	}
	return c.Next()
}

func libHex(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = respond.Fail(c, 0x191, "no")
		return nil
	}
	return c.Next()
}

func libOctal(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = respond.Fail(c, 0401, "no")
		return nil
	}
	return c.Next()
}

func libDiff(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = respond.Fail(c, base-401, "no")
		return nil
	}
	return c.Next()
}

func libEncoder(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		respond.Enc(json.NewEncoder(&bytes.Buffer{}), http.StatusUnauthorized)
		return nil
	}
	return c.Next()
}

// The status and the writer are both passed, to a call that takes neither as such.
func libSprint(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = fmt.Sprint(c, http.StatusUnauthorized)
		return nil
	}
	return c.Next()
}

func libFprintf(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		fmt.Fprintf(c, "%d", http.StatusUnauthorized)
		return nil
	}
	return c.Next()
}

func libSprintNum(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = fmt.Sprint(c, 401)
		return nil
	}
	return c.Next()
}

func libInt64(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = fmt.Sprint(c, int64(http.StatusUnauthorized))
		return nil
	}
	return c.Next()
}

func libNested(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = fmt.Sprint(fmt.Sprint(c, http.StatusOK), http.StatusUnauthorized)
		return nil
	}
	return c.Next()
}

func libFprint(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_, _ = fmt.Fprint(c, 401)
		return nil
	}
	return c.Next()
}

// An outer expression that starts with the constant is not the constant.
func libSum(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		n := len(c.Path())
		_ = respond.Fail(c, base+n, "no")
		return nil
	}
	return c.Next()
}

func libTimes(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		n := len(c.Path())
		_ = respond.Fail(c, base*n, "no")
		return nil
	}
	return c.Next()
}

// A role check: 403 is not "not authenticated", so it stays quiet.
func libForbidden(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = respond.Fail(c, 403, "no")
		return nil
	}
	return c.Next()
}

func libOwnConst(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = respond.Fail(c, denied, "no")
		return nil
	}
	return c.Next()
}

func libNote(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		respond.Note(http.StatusUnauthorized, "no")
		return nil
	}
	return c.Next()
}

func libServerError(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = respond.Fail(c, http.StatusInternalServerError, "boom")
		return nil
	}
	return c.Next()
}

func libVariable(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		code := 401
		_ = respond.Fail(c, code, "no")
		return nil
	}
	return c.Next()
}

func libSameName(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		_ = respond.Fail(c, StatusUnauthorized, "no")
		return nil
	}
	return c.Next()
}

func libLog(c *fiber.Ctx) error {
	if c.Path() == "/never" {
		log.Printf("refused %d", http.StatusUnauthorized)
		return nil
	}
	return c.Next()
}

func main() {
	app := fiber.New()
	libAuthG := app.Group("/libAuth")
	libAuthG.Use(libAuth)
	libAuthG.Get("/x", h)
	libNumberG := app.Group("/libNumber")
	libNumberG.Use(libNumber)
	libNumberG.Get("/x", h)
	libConvG := app.Group("/libConv")
	libConvG.Use(libConv)
	libConvG.Get("/x", h)
	libArithG := app.Group("/libArith")
	libArithG.Use(libArith)
	libArithG.Get("/x", h)
	libHexG := app.Group("/libHex")
	libHexG.Use(libHex)
	libHexG.Get("/x", h)
	libOctalG := app.Group("/libOctal")
	libOctalG.Use(libOctal)
	libOctalG.Get("/x", h)
	libDiffG := app.Group("/libDiff")
	libDiffG.Use(libDiff)
	libDiffG.Get("/x", h)
	libEncoderG := app.Group("/libEncoder")
	libEncoderG.Use(libEncoder)
	libEncoderG.Get("/x", h)
	libSprintG := app.Group("/libSprint")
	libSprintG.Use(libSprint)
	libSprintG.Get("/x", h)
	libFprintfG := app.Group("/libFprintf")
	libFprintfG.Use(libFprintf)
	libFprintfG.Get("/x", h)
	libSprintNumG := app.Group("/libSprintNum")
	libSprintNumG.Use(libSprintNum)
	libSprintNumG.Get("/x", h)
	libInt64G := app.Group("/libInt64")
	libInt64G.Use(libInt64)
	libInt64G.Get("/x", h)
	libNestedG := app.Group("/libNested")
	libNestedG.Use(libNested)
	libNestedG.Get("/x", h)
	libFprintG := app.Group("/libFprint")
	libFprintG.Use(libFprint)
	libFprintG.Get("/x", h)
	libSumG := app.Group("/libSum")
	libSumG.Use(libSum)
	libSumG.Get("/x", h)
	libTimesG := app.Group("/libTimes")
	libTimesG.Use(libTimes)
	libTimesG.Get("/x", h)
	libForbiddenG := app.Group("/libForbidden")
	libForbiddenG.Use(libForbidden)
	libForbiddenG.Get("/x", h)
	libOwnConstG := app.Group("/libOwnConst")
	libOwnConstG.Use(libOwnConst)
	libOwnConstG.Get("/x", h)
	libNoteG := app.Group("/libNote")
	libNoteG.Use(libNote)
	libNoteG.Get("/x", h)
	libServerErrorG := app.Group("/libServerError")
	libServerErrorG.Use(libServerError)
	libServerErrorG.Get("/x", h)
	libVariableG := app.Group("/libVariable")
	libVariableG.Use(libVariable)
	libVariableG.Get("/x", h)
	libSameNameG := app.Group("/libSameName")
	libSameNameG.Use(libSameName)
	libSameNameG.Get("/x", h)
	libLogG := app.Group("/libLog")
	libLogG.Use(libLog)
	libLogG.Get("/x", h)
	app.Get("/handler", ownHandler)
	_ = app.Listen(":8080")
}
