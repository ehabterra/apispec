package main

import (
	"flag"
	"net/http"
	"os"
	"path"
	"strings"
	"time"
)

// Paths that are not known in the source: each hole says where its text is from.

type config struct{ Prefix, Late string }

type loader interface{ Load() string }

type file struct{ name string }

func (f file) Load() string { b, _ := os.ReadFile(f.name); return string(b) }

var (
	base = flag.String("base", "/v1", "")
	late string
	conf config
)

func h(w http.ResponseWriter, r *http.Request) {}

func (c *config) setLate() { c.Late = "/never"; late = "/never" }

func load() config { return config{Prefix: os.Getenv("PREFIX")} }

func on(m *http.ServeMux, p string) { m.HandleFunc(p+"/on", h) }

func pick(l loader) string {
	if l == nil {
		return "/none"
	}
	return "/" + l.Load()
}

func main() {
	flag.Parse()
	m := http.NewServeMux()
	conf = load()
	m.HandleFunc(*base+"/flag", h)
	m.HandleFunc(conf.Prefix+"/field", h)
	m.HandleFunc("/late"+late+conf.Late, h)
	on(m, "/"+strings.ToLower(os.Args[0]))
	m.HandleFunc(pick(file{"x"})+"/load", h)
	m.HandleFunc("/time/"+time.Now().Format("2006"), h)
	m.HandleFunc(path.Join("/join", strings.Repeat("a", 2), "../b"), h)
	for i, p := range strings.SplitN("/s1,/s2,/s3", ",", 2) {
		if i == 0 {
			m.HandleFunc(p, h)
		}
	}
	for _, p := range strings.Split(os.Getenv("LIST"), ",") {
		m.HandleFunc("/list/"+p, h)
	}
	host, _ := os.Hostname()
	func() { m.HandleFunc("/host/"+host, h) }()
	http.ListenAndServe(":0", m)
}
