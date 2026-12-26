package built

import (
	"context"
	"net/http"

	"sentrequestfield/foreign"
)

type builder interface{ plain() *http.Request }

type Server struct {
	held    *http.Request
	other   builder
	factory func() *http.Request
}

func (s *Server) plain() *http.Request {
	req, _ := http.NewRequest("GET", "http://billing.internal/invoices", nil)
	return req
}

func (s *Server) tuple() (*http.Request, error) {
	return http.NewRequest("GET", "http://billing.internal/invoices", nil)
}

func (s *Server) checked(ctx context.Context) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "http://billing.internal/invoices", nil)
	if err != nil {
		return nil, err
	}
	return req, nil
}

func (s *Server) stored() *http.Request {
	s.held, _ = http.NewRequest("GET", "http://billing.internal/invoices", nil)
	return s.held
}

func (s *Server) to(target string) *http.Request {
	req, _ := http.NewRequest("GET", target, nil)
	return req
}

func (s *Server) wrap(target string) *http.Request { return s.to(target) }

func (s *Server) named(target string) *http.Request {
	req, _ := http.NewRequest("GET", target, nil)
	return req
}

func (s *Server) relay(target string) *http.Request { return s.named(target) }

func (s *Server) either(r *http.Request) *http.Request {
	if r.Method == "GET" {
		return r
	}
	return s.plain()
}

func (s *Server) traced(r *http.Request) *http.Request {
	return s.plain().WithContext(r.Context())
}

func (s *Server) Sent(w http.ResponseWriter, r *http.Request) {
	a := s.plain()
	_ = a.URL.Query().Get("local")
	_ = a.Header.Get("X-Sent")
	b, err := s.tuple()
	if err != nil {
		return
	}
	_ = b.URL.Query().Get("tuple")
	c, err := s.checked(context.Background())
	if err != nil {
		return
	}
	_ = c.URL.Query().Get("checked")
	d := s.stored()
	_ = d.URL.Query().Get("stored")
	s.held = s.plain()
	_ = s.held.URL.Query().Get("field")
	e := s.relay("http://billing.internal/invoices")
	_ = e.URL.Query().Get("wrapped")
	_ = s.plain().URL.Query().Get("direct")
	w.WriteHeader(204)
}

func (s *Server) read(target string) {
	req := s.to(target)
	_ = req.URL.Query().Get("through")
}

func (s *Server) Incoming(w http.ResponseWriter, r *http.Request) {
	a := s.either(r)
	_ = a.URL.Query().Get("either")
	b := s.to(r.URL.String())
	_ = b.URL.Query().Get("handed")
	c := s.wrap(r.URL.String())
	_ = c.URL.Query().Get("nested")
	s.read(r.URL.String())
	d := s.other.plain()
	_ = d.URL.Query().Get("abstract")
	e := s.factory()
	_ = e.URL.Query().Get("valued")
	f := foreign.Build()
	_ = f.URL.Query().Get("foreign")
	g := s.traced(r)
	_ = g.URL.Query().Get("traced")
	for _, target := range []string{r.URL.String()} {
		h := s.to(target)
		_ = h.URL.Query().Get("ranged")
	}
	i := s.plain()
	if r.Method == "GET" {
		i = r
	} else {
		i = s.plain()
	}
	_ = i.URL.Query().Get("swappedin")
	j := s.plain()
	j.URL = r.URL
	_ = j.URL.Query().Get("replaced")
	k := s.plain()
	k.URL.RawQuery = r.URL.RawQuery
	_ = k.URL.Query().Get("copied")
	l := s.plain()
	*l.URL = *r.URL
	_ = l.URL.Query().Get("pointed")
	m := s.plain()
	m.Header["X-Kept"] = r.Header["X-Kept"]
	_ = m.Header.Get("X-Kept")
	w.WriteHeader(204)
}
