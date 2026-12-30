package main

import (
	"bufio"
	"context"
	"net/http"
	"net/url"

	"sentrequestfield/across"
	"sentrequestfield/bound"
	"sentrequestfield/built"
	"sentrequestfield/derived"
	"sentrequestfield/excluded"
	"sentrequestfield/generic"
	"sentrequestfield/latest"
	"sentrequestfield/mocked"
	"sentrequestfield/overwritten"
	"sentrequestfield/swapped"
)

type direct struct{ req *http.Request }

func newDirect() *direct {
	req, _ := http.NewRequest("GET", "http://billing.internal/invoices?tenant=a", nil)
	return &direct{req: req}
}

func (c *direct) tenant() string { return c.req.URL.Query().Get("tenant") }

type assigned struct{ req *http.Request }

func (c *assigned) prepare(base string) {
	c.req, _ = http.NewRequestWithContext(context.Background(), "GET", base, nil)
}

func sent(w http.ResponseWriter, r *http.Request) {
	_ = newDirect().tenant()
	a := &assigned{}
	a.prepare("http://billing.internal/invoices?region=eu")
	_ = a.req.URL.Query().Get("region")
	w.WriteHeader(204)
}

func responses(w http.ResponseWriter, r *http.Request) {
	got, err := http.Get("http://billing.internal/invoices?page=1")
	if err != nil {
		return
	}
	_ = got.Request.URL.Query().Get("page")
	head, err := http.Head("http://billing.internal/invoices?size=1")
	if err != nil {
		return
	}
	_ = head.Request.URL.Query().Get("size")
	posted, err := http.PostForm("http://billing.internal/invoices?sort=a", url.Values{})
	if err != nil {
		return
	}
	_ = posted.Request.URL.Query().Get("sort")
	w.WriteHeader(204)
}

type forwarded struct{ req *http.Request }

func newForwarded(r *http.Request) *forwarded {
	req, _ := http.NewRequest("GET", r.URL.String(), nil)
	return &forwarded{req: req}
}

type both struct{ req *http.Request }

func newBoth() *both {
	req, _ := http.NewRequest("GET", "http://billing.internal/invoices", nil)
	return &both{req: req}
}

type wrapped struct{ req *http.Request }

type addressed struct{ req *http.Request }

type converted struct{ req *http.Request }

type source struct{ req *http.Request }

type anonymous struct{ held *http.Request }

type aliasing = struct{ kept *http.Request }

type renamed struct{ kept *http.Request }

type exported struct{ Req *http.Request }

type reassigned struct{ req *http.Request }

type looped struct{ req *http.Request }

type filled struct{ req *http.Request }

func fill(target *string, value string) { *target = value }

func incoming(w http.ResponseWriter, r *http.Request) {
	_ = newForwarded(r).req.URL.Query().Get("forwarded")

	b := newBoth()
	b.req = r
	_ = b.req.URL.Query().Get("both")

	p := wrapped{r}
	_ = p.req.URL.Query().Get("wrapped")

	a := &addressed{}
	a.req, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	slot := &a.req
	*slot = r
	_ = a.req.URL.Query().Get("addressed")

	s := source{req: r}
	c := converted(s)
	c.req, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	_ = converted(s).req.URL.Query().Get("converted")

	loose := struct{ held *http.Request }{held: r}
	var n anonymous = loose
	n.held, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	_ = n.held.URL.Query().Get("anonymous")

	var named renamed = aliasing{r}
	named.kept, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	_ = named.kept.URL.Query().Get("aliased")

	e := &exported{}
	e.Req, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	_ = e.Req.URL.Query().Get("exported")

	target := r.URL.String()
	late := &reassigned{}
	late.req, _ = http.NewRequest("GET", target, nil)
	target = "https://example.org"
	_ = late.req.URL.Query().Get("reassigned")

	origin := r.URL.String()
	handed := origin
	far := &reassigned{}
	far.req, _ = http.NewRequest("GET", handed, nil)
	origin = "https://example.org"
	_ = far.req.URL.Query().Get("chained")
	_, _ = target, origin

	l := &looped{}
	for _, target := range []string{r.URL.String()} {
		l.req, _ = http.NewRequest("GET", target, nil)
		_ = l.req.URL.Query().Get("ranged")
	}

	f := &filled{}
	var built string
	fill(&built, r.URL.String())
	f.req, _ = http.NewRequest("GET", built, nil)
	_ = f.req.URL.Query().Get("filled")
	w.WriteHeader(204)
}

func answered(w http.ResponseWriter, r *http.Request) {
	did, err := http.DefaultClient.Do(r)
	if err != nil {
		return
	}
	_ = did.Request.URL.Query().Get("done")
	read, err := http.ReadResponse(bufio.NewReader(r.Body), r)
	if err != nil {
		return
	}
	_ = read.Request.URL.Query().Get("read")
	got, err := http.Get(r.URL.String())
	if err != nil {
		return
	}
	_ = got.Request.URL.Query().Get("fetched")
	again, err := http.Get("http://billing.internal/invoices")
	if err != nil {
		return
	}
	again, err = http.DefaultClient.Do(r)
	if err != nil {
		return
	}
	_ = again.Request.URL.Query().Get("reused")
	page := r.URL.String()
	refetched, err := http.Get(page)
	if err != nil {
		return
	}
	page = "https://example.org"
	_ = refetched.Request.URL.Query().Get("refetched")
	_ = page
	w.WriteHeader(204)
}

type copied struct{ req *http.Request }

func copies(w http.ResponseWriter, r *http.Request) {
	out, _ := http.NewRequest("GET", "http://billing.internal/invoices", nil)
	out.URL.RawQuery = r.URL.RawQuery
	c := &copied{req: out}
	// Accepted limitation: both forward the caller's key, and only the one read from the field is documented.
	_ = c.req.URL.Query().Get("field")
	_ = out.URL.Query().Get("local")
	w.WriteHeader(204)
}

type fetcher interface{ Fetch(string) string }

type origin struct{ url string }

type settings struct{ url string }

func acrossPackages(w http.ResponseWriter, r *http.Request) {
	a := &across.Written{}
	a.Base = r.URL.String()
	_ = a.Page()
	_ = (&across.Literal{Base: r.URL.String() + "&v=1"}).Page()
	from := origin{url: r.URL.String()}
	var f fetcher = &across.Fetched{}
	_ = f.Fetch(from.url)
	o := across.Open()
	o.Req().URL.RawQuery = r.URL.RawQuery
	_ = o.Page()
	_ = (&across.Filled{}).Page(r.URL.RawQuery)
	p := across.Replace()
	overwritten.Restore(p, r)
	_ = p.Page()
	w.WriteHeader(204)
}

func settled(w http.ResponseWriter, r *http.Request) {
	to := settings{url: "http://billing.internal"}
	_ = (&across.Configured{Base: to.url}).Page()
	w.WriteHeader(204)
}

func remote(w http.ResponseWriter, r *http.Request) {
	_ = derived.Dial(r.URL.String()).Page()
	w.WriteHeader(204)
}

func fixed(w http.ResponseWriter, r *http.Request) {
	f := &derived.Fixed{}
	f.Use("http://billing.internal/invoices")
	_ = f.Page()
	w.WriteHeader(204)
}

func main() {
	server := &built.Server{}
	http.HandleFunc("GET /built", server.Sent)
	http.HandleFunc("GET /unbuilt", server.Incoming)
	http.HandleFunc("GET /generic", generic.Handle)
	http.HandleFunc("GET /sent", sent)
	http.HandleFunc("GET /responses", responses)
	http.HandleFunc("GET /incoming", incoming)
	http.HandleFunc("GET /answered", answered)
	http.HandleFunc("GET /copies", copies)
	http.HandleFunc("GET /latest", latest.Handle)
	http.HandleFunc("GET /mocked", mocked.Handle)
	http.HandleFunc("GET /excluded", excluded.Handle)
	http.HandleFunc("GET /overwritten", overwritten.Handle)
	http.HandleFunc("GET /swapped", swapped.Handle)
	http.HandleFunc("GET /across", acrossPackages)
	http.HandleFunc("GET /settled", settled)
	http.HandleFunc("GET /bound", bound.Bound)
	http.HandleFunc("GET /unbound", bound.Unbound)
	http.HandleFunc("GET /unmatched", bound.Unmatched)
	http.HandleFunc("GET /logged", bound.Logged)
	http.HandleFunc("GET /unread", bound.Unread)
	http.HandleFunc("GET /remote", remote)
	http.HandleFunc("GET /fixed", fixed)
	http.HandleFunc("GET /derived", derived.Forward)
	http.HandleFunc("GET /configured", derived.Configured)
	_ = http.ListenAndServe(":0", nil)
}
