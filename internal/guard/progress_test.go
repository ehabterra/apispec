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
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// A run that goes on says what it is doing: once it has taken long enough, then
// when its stage changes and after a while without news.
func TestProgressIsTold(t *testing.T) {
	var told []string
	g := &Guard{limits: Limits{
		Timeout: time.Hour, progressAfter: time.Minute, progressEvery: 5 * time.Minute,
		OnProgress: func(stage string, elapsed, timeout time.Duration) {
			if timeout != time.Hour {
				t.Errorf("timeout %s", timeout)
			}
			told = append(told, stage+" "+elapsed.String())
		},
	}}
	var said progress
	at := func(d time.Duration) {
		g.report(&said, d)
		for g.telling.Load() { // told on a goroutine of its own
			runtime.Gosched()
		}
	}
	at(59 * time.Second)
	at(time.Minute)
	at(2 * time.Minute)
	g.Stage("reading")
	at(3 * time.Minute)
	at(7 * time.Minute)
	at(8 * time.Minute)
	g.stopped.Store(true)
	at(30 * time.Minute)
	want := []string{"starting 1m0s", "reading 3m0s", "reading 8m0s"}
	if !slices.Equal(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
}

// The watcher tells it, and a callback that panics does not end the watching.
func TestProgressFromTheWatcher(t *testing.T) {
	told := make(chan string, 1)
	g := start(context.Background(), Limits{
		progressAfter: time.Nanosecond, progressEvery: time.Nanosecond,
		OnProgress: func(stage string, _, timeout time.Duration) {
			if timeout != DefaultTimeout {
				t.Errorf("timeout %s", timeout)
			}
			select {
			case told <- stage:
			default:
			}
			panic("a callback of the caller")
		},
	}, heldMemory, time.Millisecond)
	defer g.Close()
	g.Stage("mapping")
	for range 2 {
		select {
		case <-told:
		case <-time.After(time.Minute):
			t.Fatal("nothing was told")
		}
	}
}

// A callback that does not return, on a stalled pipe for one, takes nothing from
// the guard: the run is still stopped at its time limit and closed, and no
// second call is made while the first is held.
func TestProgressThatBlocks(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	var calls atomic.Int32
	entered := make(chan struct{})
	g := start(context.Background(), Limits{
		Timeout:       2 * time.Second,
		progressAfter: time.Nanosecond, progressEvery: time.Nanosecond,
		OnProgress: func(string, time.Duration, time.Duration) {
			if calls.Add(1) == 1 {
				close(entered)
			}
			<-release
		},
	}, heldMemory, time.Millisecond)
	// The stop counts only once the callback is held.
	select {
	case <-entered:
	case <-time.After(time.Minute):
		t.Fatal("nothing was told")
	}
	if g.Stopped() {
		t.Fatal("stopped before the callback was held")
	}
	select {
	case <-g.Context().Done():
	case <-time.After(time.Minute):
		t.Fatal("the run was not stopped")
	}
	closed := make(chan struct{})
	go func() {
		g.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(time.Minute):
		t.Fatal("Close waited for the callback")
	}
	if n := calls.Load(); n != 1 {
		t.Errorf("%d calls while the first was held", n)
	}
}
