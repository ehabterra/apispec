package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

const tagKey = "tag"

type server struct{}

type filter struct {
	Form map[string][]string
}

func values(r *http.Request, k string) []string {
	if r.Form == nil {
		_ = r.ParseMultipartForm(1 << 20)
	}
	if v, ok := r.Form[k]; ok {
		return v
	}
	return nil
}

func list(w http.ResponseWriter, r *http.Request) {
	_ = values(r, "status")
	w.WriteHeader(204)
}

func twice(w http.ResponseWriter, r *http.Request) {
	_ = values(r, "first")
	_ = values(r, tagKey)
	w.WriteHeader(204)
}

func inline(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query()["label"]
	_ = r.Form["state"][0]
	for range r.PostForm[tagKey] {
	}
}

func postedOnGet(w http.ResponseWriter, r *http.Request) {
	_ = r.PostForm["posted"]
	w.WriteHeader(204)
}

func formAndPosted(w http.ResponseWriter, r *http.Request) {
	_ = r.PostForm["both"]
	_ = r.Form["both"]
	_ = r.PostForm["mixed"]
	_ = r.URL.Query()["mixed"]
	w.WriteHeader(204)
}

type note struct {
	Text string `json:"text"`
}

func postedWithJSON(w http.ResponseWriter, r *http.Request) {
	var n note
	_ = json.NewDecoder(r.Body).Decode(&n)
	_ = r.PostForm["posted"]
	_ = r.Form["form"]
	w.WriteHeader(204)
}

func tags(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.WriteHeader(200)
	case http.MethodPost:
		_ = r.PostForm["tags"]
		w.WriteHeader(201)
	case http.MethodDelete:
		w.WriteHeader(204)
	}
}

func fromFirst(in, out *http.Request) []string {
	out.Form["first_only"] = []string{"1"}
	return in.Form["first_only"]
}

func writesOther(w http.ResponseWriter, r *http.Request) {
	out, _ := http.NewRequest("GET", "http://example.com", nil)
	out.Form = url.Values{}
	_ = fromFirst(r, out)
	w.WriteHeader(204)
}

func writesThenReads(r *http.Request, k string) []string {
	r.Form["internal"] = []string{"1"}
	return r.Form[k]
}

func writtenByHelper(w http.ResponseWriter, r *http.Request) {
	_ = writesThenReads(r, "internal")
	_ = writesThenReads(r, "external")
	w.WriteHeader(204)
}

func calledDirectly(w http.ResponseWriter, r *http.Request) {
	_ = r.Form["called"]
	w.WriteHeader(204)
}

func warmUp(w http.ResponseWriter) {
	out, _ := http.NewRequest("GET", "http://example.com", nil)
	calledDirectly(w, out)
}

func submit(w http.ResponseWriter, r *http.Request) {
	_, _ = r.PostForm["ids"]
	_ = r.URL.Query()["page"]
	w.WriteHeader(204)
}

func (s *server) queried(r *http.Request, k string) []string {
	return r.URL.Query()[k]
}

func (s *server) direct(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query()["direct"]
	w.WriteHeader(204)
}

func (s *server) method(w http.ResponseWriter, r *http.Request) {
	_ = s.queried(r, "owner")
	w.WriteHeader(204)
}

func accessorFirst(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query().Get("q")
	_ = r.FormValue("sort")
	_ = r.URL.Query()["q"]
	_ = r.Form["sort"]
}

func indexFirst(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query()["q"]
	_ = r.Form["sort"]
	_ = r.URL.Query().Get("q")
	_ = r.FormValue("sort")
}

func put(r *http.Request, k, v string) {
	r.Form[k] = []string{v}
}

func lowered(r *http.Request, k string) []string {
	k = strings.ToLower(k)
	return r.Form[k]
}

func writes(w http.ResponseWriter, r *http.Request) {
	r.Form["written"] = []string{"1"}
	_ = r.Form["written"]
	r.PostForm["appended"] = append(r.PostForm["appended"], "1")
	delete(r.Form, "deleted")
	if len(r.Form["counted"]) > 0 {
		w.WriteHeader(204)
	}
	put(r, "stored", "1")
	for _, r.Form["ranged"] = range [][]string{{"1"}} {
	}
}

func concatenated(w http.ResponseWriter, r *http.Request) {
	_ = values(r, "sub"+tagKey)
	_ = values(r, "a"+("b"+"c"))
	_ = values(r, ""+"plain")
	_ = values(r, "run"+mutableKey)
	_ = values(r, "header"+r.Header.Get("X"))
}

var mutableKey = "mutable"

func unknown(w http.ResponseWriter, r *http.Request) {
	localKey := "local"
	_ = values(r, mutableKey)
	_ = values(r, localKey)
	_ = r.URL.Query()[mutableKey]
	_ = r.URL.Query()[localKey]
	_ = lowered(r, "Mixed")
	_ = values(r, r.Method)
	out, _ := http.NewRequest("GET", "http://example.com", nil)
	_ = out.Form["outbound"]
	local := url.Values{}
	_ = local["local"]
	q := r.URL.Query()
	_ = q["aliased"]
	f := filter{}
	_ = f.Form["own"]
}

func wrapped() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = r.URL.Query()["closure"]
	}
}

func second(in, r *http.Request, k string) []string {
	return r.Form[k]
}

func secondQuery(in, r *http.Request, k string) []string {
	return r.URL.Query()[k]
}

func forwarded(r *http.Request, k string) []string {
	return values(r, k)
}

func both(a, b *http.Request) {
	_ = a.Form["left"]
	_ = b.URL.Query()["right"]
}

func outgoing(w http.ResponseWriter, r *http.Request) {
	out, _ := http.NewRequest("GET", "http://example.com", nil)
	_ = values(out, "form")
	_ = (&server{}).queried(out, "query")
	_ = forwarded(out, "forwarded")
}

func derived(w http.ResponseWriter, r *http.Request) {
	out, _ := http.NewRequestWithContext(r.Context(), "GET", "http://example.com", nil)
	_ = values(out, "context")
	_ = (&server{}).queried(out, "context_query")
	copied, _ := http.NewRequest(r.Method, r.URL.String(), nil)
	_ = values(copied, "copied")
}

func cloned(w http.ResponseWriter, r *http.Request) {
	_ = values(r.Clone(r.Context()), "cloned")
	c := r.Clone(r.Context())
	_ = (&server{}).queried(c, "cloned_query")
}

func pair(w http.ResponseWriter, r *http.Request) {
	out, _ := http.NewRequest("GET", "http://example.com", nil)
	_ = second(out, r, "second_in")
	_ = second(r, out, "second_out")
	_ = secondQuery(out, r, "second_query_in")
	_ = secondQuery(r, out, "second_query_out")
	both(r, out)
}

func shared(w http.ResponseWriter, r *http.Request) {
	out, _ := http.NewRequest("GET", "http://example.com", nil)
	_ = values(out, "theirs")
	_ = values(r, "ours")
	_ = forwarded(r, "passed")
}

func adapt(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { h(w, r) }
}

func adapted(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query()["adapted"]
}

type handler struct{}

func (handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.URL.Query()["served"]
	_ = values(r, "helped")
}

type Base struct {
	Req   *http.Request
	Other *http.Request
}

func (b *Base) Strings(key string) []string {
	if v, ok := b.Req.Form[key]; ok {
		return v
	}
	return nil
}

func (b *Base) Posted(key string) []string {
	return b.Req.PostForm[key]
}

func (b *Base) Queried(key string) []string {
	return b.Req.URL.Query()[key]
}

func (b *Base) Request() *http.Request {
	return b.Req
}

type APIContext struct{ *Base }

func fields(w http.ResponseWriter, r *http.Request) {
	ctx := &APIContext{Base: &Base{Req: r}}
	_ = ctx.Strings("form")
	_ = ctx.Queried("queried")
	_ = ctx.Posted("posted")
	_ = ctx.Req.Form["direct"]
	_ = ctx.Request().Form["returned"]
	w.WriteHeader(204)
}

func fieldsPosted(w http.ResponseWriter, r *http.Request) {
	b := &Base{Req: r}
	_ = b.Posted("posted")
	w.WriteHeader(204)
}

func fieldWrites(w http.ResponseWriter, r *http.Request) {
	b := &Base{Req: r, Other: r}
	b.Req.Form["written"] = []string{"1"}
	_ = b.Req.Form["written"]
	_ = b.Other.Form["written"]
	b.Request().Form["returned"] = []string{"1"}
	_ = b.Request().Form["returned"]
	b.Other.Form["kept"] = []string{"1"}
	_ = b.Req.Form["kept"]
	w.WriteHeader(204)
}

func fieldOutgoing(w http.ResponseWriter, r *http.Request) {
	out, _ := http.NewRequest("GET", "http://example.com", nil)
	b := &Base{Req: out}
	_ = b.Req.FormValue("accessor")
	_ = b.Strings("helper")
	_ = b.Req.Form["direct"]
	w.WriteHeader(204)
}

func indexed(r *http.Request, k string) []string { return r.Form[k] }

func posted(r *http.Request, k string) []string { return r.PostForm[k] }

func count(v []string) int { return len(v) }

func same(v []string) []string { return v }

func counted(r *http.Request, k string) int { return count(indexed(r, k)) }

func relayed(r *http.Request, k string) []string { return same(same(indexed(r, k))) }

func nestedArgument(w http.ResponseWriter, r *http.Request) {
	_ = count(indexed(r, "labels"))
	w.WriteHeader(204)
}

func nestedDeep(w http.ResponseWriter, r *http.Request) {
	_ = count(same(same(indexed(r, "deep"))))
	w.WriteHeader(204)
}

func nestedHelpers(w http.ResponseWriter, r *http.Request) {
	_ = count(relayed(r, "forwarded"))
	_ = counted(r, "returned")
	w.WriteHeader(204)
}

func (s *server) nestedMethod(w http.ResponseWriter, r *http.Request) {
	_ = count(s.queried(r, "owner"))
	w.WriteHeader(204)
}

func nestedCondition(w http.ResponseWriter, r *http.Request) {
	if count(indexed(r, "condition")) > 0 {
		w.WriteHeader(204)
	}
}

func nestedRange(w http.ResponseWriter, r *http.Request) {
	for range same(indexed(r, "ranged")) {
	}
	w.WriteHeader(204)
}

func nestedTwice(w http.ResponseWriter, r *http.Request) {
	_ = count(indexed(r, "left"))
	_ = count(indexed(r, "right"))
	_ = count(indexed(r, "left"))
	w.WriteHeader(204)
}

func nestedPosted(w http.ResponseWriter, r *http.Request) {
	_ = count(posted(r, "ids"))
	w.WriteHeader(204)
}

func nestedOutgoing(w http.ResponseWriter, r *http.Request) {
	out, _ := http.NewRequest("GET", "http://example.com", nil)
	_ = count(indexed(out, "sent"))
	w.WriteHeader(204)
}

func nestedExpression(w http.ResponseWriter, r *http.Request) {
	_ = len(indexed(r, "length"))
	_ = count(append([]string{}, indexed(r, "spread")...))
	w.WriteHeader(204)
}

func main() {
	s := &server{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /list", list)
	mux.HandleFunc("GET /twice", twice)
	mux.HandleFunc("GET /inline", inline)
	mux.HandleFunc("POST /submit", submit)
	mux.HandleFunc("GET /writes-other", writesOther)
	mux.HandleFunc("GET /written-by-helper", writtenByHelper)
	mux.HandleFunc("GET /called-directly", calledDirectly)
	mux.HandleFunc("GET /posted", postedOnGet)
	mux.HandleFunc("GET /both", formAndPosted)
	mux.HandleFunc("POST /both", formAndPosted)
	mux.HandleFunc("POST /json", postedWithJSON)
	mux.HandleFunc("/tags", tags)
	mux.HandleFunc("GET /method", s.method)
	mux.HandleFunc("GET /direct", s.direct)
	mux.HandleFunc("GET /accessor-first", accessorFirst)
	mux.HandleFunc("GET /index-first", indexFirst)
	mux.HandleFunc("GET /writes", writes)
	mux.HandleFunc("GET /unknown", unknown)
	mux.HandleFunc("GET /concatenated", concatenated)
	mux.HandleFunc("GET /wrapped", wrapped())
	mux.HandleFunc("GET /literal", func(w http.ResponseWriter, r *http.Request) {
		_ = r.URL.Query()["literal"]
	})
	mux.HandleFunc("GET /outgoing", outgoing)
	mux.HandleFunc("GET /derived", derived)
	mux.HandleFunc("GET /cloned", cloned)
	mux.HandleFunc("GET /pair", pair)
	mux.HandleFunc("GET /shared", shared)
	mux.HandleFunc("GET /adapted", adapt(adapted))
	mux.Handle("GET /served", handler{})
	mux.HandleFunc("GET /fields", fields)
	mux.HandleFunc("POST /fields-posted", fieldsPosted)
	mux.HandleFunc("GET /field-writes", fieldWrites)
	mux.HandleFunc("GET /field-outgoing", fieldOutgoing)
	mux.HandleFunc("GET /nested", nestedArgument)
	mux.HandleFunc("GET /nested-deep", nestedDeep)
	mux.HandleFunc("GET /nested-helpers", nestedHelpers)
	mux.HandleFunc("GET /nested-method", s.nestedMethod)
	mux.HandleFunc("GET /nested-condition", nestedCondition)
	mux.HandleFunc("GET /nested-range", nestedRange)
	mux.HandleFunc("GET /nested-twice", nestedTwice)
	mux.HandleFunc("POST /nested-posted", nestedPosted)
	mux.HandleFunc("GET /nested-expression", nestedExpression)
	mux.HandleFunc("GET /nested-outgoing", nestedOutgoing)
	_ = http.ListenAndServe(":8080", mux)
}
