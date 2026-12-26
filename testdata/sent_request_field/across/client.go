package across

import "net/http"

type Written struct {
	Base string
	req  *http.Request
}

func (c *Written) Page() string {
	c.req, _ = http.NewRequest("GET", c.Base, nil)
	return c.req.URL.Query().Get("written")
}

type Fetched struct{ req *http.Request }

func (s *Fetched) Fetch(target string) string {
	s.req, _ = http.NewRequest("GET", target, nil)
	return s.req.URL.Query().Get("called")
}

type Opened struct{ req *http.Request }

func Open() *Opened {
	a := &Opened{}
	a.req, _ = http.NewRequest("GET", "http://x", nil)
	return a
}
func (a *Opened) Req() *http.Request { return a.req }
func (a *Opened) Page() string       { return a.req.URL.Query().Get("opened") }

type Replaced struct{ req *http.Request }

func Replace() *Replaced {
	a := &Replaced{}
	a.req, _ = http.NewRequest("GET", "http://x", nil)
	return a
}
func (a *Replaced) Req() *http.Request { return a.req }
func (a *Replaced) Page() string       { return a.req.URL.Query().Get("overwritten") }

type Filled struct{ req *http.Request }

func (g *Filled) Page(raw string) string {
	g.req, _ = http.NewRequest("GET", "http://x", nil)
	fill(g.req, raw)
	return g.req.URL.Query().Get("filled")
}
func fill(out *http.Request, raw string) { out.URL.RawQuery = raw }

type Literal struct {
	Base string
	req  *http.Request
}

func (c *Literal) Page() string {
	c.req, _ = http.NewRequest("GET", c.Base, nil)
	return c.req.URL.Query().Get("literal")
}

type Configured struct {
	Base string
	req  *http.Request
}

func (c *Configured) Page() string {
	c.req, _ = http.NewRequest("GET", c.Base+"/v1", nil)
	return c.req.URL.Query().Get("configured")
}
