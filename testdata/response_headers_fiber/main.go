// Package main sets response headers from fiber handlers (issue #363); see
// testdata/response_headers for the shapes.
package main

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
)

type Item struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Error struct {
	Message string `json:"message"`
}

func list(c *fiber.Ctx) error {
	items := []Item{{ID: 1, Name: "a"}}
	c.Set("X-Total-Count", strconv.Itoa(len(items)))
	c.Set("Link", "</items?page=2>; rel=\"next\"")
	return c.JSON(items)
}

func create(c *fiber.Ctx) error {
	c.Set("X-Request-Id", "req-1")
	var in Item
	if err := c.BodyParser(&in); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(Error{Message: err.Error()})
	}
	if in.Name == "" {
		c.Set("Retry-After", "30")
		return c.SendStatus(fiber.StatusTooManyRequests)
	}
	c.Set(c.Method()+"-Echo", "1")
	c.Set("Location", "/items/1")
	return c.Status(fiber.StatusCreated).JSON(in)
}

// twice renders twice. fasthttp sends the response when the handler returns,
// so X-After, set between the two, still goes out.
func twice(c *fiber.Ctx) error {
	_ = c.JSON(Item{ID: 1})
	c.Set("X-After", "1")
	return c.JSON(Item{ID: 2})
}

// after sets X-After past its only render. The response is still unsent, so
// the header goes out with it.
func after(c *fiber.Ctx) error {
	_ = c.JSON(Item{ID: 1})
	c.Set("X-After", "1")
	return nil
}

// afterSometimes sets X-Maybe after the render on one path only, and X-Skipped
// past a return that leaves without it: neither is documented.
func afterSometimes(c *fiber.Ctx) error {
	_ = c.JSON(Item{ID: 1})
	if c.Query("maybe") != "" {
		c.Set("X-Maybe", "1")
	}
	if c.Query("skip") != "" {
		return nil
	}
	c.Set("X-Skipped", "1")
	return nil
}

// afterHelper sets X-Helper after a helper rendered the response.
func afterHelper(c *fiber.Ctx) error {
	renderItem(c)
	c.Set("X-Helper", "1")
	return nil
}

func renderItem(c *fiber.Ctx) {
	_ = c.JSON(Item{ID: 1})
}

// afterBranch renders on one path only, then sets X-After on every path: each
// response that is sent is followed by it.
func afterBranch(c *fiber.Ctx) error {
	if c.Query("ok") != "" {
		_ = c.JSON(Item{ID: 1})
	}
	c.Set("X-After", "1")
	return nil
}

// afterBranchHelper does the same through a helper, so the render and the
// header meet in the handler's own frame.
func afterBranchHelper(c *fiber.Ctx) error {
	if c.Query("ok") != "" {
		renderItem(c)
	}
	c.Set("X-Helper", "1")
	return nil
}

// afterBranchReturns leaves on the arm that renders, so the header below is
// never set after it; afterBranchExit leaves on a path between the render and
// the header. Neither documents X-Skipped.
func afterBranchReturns(c *fiber.Ctx) error {
	if c.Query("ok") != "" {
		return c.JSON(Item{ID: 1})
	}
	c.Set("X-Skipped", "1")
	return nil
}

func afterBranchExit(c *fiber.Ctx) error {
	if c.Query("ok") != "" {
		_ = c.JSON(Item{ID: 1})
	}
	if c.Query("skip") != "" {
		return nil
	}
	c.Set("X-Skipped", "1")
	return nil
}

// afterLoopContinue leaves the 201's arm with `continue`, which skips the
// header below it, so X-After is not sent with the 201.
func afterLoopContinue(c *fiber.Ctx) error {
	for i := 0; i < 1; i++ {
		if c.Query("bad") != "" {
			_ = c.Status(fiber.StatusCreated).JSON(Item{})
			continue
		}
		c.Set("X-After", "1")
	}
	return nil
}

// afterSwitchBreak leaves its 202 with a `break` that ends the switch, not the
// loop: the header after the switch still runs, so it is documented.
func afterSwitchBreak(c *fiber.Ctx) error {
	for i := 0; i < 1; i++ {
		switch c.Query("mode") {
		case "a":
			if c.Query("ok") != "" {
				_ = c.Status(fiber.StatusAccepted).JSON(Item{})
				break
			}
		}
		c.Set("X-After", "1")
	}
	return nil
}

// afterCaseBreak breaks out of the switch from inside an arm, which skips the
// rest of the case: X-Skipped is never set after the 202.
func afterCaseBreak(c *fiber.Ctx) error {
	switch c.Query("mode") {
	case "a":
		if c.Query("ok") != "" {
			_ = c.Status(fiber.StatusAccepted).JSON(Item{})
			break
		}
		c.Set("X-Skipped", "1")
	}
	return nil
}

// afterLoopContinueOut and afterLoopBreakOut leave the loop's arm, but the
// header is past the loop, where both land: it is documented.
func afterLoopContinueOut(c *fiber.Ctx) error {
	for i := 0; i < 1; i++ {
		if c.Query("bad") != "" {
			_ = c.Status(fiber.StatusCreated).JSON(Item{})
			continue
		}
	}
	c.Set("X-After", "1")
	return nil
}

func afterLoopBreakOut(c *fiber.Ctx) error {
	for i := 0; i < 1; i++ {
		if c.Query("bad") != "" {
			_ = c.Status(fiber.StatusCreated).JSON(Item{})
			break
		}
	}
	c.Set("X-After", "1")
	return nil
}

// afterLabeledContinue continues the OUTER loop from the inner one, skipping
// the header written after the inner loop.
func afterLabeledContinue(c *fiber.Ctx) error {
outer:
	for i := 0; i < 1; i++ {
		for j := 0; j < 1; j++ {
			if c.Query("bad") != "" {
				_ = c.Status(fiber.StatusCreated).JSON(Item{})
				continue outer
			}
		}
		c.Set("X-Skipped", "1")
	}
	return nil
}

// afterLoopSometimes renders, then takes a `continue` past the header on one
// path: like afterSometimes, the header is not on every path after the render.
func afterLoopSometimes(c *fiber.Ctx) error {
	for i := 0; i < 1; i++ {
		_ = c.Status(fiber.StatusCreated).JSON(Item{})
		if c.Query("skip") != "" {
			continue
		}
		c.Set("X-Skipped", "1")
	}
	return nil
}

// afterElseContinue and afterElseReturn leave on the OTHER arm of the render's
// conditional: that arm never runs after the render, so the header below is
// set whenever the 201 is sent, and is documented.
func afterElseContinue(c *fiber.Ctx) error {
	for i := 0; i < 1; i++ {
		if c.Query("ok") != "" {
			_ = c.Status(fiber.StatusCreated).JSON(Item{})
		} else {
			continue
		}
		c.Set("X-After", "1")
	}
	return nil
}

func afterElseReturn(c *fiber.Ctx) error {
	if c.Query("ok") != "" {
		_ = c.Status(fiber.StatusCreated).JSON(Item{})
	} else {
		return nil
	}
	c.Set("X-After", "1")
	return nil
}

// afterFallthroughReturn falls from the 201's case into one that can return
// before the header: the two clauses run as one path, so the header is not
// always sent with the 201.
func afterFallthroughReturn(c *fiber.Ctx) error {
	switch c.Query("mode") {
	case "a":
		_ = c.Status(fiber.StatusCreated).JSON(Item{})
		fallthrough
	default:
		if c.Query("bad") != "" {
			return nil
		}
	}
	c.Set("X-After", "1")
	return nil
}

// afterCaseOtherReturn returns only from a case the 201's never runs into, so
// the header is set whenever the 201 is sent.
func afterCaseOtherReturn(c *fiber.Ctx) error {
	switch c.Query("mode") {
	case "a":
		_ = c.Status(fiber.StatusCreated).JSON(Item{})
	default:
		if c.Query("bad") != "" {
			return nil
		}
	}
	c.Set("X-After", "1")
	return nil
}

// afterBreakBeforeFallthrough breaks out of the 201's case before its
// `fallthrough`, so the 201 never runs into the clause that can return: the
// header after the switch is set whenever the 201 is sent.
func afterBreakBeforeFallthrough(c *fiber.Ctx) error {
	switch c.Query("mode") {
	case "a":
		if c.Query("ok") != "" {
			_ = c.Status(fiber.StatusCreated).JSON(Item{})
			break
		}
		fallthrough
	default:
		if c.Query("bad") != "" {
			return nil
		}
	}
	c.Set("X-After", "1")
	return nil
}

func main() {
	app := fiber.New()
	app.Get("/items", list)
	app.Post("/items", create)
	app.Get("/twice", twice)
	app.Get("/after", after)
	app.Get("/after-sometimes", afterSometimes)
	app.Get("/after-helper", afterHelper)
	app.Get("/after-branch", afterBranch)
	app.Get("/after-branch-helper", afterBranchHelper)
	app.Get("/after-branch-returns", afterBranchReturns)
	app.Get("/after-branch-exit", afterBranchExit)
	app.Get("/after-loop-continue", afterLoopContinue)
	app.Get("/after-switch-break", afterSwitchBreak)
	app.Get("/after-case-break", afterCaseBreak)
	app.Get("/after-loop-continue-out", afterLoopContinueOut)
	app.Get("/after-loop-break-out", afterLoopBreakOut)
	app.Get("/after-labeled-continue", afterLabeledContinue)
	app.Get("/after-loop-sometimes", afterLoopSometimes)
	app.Get("/after-else-continue", afterElseContinue)
	app.Get("/after-else-return", afterElseReturn)
	app.Get("/after-fallthrough-return", afterFallthroughReturn)
	app.Get("/after-case-other-return", afterCaseOtherReturn)
	app.Get("/after-break-before-fallthrough", afterBreakBeforeFallthrough)
	_ = app.Listen(":8080")
}
