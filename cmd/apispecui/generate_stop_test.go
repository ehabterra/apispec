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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A run that fails says why, and is not reported as stopped by the user: here it
// is over its time limit, and the answer names the flag that raises it.
func TestGenerateThatFailsSaysWhy(t *testing.T) {
	dir := strictModule(t)
	s := &UIServer{cfg: &ServerConfig{Timeout: time.Nanosecond}, inputDir: dir}
	code, _, raw := postGenerate(t, s, GenerateRequest{Dir: dir})
	if code != http.StatusInternalServerError || strings.Contains(raw, "cancelled") {
		t.Fatalf("status %d: %s", code, raw)
	}
	for _, said := range []string{"generation failed", "--timeout"} {
		if !strings.Contains(raw, said) {
			t.Errorf("the answer does not say %q: %s", said, raw)
		}
		if !strings.Contains(s.lastErr, said) && said == "--timeout" {
			t.Errorf("the last error does not say %q: %q", said, s.lastErr)
		}
	}
}

// A run that the user stops still says that it was stopped.
func TestGenerateThatIsStoppedSaysSo(t *testing.T) {
	dir := strictModule(t)
	s := &UIServer{cfg: &ServerConfig{}, inputDir: dir, lastErr: "an earlier run failed"}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for range time.Tick(100 * time.Microsecond) {
			s.mu.RLock()
			running := s.genCancel != nil
			s.mu.RUnlock()
			if running {
				s.handleGenerateCancel(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/generate/cancel", nil))
				return
			}
		}
	}()
	code, _, raw := postGenerate(t, s, GenerateRequest{Dir: dir})
	<-stopped
	if code != http.StatusOK || !strings.Contains(raw, "generation stopped") {
		t.Errorf("status %d: %s", code, raw)
	}
	if s.lastErr != "" {
		t.Errorf("a stop is not an error, and an earlier one is not kept: %q", s.lastErr)
	}
	// The abandoned run is over before the folder is removed.
	for running := true; running; {
		time.Sleep(time.Millisecond)
		s.mu.RLock()
		running = s.genRunning
		s.mu.RUnlock()
	}
}
