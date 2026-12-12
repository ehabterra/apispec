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
// header below it, so X-After is not sent with the 201. Change-detector: the
// block facts do not treat `continue` as leaving the arm, so it is documented
// today (issue #806).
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
	_ = app.Listen(":8080")
}
