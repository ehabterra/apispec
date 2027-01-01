package main

import "net/http"

type Writer interface {
	http.ResponseWriter
	http.Flusher
}

type Base struct {
	Resp http.ResponseWriter
	Own  Writer
	Req  *http.Request
	hdr  func() http.Header
}

type Context struct{ *Base }

func (b *Base) RespHeader() http.Header           { return b.Resp.Header() }
func (b *Base) TwoHops() http.Header              { return b.RespHeader() }
func (b *Base) OwnHeader() http.Header            { return b.Own.Header() }
func (b *Base) ReqHeader() http.Header            { return b.Req.Header }
func headerOf(w http.ResponseWriter) http.Header  { return w.Header() }
func requestHeaderOf(r *http.Request) http.Header { return r.Header }
func same(h http.Header) http.Header              { return h }

func (Base) Headers(r *http.Request) http.Header { return r.Header }
func Headers() http.Header                       { return out.Header() }

var out http.ResponseWriter

func shadowed(*http.Request) http.Header { return out.Header() }
func hdr() http.Header                   { return out.Header() }

func (b *Base) Either(out bool) http.Header {
	if out {
		return b.Resp.Header()
	}
	return b.Req.Header
}

func typed[T any](_ *http.Request, w http.ResponseWriter) http.Header { return w.Header() }

func pair[K, V any](_ *http.Request, w http.ResponseWriter) http.Header { return w.Header() }

func deferred(b *Base) (h http.Header) {
	defer func() { h = b.Req.Header }()
	return b.Resp.Header()
}

func (b *Base) Deferred() (h http.Header) {
	defer func() { h = b.Req.Header }()
	return b.Resp.Header()
}

func read(h http.Header) string { return h.Get("X-Passed") }

func (b *Base) Total(ctx *Context) {
	_ = b.RespHeader().Get("X-Method")
	_ = b.RespHeader().Values("X-Values")
	_ = b.TwoHops().Get("X-Two-Hops")
	_ = b.OwnHeader().Get("X-Own-Interface")
	_ = ctx.RespHeader().Get("X-Promoted")
	_ = headerOf(b.Resp).Get("X-Function")
	_ = b.Either(true).Get("X-Either")
	h := b.RespHeader()
	_ = h.Get("X-Variable")
	_ = read(b.RespHeader())
	one := typed[int](b.Req, b.Resp)
	_ = one.Get("X-Typed")
	two := pair[int, string](b.Req, b.Resp)
	_ = two.Get("X-Typed-Pair")

	_ = b.ReqHeader().Get("X-Req-Method")
	_ = requestHeaderOf(b.Req).Get("X-Req-Function")
	_ = same(b.Req.Header).Get("X-Req-Same")
	_ = b.hdr().Get("X-Func-Field")
	_ = Base.Headers(Base{}, b.Req).Get("X-Method-Expression")
	_ = deferred(b).Get("X-Deferred-Function")
	_ = b.Deferred().Get("X-Deferred-Method")
}

func local(r *http.Request) {
	shadowed := func(r *http.Request) http.Header { return r.Header }
	_ = shadowed(r).Get("X-Shadowed")
	v := shadowed(r)
	_ = v.Get("X-Shadowed-Variable")
}

func newContext(_ *http.Request, b *Base) *Context { return &Context{Base: b} }

func items(w Writer, r *http.Request) {
	b := &Base{Resp: w, Own: w, Req: r, hdr: func() http.Header { return r.Header }}
	b.Total(newContext(r, b))
	local(r)
}

func main() {
	http.HandleFunc("GET /items", func(w http.ResponseWriter, r *http.Request) {
		items(w.(Writer), r)
	})
	_ = shadowed(nil)
	_ = hdr()
	_ = Headers()
	_ = http.ListenAndServe(":8080", nil)
}
