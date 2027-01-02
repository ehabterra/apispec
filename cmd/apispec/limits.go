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

package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/ehabterra/apispec/internal/guard"
)

// stoppedExitCode is what a run ends with that a limit or a signal stopped:
// not 1, which is a run that failed, and not strictExitCode, which is a run
// that finished.
const stoppedExitCode = 4

// backstopAfter is how long a stopped run may take to return before the process
// ends without it. It is longer than the five seconds go/packages gives an
// interrupted `go list` before it kills it.
const backstopAfter = 8 * time.Second

// byteSize is a size flag such as 8GB.
type byteSize uint64

func (b *byteSize) String() string {
	if *b == 0 {
		return ""
	}
	return guard.FormatBytes(uint64(*b))
}

func (b *byteSize) Set(value string) error {
	n, err := guard.ParseBytes(value)
	*b = byteSize(n)
	return err
}

// progressMessage is the line of a run that takes long: where it is, and when it
// is given up.
func progressMessage(stage string, elapsed, timeout time.Duration) string {
	message := fmt.Sprintf("still working: %s, %s so far", stage, elapsed.Round(time.Second))
	if timeout > 0 {
		message += fmt.Sprintf("; stops after %s, see --timeout", timeout)
	}
	return message
}

// stopMessage is what the user is told of a stopped run, with what to do about
// it.
func stopMessage(stopped *guard.Error) string {
	switch stopped.Reason {
	case guard.TimeLimit:
		return stopped.Error() + ". --timeout raises the limit"
	case guard.MemoryLimit:
		return stopped.Error() + ". --max-memory raises the limit"
	default:
		return stopped.Error()
	}
}

// runLimits is what the command does around a run that only the owner of the
// process may do: take the signals, set the collector's limit, and leave when a
// stopped run does not return.
type runLimits struct {
	release func()
	done    chan struct{}
}

// startLimits fills in the context and the stop callback of config.
func startLimits(config *CLIConfig) *runLimits {
	ctx, release := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// A second Ctrl+C is not caught, so it ends the process at once.
	context.AfterFunc(ctx, release)
	limits := &runLimits{release: release, done: make(chan struct{})}
	config.context = ctx
	// To stderr: stdout may be where the document goes.
	config.onProgress = func(stage string, elapsed, timeout time.Duration) {
		fmt.Fprintln(os.Stderr, progressMessage(stage, elapsed, timeout))
	}
	config.onStop = func(stopped *guard.Error) {
		go limits.backstop(stopped, backstopAfter, os.Exit)
	}

	most := uint64(config.MaxMemory)
	if most == 0 {
		most = guard.DefaultMaxMemory()
	}
	// The collector works harder as the limit comes near, so that garbage does
	// not count against the run. A GOMEMLIMIT of the user's own stays.
	if most < math.MaxInt64 && os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(int64(most / 20 * 19))
	}
	return limits
}

// backstop ends the process if the run has not returned in time: some code did
// not poll the guard.
func (l *runLimits) backstop(stopped *guard.Error, after time.Duration, exit func(int)) {
	select {
	case <-l.done:
	case <-time.After(after):
		log.Printf("%s. The run did not end in %s, so the process is ending", stopMessage(stopped), after)
		exit(stoppedExitCode)
	}
}

// ended says the run has returned; signals do what they did before.
func (l *runLimits) ended() {
	close(l.done)
	l.release()
}
