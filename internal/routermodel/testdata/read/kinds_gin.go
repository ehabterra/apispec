package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

func h(c *gin.Context) {}

type fault struct{ code int }

func (f *fault) Error() string { return "fault" }

type temporary interface{ Temporary() bool }

func try(n int) error {
	switch n {
	case 0:
		return nil
	case 1:
		return &fault{1}
	}
	return errors.New("other")
}

type owner struct {
	engine gin.Engine
	groups [2]gin.RouterGroup
	on     map[string]func(string, ...gin.HandlerFunc) gin.IRoutes
}

type env string

type conf struct{ prefix env }

func (c conf) path() env { return c.prefix }

func trimmed(p string) string {
	if rest, ok := strings.CutPrefix(p, "/old"); ok {
		return "/new" + rest
	}
	rest, _ := strings.CutSuffix(p, "/")
	return rest
}

func all(w io.Writer, rs ...gin.IRoutes) {
	for _, r := range rs {
		r.GET("/all", h)
	}
}

func main() {
	e := gin.New()
	api := e.Group("/api")
	e.GET(path.Join(api.BasePath(), "joined"), h)
	e.GET(path.Join(os.Args...), h)
	for i := 0; i < 3; i++ {
		err := try(i)
		if f, ok := err.(*fault); ok {
			api.GET(fmt.Sprint("fault"), h)
			_ = f
		}
		if _, ok := err.(temporary); ok {
			api.GET("/temporary", h)
		}
		if err != nil && err != io.EOF {
			api.GET(fmt.Sprintf("/err%d", i), h)
		}
	}
	e.GET(trimmed("/old/a"), h)
	e.GET(trimmed("/keep/"), h)

	var o owner
	o.engine = *gin.New()
	o.groups[0] = *e.Group("/held")
	o.groups[0].GET("/a", h)
	o.on = map[string]func(string, ...gin.HandlerFunc) gin.IRoutes{"get": api.GET, "put": api.PUT}
	o.on["get"]("/by-name", h)
	if put := o.on["put"]; put != nil {
		put("/by-name", h)
	}

	c := conf{env(os.Getenv("PREFIX"))}
	e.GET("/"+string(c.path())+"/typed", h)
	e.GET("/"+string(c.prefix)+"/field", h)
	name := "a"
	for _, x := range strings.Split("a b c d e", " ") {
		if strings.Contains(os.Getenv("NAMES"), x) {
			name += x
		}
	}
	e.GET("/names/"+name, h)
	all(os.Stdout, e.Group("/r1"), api)
	quiet := !(len(os.Args) > 1)
	if quiet {
		e.GET("/quiet", h)
	}
	var mw func(*gin.Context)
	if f, ok := any(mw).(gin.HandlerFunc); ok && f != nil {
		e.Use(f)
	}
	http.ListenAndServe(":0", e)
}
