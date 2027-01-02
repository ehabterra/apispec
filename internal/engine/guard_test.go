// Copyright 2027 Ehab Terra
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

package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ehabterra/apispec/internal/guard"
)

// program writes a module of one main.go into a temporary directory.
func program(t *testing.T, main string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"go.mod": "module probe\n\ngo 1.24\n", "main.go": "package main\n\nimport (\n\t\"encoding/json\"\n\t\"net/http\"\n)\n\nvar _ = json.Marshal\n\n" + main} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runConfig(dir string) *EngineConfig {
	config := DefaultEngineConfig()
	config.InputDir = dir
	return config
}

// handlers is a program of n routes that reply through one helper.
func handlers(n int) string {
	var b strings.Builder
	b.WriteString("type Item struct{ Name string }\n\nfunc reply(w http.ResponseWriter, v any) { json.NewEncoder(w).Encode(v) }\n\n")
	for i := range n {
		fmt.Fprintf(&b, "func h%d(w http.ResponseWriter, r *http.Request) { reply(w, Item{}) }\n", i)
	}
	b.WriteString("\nfunc main() {\n")
	for i := range n {
		fmt.Fprintf(&b, "\thttp.HandleFunc(\"GET /r%d\", h%d)\n", i, i)
	}
	b.WriteString("}\n")
	return b.String()
}

// Programs built to grow without end. Each ends, with a document or with the
// guard's error, well before the test's own limit (#1298).
func TestProgramsThatGrowEnd(t *testing.T) {
	var doubling strings.Builder
	doubling.WriteString("type Pair[A, B any] struct {\n\tA A\n\tB B\n}\n\nfunc f0[A, B any](w http.ResponseWriter, a A, b B) { json.NewEncoder(w).Encode(Pair[A, B]{a, b}) }\n")
	const levels = 7
	for i := 1; i <= levels; i++ {
		fmt.Fprintf(&doubling, "func f%d[A, B any](w http.ResponseWriter, a A, b B) {\n\tf%d(w, Pair[A, B]{a, b}, b)\n\tf%d(w, a, Pair[B, A]{b, a})\n}\n", i, i-1, i-1)
	}
	fmt.Fprintf(&doubling, "\nfunc main() {\n\thttp.HandleFunc(\"GET /x\", func(w http.ResponseWriter, r *http.Request) { f%d(w, 1, \"\") })\n}\n", levels)

	for name, source := range map[string]string{
		"generic helpers that double": doubling.String(),
		"recursive closures": `func main() {
	var a, b func(http.ResponseWriter, *http.Request, int)
	a = func(w http.ResponseWriter, r *http.Request, n int) { b(w, r, n); b(w, r, n+1); a(w, r, n) }
	b = func(w http.ResponseWriter, r *http.Request, n int) { a(w, r, n); json.NewEncoder(w).Encode(n) }
	http.HandleFunc("GET /x", func(w http.ResponseWriter, r *http.Request) { a(w, r, 0) })
}
`,
		"routers in loops": `func mount(m *http.ServeMux, depth int) {
	for i := 0; i < depth; i++ {
		sub := http.NewServeMux()
		for j := 0; j < depth; j++ {
			mount(sub, depth-1)
		}
		m.Handle("/a/", http.StripPrefix("/a", sub))
		m.Handle("/b/", sub)
		m = sub
	}
	m.HandleFunc("GET /x", func(http.ResponseWriter, *http.Request) {})
}

func main() {
	m := http.NewServeMux()
	mount(m, 1<<20)
	http.ListenAndServe(":0", m)
}
`,
		"types that contain themselves": `type Tree[T any] struct {
	Value    T
	Left     *Tree[T]
	Children []Tree[T]
	Next     map[string]*Tree[T]
}

func main() {
	http.HandleFunc("GET /x", func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(Tree[int]{}) })
}
`,
	} {
		t.Run(name, func(t *testing.T) {
			config := runConfig(program(t, source))
			config.Timeout = 15 * time.Second
			config.MaxMemory = 2 << 30
			began := time.Now()
			_, err := NewEngine(config).GenerateOpenAPI()
			var stopped *guard.Error
			if err != nil && !errors.As(err, &stopped) {
				t.Fatal(err)
			}
			took := time.Since(began)
			t.Logf("ended in %s: %v", took, err)
			if took > config.Timeout+10*time.Second {
				t.Errorf("took %s", took)
			}
		})
	}
}

// The work of a run grows in proportion to the program.
func TestWorkIsProportional(t *testing.T) {
	work := func(n int) int {
		engine := NewEngine(runConfig(program(t, handlers(n))))
		doc, err := engine.GenerateOpenAPI()
		if err != nil || len(doc.Paths) != n {
			t.Fatalf("%v", err)
		}
		return engine.GetExpansionStats().NodesMaterialized
	}
	small, large := work(40), work(160)
	if small == 0 || large > 6*small {
		t.Errorf("4 times the program took %d nodes, against %d", large, small)
	}
}

// A cancel that comes during the last step still ends a metadata-only run.
func TestCancelBeforeReturning(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	config := runConfig(program(t, handlers(1)))
	config.Context = ctx
	config.OnPhase = func(phase string, _ time.Duration) {
		if strings.HasPrefix(phase, "router model built") {
			cancel()
		}
	}
	meta, err := NewEngine(config).GenerateMetadataOnly()
	if meta != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, %v", meta != nil, err)
	}
}

// What runs on the context returns its own error when that is cancelled, and can
// do so before the watcher has seen it (#1332). Such an error is the stop; one
// of a run that was not stopped stays as it is.
func TestErrorOfACancelledRun(t *testing.T) {
	own := errors.New("failed to load filtered packages")
	for _, cancelled := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		config := runConfig(t.TempDir())
		config.Context = ctx
		err := NewEngine(config).guarded(func() error {
			if cancelled {
				cancel()
			}
			return own
		})
		cancel()
		var stop *guard.Error
		if cancelled && (!errors.As(err, &stop) || stop.Reason != guard.Cancelled || !errors.Is(err, context.Canceled)) {
			t.Errorf("cancelled: got %v, want a *guard.Error for the cancel", err)
		}
		if !cancelled && err != own {
			t.Errorf("not cancelled: got %v, want the run's own error", err)
		}
	}
}

// A cancel that lands inside a stage, not at its boundary, is seen by the
// loops of that stage.
func TestCancelInsideStages(t *testing.T) {
	dir := program(t, handlers(300))
	for stage, after := range map[string]string{
		"reading the code":     "framework dependencies",
		"building the tree":    "router model built",
		"mapping the document": "tracker tree ready",
	} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var at time.Time
			config := runConfig(dir)
			config.Context = ctx
			config.OnPhase = func(phase string, _ time.Duration) {
				if strings.HasPrefix(phase, after) {
					time.AfterFunc(5*time.Millisecond, func() {
						at = time.Now()
						cancel()
					})
				}
			}
			_, err := NewEngine(config).GenerateOpenAPI()
			var stopped *guard.Error
			if err == nil {
				t.Skip("the run ended before the cancel")
			}
			if !errors.As(err, &stopped) {
				t.Fatalf("the run failed: %v", err)
			}
			if took := time.Since(at); took > time.Second {
				t.Errorf("returned %s after the cancel", took)
			}
			t.Log(err)
		})
	}
}

// A run is cancelled at every stage, and returns within a second of it.
func TestCancelAtEveryStage(t *testing.T) {
	dir := program(t, handlers(20))
	before := runtime.NumGoroutine()
	for after, stage := range map[string]string{
		"":                          "loading packages",
		"loaded":                    "loading packages",
		"framework dependencies":    "reading the code",
		"metadata generated":        "reading the code",
		"resolved call graph built": "building the resolved call graph",
		"router model built":        "building the router model",
		"tracker tree ready":        "building the tree",
		"spec mapped":               "mapping the document",
	} {
		t.Run(stage+" "+after, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var at time.Time
			config := runConfig(dir)
			config.Context = ctx
			config.ResolveCallGraph = true
			config.OnPhase = func(phase string, _ time.Duration) {
				if after != "" && strings.HasPrefix(phase, after) {
					at = time.Now()
					cancel()
				}
			}
			if after == "" {
				at = time.Now()
				cancel()
			}
			doc, err := NewEngine(config).GenerateOpenAPI()
			var stopped *guard.Error
			if doc != nil || !errors.As(err, &stopped) || !errors.Is(err, context.Canceled) {
				t.Fatalf("got %v, %v", doc != nil, err)
			}
			if took := time.Since(at); took > time.Second {
				t.Errorf("returned %s after the cancel", took)
			}
			t.Log(err)
		})
	}
	// The watcher, the model and what `go list` needed are gone.
	for end := time.Now().Add(5 * time.Second); runtime.NumGoroutine() > before; {
		if time.Now().After(end) {
			stacks := make([]byte, 1<<20)
			t.Fatalf("%d goroutines, was %d\n%s", runtime.NumGoroutine(), before, stacks[:runtime.Stack(stacks, true)])
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestLimitsStopARun(t *testing.T) {
	dir := program(t, handlers(2))
	for reason, limit := range map[guard.Reason]func(*EngineConfig){
		guard.TimeLimit:   func(c *EngineConfig) { c.Timeout = time.Nanosecond },
		guard.MemoryLimit: func(c *EngineConfig) { c.MaxMemory = 1 },
	} {
		config := runConfig(dir)
		limit(config)
		var told *guard.Error
		config.OnStop = func(e *guard.Error) { told = e }
		meta, err := NewEngine(config).GenerateMetadataOnly()
		var stopped *guard.Error
		if meta != nil || !errors.As(err, &stopped) || stopped.Reason != reason || told == nil || told.Reason != reason {
			t.Errorf("reason %d: %v", reason, err)
		}
	}
}

// A guard belongs to a run: one that is stopped does not stop another.
func TestTwoRunsAtOnce(t *testing.T) {
	dir := program(t, handlers(30))
	var wg sync.WaitGroup
	var stoppedErr, otherErr error
	var paths int
	wg.Go(func() {
		config := runConfig(dir)
		config.Timeout = time.Millisecond
		_, stoppedErr = NewEngine(config).GenerateOpenAPI()
	})
	wg.Go(func() {
		config := runConfig(dir)
		config.Timeout, config.MaxMemory = -1, math.MaxUint64
		engine := NewEngine(config)
		doc, err := engine.GenerateOpenAPI()
		if otherErr = err; err == nil {
			paths = len(doc.Paths)
			_ = engine.GetMetadata().StringPool.GetString(1) // readable after the run
		}
	})
	wg.Wait()
	if stoppedErr == nil || otherErr != nil || paths != 30 {
		t.Errorf("%v / %v / %d paths", stoppedErr, otherErr, paths)
	}
}
