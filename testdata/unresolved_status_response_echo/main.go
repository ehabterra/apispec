// The unreadable status write of issue #828, on echo: `c.NoContent` sends a
// bare status, and `c.Response()` is the writer bytes are copied into.
package main

import (
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/labstack/echo/v4"
)

type ErrorResp struct {
	Message string `json:"message"`
}

func statusFor(c echo.Context) int { return len(c.Path()) }

func proxy(c echo.Context) error {
	resp, err := http.Get("http://upstream")
	if err != nil {
		return c.JSON(http.StatusBadGateway, ErrorResp{Message: err.Error()})
	}
	c.Response().WriteHeader(resp.StatusCode)
	_, err = io.Copy(c.Response(), resp.Body)
	return err
}

func declared(c echo.Context) error {
	resp, _ := http.Get("http://upstream")
	c.Response().Header().Set("Content-Type", "text/csv")
	c.Response().WriteHeader(resp.StatusCode)
	_, err := io.Copy(c.Response(), resp.Body)
	return err
}

// Ctx is an application's own context; its NoContent is echo's, promoted.
type Ctx struct{ echo.Context }

func wrap(c echo.Context) *Ctx { return &Ctx{c} }

func finish(x *Ctx, code int) error { return x.NoContent(code) }

func wrappedLiteral(c echo.Context) error {
	if c.QueryParam("bad") != "" {
		return c.JSON(http.StatusBadGateway, ErrorResp{})
	}
	x := &Ctx{c}
	return x.NoContent(statusFor(c))
}

func wrappedBuilt(c echo.Context) error {
	x := wrap(c)
	return x.NoContent(statusFor(c))
}

func wrappedPassed(c echo.Context) error { return finish(&Ctx{c}, statusFor(c)) }

func wrappedConst(c echo.Context) error {
	x := &Ctx{c}
	return x.NoContent(http.StatusAccepted)
}

type statusWriter struct{ http.ResponseWriter }

func send(w http.ResponseWriter, code int) { w.WriteHeader(code) }

func writerWrapped(c echo.Context) error {
	send(&statusWriter{c.Response()}, statusFor(c))
	return nil
}

// recorder writes to recorders through the same helper: nothing is answered.
func recorder(c echo.Context) error {
	send(httptest.NewRecorder(), statusFor(c))
	send(&statusWriter{httptest.NewRecorder()}, statusFor(c))
	return c.NoContent(http.StatusNoContent)
}

func main() {
	e := echo.New()
	e.GET("/proxy", proxy)
	e.GET("/declared", declared)
	e.GET("/wrapped-literal", wrappedLiteral)
	e.GET("/wrapped-built", wrappedBuilt)
	e.GET("/wrapped-passed", wrappedPassed)
	e.GET("/wrapped-const", wrappedConst)
	e.GET("/writer-wrapped", writerWrapped)
	e.GET("/recorder", recorder)
	_ = e.Start(":8080")
}
