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
	"math"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/ehabterra/apispec/internal/guard"
)

func TestLimitFlags(t *testing.T) {
	config, err := parseFlags([]string{"--timeout", "90s", "--max-memory", "2GB"})
	if err != nil {
		t.Fatal(err)
	}
	if config.Timeout != 90*time.Second || config.MaxMemory != 2<<30 || config.MaxMemory.String() != "2GB" {
		t.Errorf("%v %v", config.Timeout, config.MaxMemory)
	}
	config, err = parseFlags(nil)
	if err != nil || config.Timeout != guard.DefaultTimeout || config.MaxMemory != 0 || config.MaxMemory.String() != "" {
		t.Errorf("defaults: %v %v %v", config.Timeout, config.MaxMemory, err)
	}
	if _, err := parseFlags([]string{"--max-memory", "lots"}); err == nil {
		t.Error("a bad size was accepted")
	}
}

func TestStopMessage(t *testing.T) {
	for reason, flag := range map[guard.Reason]string{guard.TimeLimit: "--timeout", guard.MemoryLimit: "--max-memory", guard.Cancelled: ""} {
		got := stopMessage(&guard.Error{Reason: reason, Stage: "building the tree"})
		if !strings.Contains(got, "building the tree") || (flag != "" && !strings.Contains(got, flag)) || (flag == "" && strings.Contains(got, "--")) {
			t.Errorf("%d: %s", reason, got)
		}
	}
}

func TestBackstop(t *testing.T) {
	previous := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(previous)
	t.Setenv("GOMEMLIMIT", "")

	config := &CLIConfig{MaxMemory: 20 << 30}
	limits := startLimits(config)
	if got := debug.SetMemoryLimit(-1); got != 19<<30 {
		t.Errorf("memory limit %d", got)
	}
	var code int
	stopped := &guard.Error{Reason: guard.TimeLimit}
	limits.backstop(stopped, time.Millisecond, func(c int) { code = c })
	if code != stoppedExitCode {
		t.Errorf("a run that does not return: exit %d", code)
	}
	config.onStop(stopped) // returns at once, as the run ends below
	limits.ended()
	limits.backstop(stopped, time.Hour, func(int) { t.Error("the run had returned") })
	if config.context.Err() == nil {
		t.Error("the context must be released")
	}

	// With no limit the collector is left alone.
	debug.SetMemoryLimit(math.MaxInt64)
	startLimits(&CLIConfig{MaxMemory: math.MaxInt64}).ended()
	startLimits(&CLIConfig{}).ended()
}

func TestProgressMessage(t *testing.T) {
	for want, timeout := range map[string]time.Duration{
		"still working: mapping the document, 1m0s so far; stops after 15m0s, see --timeout": 15 * time.Minute,
		"still working: mapping the document, 1m0s so far":                                   -1,
	} {
		if got := progressMessage("mapping the document", time.Minute+time.Millisecond, timeout); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
