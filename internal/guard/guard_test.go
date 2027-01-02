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

package guard

import (
	"context"
	"errors"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"
)

// spin polls until the guard unwinds it, and returns the run's error.
func spin(t *testing.T, g *Guard, poll func()) (err error) {
	t.Helper()
	defer g.Recover(&err)
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		poll()
		runtime.Gosched()
	}
	t.Fatal("the guard did not stop the loop")
	return nil
}

func TestStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	used := func() uint64 { return 2 << 30 }
	for name, c := range map[string]struct {
		parent context.Context
		limits Limits
		reason Reason
		says   string
	}{
		"cancelled": {ctx, Limits{}, Cancelled, "it was cancelled"},
		"time":      {context.Background(), Limits{Timeout: time.Millisecond}, TimeLimit, "the time limit of 1ms"},
		"memory":    {context.Background(), Limits{Timeout: -1, MaxMemory: 1 << 30}, MemoryLimit, "the memory limit of 1GB"},
	} {
		t.Run(name, func(t *testing.T) {
			g := start(c.parent, c.limits, used, time.Millisecond)
			defer g.Close()
			g.Stage("mapping the document")
			g.At("route GET /x")
			err := spin(t, g, g.Check)
			var stopped *Error
			if !errors.As(err, &stopped) || stopped.Reason != c.reason {
				t.Fatalf("got %v", err)
			}
			want := "the run was stopped while mapping the document (route GET /x): "
			if !strings.HasPrefix(err.Error(), want) || !strings.Contains(err.Error(), c.says) {
				t.Errorf("message: %s", err)
			}
			if got := errors.Is(err, context.Canceled); got != (c.reason == Cancelled) {
				t.Errorf("errors.Is(Canceled) = %v", got)
			}
			if !g.Stopped() || g.Context().Err() == nil {
				t.Error("the flag and the context must say it is over")
			}
		})
	}
}

func TestSync(t *testing.T) {
	run := func(g *Guard) (err error) {
		defer g.Recover(&err)
		g.Sync()
		return nil
	}
	g := start(context.Background(), Limits{}, heldMemory, time.Hour)
	if err := run(g); err != nil {
		t.Fatal(err)
	}
	g.started = time.Now().Add(-2 * DefaultTimeout)
	if err := run(g); err == nil || !strings.Contains(err.Error(), "time limit") {
		t.Errorf("got %v", err)
	}
	g.Close()

	// The memory is read at once: the watcher here would take an hour.
	g = start(context.Background(), Limits{MaxMemory: 1 << 30}, func() uint64 { return 2 << 30 }, time.Hour)
	if err := run(g); err == nil || !strings.Contains(err.Error(), "memory limit") {
		t.Errorf("got %v", err)
	}
	g.Close()

	ctx, cancel := context.WithCancel(context.Background())
	g = Start(ctx, Limits{})
	defer g.Close()
	cancel()
	if err := run(g); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestPlaceAndHalt(t *testing.T) {
	g := Start(context.Background(), Limits{})
	defer g.Close()
	g.At("file a.go")
	g.Stage("building the router model")
	g.Abort("never") // not stopped yet
	g.Halt()
	err := spin(t, g, func() { g.Abort("function f") })
	var stopped *Error
	if !errors.As(err, &stopped) || stopped.Place != "function f" || stopped.Reason != Cancelled {
		t.Errorf("got %v", err)
	}
}

func TestRecoverPassesOtherThings(t *testing.T) {
	g := Start(context.Background(), Limits{})
	defer g.Close()

	own := errors.New("its own error")
	run := func() (err error) {
		defer g.Recover(&err)
		return own
	}
	if err := run(); err != own {
		t.Errorf("an error of the run was replaced: %v", err)
	}
	var told []Reason
	g.limits.OnStop = func(e *Error) { told = append(told, e.Reason) }
	g.stop(TimeLimit, nil)
	g.stop(MemoryLimit, nil) // the first reason stays
	if len(told) != 1 || told[0] != TimeLimit {
		t.Errorf("OnStop: %v", told)
	}
	var stopped *Error
	if err := run(); !errors.As(err, &stopped) || stopped.Reason != TimeLimit {
		t.Errorf("an error after a stop is the stop: %v", err)
	}

	other := Start(context.Background(), Limits{})
	defer other.Close()
	other.Halt()
	for _, thrown := range []func(){func() { panic("boom") }, other.Check} {
		func() {
			defer func() {
				r := recover()
				if r == nil {
					t.Error("the panic was swallowed")
				}
				if r != "boom" && !Is(r) {
					t.Errorf("recovered %v", r)
				}
			}()
			var err error
			defer g.Recover(&err)
			thrown()
		}()
	}
}

func TestNilGuardNeverStops(t *testing.T) {
	var g *Guard
	g.Check()
	g.Abort("x")
	g.Sync()
	g.Stage("x")
	g.At("x")
	g.Halt()
	g.Close()
	if g.Stopped() || g.Context() == nil || Is("x") {
		t.Error("a nil guard must do nothing")
	}
}

func TestCloseLeavesNothing(t *testing.T) {
	before := runtime.NumGoroutine()
	for range 50 {
		g := Start(context.Background(), Limits{})
		g.Halt()
		g.Close()
		if g.Stopped() {
			t.Fatal("a closed guard must not stop readers of the result")
		}
	}
	for end := time.Now().Add(time.Second); runtime.NumGoroutine() > before; {
		if time.Now().After(end) {
			t.Fatalf("goroutines: %d, was %d", runtime.NumGoroutine(), before)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestMemory(t *testing.T) {
	runtime.GC()
	if heldMemory() == 0 {
		t.Error("no memory held")
	}
	if threeQuarters(0) != math.MaxUint64 || threeQuarters(8<<30) != 6<<30 {
		t.Error("threeQuarters")
	}
	if DefaultMaxMemory() == 0 {
		t.Error("no default")
	}
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		if physicalMemory() < 1<<28 {
			t.Errorf("physical memory: %d", physicalMemory())
		}
	}
	const info = "MemFree: 1 kB\nMemTotal:       1000 kB\n"
	for name, tc := range map[string]struct {
		files map[string]string
		want  uint64
	}{
		"no group":       {map[string]string{}, 1024000},
		"no limit":       {map[string]string{"/proc/self/cgroup": "0::/\n", "/sys/fs/cgroup/memory.max": "max\n"}, 1024000},
		"at the root":    {map[string]string{"/proc/self/cgroup": "0::/\n", "/sys/fs/cgroup/memory.max": "2048\n"}, 2048},
		"above the host": {map[string]string{"/proc/self/cgroup": "0::/\n", "/sys/fs/cgroup/memory.max": "9999999999\n"}, 1024000},
		"of the process": {map[string]string{"/proc/self/cgroup": "0::/a/b\n", "/sys/fs/cgroup/a/b/memory.max": "4096\n", "/sys/fs/cgroup/a/memory.max": "max\n"}, 4096},
		"of one above":   {map[string]string{"/proc/self/cgroup": "0::/a/b\n", "/sys/fs/cgroup/a/b/memory.max": "max\n", "/sys/fs/cgroup/a/memory.max": "2048\n"}, 2048},
		"version 1":      {map[string]string{"/proc/self/cgroup": "5:cpu:/x\n4:memory:/a\n", "/sys/fs/cgroup/memory/a/memory.limit_in_bytes": "8192\n"}, 8192},
	} {
		tc.files["/proc/meminfo"] = info
		if got := linuxMemory(func(file string) string { return tc.files[file] }); got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}
	if linuxMemory(func(string) string { return "" }) != 0 {
		t.Error("linuxMemory with nothing told")
	}
}

// A caller that meets a stop another one is making waits for it.
func TestSyncWaitsForAStopUnderWay(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	g := start(context.Background(), Limits{MaxMemory: 1, OnStop: func(*Error) {
		close(entered)
		<-release
	}}, func() uint64 { return 2 }, time.Millisecond)
	defer g.Close()
	<-entered
	result := make(chan error, 1)
	go func() {
		var err error
		defer func() { result <- err }()
		defer g.Recover(&err)
		g.Sync()
	}()
	select {
	case err := <-result:
		t.Fatalf("Sync returned while the stop was under way: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-result; err == nil {
		t.Error("Sync passed a stop")
	}
}

func TestBytes(t *testing.T) {
	for in, want := range map[string]uint64{"8GB": 8 << 30, "8gib": 8 << 30, "1.5 G": 3 << 29, "512MB": 512 << 20, "2KB": 2048, "1TB": 1 << 40, "100B": 100, "7": 7} {
		if got, err := ParseBytes(in); err != nil || got != want {
			t.Errorf("ParseBytes(%q) = %d, %v", in, got, err)
		}
	}
	for _, in := range []string{"0.5B", "1e-99GB", "", "GB", "-1GB", "0", "nan", "8XB", "1e30GB"} {
		if _, err := ParseBytes(in); err == nil {
			t.Errorf("ParseBytes(%q) was accepted", in)
		}
	}
	for n, want := range map[uint64]string{12: "12B", 2048: "2KB", 3 << 29: "1.5GB", 1 << 40: "1TB"} {
		if got := FormatBytes(n); got != want {
			t.Errorf("FormatBytes(%d) = %s", n, got)
		}
	}
}
