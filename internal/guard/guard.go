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

// Package guard is the one limit on time and memory of a whole run, and the one
// way a run is cancelled.
//
// A Guard belongs to one run, never to the process: the library may run twice at
// the same time. A goroutine watches the context, the timer and the memory, and
// sets one flag. The long loops of the analysis poll that flag, and unwind by
// panicking with a private value which the run's boundary recovers and turns
// into an *Error. A panic is used because the loops are deep inside functions
// that return no error, and a partial answer must never be taken for a whole one.
package guard

import (
	"context"
	"fmt"
	"math"
	"runtime/metrics"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultTimeout is the time limit of a run that sets none. The largest projects
// measured end in a few minutes, so a run still going after it is taken for one
// that would not end; a slow machine or a far larger project raises it.
const DefaultTimeout = 15 * time.Minute

// A run that takes longer than progressAfter says that it is still working, and
// says it again when its stage changes and every progressEvery, so that a long
// run is not mistaken for a stuck one.
const (
	progressAfter = time.Minute
	progressEvery = 5 * time.Minute
)

// interval is how often memory is read. The context and the timer are not
// polled: they are acted on at once.
const interval = 250 * time.Millisecond

// Limits bounds a run. A zero field takes its default.
type Limits struct {
	// Timeout bounds the time of the run. Zero is DefaultTimeout; negative is no
	// limit.
	Timeout time.Duration
	// MaxMemory bounds the live heap and the goroutine stacks of the process, in
	// bytes. Zero is DefaultMaxMemory(); math.MaxUint64 is no limit.
	MaxMemory uint64
	// OnStop, if set, is told of the stop as it happens, on the watching
	// goroutine. A program that owns its process arms its backstop here, for
	// code that does not poll.
	OnStop func(*Error)
	// OnProgress, if set, is told what a long run is doing: the stage, the time
	// since it began and its time limit, which is negative when there is none.
	// It is called on a goroutine of its own, one call at a time: a report that
	// is due while the last is still being told is skipped. Nothing waits for
	// it, so one may still arrive just after the run has returned.
	OnProgress func(stage string, elapsed, timeout time.Duration)

	// progressAfter and progressEvery replace the constants in tests.
	progressAfter, progressEvery time.Duration
}

// DefaultMaxMemory is three quarters of the memory the process can have, and no
// limit when that cannot be found out.
func DefaultMaxMemory() uint64 {
	return threeQuarters(physicalMemory())
}

func threeQuarters(total uint64) uint64 {
	if total == 0 {
		return math.MaxUint64
	}
	return total / 4 * 3
}

// Reason says why a run was stopped.
type Reason int

// The reasons a run is stopped.
const (
	Cancelled Reason = iota + 1
	TimeLimit
	MemoryLimit
)

// Error is a run that was stopped. It has produced no document.
type Error struct {
	Reason Reason
	// Stage is the stage of the run, and Place the function, route, type or file
	// that was being read, when that is known.
	Stage, Place string
	// Timeout and MaxMemory are the limits of the run.
	Timeout   time.Duration
	MaxMemory uint64

	cause error
}

func (e *Error) Error() string {
	var why string
	switch e.Reason {
	case TimeLimit:
		why = fmt.Sprintf("it passed the time limit of %s", e.Timeout)
	case MemoryLimit:
		why = "it passed the memory limit of " + FormatBytes(e.MaxMemory)
	default:
		why = "it was cancelled"
	}
	where := e.Stage
	if e.Place != "" {
		where += " (" + e.Place + ")"
	}
	return "the run was stopped while " + where + ": " + why + "; no document was written"
}

// Unwrap gives the context's error for a cancelled run.
func (e *Error) Unwrap() error { return e.cause }

// signal is what a poll panics with.
type signal struct {
	g     *Guard
	place string
}

// Is reports that a recovered value is a stop on its way out. Code with a
// recover of its own must panic with it again.
func Is(recovered any) bool {
	_, ok := recovered.(signal)
	return ok
}

// Guard watches one run. All methods accept a nil Guard, which never stops.
type Guard struct {
	stopped      atomic.Bool
	why          atomic.Pointer[Error]
	stopping     sync.Once
	stage, place atomic.Pointer[string]

	limits   Limits
	started  time.Time
	parent   context.Context
	ctx      context.Context
	cancel   context.CancelFunc
	used     func() uint64 // the memory held; replaced by tests
	done     chan struct{}
	watching sync.WaitGroup
	telling  atomic.Bool // a call of OnProgress has not returned yet
}

// Start makes the guard of a run that begins now. Close must be called when the
// run ends.
func Start(parent context.Context, limits Limits) *Guard {
	return start(parent, limits, heldMemory, interval)
}

func start(parent context.Context, limits Limits, used func() uint64, every time.Duration) *Guard {
	if limits.Timeout == 0 {
		limits.Timeout = DefaultTimeout
	}
	if limits.MaxMemory == 0 {
		limits.MaxMemory = DefaultMaxMemory()
	}
	if limits.progressAfter == 0 {
		limits.progressAfter = progressAfter
	}
	if limits.progressEvery == 0 {
		limits.progressEvery = progressEvery
	}
	g := &Guard{limits: limits, started: time.Now(), parent: parent, used: used, done: make(chan struct{})}
	g.ctx, g.cancel = context.WithCancel(parent)
	g.watching.Add(1)
	go g.watch(every)
	return g
}

func (g *Guard) watch(every time.Duration) {
	defer g.watching.Done()
	var expired <-chan time.Time
	if g.limits.Timeout > 0 {
		timer := time.NewTimer(g.limits.Timeout)
		defer timer.Stop()
		expired = timer.C
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	var said progress
	for {
		select {
		case <-g.done:
			return
		case <-g.parent.Done():
			g.stop(Cancelled, g.parent.Err())
			return
		case <-expired:
			g.stop(TimeLimit, nil)
			return
		case <-tick.C:
			if g.used() > g.limits.MaxMemory {
				g.stop(MemoryLimit, nil)
				return
			}
			g.report(&said, time.Since(g.started))
		}
	}
}

// progress is what OnProgress was told last.
type progress struct {
	stage string
	at    time.Duration // zero until it is first told
}

// report tells OnProgress of a run that has gone on for long enough, if there is
// news: the stage changed, or it has been a while.
func (g *Guard) report(said *progress, elapsed time.Duration) {
	if g.limits.OnProgress == nil || elapsed < g.limits.progressAfter || g.stopped.Load() {
		return
	}
	stage := "starting"
	if s := g.stage.Load(); s != nil {
		stage = *s
	}
	if said.at != 0 && stage == said.stage && elapsed-said.at < g.limits.progressEvery {
		return
	}
	// The callback is the caller's code, and may block on a stalled pipe: on the
	// watching goroutine it would keep the limits from being watched.
	if !g.telling.CompareAndSwap(false, true) {
		return
	}
	*said = progress{stage, elapsed}
	tell, timeout := g.limits.OnProgress, g.limits.Timeout
	go func() {
		defer g.telling.Store(false)
		// A callback that fails must not end the program.
		defer func() { _ = recover() }()
		tell(stage, elapsed, timeout)
	}()
}

// heldMemory is the heap that survived the last collection plus the stacks: what
// the run holds, without the garbage it has not collected yet.
func heldMemory() uint64 {
	samples := []metrics.Sample{{Name: "/gc/heap/live:bytes"}, {Name: "/memory/classes/heap/stacks:bytes"}}
	metrics.Read(samples)
	return samples[0].Value.Uint64() + samples[1].Value.Uint64()
}

// stop records the first reason, raises the flag, and cancels the context so a
// started `go list` is told to end.
func (g *Guard) stop(reason Reason, cause error) {
	// A second caller waits here until the flag is up, so that the Check after
	// its own stop cannot pass.
	g.stopping.Do(func() {
		why := &Error{Reason: reason, Timeout: g.limits.Timeout, MaxMemory: g.limits.MaxMemory, cause: cause}
		g.why.Store(why)
		if g.limits.OnStop != nil {
			g.limits.OnStop(g.failure("").(*Error)) // before the flag: the run cannot have returned yet
		}
		// The context first: whoever sees the flag finds it cancelled.
		g.cancel()
		g.stopped.Store(true)
	})
}

// Halt stops whatever still polls this guard, for a run that is ending for a
// reason of its own and must not leave work behind.
func (g *Guard) Halt() {
	if g != nil {
		// The context first: whoever sees the flag finds it cancelled.
		g.cancel()
		g.stopped.Store(true)
	}
}

// Close ends the watching. The flag is lowered, so that what the run produced
// can still be read by code that polls.
func (g *Guard) Close() {
	if g == nil {
		return
	}
	close(g.done)
	g.watching.Wait()
	g.cancel()
	g.stopped.Store(false)
}

// Context is cancelled when the run is stopped. It is for what cannot poll.
func (g *Guard) Context() context.Context {
	if g == nil {
		return context.Background()
	}
	return g.ctx
}

// Stopped reports that the run must end. It is one atomic load.
func (g *Guard) Stopped() bool { return g != nil && g.stopped.Load() }

// Check unwinds the run if it must end. It is small enough to be inlined into
// the hottest loops.
func (g *Guard) Check() {
	if g != nil && g.stopped.Load() {
		panic(signal{g: g})
	}
}

// Abort is Check for a caller that can say what it was reading.
func (g *Guard) Abort(place string) {
	if g.Stopped() {
		panic(signal{g, place})
	}
}

// Sync is Check between stages: it looks at the context, the clock and the
// memory itself, so a stop is acted on even if the watcher has not come to it
// yet — a run can end between two of its readings. Reading the memory costs
// far more than a Check, so Sync is not for loops.
func (g *Guard) Sync() {
	if g == nil {
		return
	}
	if err := g.parent.Err(); err != nil {
		g.stop(Cancelled, err)
	} else if g.limits.Timeout > 0 && time.Since(g.started) > g.limits.Timeout {
		g.stop(TimeLimit, nil)
	} else if g.used() > g.limits.MaxMemory {
		g.stop(MemoryLimit, nil)
	}
	g.Check()
}

// Stage names the stage that begins.
func (g *Guard) Stage(name string) {
	if g != nil {
		g.stage.Store(&name)
		g.place.Store(nil)
	}
}

// At notes what is being read, for the message of a stop.
func (g *Guard) At(place string) {
	if g != nil {
		g.place.Store(&place)
	}
}

// Recover is deferred at the boundary of a run. It turns a stop into *err, and
// so does an error that a stop brought about, such as a `go list` that was
// killed. Any other panic goes on.
//
// An error after the caller cancelled is the stop too: what runs on the context
// can return before the watcher has raised the flag (#1332). A limit needs no
// such look, as it is recorded before the context is cancelled.
func (g *Guard) Recover(err *error) {
	if r := recover(); r != nil {
		s, ok := r.(signal)
		if !ok || s.g != g {
			panic(r)
		}
		*err = g.failure(s.place)
		return
	}
	if *err == nil {
		return
	}
	if cause := g.parent.Err(); cause != nil {
		g.stop(Cancelled, cause)
	}
	if g.why.Load() != nil {
		*err = g.failure("")
	}
}

func (g *Guard) failure(place string) error {
	why := g.why.Load()
	if why == nil { // halted, not stopped by a limit
		why = &Error{Reason: Cancelled, cause: context.Canceled}
	}
	e := *why
	if s := g.stage.Load(); s != nil {
		e.Stage = *s
	}
	if p := g.place.Load(); p != nil {
		e.Place = *p
	}
	if place != "" {
		e.Place = place
	}
	return &e
}
