package main

import (
	"io"
	"os"

	"github.com/labstack/echo/v4"
)

func main() {
	e := echo.New()
	e.GET("/runtime-text", runtimeText)
	e.GET("/runtime-bytes", runtimeBytes)
	e.GET("/runtime-json", runtimeJson)
	e.GET("/runtime-local", runtimeLocal)
	e.GET("/undeclared-bytes", undeclaredBytes)
	e.GET("/two-const-200", twoConst200)
	e.GET("/const-runtime-200", constRuntime200)
	e.GET("/runtime-const-200", runtimeConst200)
	e.GET("/conditional-runtime-200", conditionalRuntime200)
	e.GET("/conditional-const-200", conditionalConst200)
	e.GET("/const-runtime-bytes-200", constRuntimeBytes200)
	e.GET("/early-return-200", earlyReturn200)
	e.GET("/two-const-201", twoConst201)
	e.GET("/const-runtime-201", constRuntime201)
	e.GET("/runtime-const-201", runtimeConst201)
	e.GET("/conditional-runtime-201", conditionalRuntime201)
	e.GET("/conditional-const-201", conditionalConst201)
	e.GET("/const-runtime-bytes-201", constRuntimeBytes201)
	e.GET("/early-return-201", earlyReturn201)
	e.GET("/helper-const-argument", helperConstArgument)
	e.GET("/helper-runtime-argument", helperRuntimeArgument)
	e.GET("/helper-argument-after-const", helperArgumentAfterConst)
	e.GET("/helper-error-branch", helperErrorBranch)
	e.GET("/runtime-before-error-branch", runtimeBeforeErrorBranch)
	e.GET("/inline-error-branch", inlineErrorBranch)
	e.GET("/declared-before-error-branch", declaredBeforeErrorBranch)
	e.GET("/branch-without-return", branchWithoutReturn)
	_ = e.Start(":8080")
}

func runtimeText(c echo.Context) error {
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	return c.String(200, "x")
}

func runtimeBytes(c echo.Context) error {
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	_, _ = c.Response().Write([]byte("x"))
	return nil
}

func runtimeJson(c echo.Context) error {
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	return c.JSON(200, map[string]bool{"ok": true})
}

func runtimeLocal(c echo.Context) error {
	contentType := c.QueryParam("type")
	c.Response().Header().Set("Content-Type", contentType)
	_, _ = c.Response().Write([]byte("x"))
	return nil
}

func undeclaredBytes(c echo.Context) error {
	_, _ = c.Response().Write([]byte("x"))
	return nil
}

func twoConst200(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/csv")
	c.Response().Header().Set("Content-Type", "text/xml")
	return c.String(200, "x")
}

func constRuntime200(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/csv")
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	return c.String(200, "x")
}

func runtimeConst200(c echo.Context) error {
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	c.Response().Header().Set("Content-Type", "text/csv")
	return c.String(200, "x")
}

func conditionalRuntime200(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/csv")
	if c.QueryParam("a") != "" {
		c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	}
	return c.String(200, "x")
}

func conditionalConst200(c echo.Context) error {
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	if c.QueryParam("a") != "" {
		c.Response().Header().Set("Content-Type", "text/csv")
	}
	return c.String(200, "x")
}

func constRuntimeBytes200(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/csv")
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	c.Response().WriteHeader(200)
	_, _ = c.Response().Write([]byte("x"))
	return nil
}

func earlyReturn200(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "application/octet-stream")
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	file, err := os.Open(c.QueryParam("name"))
	if err != nil {
		c.Response().WriteHeader(500)
		return nil
	}
	c.Response().WriteHeader(200)
	_, _ = io.Copy(c.Response(), file)
	return nil
}

func twoConst201(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/csv")
	c.Response().Header().Set("Content-Type", "text/xml")
	return c.String(201, "x")
}

func constRuntime201(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/csv")
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	return c.String(201, "x")
}

func runtimeConst201(c echo.Context) error {
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	c.Response().Header().Set("Content-Type", "text/csv")
	return c.String(201, "x")
}

func conditionalRuntime201(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/csv")
	if c.QueryParam("a") != "" {
		c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	}
	return c.String(201, "x")
}

func conditionalConst201(c echo.Context) error {
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	if c.QueryParam("a") != "" {
		c.Response().Header().Set("Content-Type", "text/csv")
	}
	return c.String(201, "x")
}

func constRuntimeBytes201(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/csv")
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	c.Response().WriteHeader(201)
	_, _ = c.Response().Write([]byte("x"))
	return nil
}

func earlyReturn201(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "application/octet-stream")
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	file, err := os.Open(c.QueryParam("name"))
	if err != nil {
		c.Response().WriteHeader(500)
		return nil
	}
	c.Response().WriteHeader(201)
	_, _ = io.Copy(c.Response(), file)
	return nil
}

func helperConstArgument(c echo.Context) error {
	send(c, "image/png", []byte("x"))
	return nil
}

func helperRuntimeArgument(c echo.Context) error {
	send(c, c.QueryParam("type"), []byte("x"))
	return nil
}

func helperArgumentAfterConst(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/csv")
	send(c, "image/png", []byte("x"))
	return nil
}

func send(c echo.Context, contentType string, body []byte) {
	c.Response().Header().Set("Content-Type", contentType)
	_, _ = c.Response().Write(body)
}

func helperErrorBranch(c echo.Context) error {
	if c.QueryParam("a") != "" {
		writeError(c, 404)
		return nil
	}
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	_, _ = c.Response().Write([]byte("x"))
	return nil
}

func runtimeBeforeErrorBranch(c echo.Context) error {
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	if c.QueryParam("a") != "" {
		writeError(c, 404)
		return nil
	}
	_, _ = c.Response().Write([]byte("x"))
	return nil
}

func inlineErrorBranch(c echo.Context) error {
	if c.QueryParam("a") != "" {
		c.Response().Header().Set("Content-Type", "application/json")
		c.Response().WriteHeader(404)
		_, _ = c.Response().Write([]byte("x"))
		return nil
	}
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	_, _ = c.Response().Write([]byte("x"))
	return nil
}

func declaredBeforeErrorBranch(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/csv")
	if c.QueryParam("a") != "" {
		writeError(c, 404)
		return nil
	}
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	_, _ = c.Response().Write([]byte("x"))
	return nil
}

func branchWithoutReturn(c echo.Context) error {
	if c.QueryParam("a") != "" {
		c.Response().Header().Set("Content-Type", "text/csv")
	}
	c.Response().Header().Set("Content-Type", c.QueryParam("type"))
	_, _ = c.Response().Write([]byte("x"))
	return nil
}

func writeError(c echo.Context, code int) {
	c.Response().Header().Set("Content-Type", "application/json")
	_ = c.JSON(code, map[string]string{"error": "no"})
}
