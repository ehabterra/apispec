package main

import (
	"io"
	"os"

	"github.com/gofiber/fiber/v2"
)

func main() {
	app := fiber.New()
	app.Get("/runtime-text", runtimeText)
	app.Get("/runtime-bytes", runtimeBytes)
	app.Get("/runtime-json", runtimeJson)
	app.Get("/runtime-local", runtimeLocal)
	app.Get("/undeclared-bytes", undeclaredBytes)
	app.Get("/two-const-200", twoConst200)
	app.Get("/const-runtime-200", constRuntime200)
	app.Get("/runtime-const-200", runtimeConst200)
	app.Get("/conditional-runtime-200", conditionalRuntime200)
	app.Get("/conditional-const-200", conditionalConst200)
	app.Get("/const-runtime-bytes-200", constRuntimeBytes200)
	app.Get("/early-return-200", earlyReturn200)
	app.Get("/two-const-201", twoConst201)
	app.Get("/const-runtime-201", constRuntime201)
	app.Get("/runtime-const-201", runtimeConst201)
	app.Get("/conditional-runtime-201", conditionalRuntime201)
	app.Get("/conditional-const-201", conditionalConst201)
	app.Get("/const-runtime-bytes-201", constRuntimeBytes201)
	app.Get("/early-return-201", earlyReturn201)
	app.Get("/helper-const-argument", helperConstArgument)
	app.Get("/helper-runtime-argument", helperRuntimeArgument)
	app.Get("/helper-argument-after-const", helperArgumentAfterConst)
	app.Get("/helper-error-branch", helperErrorBranch)
	app.Get("/runtime-before-error-branch", runtimeBeforeErrorBranch)
	app.Get("/inline-error-branch", inlineErrorBranch)
	app.Get("/declared-before-error-branch", declaredBeforeErrorBranch)
	app.Get("/branch-without-return", branchWithoutReturn)
	_ = app.Listen(":3000")
}

func runtimeText(c *fiber.Ctx) error {
	c.Set("Content-Type", c.Query("type"))
	return c.Status(200).SendString("x")
}

func runtimeBytes(c *fiber.Ctx) error {
	c.Set("Content-Type", c.Query("type"))
	_, _ = c.Write([]byte("x"))
	return nil
}

func runtimeJson(c *fiber.Ctx) error {
	c.Set("Content-Type", c.Query("type"))
	return c.JSON(map[string]bool{"ok": true})
}

func runtimeLocal(c *fiber.Ctx) error {
	contentType := c.Query("type")
	c.Set("Content-Type", contentType)
	_, _ = c.Write([]byte("x"))
	return nil
}

func undeclaredBytes(c *fiber.Ctx) error {
	_, _ = c.Write([]byte("x"))
	return nil
}

func twoConst200(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/csv")
	c.Set("Content-Type", "text/xml")
	return c.Status(200).SendString("x")
}

func constRuntime200(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/csv")
	c.Set("Content-Type", c.Query("type"))
	return c.Status(200).SendString("x")
}

func runtimeConst200(c *fiber.Ctx) error {
	c.Set("Content-Type", c.Query("type"))
	c.Set("Content-Type", "text/csv")
	return c.Status(200).SendString("x")
}

func conditionalRuntime200(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/csv")
	if c.Query("a") != "" {
		c.Set("Content-Type", c.Query("type"))
	}
	return c.Status(200).SendString("x")
}

func conditionalConst200(c *fiber.Ctx) error {
	c.Set("Content-Type", c.Query("type"))
	if c.Query("a") != "" {
		c.Set("Content-Type", "text/csv")
	}
	return c.Status(200).SendString("x")
}

func constRuntimeBytes200(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/csv")
	c.Set("Content-Type", c.Query("type"))
	c.Status(200)
	_, _ = c.Write([]byte("x"))
	return nil
}

func earlyReturn200(c *fiber.Ctx) error {
	c.Set("Content-Type", "application/octet-stream")
	c.Set("Content-Type", c.Query("type"))
	file, err := os.Open(c.Query("name"))
	if err != nil {
		c.Status(500)
		return nil
	}
	c.Status(200)
	_, _ = io.Copy(c, file)
	return nil
}

func twoConst201(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/csv")
	c.Set("Content-Type", "text/xml")
	return c.Status(201).SendString("x")
}

func constRuntime201(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/csv")
	c.Set("Content-Type", c.Query("type"))
	return c.Status(201).SendString("x")
}

func runtimeConst201(c *fiber.Ctx) error {
	c.Set("Content-Type", c.Query("type"))
	c.Set("Content-Type", "text/csv")
	return c.Status(201).SendString("x")
}

func conditionalRuntime201(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/csv")
	if c.Query("a") != "" {
		c.Set("Content-Type", c.Query("type"))
	}
	return c.Status(201).SendString("x")
}

func conditionalConst201(c *fiber.Ctx) error {
	c.Set("Content-Type", c.Query("type"))
	if c.Query("a") != "" {
		c.Set("Content-Type", "text/csv")
	}
	return c.Status(201).SendString("x")
}

func constRuntimeBytes201(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/csv")
	c.Set("Content-Type", c.Query("type"))
	c.Status(201)
	_, _ = c.Write([]byte("x"))
	return nil
}

func earlyReturn201(c *fiber.Ctx) error {
	c.Set("Content-Type", "application/octet-stream")
	c.Set("Content-Type", c.Query("type"))
	file, err := os.Open(c.Query("name"))
	if err != nil {
		c.Status(500)
		return nil
	}
	c.Status(201)
	_, _ = io.Copy(c, file)
	return nil
}

func helperConstArgument(c *fiber.Ctx) error {
	send(c, "image/png", []byte("x"))
	return nil
}

func helperRuntimeArgument(c *fiber.Ctx) error {
	send(c, c.Query("type"), []byte("x"))
	return nil
}

func helperArgumentAfterConst(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/csv")
	send(c, "image/png", []byte("x"))
	return nil
}

func send(c *fiber.Ctx, contentType string, body []byte) {
	c.Set("Content-Type", contentType)
	_, _ = c.Write(body)
}

func helperErrorBranch(c *fiber.Ctx) error {
	if c.Query("a") != "" {
		writeError(c, 404)
		return nil
	}
	c.Set("Content-Type", c.Query("type"))
	_, _ = c.Write([]byte("x"))
	return nil
}

func runtimeBeforeErrorBranch(c *fiber.Ctx) error {
	c.Set("Content-Type", c.Query("type"))
	if c.Query("a") != "" {
		writeError(c, 404)
		return nil
	}
	_, _ = c.Write([]byte("x"))
	return nil
}

func inlineErrorBranch(c *fiber.Ctx) error {
	if c.Query("a") != "" {
		c.Set("Content-Type", "application/json")
		c.Status(404)
		_, _ = c.Write([]byte("x"))
		return nil
	}
	c.Set("Content-Type", c.Query("type"))
	_, _ = c.Write([]byte("x"))
	return nil
}

func declaredBeforeErrorBranch(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/csv")
	if c.Query("a") != "" {
		writeError(c, 404)
		return nil
	}
	c.Set("Content-Type", c.Query("type"))
	_, _ = c.Write([]byte("x"))
	return nil
}

func branchWithoutReturn(c *fiber.Ctx) error {
	if c.Query("a") != "" {
		c.Set("Content-Type", "text/csv")
	}
	c.Set("Content-Type", c.Query("type"))
	_, _ = c.Write([]byte("x"))
	return nil
}

func writeError(c *fiber.Ctx, code int) {
	c.Set("Content-Type", "application/json")
	_ = c.Status(code).JSON(map[string]string{"error": "no"})
}
