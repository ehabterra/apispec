package derived

import (
	"maps"
	"net/http"
	"net/url"
)

type client struct {
	req  *http.Request
	base string
}

type config struct{ base string }

func newClient(base string) *client { return &client{base: base} }

func (c *client) target() string { return c.base + "/invoices" }

type fromField struct{ req *http.Request }

type holder struct{ base string }

type joined struct{ req *http.Request }

type copied struct{ req *http.Request }

type mapped struct{ req *http.Request }

type viewed struct{ req *http.Request }

type filled struct{ req *http.Request }

type stored struct{ req *http.Request }

type parsed struct{ req *http.Request }

type called struct{ req *http.Request }

type Remote struct {
	base string
	req  *http.Request
}

func Dial(base string) *Remote { return &Remote{base: base} }

func (d *Remote) Page() string {
	d.req, _ = http.NewRequest("GET", d.base+"&v=1", nil)
	return d.req.URL.Query().Get("remote")
}

type Fixed struct {
	base string
	req  *http.Request
}

func (f *Fixed) Use(base string) { f.base = base }

func (f *Fixed) Page() string {
	f.req, _ = http.NewRequest("GET", f.base+"&v=1", nil)
	return f.req.URL.Query().Get("fixed")
}

type passed struct {
	req    *http.Request
	origin string
}

func newPassed(origin string) *passed { return &passed{origin: origin} }

func fill(out, in *http.Request) { out.URL.RawQuery = in.URL.RawQuery }

func current(r *http.Request) string { return "http://billing.internal" + r.URL.RequestURI() }

func Forward(w http.ResponseWriter, r *http.Request) {
	h := &holder{base: r.URL.String()}
	a := &fromField{}
	a.req, _ = http.NewRequest("GET", h.base, nil)
	_ = a.req.URL.Query().Get("field")

	b := &joined{}
	b.req, _ = http.NewRequest("GET", r.URL.String()+"&v=1", nil)
	_ = b.req.URL.Query().Get("joined")

	c := &copied{}
	c.req, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	c.req.URL.RawQuery = r.URL.RawQuery
	_ = c.req.URL.Query().Get("copied")

	d := &mapped{}
	d.req, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	maps.Copy(d.req.Header, r.Header)
	_ = d.req.Header.Get("X-Mapped")

	e := &viewed{}
	e.req, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	u := e.req.URL
	u.RawQuery = r.URL.RawQuery
	_ = e.req.URL.Query().Get("viewed")

	f := &filled{}
	f.req, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	fill(f.req, r)
	_ = f.req.URL.Query().Get("filled")

	out, _ := http.NewRequest("GET", "http://billing.internal/invoices", nil)
	out.URL.RawQuery = r.URL.RawQuery
	g := &stored{req: out}
	_ = g.req.URL.Query().Get("stored")

	p, _ := url.Parse("http://billing.internal/invoices")
	p.RawQuery = r.URL.RawQuery
	i := &parsed{}
	i.req, _ = http.NewRequest("GET", p.String(), nil)
	_ = i.req.URL.Query().Get("parsed")

	j := &called{}
	j.req, _ = http.NewRequest("GET", current(r), nil)
	_ = j.req.URL.Query().Get("called")

	k := newPassed(r.URL.String())
	k.req, _ = http.NewRequest("GET", k.origin+"&v=1", nil)
	_ = k.req.URL.Query().Get("passed")
	w.WriteHeader(204)
}

func Configured(w http.ResponseWriter, r *http.Request) {
	cfg := config{base: "http://billing.internal"}
	c := newClient(cfg.base)
	c.req, _ = http.NewRequest("GET", c.target()+"?region=eu", nil)
	c.req.Header.Set("X-Region", "eu")
	c.req.Host = r.Host
	c.req.ContentLength = 0
	_ = c.req.URL.Query().Get("region")
	resp, err := http.Get(c.base + "/status")
	if err != nil {
		return
	}
	maps.Copy(w.Header(), resp.Header)
	_ = resp.Request.URL.Query().Get("status")
	w.WriteHeader(204)
}
