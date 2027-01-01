package main

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

func h(w http.ResponseWriter, r *http.Request) {}

type level int

const (
	low level = iota + 1
	mid
	high
)

func (l level) String() string { return [...]string{"", "low", "mid", "high"}[l] }

var errStop = errors.New("stop")

func step(i int) error {
	if i > 1 {
		return errStop
	}
	return nil
}

type opt struct {
	debug, trace bool
	max          level
	hook         func(string) string
	next         *opt
}

type byKey struct{ a, b string }

func (o opt) with(f func(*opt)) opt { f(&o); return o }

func main() {
	r := chi.NewRouter()
	o := opt{max: mid, next: &opt{trace: true}}.with(func(o *opt) { o.debug = !o.debug })
	if o.debug == true {
		r.Get("/debug", h)
	}
	if !o.trace && o.next.trace {
		r.Get("/next-trace", h)
	}
	if o.next.next == nil || o.next.next.trace {
		r.Get("/no-next", h)
	}
	for l := low; l <= high; l++ {
		if l <= o.max {
			r.Get("/le/"+l.String(), h)
		}
		if l >= o.max {
			r.Get("/ge/"+l.String(), h)
		}
	}
	for i := 0; ; i++ {
		if err := step(i); err != nil {
			if errors.Is(err, errStop) || err == errStop {
				r.Get("/stopped", h)
			}
			break
		}
		r.Get("/step/"+strconv.Itoa(i), h)
	}
	var x, y any = "same", "same"
	if x == y {
		r.Get("/same", h)
	}
	if x != nil {
		r.Get("/not-nil", h)
	}
	if x == any(1) {
		r.Get("/never", h)
	}
	m := map[byKey]string{{"a", "b"}: "/struct-key"}
	r.Get(m[byKey{"a", "b"}], h)
	sw := map[bool]string{true: "/yes", false: "/no"}
	r.Get(sw[o.debug], h)
	ps := [][]string{{"/s1", "/s2"}, {"/s3"}}
	for _, row := range ps {
		for i := range row {
			r.Get(row[i], h)
		}
	}
	list := []string{"/c1", "/c2", "/c3", "/c4"}
	cut := append([]string(nil), list[1:3]...)
	cut = append(cut, list[0], list[len(list)-1])
	for _, p := range cut {
		r.Get(p, h)
	}
	if o.hook != nil {
		r.Get(o.hook("x"), h)
	}
	switch f := any(r).(type) {
	case http.Handler:
		_ = f
		r.Get("/is-handler", h)
	}
	_ = chi.Walk(r, func(m, p string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		println("RT", m, p)
		return nil
	})
	http.ListenAndServe("256.0.0.1:0", r)
}
