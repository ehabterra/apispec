package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/labstack/echo/v4"
)

func ok(c echo.Context) error { return c.NoContent(204) }
func find(tok string) (string, error) {
	if tok == "" {
		return "", errors.New("no")
	}
	return tok, nil
}
func bearer(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		tok, has := strings.CutPrefix(c.Request().Header.Get("Authorization"), "Bearer ")
		if !has {
			return echo.ErrUnauthorized
		}
		u, err := find(tok)
		if err != nil {
			return echo.NewHTTPError(http.StatusUnauthorized, "bad")
		}
		c.Set("user", u)
		return next(c)
	}
}
func cookie(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		ck, err := c.Cookie("sid")
		if err != nil {
			return c.JSON(http.StatusUnauthorized, map[string]string{"e": "no"})
		}
		if _, err := find(ck.Value); err != nil {
			return echo.NewHTTPError(401)
		}
		return next(c)
	}
}
func other(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().Header.Get("X-Key") == "" {
			c.Set("anon", true)
		}
		if err := next(c); err != nil {
			return echo.ErrUnauthorized
		}
		return nil
	}
}
func main() {
	e := echo.New()
	e.GET("/yes/bearer", ok, bearer)
	g := e.Group("/yes", cookie)
	g.GET("/cookie", ok)
	e.GET("/no/other", ok, other)
	if len(os.Args) > 1 {
		for _, p := range []string{"/yes/bearer", "/yes/cookie", "/no/other"} {
			w := httptest.NewRecorder()
			e.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
			fmt.Println(p, w.Code)
		}
		return
	}
	_ = e.Start(":0")
}
