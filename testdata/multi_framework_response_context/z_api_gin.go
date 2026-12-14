package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Label is the JSON body of the plain gin route.
type Label struct {
	Name string `json:"name"`
}

// labels declares its media type through gin's own c.Header shorthand and
// streams the bytes itself, so the declaration is the only thing that says
// what the body is.
func labels(c *gin.Context) {
	c.Header("Content-Type", "application/vnd.labels+json")
	_, _ = c.Writer.Write([]byte(`[]`))
}

// export sets a response header through the same gin shorthand.
func export(c *gin.Context) {
	c.Header("X-Export-Id", "exp-1")
	c.JSON(http.StatusOK, Label{})
}

// houseCtx has a Header(k, v) method of its own. It is not gin's context, so a
// Content-Type it names says nothing about the response.
type houseCtx struct{ headers map[string]string }

func (h *houseCtx) Header(k, v string) { h.headers[k] = v }

// outbound sets a Content-Type on a request it builds and on a house type,
// neither of which is the response.
func outbound(c *gin.Context) {
	req, _ := http.NewRequest(http.MethodPost, "http://upstream.invalid", nil)
	req.Header.Set("Content-Type", "application/x-outbound")
	h := &houseCtx{headers: map[string]string{}}
	h.Header("Content-Type", "application/x-house")
	_ = req
	c.JSON(http.StatusOK, Label{})
}

// plain declares nothing: it documents exactly what a gin-only module does.
func plain(c *gin.Context) {
	c.JSON(http.StatusOK, Label{})
}

func main() {
	g := gin.New()
	g.GET("/api/v1/labels", labels)
	g.GET("/api/v1/export", export)
	g.GET("/api/v1/outbound", outbound)
	g.GET("/api/v1/plain", plain)

	go func() { _ = http.ListenAndServe(":9091", adminRouter()) }()
	_ = g.Run(":8080")
}
