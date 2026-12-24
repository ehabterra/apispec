package main

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
)

// show returns an error for a bad id and page (issue #911).
func show(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid id")
	}
	page, err := strconv.Atoi(c.QueryParam("page"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]int{"id": id, "page": page})
}

// loose answers 200 to a bad id, so the id is any text.
func loose(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusOK, map[string]int{})
	}
	return c.JSON(http.StatusOK, map[string]int{"id": id})
}

type items struct{}

// show returns the error itself, from a method.
func (*items) show(c echo.Context) error {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]int{"id": id})
}

// helped calls a helper that returns its error, and goes on without it.
func helped(c echo.Context) error {
	page := 1
	_ = load(c, &page)
	return c.JSON(http.StatusOK, map[string]int{"page": page})
}

func load(c echo.Context, page *int) error {
	n, err := strconv.Atoi(c.QueryParam("page"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid page")
	}
	*page = n
	return nil
}

// answered calls a helper that sends the refusal.
func answered(c echo.Context) error {
	size := 1
	if err := loadSize(c, &size); err != nil || c.Response().Committed {
		return err
	}
	return c.JSON(http.StatusOK, map[string]int{"size": size})
}

func loadSize(c echo.Context, size *int) error {
	n, err := strconv.Atoi(c.QueryParam("size"))
	if err != nil {
		return c.String(http.StatusBadRequest, "invalid size")
	}
	*size = n
	return nil
}

func main() {
	e := echo.New()
	e.GET("/items/:id", show)
	e.GET("/loose/:id", loose)
	h := &items{}
	e.GET("/method/:id", h.show)
	e.GET("/helped", helped)
	e.GET("/answered", answered)
	e.GET("/inline/:id", func(c echo.Context) error {
		id, err := strconv.Atoi(c.Param("id"))
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, map[string]int{"id": id})
	})
	_ = e.Start(":8080")
}
