// The streamed-body detection of issue #517, on echo.
//
// echo has no shorthand for the declaration — it reaches net/http's header map
// through c.Response(), so the stdlib ContentTypeWrite entry already matched.
// What was missing is the other half: the declaration counts only when it is
// made on the RESPONSE, and with no ResponseContext.WriterTypeRegexes that
// check could not run, so nothing was claimed.
package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/labstack/echo/v4"
)

func csvExport(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/csv")
	cw := csv.NewWriter(c.Response())
	if err := cw.Write([]string{"a", "b"}); err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "boom"})
	}
	cw.Flush()
	return nil
}

func download(c echo.Context) error {
	f, err := os.Open("/tmp/x.pdf")
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": "boom"})
	}
	defer f.Close()
	c.Response().Header().Set("Content-Type", "application/pdf")
	_, _ = io.Copy(c.Response(), f)
	return nil
}

// Negative: a csv writer over a FILE never reaches the wire.
func internalOnly(c echo.Context) error {
	f, _ := os.Create("/tmp/out.csv")
	defer f.Close()
	cw := csv.NewWriter(f)
	_ = cw.Write([]string{"x"})
	cw.Flush()
	return c.NoContent(http.StatusNoContent)
}

// The framework's own raw-bytes renderer, which states the media type in an
// argument (issue #544).
func rawPDF(c echo.Context) error {
	return c.Blob(http.StatusOK, "application/pdf", []byte("%PDF"))
}

// Under a media type a serializer covers (issue #570): c.Blob names YAML and
// writes the bytes itself, so they are bytes. So are the bytes echo's own
// writer, c.Response(), writes under a declared YAML (issue #576).
func rawYAML(c echo.Context) error {
	return c.Blob(http.StatusOK, "application/yaml", []byte("a: 1"))
}

func rawHeaderYAML(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "application/yaml")
	_, err := c.Response().Write([]byte("a: 1"))
	return err
}

// The writer's own WriteHeader sets the status the bytes go out under (#576).
func rawCreatedYAML(c echo.Context) error {
	c.Response().Header().Set("Content-Type", "application/yaml")
	c.Response().WriteHeader(http.StatusCreated)
	_, err := c.Response().Write([]byte("a: 1"))
	return err
}

// No declaration: echo writes through net/http, which sniffs the bytes, so
// this page goes out as text/html (issue #596).
func undeclared(c echo.Context) error {
	_, err := c.Response().Write([]byte("<!DOCTYPE html><p>hi</p>"))
	return err
}

func greeting(c echo.Context) error {
	c.Response().WriteHeader(http.StatusCreated)
	_, err := fmt.Fprintf(c.Response(), "hello %d", 1)
	return err
}

func printToWriter(c echo.Context) error {
	_, err := fmt.Fprint(c.Response().Writer, "<html>hi")
	return err
}

func main() {
	e := echo.New()
	e.GET("/greeting", greeting)
	e.GET("/writer", printToWriter)
	e.GET("/export.csv", csvExport)
	e.GET("/file.pdf", download)
	e.GET("/internal", internalOnly)
	e.GET("/raw.pdf", rawPDF)
	e.GET("/raw.yaml", rawYAML)
	e.GET("/raw-header.yaml", rawHeaderYAML)
	e.GET("/raw-created.yaml", rawCreatedYAML)
	e.GET("/undeclared", undeclared)
	e.Logger.Fatal(e.Start(":8080"))
}
