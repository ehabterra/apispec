package main

import (
	"io"
	"os"

	"github.com/gin-gonic/gin"
)

func main() {
	r := gin.New()
	r.GET("/runtime-text", runtimeText)
	r.GET("/runtime-bytes", runtimeBytes)
	r.GET("/runtime-json", runtimeJson)
	r.GET("/runtime-local", runtimeLocal)
	r.GET("/undeclared-bytes", undeclaredBytes)
	r.GET("/two-const-200", twoConst200)
	r.GET("/const-runtime-200", constRuntime200)
	r.GET("/runtime-const-200", runtimeConst200)
	r.GET("/conditional-runtime-200", conditionalRuntime200)
	r.GET("/conditional-const-200", conditionalConst200)
	r.GET("/const-runtime-bytes-200", constRuntimeBytes200)
	r.GET("/early-return-200", earlyReturn200)
	r.GET("/two-const-201", twoConst201)
	r.GET("/const-runtime-201", constRuntime201)
	r.GET("/runtime-const-201", runtimeConst201)
	r.GET("/conditional-runtime-201", conditionalRuntime201)
	r.GET("/conditional-const-201", conditionalConst201)
	r.GET("/const-runtime-bytes-201", constRuntimeBytes201)
	r.GET("/early-return-201", earlyReturn201)
	r.GET("/helper-const-argument", helperConstArgument)
	r.GET("/helper-runtime-argument", helperRuntimeArgument)
	r.GET("/helper-argument-after-const", helperArgumentAfterConst)
	r.GET("/helper-error-branch", helperErrorBranch)
	r.GET("/runtime-before-error-branch", runtimeBeforeErrorBranch)
	r.GET("/inline-error-branch", inlineErrorBranch)
	r.GET("/declared-before-error-branch", declaredBeforeErrorBranch)
	r.GET("/branch-without-return", branchWithoutReturn)
	_ = r.Run()
}

func runtimeText(c *gin.Context) {
	c.Header("Content-Type", c.Query("type"))
	c.String(200, "x")
}

func runtimeBytes(c *gin.Context) {
	c.Header("Content-Type", c.Query("type"))
	_, _ = c.Writer.Write([]byte("x"))
}

func runtimeJson(c *gin.Context) {
	c.Header("Content-Type", c.Query("type"))
	c.JSON(200, gin.H{"ok": true})
}

func runtimeLocal(c *gin.Context) {
	contentType := c.Query("type")
	c.Header("Content-Type", contentType)
	_, _ = c.Writer.Write([]byte("x"))
}

func undeclaredBytes(c *gin.Context) {
	_, _ = c.Writer.Write([]byte("x"))
}

func twoConst200(c *gin.Context) {
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Type", "text/xml")
	c.String(200, "x")
}

func constRuntime200(c *gin.Context) {
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Type", c.Query("type"))
	c.String(200, "x")
}

func runtimeConst200(c *gin.Context) {
	c.Header("Content-Type", c.Query("type"))
	c.Header("Content-Type", "text/csv")
	c.String(200, "x")
}

func conditionalRuntime200(c *gin.Context) {
	c.Header("Content-Type", "text/csv")
	if c.Query("a") != "" {
		c.Header("Content-Type", c.Query("type"))
	}
	c.String(200, "x")
}

func conditionalConst200(c *gin.Context) {
	c.Header("Content-Type", c.Query("type"))
	if c.Query("a") != "" {
		c.Header("Content-Type", "text/csv")
	}
	c.String(200, "x")
}

func constRuntimeBytes200(c *gin.Context) {
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Type", c.Query("type"))
	c.Status(200)
	_, _ = c.Writer.Write([]byte("x"))
}

func earlyReturn200(c *gin.Context) {
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Type", c.Query("type"))
	file, err := os.Open(c.Query("name"))
	if err != nil {
		c.Status(500)
		return
	}
	c.Status(200)
	_, _ = io.Copy(c.Writer, file)
}

func twoConst201(c *gin.Context) {
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Type", "text/xml")
	c.String(201, "x")
}

func constRuntime201(c *gin.Context) {
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Type", c.Query("type"))
	c.String(201, "x")
}

func runtimeConst201(c *gin.Context) {
	c.Header("Content-Type", c.Query("type"))
	c.Header("Content-Type", "text/csv")
	c.String(201, "x")
}

func conditionalRuntime201(c *gin.Context) {
	c.Header("Content-Type", "text/csv")
	if c.Query("a") != "" {
		c.Header("Content-Type", c.Query("type"))
	}
	c.String(201, "x")
}

func conditionalConst201(c *gin.Context) {
	c.Header("Content-Type", c.Query("type"))
	if c.Query("a") != "" {
		c.Header("Content-Type", "text/csv")
	}
	c.String(201, "x")
}

func constRuntimeBytes201(c *gin.Context) {
	c.Header("Content-Type", "text/csv")
	c.Header("Content-Type", c.Query("type"))
	c.Status(201)
	_, _ = c.Writer.Write([]byte("x"))
}

func earlyReturn201(c *gin.Context) {
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Type", c.Query("type"))
	file, err := os.Open(c.Query("name"))
	if err != nil {
		c.Status(500)
		return
	}
	c.Status(201)
	_, _ = io.Copy(c.Writer, file)
}

func helperConstArgument(c *gin.Context) {
	send(c, "image/png", []byte("x"))
}

func helperRuntimeArgument(c *gin.Context) {
	send(c, c.Query("type"), []byte("x"))
}

func helperArgumentAfterConst(c *gin.Context) {
	c.Header("Content-Type", "text/csv")
	send(c, "image/png", []byte("x"))
}

func send(c *gin.Context, contentType string, body []byte) {
	c.Header("Content-Type", contentType)
	_, _ = c.Writer.Write(body)
}

func helperErrorBranch(c *gin.Context) {
	if c.Query("a") != "" {
		writeError(c, 404)
		return
	}
	c.Header("Content-Type", c.Query("type"))
	_, _ = c.Writer.Write([]byte("x"))
}

func runtimeBeforeErrorBranch(c *gin.Context) {
	c.Header("Content-Type", c.Query("type"))
	if c.Query("a") != "" {
		writeError(c, 404)
		return
	}
	_, _ = c.Writer.Write([]byte("x"))
}

func inlineErrorBranch(c *gin.Context) {
	if c.Query("a") != "" {
		c.Header("Content-Type", "application/json")
		c.Status(404)
		_, _ = c.Writer.Write([]byte("x"))
		return
	}
	c.Header("Content-Type", c.Query("type"))
	_, _ = c.Writer.Write([]byte("x"))
}

func declaredBeforeErrorBranch(c *gin.Context) {
	c.Header("Content-Type", "text/csv")
	if c.Query("a") != "" {
		writeError(c, 404)
		return
	}
	c.Header("Content-Type", c.Query("type"))
	_, _ = c.Writer.Write([]byte("x"))
}

func branchWithoutReturn(c *gin.Context) {
	if c.Query("a") != "" {
		c.Header("Content-Type", "text/csv")
	}
	c.Header("Content-Type", c.Query("type"))
	_, _ = c.Writer.Write([]byte("x"))
}

func writeError(c *gin.Context, code int) {
	c.Header("Content-Type", "application/json")
	c.JSON(code, map[string]string{"error": "no"})
}
