package main

import (
	"flag"
	"fmt"
	"iter"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
)

func h(w http.ResponseWriter, r *http.Request) {}

type opts struct {
	base   string
	quiet  bool
	limits [3]int
	names  iter.Seq[string]
	next   http.Handler
	table  map[string]string
}

func load() opts {
	f := opts{base: os.Getenv("BASE"), quiet: len(os.Args) > 1}
	return f
}

// parts is called twice with the same arguments and returns more than text.
func parts(m *http.ServeMux) (opts, bool) {
	return opts{
		names: slices.Values([]string{"n1", "n2"}), next: http.StripPrefix("/p", m),
		table: map[string]string{"k": "/tk"}, limits: [3]int{1, 2, 3},
	}, true
}

// many reads more things than one remembered call may depend on.
func many(all []string, last string) string {
	n := 0
	for _, a := range all {
		n += len(a)
	}
	return "/" + last + strconv.Itoa(n)
}

type path string

func (p path) under(s string) path { return p + path(s) }

type visitor func(path) visitor

func walk(m *http.ServeMux) visitor {
	return func(p path) visitor { m.HandleFunc(string(p), h); return walk(m) }
}

func main() {
	m := http.NewServeMux()

	for range 2 {
		o, ok := parts(m)
		if !ok {
			return
		}
		for n := range o.names {
			m.HandleFunc("/"+n, h)
		}
		m.HandleFunc(o.table["k"]+strconv.Itoa(o.limits[1]), h)
	}

	c := load()
	if !c.quiet {
		m.HandleFunc("/loud", h)
	}
	m.HandleFunc(c.base+"/based", h)
	m.HandleFunc(fmt.Sprintf("%s/%v/fmt", c.base, any(c.base)), h)
	where := "/w1"
	if c.quiet {
		where = "/w2"
	}
	m.HandleFunc(where, h)
	m.HandleFunc(string(path("/typed").under("/x")), h)
	walk(m)("/visit/1")("/visit/2")

	var all []string
	for i := 0; i < 300; i++ {
		all = append(all, "ab")
	}
	m.HandleFunc(many(all, "sum"), h)
	m.HandleFunc(many(all, "sum"), h)

	step := 0
	for strings.Contains(os.Getenv("STEPS"), strconv.Itoa(step)) {
		step += 3
		step -= 1
	}
	m.HandleFunc("/step/"+strconv.Itoa(-step), h)

	shared := http.NewServeMux()
	shared.HandleFunc("/shared", h)
	for i := range 3 {
		p := "/at" + strconv.Itoa(i)
		m.Handle(p+"/", http.StripPrefix(p, shared))
	}

	fs := flag.NewFlagSet("x", flag.ExitOnError)
	fs.Usage = func() {
		m.HandleFunc("/usage", h)
	}
	if err := fs.Parse(os.Args[1:]); err != nil {
		return
	}
	srv := http.Server{Handler: m}
	srv.ListenAndServe()
}
