// Package main binds with gin's general binders, whose source depends on the
// verb: the query string on a GET or HEAD, the body otherwise (issue #1120).
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

type Q struct {
	Page int `form:"page" json:"page"`
}

// OnlyQuery is bound on a GET alone, so it names no component.
type OnlyQuery struct {
	Term string `form:"term"`
}

type Login struct {
	Email string `form:"email" json:"email"`
}

type Payload struct {
	Name string `json:"name"`
}

func list(c *gin.Context) {
	var q OnlyQuery
	if err := c.ShouldBind(&q); err != nil {
		return
	}
	c.JSON(200, q.Term)
}

func mustList(c *gin.Context) {
	var q Q
	if err := c.Bind(&q); err != nil {
		return
	}
	c.JSON(200, q.Page)
}

// shared is registered for several verbs.
func shared(c *gin.Context) {
	var q Q
	if err := c.ShouldBind(&q); err != nil {
		return
	}
	c.JSON(200, q.Page)
}

// jsonBody names its format, so it reads the body whatever the verb.
func jsonBody(c *gin.Context) {
	var p Payload
	if err := c.ShouldBindJSON(&p); err != nil {
		return
	}
	c.JSON(200, p.Name)
}

// queryThenBody decodes the body itself, then binds the query.
func queryThenBody(c *gin.Context) {
	var p Payload
	if err := json.NewDecoder(c.Request.Body).Decode(&p); err != nil {
		return
	}
	var q Q
	if err := c.ShouldBind(&q); err != nil {
		return
	}
	c.JSON(200, p.Name)
}

// dispatch serves two verbs from one registration that names neither.
func dispatch(c *gin.Context) {
	var q Q
	switch c.Request.Method {
	case http.MethodGet:
		if err := c.ShouldBind(&q); err != nil {
			return
		}
		c.JSON(200, q.Page)
	case http.MethodPost:
		if err := c.ShouldBind(&q); err != nil {
			return
		}
		c.JSON(201, q.Page)
	}
}

func bind(c *gin.Context, v any) error {
	return c.ShouldBind(v)
}

func wrapped(c *gin.Context) {
	var q Q
	if err := bind(c, &q); err != nil {
		return
	}
	c.JSON(200, q.Page)
}

// login only binds after the GET has returned.
func login(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		c.String(200, "the login page")
		return
	}
	var in Login
	if err := c.ShouldBind(&in); err != nil {
		return
	}
	c.JSON(201, in.Email)
}

// items binds something else in each arm.
func items(c *gin.Context) {
	switch c.Request.Method {
	case http.MethodPost:
		var in Payload
		if err := c.ShouldBindJSON(&in); err != nil {
			return
		}
		c.JSON(201, in.Name)
	case http.MethodGet:
		var f Q
		if err := c.ShouldBind(&f); err != nil {
			return
		}
		c.JSON(200, f.Page)
	}
}

func bindLogin(c *gin.Context) {
	var in Login
	if err := c.ShouldBind(&in); err != nil {
		return
	}
	c.JSON(201, in.Email)
}

// postArm binds in a helper that only the POST calls, and no arm names GET.
func postArm(c *gin.Context) {
	if c.Request.Method == http.MethodPost {
		bindLogin(c)
		return
	}
	c.String(200, "page")
}

// ahead binds before it looks at the method, so every verb binds.
func ahead(c *gin.Context) {
	var in Login
	if err := c.ShouldBind(&in); err != nil {
		return
	}
	if c.Request.Method == http.MethodPost {
		c.JSON(201, in.Email)
		return
	}
	c.String(200, "page")
}

// logged has a GET arm that does not return, so a GET still binds after it.
func logged(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		log.Print("read")
	}
	var in Login
	if err := c.ShouldBind(&in); err != nil {
		return
	}
	c.JSON(200, in.Email)
}

// sometimes returns the GET early only behind another condition.
func sometimes(c *gin.Context) {
	if gin.IsDebugging() {
		if c.Request.Method == http.MethodGet {
			return
		}
	}
	var in Login
	if err := c.ShouldBind(&in); err != nil {
		return
	}
	c.JSON(200, in.Email)
}

// sibling returns the GET early only where no arm ahead of it was taken.
func sibling(c *gin.Context) {
	if gin.IsDebugging() {
		log.Print("debug")
	} else if c.Request.Method == http.MethodGet {
		return
	}
	var in Login
	if err := c.ShouldBind(&in); err != nil {
		return
	}
	c.JSON(200, in.Email)
}

// chained is its control: the arm ahead of the GET's is another verb's.
func chained(c *gin.Context) {
	if c.Request.Method == http.MethodPost {
		log.Print("post")
	} else if c.Request.Method == http.MethodGet {
		return
	}
	var in Login
	if err := c.ShouldBind(&in); err != nil {
		return
	}
	c.JSON(200, in.Email)
}

// falls runs the POST case for a GET too, through two fallthroughs.
func falls(c *gin.Context) {
	switch c.Request.Method {
	case http.MethodGet:
		log.Print("get")
		fallthrough
	case http.MethodPut:
		fallthrough
	case http.MethodPost:
		var in Login
		if err := c.ShouldBind(&in); err != nil {
			return
		}
		c.JSON(200, in.Email)
	}
}

// fallsDefault falls into the default.
func fallsDefault(c *gin.Context) {
	switch c.Request.Method {
	case http.MethodGet:
		log.Print("get")
		fallthrough
	default:
		var in Login
		if err := c.ShouldBind(&in); err != nil {
			return
		}
		c.JSON(200, in.Email)
	}
}

// initBind binds ahead of the condition, on the line of the arm's brace.
func initBind(c *gin.Context) {
	var in Login
	if err := c.ShouldBind(&in); c.Request.Method == http.MethodPost {
		log.Print(err)
	}
	c.JSON(200, in.Email)
}

// switchInit does the same ahead of a switch.
func switchInit(c *gin.Context) {
	var in Login
	switch err := c.ShouldBind(&in); c.Request.Method {
	case http.MethodPost:
		log.Print(err)
	}
	c.JSON(200, in.Email)
}

var narrow = os.Getenv("NARROW") != ""

// breaks leaves the arm ahead of its return, so a GET can reach the bind.
func breaks(c *gin.Context) {
	var in Login
	switch c.Request.Method {
	case http.MethodGet:
		if narrow {
			break
		}
		return
	}
	_ = c.ShouldBind(&in)
}

// returns leaves on every path of the arm.
func returns(c *gin.Context) {
	var in Login
	switch c.Request.Method {
	case http.MethodGet:
		return
	}
	_ = c.ShouldBind(&in)
}

// labelled leaves the outer switch from inside a loop.
func labelled(c *gin.Context) {
	var in Login
out:
	switch c.Request.Method {
	case http.MethodGet:
		for {
			switch {
			case narrow:
				break out
			}
			return
		}
	}
	_ = c.ShouldBind(&in)
}

// looped skips the bind on every round of a GET.
func looped(c *gin.Context) {
	var in Login
	for i := 0; i < 2; i++ {
		switch c.Request.Method {
		case http.MethodGet:
			continue
		}
		_ = c.ShouldBind(&in)
	}
}

// named reads the request under another name.
func named(c *gin.Context) {
	var in Login
	req := c.Request
	if req.Method == http.MethodGet {
		return
	}
	_ = c.ShouldBind(&in)
}

// answers sends its response ahead of the test, on the same line.
func answers(c *gin.Context) {
	if c.JSON(200, Payload{}); c.Request.Method == http.MethodGet {
		return
	}
}

// other and many are requests that are not the handler's own.
var (
	other *http.Request
	many  []*gin.Context
)

// ranged tests a name that a range has since given another request.
func ranged(c *gin.Context) {
	req := c.Request
	for _, req = range []*http.Request{other} {
	}
	var in Login
	if req.Method == http.MethodPost {
		_ = c.ShouldBind(&in)
	}
	c.JSON(200, in.Email)
}

// shadowed binds under the method of another context that is also called c.
func shadowed(c *gin.Context) {
	var in Login
	if c.Request.Method == http.MethodGet {
		c.Header("X-A", "1")
	}
	for _, c := range many {
		if c.Request.Method == http.MethodPost {
			_ = c.ShouldBind(&in)
		}
	}
	c.JSON(200, in.Email)
}

// shadowedSwitch is the same with a switch.
func shadowedSwitch(c *gin.Context) {
	var in Login
	if c.Request.Method == http.MethodGet {
		c.Header("X-A", "1")
	}
	for _, c := range many {
		switch c.Request.Method {
		case http.MethodPost:
			_ = c.ShouldBind(&in)
		}
	}
	c.JSON(200, in.Email)
}

// innerRequest binds under the method of another request held in a local.
func innerRequest(c *gin.Context) {
	var in Login
	if c.Request.Method == http.MethodGet {
		c.Header("X-A", "1")
	}
	{
		c := many[0]
		req := c.Request
		if req.Method == http.MethodPost {
			_ = bindInto(c, &in)
		}
	}
	c.JSON(200, in.Email)
}

func bindInto(c *gin.Context, in *Login) error { return c.ShouldBind(in) }

// panics has a function of its own called panic, which returns.
func panics(c *gin.Context) {
	panic := func(string) {}
	if c.Request.Method == http.MethodGet {
		panic("logged")
	}
	var in Login
	if err := c.ShouldBind(&in); err != nil {
		return
	}
	c.JSON(200, in.Email)
}

func main() {
	r := gin.Default()
	r.GET("/ranged", ranged)
	r.GET("/shadowed", shadowed)
	r.GET("/shadowed-switch", shadowedSwitch)
	r.GET("/inner-request", innerRequest)
	r.GET("/panics", panics)
	r.GET("/login", login)
	r.POST("/login", login)
	r.Any("/items", items)
	r.GET("/post-arm", postArm)
	r.POST("/post-arm", postArm)
	r.GET("/ahead", ahead)
	r.POST("/ahead", ahead)
	r.GET("/logged", logged)
	r.GET("/sometimes", sometimes)
	r.GET("/init", initBind)
	r.GET("/switch-init", switchInit)
	r.GET("/breaks", breaks)
	r.GET("/returns", returns)
	r.GET("/labelled", labelled)
	r.GET("/looped", looped)
	r.GET("/named", named)
	r.GET("/answers", answers)
	r.GET("/sibling", sibling)
	r.GET("/chained", chained)
	r.GET("/falls", falls)
	r.GET("/falls-default", fallsDefault)
	r.GET("/list", list)
	r.GET("/must", mustList)
	r.GET("/shared", shared)
	r.HEAD("/shared", shared)
	r.POST("/shared", shared)
	r.Match([]string{"GET", "POST"}, "/match", shared)
	r.Match([]string{"GET", "POST"}, "/mixed", queryThenBody)
	r.GET("/json", jsonBody)
	r.GET("/both", queryThenBody)
	r.Any("/dispatch", dispatch)
	r.GET("/wrapped", wrapped)
	r.POST("/wrapped", wrapped)
	_ = r.Run()
}
