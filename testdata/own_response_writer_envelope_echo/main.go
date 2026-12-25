package main

import "github.com/labstack/echo/v4"

type Item struct{ ID int }
type Env struct {
	Data any
	Msg  string
}
type Ctx struct{ echo.Context }

func (c *Ctx) JSON(code int, v any) error                  { return c.Context.JSON(code, Env{Data: v}) }
func (c *Ctx) JSONPretty(code int, v any, in string) error { return c.Context.JSONPretty(code, v, in) }

func env(c echo.Context) error   { return (&Ctx{c}).JSON(201, Item{}) }
func plain(c echo.Context) error { return (&Ctx{c}).JSONPretty(201, Item{}, " ") }
func cast(c echo.Context) error  { cc := c.(*Ctx); return cc.JSON(201, Item{}) }

func main() {
	e := echo.New()
	e.GET("/env", env)
	e.GET("/plain", plain)
	e.GET("/cast", cast)
	e.Start(":1")
}
