// The unreadable status write of issue #828, on gin: `c.Status` records the
// status and leaves the headers open, so a later renderer can still replace it.
package main

import (
	"io"
	"net/http"
	"net/http/httptest"

	"github.com/gin-gonic/gin"
)

type ErrorResp struct {
	Message string `json:"message"`
}

type Item struct {
	ID string `json:"id"`
}

func proxy(c *gin.Context) {
	resp, err := http.Get("http://upstream")
	if err != nil {
		c.JSON(http.StatusBadGateway, ErrorResp{})
		return
	}
	c.Status(resp.StatusCode)
	_, _ = io.Copy(c.Writer, resp.Body)
}

// writer goes through gin's own writer.
func writer(c *gin.Context) {
	resp, _ := http.Get("http://upstream")
	c.Writer.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(c.Writer, resp.Body)
}

// rawBeside502 relays bytes read up front.
func rawBeside502(c *gin.Context) {
	resp, err := http.Get("http://upstream")
	if err != nil {
		c.JSON(http.StatusBadGateway, ErrorResp{})
		return
	}
	b, _ := io.ReadAll(resp.Body)
	c.Status(resp.StatusCode)
	_, _ = c.Writer.Write(b)
}

func statusOnly(c *gin.Context) {
	resp, _ := http.Get("http://upstream")
	c.Status(resp.StatusCode)
}

func declared(c *gin.Context) {
	resp, _ := http.Get("http://upstream")
	c.Header("Content-Type", "text/csv")
	c.Status(resp.StatusCode)
	_, _ = io.Copy(c.Writer, resp.Body)
}

func relay(c *gin.Context, resp *http.Response) {
	c.Status(resp.StatusCode)
	_, _ = io.Copy(c.Writer, resp.Body)
}

func helper(c *gin.Context) {
	resp, _ := http.Get("http://upstream")
	relay(c, resp)
}

// replaced renders under its own status: the one recorded first is never sent.
func replaced(c *gin.Context) {
	resp, _ := http.Get("http://upstream")
	c.Status(resp.StatusCode)
	c.JSON(http.StatusOK, Item{})
}

// typed carries its unreadable status with the body.
func typed(c *gin.Context) {
	resp, _ := http.Get("http://upstream")
	c.JSON(resp.StatusCode, Item{})
}

func describe(err error) (int, any) { return len(err.Error()), ErrorResp{Message: err.Error()} }

// spread passes the status and the body as one call's results: a body is sent,
// so it is no status on its own.
func spread(c *gin.Context) {
	if _, err := http.Get("http://upstream"); err != nil {
		c.JSON(describe(err))
		return
	}
	c.JSON(http.StatusOK, Item{})
}

func constStatus(c *gin.Context) {
	resp, _ := http.Get("http://upstream")
	c.Status(http.StatusAccepted)
	_, _ = io.Copy(c.Writer, resp.Body)
}

// Ctx is an application's own context; its Status is gin's, promoted.
type Ctx struct{ *gin.Context }

func wrap(c *gin.Context) *Ctx { return &Ctx{c} }

func finish(x *Ctx, code int) { x.Status(code) }

func statusFor(c *gin.Context) int { return len(c.Request.URL.Path) }

// wrappedLiteral, wrappedBuilt and wrappedPassed answer through it.
func wrappedLiteral(c *gin.Context) {
	if c.Query("bad") != "" {
		c.JSON(http.StatusBadGateway, ErrorResp{})
		return
	}
	x := &Ctx{c}
	x.Status(statusFor(c))
}

func wrappedBuilt(c *gin.Context) {
	x := wrap(c)
	x.Status(statusFor(c))
}

func wrappedPassed(c *gin.Context) { finish(&Ctx{c}, statusFor(c)) }

// statusWriter wraps gin's writer, as a middleware that logs bodies does.
type statusWriter struct{ http.ResponseWriter }

func newStatusWriter(c *gin.Context) *statusWriter { return &statusWriter{c.Writer} }

func send(w http.ResponseWriter, code int) { w.WriteHeader(code) }

func writerLiteral(c *gin.Context) {
	w := &statusWriter{c.Writer}
	w.WriteHeader(statusFor(c))
}

func writerBuilt(c *gin.Context) {
	w := newStatusWriter(c)
	w.WriteHeader(statusFor(c))
}

func writerPassed(c *gin.Context) { send(&statusWriter{c.Writer}, statusFor(c)) }

// use points the wrapper at the context's writer.
func (s *statusWriter) use(c *gin.Context) { s.ResponseWriter = c.Writer }

func writerUsed(c *gin.Context) {
	w := &statusWriter{}
	w.use(c)
	send(w, statusFor(c))
}

// recorder writes to a recorder through the same helper: nothing is answered.
func recorder(c *gin.Context) {
	send(httptest.NewRecorder(), statusFor(c))
	send(&statusWriter{httptest.NewRecorder()}, statusFor(c))
	c.Status(http.StatusNoContent)
}

// recorderAfter records the status on the context, then sends a recorder another:
// that one does not replace it.
func recorderAfter(c *gin.Context) {
	var scratch http.ResponseWriter = httptest.NewRecorder()
	c.Status(statusFor(c))
	scratch.WriteHeader(http.StatusAccepted)
}

func main() {
	r := gin.New()
	r.GET("/proxy", proxy)
	r.GET("/writer", writer)
	r.GET("/raw-beside-502", rawBeside502)
	r.GET("/status-only", statusOnly)
	r.GET("/declared", declared)
	r.GET("/helper", helper)
	r.GET("/replaced", replaced)
	r.GET("/typed", typed)
	r.GET("/spread", spread)
	r.GET("/const-status", constStatus)
	r.GET("/wrapped-literal", wrappedLiteral)
	r.GET("/wrapped-built", wrappedBuilt)
	r.GET("/wrapped-passed", wrappedPassed)
	r.GET("/writer-literal", writerLiteral)
	r.GET("/writer-built", writerBuilt)
	r.GET("/writer-passed", writerPassed)
	r.GET("/writer-used", writerUsed)
	r.GET("/recorder", recorder)
	r.GET("/recorder-after", recorderAfter)
	_ = r.Run()
}
