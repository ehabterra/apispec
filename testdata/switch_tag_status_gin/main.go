package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Session struct{ Status int }

type ErrBody struct {
	Error string `json:"error"`
}

// Abort answers with the status it switches on (issue #933).
func (m *Session) Abort(c *gin.Context) bool {
	switch m.Status {
	case http.StatusTooManyRequests:
		c.AbortWithStatusJSON(m.Status, ErrBody{Error: "rate limited"})
		return true
	case http.StatusUnauthorized:
		c.AbortWithStatusJSON(m.Status, ErrBody{Error: "unauthorized"})
		return true
	}
	return false
}

func handle(c *gin.Context) {
	s := &Session{Status: len(c.Param("id"))}
	if s.Abort(c) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func local(c *gin.Context) {
	code := len(c.Param("id"))
	switch code {
	case http.StatusTooManyRequests:
		c.AbortWithStatusJSON(code, ErrBody{Error: "rate limited"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func main() {
	r := gin.New()
	r.GET("/session", handle)
	r.GET("/local", local)
	_ = r.Run()
}
