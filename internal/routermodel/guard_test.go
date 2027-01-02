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

package routermodel

import (
	"context"
	"strings"
	"testing"
	"time"

	runguard "github.com/ehabterra/apispec/internal/guard"
	"golang.org/x/tools/go/packages"
)

// A stop leaves the model as a stop: its recover must not take it for a fault
// of its own (#1298).
func TestStopPassesThrough(t *testing.T) {
	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadSyntax, Dir: "../../testdata/method_switch"}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	run := runguard.Start(context.Background(), runguard.Limits{})
	defer run.Close()
	if res := AnalyzeGuarded(pkgs, run); res.Cut != "" {
		t.Fatalf("not stopped: %s", res.Cut)
	}
	run.Halt()
	defer func() {
		if r := recover(); !runguard.Is(r) {
			t.Errorf("recovered %v", r)
		}
	}()
	t.Errorf("returned %v", AnalyzeGuarded(pkgs, run))
}

// A stop passes the recover that ends the first reading of a program, in that
// reading and in the one that follows it.
func TestStopPassesThroughBothReadings(t *testing.T) {
	pkgs := loadSource(t, strings.Replace(mounting, "DEPTH", "1<<20", 1))
	for name, limits := range map[string]runguard.Limits{"cancel": {}, "time limit": {Timeout: time.Millisecond}} {
		for _, whole := range []bool{false, true} {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			run := runguard.Start(ctx, limits)
			defer run.Close()
			// The slicer is made before the stop, which its own loops would see.
			sl := newSlicer(pkgs, newTable(), nil)
			sl.run, sl.first, sl.whole = run, !whole, whole
			if limits.Timeout == 0 {
				cancel()
			}
			for !run.Stopped() {
				time.Sleep(time.Millisecond)
			}
			func() {
				defer func() {
					if r := recover(); !runguard.Is(r) {
						t.Errorf("%s, second reading %v: recovered %v", name, whole, r)
					}
				}()
				res, over := readPrograms(pkgs, sl)
				t.Errorf("%s, second reading %v: returned %v, %v", name, whole, res.Cut, over)
			}()
		}
	}
}
