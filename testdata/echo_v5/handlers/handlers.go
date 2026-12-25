// Package handlers holds the echo v5 handlers of the fixture.
package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/ehabterra/apispec/testdata/echo_v5/httpx"
	"github.com/ehabterra/apispec/testdata/echo_v5/models"
)

// Create binds in the handler itself and answers 201.
func Create(c *echo.Context) error {
	var in models.CreateItem
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"error": "bad"})
	}
	return c.JSON(http.StatusCreated, models.Item{Name: in.Name})
}

// Get reads its parameters through the generic helpers.
func Get(c *echo.Context) error {
	id, err := echo.PathParam[int](c, "id")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "bad id")
	}
	page, _ := echo.QueryParamOr[int](c, "page", 1)
	_ = page
	if id == 0 {
		return echo.ErrNotFound
	}
	return c.JSON(http.StatusOK, models.Item{ID: id})
}

// List binds the query string whole, through a package function.
func List(c *echo.Context) error {
	var f models.ItemFilter
	if err := echo.BindQueryParams(c, &f); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, []models.Item{})
}

// Update reads its body in a helper of another package.
func Update(c *echo.Context) error {
	var p models.Patch
	if err := httpx.ReadBody(c, &p); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, models.Item{ID: p.ID, Name: p.Name})
}

// Delete answers without a body, and refuses with a sentinel.
func Delete(c *echo.Context) error {
	if c.Param("id") == "0" {
		return echo.ErrForbidden
	}
	return c.NoContent(http.StatusNoContent)
}

// Raw writes through c.Response(), an http.ResponseWriter in v5.
func Raw(c *echo.Context) error {
	c.Response().Header().Set("Content-Type", "text/plain")
	c.Response().WriteHeader(http.StatusAccepted)
	_, err := c.Response().Write([]byte("queued"))
	return err
}

// Download sends bytes of a stated type.
func Download(c *echo.Context) error {
	return c.Blob(http.StatusOK, "application/pdf", []byte("%PDF"))
}

// Health answers from a handler factory.
func Health(status string) echo.HandlerFunc {
	return func(c *echo.Context) error {
		return c.JSON(http.StatusOK, models.Health{Status: status})
	}
}

// Fail answers through a helper that writes the body.
func Fail(c *echo.Context) error {
	return httpx.Fail(c, http.StatusConflict, "conflict")
}

// Import binds the body through the package function.
func Import(c *echo.Context) error {
	var in []models.CreateItem
	if err := echo.BindBody(c, &in); err != nil {
		return err
	}
	return c.JSON(http.StatusAccepted, models.Health{Status: "queued"})
}

// Defaults reads through the Context's own methods with a default, which have
// the names of the package functions but take no context argument.
func Defaults(c *echo.Context) error {
	_ = c.ParamOr("id", "none")
	_ = c.QueryParamOr("page", "1")
	return c.NoContent(http.StatusNoContent)
}

// Upload reads form values, one with a default.
func Upload(c *echo.Context) error {
	_ = c.FormValue("title")
	_ = c.FormValueOr("lang", "en")
	return c.NoContent(http.StatusCreated)
}
