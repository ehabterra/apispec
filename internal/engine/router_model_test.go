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

package engine

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// The prototype router model runs beside the engine and must not change what the
// engine writes.
func TestRouterModelChangesNoOutput(t *testing.T) {
	for _, name := range []string{"chi", "gin", "mux", "echo", "fiber"} {
		t.Run(name, func(t *testing.T) {
			var docs [2]string
			for i, on := range []bool{false, true} {
				cfg := DefaultEngineConfig()
				cfg.InputDir = filepath.Join("..", "..", "testdata", name)
				cfg.RouterModel = on
				e := NewEngine(cfg)
				doc, err := e.GenerateOpenAPI()
				if err != nil {
					t.Fatal(err)
				}
				b, err := json.Marshal(doc)
				if err != nil {
					t.Fatal(err)
				}
				docs[i] = string(b)
				if got := e.GetRouterModel(); on != (got != nil) {
					t.Fatalf("switch %v, model %v", on, got)
				} else if on && len(got.Routes) == 0 {
					t.Error("the model found no routes")
				}
			}
			if docs[0] != docs[1] {
				t.Error("the document changed")
			}
		})
	}
}
