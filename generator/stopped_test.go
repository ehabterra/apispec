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

package generator

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A library user can cancel a generation and bound it (#1298).
func TestGenerationIsStopped(t *testing.T) {
	dir := "../testdata/method_switch"
	g := NewGenerator(nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	doc, err := g.GenerateFromDirectoryContext(ctx, dir)
	var stopped *StoppedError
	if doc != nil || !errors.As(err, &stopped) || stopped.Reason != Cancelled || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
	g.SetLimits(time.Nanosecond, 0)
	if _, err := g.GenerateFromDirectory(dir); !errors.As(err, &stopped) || stopped.Reason != TimeLimit {
		t.Fatalf("time: %v", err)
	}
}
