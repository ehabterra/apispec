// Copyright 2026 Ehab Terra
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Command routerscore compares the router model with what the engine documents
// and with the routes a program really serves.
//
//	routerscore DIR...                 print the model's routes of each project
//	routerscore -truth FILE -root DIR  score both against a list of served routes
//	routerscore -compare DIR...        list where the model and the engine differ
//
// A line of FILE is "PROJECT VERB PATH" with an optional last word GUARD (the
// auth middleware runs) or OPEN (it does not).
package main

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime/pprof"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/tools/go/packages"

	"gopkg.in/yaml.v3"

	"github.com/ehabterra/apispec/internal/engine"
	"github.com/ehabterra/apispec/internal/routermodel"
	"github.com/ehabterra/apispec/internal/spec"
)

var (
	notes   = flag.Bool("notes", false, "print what the model could not follow")
	truth   = flag.String("truth", "", "file of served routes")
	root    = flag.String("root", ".", "directory that holds the projects of the truth file")
	compare = flag.Bool("compare", false, "compare with the engine")
	doc     = flag.String("doc", "", "with -compare: an OpenAPI document to compare with, instead of running the engine")
	verbose = flag.Bool("v", false, "list every difference")
	cost    = flag.String("cost", "", "run only the engine, with the model \"on\" or \"off\", and print its phases and the document's checksum")
	guard   = flag.String("guard", "^auth$", "names of the middleware that counts as a guard")
)

func main() {
	log.SetFlags(0)
	prof := flag.String("cpuprofile", "", "write a CPU profile")
	flag.Parse()
	if *prof != "" {
		f, err := os.Create(*prof)
		if err != nil {
			log.Fatal(err)
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			log.Fatal(err)
		}
		defer pprof.StopCPUProfile()
	}
	switch {
	case *cost != "":
		for _, dir := range flag.Args() {
			doc, err := generate(dir, *cost == "on")
			if err != nil {
				log.Fatal(dir, " ", err)
			}
			b, err := yaml.Marshal(doc)
			if err != nil {
				log.Fatal(err)
			}
			fmt.Printf("%x %s\n", sha256.Sum256(b), dir)
		}
	case *truth != "":
		score()
	case *compare:
		for _, dir := range flag.Args() {
			compareOne(dir)
		}
	default:
		for _, dir := range flag.Args() {
			printOne(dir)
		}
	}
}

func model(dir string) (*routermodel.Result, error) {
	pkgs, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax | packages.NeedModule}, "./...")
	if err != nil {
		return nil, err
	}
	return routermodel.Analyze(pkgs), nil
}

func printOne(dir string) {
	start := time.Now()
	res, err := model(dir)
	if err != nil {
		log.Fatal(dir, " ", err)
	}
	for _, r := range res.Routes {
		verbs := strings.Join(r.Verbs, ",")
		if verbs == "" {
			verbs = "ANY"
		}
		var mw []string
		for _, l := range r.Middleware {
			mw = append(mw, "["+strings.Join(l, " ")+"]")
		}
		fmt.Printf("%s %s %s %s %s:%d %s\n", verbs, r.Path, strings.Join(mw, "|"), r.Handler, filepath.Base(r.Pos.Filename), r.Pos.Line, strings.TrimSpace(r.Unknown+map[bool]string{true: " UNSERVED"}[r.Unserved]))
	}
	if *notes {
		for _, n := range res.Notes {
			fmt.Printf("note %s:%d %s\n", n.Pos.Filename, n.Pos.Line, n.Text)
		}
	}
	log.Printf("%s: %d routes, %d notes, %d instructions, %v", dir, len(res.Routes), len(res.Notes), res.Instrs, time.Since(start).Round(time.Millisecond))
}

// ---- comparing ----

// A set holds "VERB shape" -> how the route is guarded: "GUARD", "OPEN" or "?".
type set map[string]string

var (
	param   = regexp.MustCompile(`:[^/]+|\*[^/]*|\{\}`)
	docable = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD"}
)

// shape ignores the names of parameters, as the gin route check does.
func shape(p string) string {
	if p == "" {
		p = "/"
	}
	// echo's Static serves "/files*"; the documents write "/files/{path}".
	if n := len(p) - 1; n > 0 && p[n] == '*' && p[n-1] != '/' {
		p = p[:n] + "/*"
	}
	return param.ReplaceAllString(braces(p), "{}")
}

// braces empties each {name:pattern}; a pattern can hold braces of its own.
func braces(p string) string {
	var b strings.Builder
	depth := 0
	for _, r := range p {
		if r == '}' && depth > 0 {
			depth--
		}
		if depth == 0 {
			b.WriteRune(r)
		}
		if r == '{' {
			depth++
		}
	}
	return b.String()
}

func (s set) add(verb, p, g string) {
	k := verb + " " + shape(p)
	if old, ok := s[k]; ok && old != g {
		g = "?"
	}
	s[k] = g
}

// modelSet splits the model's answer into routes it is sure of and patterns for
// those with a part that is not known.
func modelSet(res *routermodel.Result) (known set, unsure map[string]*regexp.Regexp) {
	known, unsure = set{}, map[string]*regexp.Regexp{}
	isGuard := regexp.MustCompile(*guard)
	for _, r := range res.Routes {
		with, without := false, false
		for _, l := range r.Middleware {
			if slices.ContainsFunc(l, isGuard.MatchString) {
				with = true
			} else {
				without = true
			}
			with, without = with || slices.Contains(l, "?"), without || slices.Contains(l, "?")
		}
		g := "OPEN"
		if with && without {
			g = "?"
		} else if with {
			g = "GUARD"
		}
		verbs := r.Verbs
		if len(verbs) == 0 {
			verbs = []string{"ANY"}
		}
		for _, v := range verbs {
			if r.Unknown != "" || strings.Contains(v, "{") {
				k := v + " " + r.Path
				parts := param.Split(braces(r.Path), -1)
				for i := range parts {
					parts[i] = regexp.QuoteMeta(parts[i])
				}
				verb := v
				if v == "ANY" || strings.Contains(v, "{") {
					verb = "[A-Z]+"
				}
				unsure[k] = regexp.MustCompile("^" + verb + " " + strings.ReplaceAll(strings.Join(parts, ".*"), "/.*/", "/(.*/)?") + "$")
				continue
			}
			known.add(v, r.Path, g)
		}
	}
	return known, unsure
}

// document reads the routes of an OpenAPI file.
func document(file string) (set, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var d struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	s := set{}
	for p, ops := range d.Paths {
		for v, op := range ops {
			if v = strings.ToUpper(v); slices.Contains(docable, v) {
				g := "OPEN"
				if m, ok := op.(map[string]any); ok && m["security"] != nil {
					g = "GUARD"
				}
				s.add(v, p, g)
			}
		}
	}
	return s, nil
}

func generate(dir string, withModel bool) (*spec.OpenAPISpec, error) {
	cfg := engine.DefaultEngineConfig()
	cfg.InputDir = dir
	cfg.RouterModel = withModel
	if _, err := os.Stat(filepath.Join(dir, "c.yaml")); err == nil {
		cfg.ConfigFile = filepath.Join(dir, "c.yaml")
	}
	return engine.NewEngine(cfg).GenerateOpenAPI()
}

func engineSet(dir string) (set, error) {
	if *doc != "" {
		return document(*doc)
	}
	out, err := generate(dir, false)
	if err != nil {
		return nil, err
	}
	s := set{}
	for p, item := range out.Paths {
		ops := map[string]*spec.Operation{"GET": item.Get, "POST": item.Post, "PUT": item.Put, "PATCH": item.Patch, "DELETE": item.Delete, "OPTIONS": item.Options, "HEAD": item.Head}
		for _, v := range docable {
			if op := ops[v]; op != nil {
				g := "OPEN"
				if op.Security != nil && len(*op.Security) > 0 {
					g = "GUARD"
				}
				s.add(v, p, g)
			}
		}
	}
	return s, nil
}

func (s set) has(verb, shape string) (string, bool) {
	g, ok := s[verb+" "+shape]
	if !ok {
		g, ok = s["ANY "+shape]
	}
	if !ok && verb == "ANY" { // documented under one verb
		for _, v := range docable {
			if g, ok = s[v+" "+shape]; ok {
				break
			}
		}
	}
	return g, ok
}

func sorted[V any](m map[string]V) (out []string) {
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type tally struct {
	truth, mainRight, right                                 int
	mainMissed, fixed, fixedUnsure                          int // routes main misses
	lostUnsure, lost                                        int // routes main has right
	mainWrong, wrong, unsure, alone, mainAlone              int // answers the program does not serve
	guards, mainGuard, guardRight, guardUnsure, guardsWrong int
	lines                                                   []string
}

func (t *tally) plus(o tally) {
	t.truth += o.truth
	t.mainRight += o.mainRight
	t.right += o.right
	t.mainMissed += o.mainMissed
	t.fixed += o.fixed
	t.fixedUnsure += o.fixedUnsure
	t.lostUnsure += o.lostUnsure
	t.lost += o.lost
	t.mainWrong += o.mainWrong
	t.wrong += o.wrong
	t.unsure += o.unsure
	t.alone += o.alone
	t.mainAlone += o.mainAlone
	t.guards += o.guards
	t.mainGuard += o.mainGuard
	t.guardRight += o.guardRight
	t.guardUnsure += o.guardUnsure
	t.guardsWrong += o.guardsWrong
}

func score() {
	raw, err := os.ReadFile(*truth)
	if err != nil {
		log.Fatal(err)
	}
	served := map[string]set{}
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || f[0] == "#" || f[1] == "SOURCE" || f[1] == "CRASHED" {
			continue
		}
		if served[f[0]] == nil {
			served[f[0]] = set{}
		}
		g := ""
		if len(f) > 3 {
			g = f[3]
		}
		served[f[0]].add(f[1], f[2], g)
	}
	names := sorted(served)
	results := make([]tally, len(names))
	var wg sync.WaitGroup
	slot := make(chan bool, 4)
	for i, n := range names {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slot <- true
			defer func() { <-slot }()
			results[i] = scoreOne(n, foldAny(served[n]))
		}()
	}
	wg.Wait()
	var all tally
	for i, n := range names {
		r := results[i]
		all.plus(r)
		if *verbose && len(r.lines) > 0 {
			fmt.Println("==", n)
			for _, l := range r.lines {
				fmt.Println("  ", l)
			}
		}
	}
	pct := func(a, b int) string {
		if b == 0 {
			return "-"
		}
		return fmt.Sprintf("%.1f%%", 100*float64(a)/float64(b))
	}
	fmt.Printf("projects %d, served routes %d\n", len(names), all.truth)
	fmt.Printf("%-42s %8s %8s\n", "", "main", "model")
	fmt.Printf("%-42s %8d %8d\n", "right verb and path", all.mainRight, all.right)
	fmt.Printf("%-42s %8d %8d\n", "answers the run did not show", all.mainWrong, all.wrong)
	fmt.Printf("%-42s %8d %8d\n", "  of these, the other one disagrees", all.mainAlone, all.alone)
	fmt.Printf("%-42s %8s %8d\n", "answers marked not known", "", all.unsure)
	fmt.Printf("%-42s %8d %8d\n", fmt.Sprintf("guard right (of %d)", all.guards), all.mainGuard, all.guardRight)
	fmt.Printf("%-42s %8s %8d\n", "guard marked not known", "", all.guardUnsure)
	fmt.Printf("routes main misses: %d; model right %d (%s), marked not known %d, silent %d\n", all.mainMissed, all.fixed, pct(all.fixed, all.mainMissed), all.fixedUnsure, all.mainMissed-all.fixed-all.fixedUnsure)
	fmt.Printf("routes main has right: %d; model lost %d: marked not known %d (%s), silent %d (%s)\n", all.mainRight, all.lost+all.lostUnsure, all.lostUnsure, pct(all.lostUnsure, all.mainRight), all.lost, pct(all.lost, all.mainRight))
}

// foldAny turns a path served under every verb into one ANY route.
func foldAny(s set) set {
	out := set{}
	for _, k := range sorted(s) {
		verb, p, _ := strings.Cut(k, " ")
		all := true
		for _, v := range append([]string{"CONNECT", "TRACE"}, docable...) {
			if _, ok := s[v+" "+p]; !ok {
				all = false
			}
		}
		if all {
			out["ANY "+p] = s[k]
		} else if slices.Contains(docable, verb) {
			out[k] = s[k]
		}
	}
	return out
}

func scoreOne(name string, served set) (t tally) {
	dir := filepath.Join(*root, name)
	res, err := model(dir)
	if err != nil {
		log.Fatal(name, " ", err)
	}
	known, unsure := modelSet(res)
	doc, err := engineSet(dir)
	if err != nil {
		t.lines = append(t.lines, "engine: "+err.Error())
	}
	for _, k := range sorted(served) {
		verb, p, _ := strings.Cut(k, " ")
		t.truth++
		mg, inMain := doc.has(verb, p)
		g, inModel := known.has(verb, p)
		maybe := slices.ContainsFunc(sorted(unsure), func(u string) bool {
			return unsure[u].MatchString(k) || verb == "ANY" && unsure[u].MatchString("GET "+p)
		})
		if inMain {
			t.mainRight++
		} else {
			t.mainMissed++
		}
		switch {
		case inModel:
			t.right++
			if !inMain {
				t.fixed++
			}
		case inMain && maybe:
			t.lostUnsure++
			t.lines = append(t.lines, "not known, main right: "+k)
		case inMain:
			t.lost++
			t.lines = append(t.lines, "LOST, main right: "+k)
		case maybe:
			t.fixedUnsure++
			t.lines = append(t.lines, "not known, main wrong: "+k)
		default:
			t.lines = append(t.lines, "missing in both: "+k)
		}
		if want := served[k]; want == "GUARD" || want == "OPEN" {
			t.guards++
			if inMain && mg == want {
				t.mainGuard++
			}
			switch {
			case inModel && g == want:
				t.guardRight++
			case inModel && g == "?":
				t.guardUnsure++
			default:
				t.guardsWrong++
				t.lines = append(t.lines, "guard: "+k+" is "+want+", model "+g)
			}
		}
	}
	for _, k := range sorted(known) {
		verb, p, _ := strings.Cut(k, " ")
		if _, ok := served.has(verb, p); !ok && (verb == "ANY" || slices.Contains(docable, verb)) {
			t.wrong++
			if _, ok := doc.has(verb, p); ok {
				t.lines = append(t.lines, "model and main: "+k)
			} else {
				t.alone++
				t.lines = append(t.lines, "MODEL ONLY: "+k)
			}
		}
	}
	for _, k := range sorted(doc) {
		verb, p, _ := strings.Cut(k, " ")
		if _, ok := served.has(verb, p); !ok {
			t.mainWrong++
			if _, ok := known.has(verb, p); !ok {
				t.mainAlone++
				t.lines = append(t.lines, "MAIN ONLY: "+k)
			}
		}
	}
	t.unsure = len(unsure)
	for _, k := range sorted(unsure) {
		t.lines = append(t.lines, "model not known: "+k)
	}
	return t
}

func compareOne(dir string) {
	start := time.Now()
	res, err := model(dir)
	if err != nil {
		log.Fatal(dir, " ", err)
	}
	took := time.Since(start)
	known, unsure := modelSet(res)
	doc, err := engineSet(dir)
	if err != nil {
		log.Fatal(dir, " ", err)
	}
	both, held := 0, 0
	var lines []string
	for _, k := range sorted(doc) {
		verb, p, _ := strings.Cut(k, " ")
		if _, ok := known.has(verb, p); ok {
			both++
		} else if slices.ContainsFunc(sorted(unsure), func(u string) bool { return unsure[u].MatchString(k) }) {
			held++
			if !strings.Contains(p, "{}") || !strings.HasPrefix(p, "/{}") {
				lines = append(lines, "with a hole: "+k)
			}
		} else {
			lines = append(lines, "main only:  "+k)
		}
	}
	for _, k := range sorted(known) {
		verb, p, _ := strings.Cut(k, " ")
		if _, ok := doc.has(verb, p); !ok {
			lines = append(lines, "model only: "+k)
		}
	}
	for _, k := range sorted(unsure) {
		lines = append(lines, "not known:  "+k)
	}
	log.Printf("%d instructions, %v", res.Instrs, took.Round(time.Millisecond))
	if *notes {
		for _, n := range res.Notes {
			fmt.Printf("note %s:%d %s\n", n.Pos.Filename, n.Pos.Line, n.Text)
		}
	}
	fmt.Printf("== %s: both %d, only with a part not known %d, engine %d, model %d + %d not known\n", filepath.Base(dir), both, held, len(doc), len(known), len(unsure))
	for _, l := range lines {
		fmt.Println("  ", l)
	}
}
