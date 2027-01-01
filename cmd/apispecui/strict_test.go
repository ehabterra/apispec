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

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ehabterra/apispec/spec"
)

// strictModule is a module with a call graph and no route registration, so a
// run over it has exactly one strict finding: nothing matched (category paths).
func strictModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":  "module example.com/strictui\n\ngo 1.22\n",
		"main.go": "package main\n\nimport \"fmt\"\n\nfunc main() { greet() }\n\nfunc greet() { fmt.Println(\"hi\") }\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func postGenerate(t *testing.T, s *UIServer, req GenerateRequest) (int, GenerateResponse, string) {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.handleGenerate(rec, httptest.NewRequest(http.MethodPost, "/api/generate", bytes.NewReader(body)))
	var resp GenerateResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return rec.Code, resp, rec.Body.String()
}

// The UI's --strict: findings are reported on every run, and a run is marked
// failed only when a finding falls in a category the request gated on. It was
// unreachable from the UI before — the CLI was the only way to see findings.
func TestGenerateReportsStrictFindings(t *testing.T) {
	dir := strictModule(t)

	for _, tc := range []struct {
		name       string
		strict     []string
		wantFailed bool
	}{
		{"no gate: findings reported, run not failed", nil, false},
		{"gated on the finding's category", []string{"paths"}, true},
		{"gated on another category", []string{"security"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &UIServer{cfg: &ServerConfig{}, inputDir: dir}
			code, resp, raw := postGenerate(t, s, GenerateRequest{Dir: dir, Strict: tc.strict})
			if code != http.StatusOK {
				t.Fatalf("status %d: %s", code, raw)
			}
			found := false
			for _, f := range resp.StrictFindings {
				if f.Category == "paths" {
					found = true
				}
			}
			if !found {
				t.Errorf("no paths finding for a module with no routes: %+v", resp.StrictFindings)
			}
			if resp.StrictFailed != tc.wantFailed {
				t.Errorf("strictFailed = %v, want %v", resp.StrictFailed, tc.wantFailed)
			}
		})
	}
}

// A misspelt category is refused, as the CLI refuses it: a gate that ignored an
// unknown category would pass runs it was meant to fail.
func TestGenerateRejectsUnknownStrictCategory(t *testing.T) {
	dir := strictModule(t)
	s := &UIServer{cfg: &ServerConfig{}, inputDir: dir}
	code, _, raw := postGenerate(t, s, GenerateRequest{Dir: dir, Strict: []string{"secruity"}})
	if code != http.StatusBadRequest || !strings.Contains(raw, "strict") {
		t.Errorf("got %d %s, want 400 naming strict", code, raw)
	}
}

// An unset analysis switch keeps the value the UI always ran with (on); only
// an explicit false turns one off.
func TestAnalysisSwitchDefaultsOn(t *testing.T) {
	f := false
	tr := true
	if !on(nil) || !on(&tr) || on(&f) {
		t.Error("on(nil) and on(&true) must be true, on(&false) false")
	}
}

// The Overview must not read as complete while a registration is missing from
// the spec (#1046). Its counts see only the operations that were found, so the
// report carries what its run left out: the findings, and the number of
// registrations not documented. It has no percentage to read as 100.
func TestOverviewShowsAnUndocumentedRegistration(t *testing.T) {
	allLeftOut := t.TempDir()
	for name, body := range map[string]string{
		"go.mod": "module example.com/leftout\n\ngo 1.24\n",
		"main.go": `package main

import (
	"net/http"
	"os"
)

func get(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }

func main() {
	http.HandleFunc("GET "+os.Getenv("ITEMS"), get)
	http.HandleFunc("POST "+os.Getenv("ORDERS"), get)
	_ = http.ListenAndServe(":8080", nil)
}
`,
	} {
		if err := os.WriteFile(filepath.Join(allLeftOut, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// One server for all of them, so a report must not keep the findings of the
	// generation before it.
	s := &UIServer{cfg: &ServerConfig{}, inputDir: allLeftOut}
	for _, tc := range []struct {
		name, dir            string
		wantOps, wantLeftOut int
		wantPathsFinding     bool
	}{
		{name: "table registration left out", dir: "../../testdata/route_table_runtime", wantOps: 2, wantLeftOut: 1, wantPathsFinding: true},
		{name: "every registration left out", dir: allLeftOut, wantLeftOut: 2, wantPathsFinding: true},
		{name: "clean project", dir: "../../testdata/echo", wantOps: 7},
		// The same finding, and no registration behind it.
		{name: "nothing matched", dir: strictModule(t), wantPathsFinding: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.inputDir = tc.dir
			code, resp, raw := postGenerate(t, s, GenerateRequest{Dir: tc.dir})
			if code != http.StatusOK {
				t.Fatalf("status %d: %s", code, raw)
			}

			rec := httptest.NewRecorder()
			s.handleInsightOverview(rec, httptest.NewRequest(http.MethodGet, "/api/insight/overview", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("overview status %d: %s", rec.Code, rec.Body.String())
			}
			var rep struct {
				Operations     int                 `json:"operations"`
				Health         map[string]int      `json:"health"`
				StrictFindings []StrictFindingJSON `json:"strictFindings"`
				NotDocumented  *int                `json:"notDocumented"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
				t.Fatal(err)
			}
			if rep.Health == nil || rep.NotDocumented == nil {
				t.Fatalf("overview has no health or notDocumented: %s", rec.Body.String())
			}
			if _, ok := rep.Health["score"]; ok {
				t.Errorf("overview still carries health.score: %s", rec.Body.String())
			}
			if rep.Operations != tc.wantOps {
				t.Errorf("operations = %d, want %d", rep.Operations, tc.wantOps)
			}
			if rep.Health["totalRoutes"] != rep.Operations || rep.Health["cleanRoutes"]+rep.Health["withGap"] != rep.Operations {
				t.Errorf("health %v does not add up to %d operations", rep.Health, rep.Operations)
			}
			if *rep.NotDocumented != tc.wantLeftOut {
				t.Errorf("notDocumented = %d, want %d", *rep.NotDocumented, tc.wantLeftOut)
			}
			if !slices.Equal(rep.StrictFindings, resp.StrictFindings) {
				t.Errorf("overview findings %+v, the run's are %+v", rep.StrictFindings, resp.StrictFindings)
			}
			if got := slices.ContainsFunc(rep.StrictFindings, func(f StrictFindingJSON) bool { return f.Category == "paths" }); got != tc.wantPathsFinding {
				t.Errorf("a paths finding: %v, want %v (%+v)", got, tc.wantPathsFinding, rep.StrictFindings)
			}

			// The export says what the page says (#1065).
			export := func(query string) string {
				t.Helper()
				out := httptest.NewRecorder()
				s.handleInsightExport(out, httptest.NewRequest(http.MethodGet, "/api/insight/export"+query, nil))
				if out.Code != http.StatusOK {
					t.Fatalf("export status %d: %s", out.Code, out.Body.String())
				}
				return out.Body.String()
			}
			if got := export("?format=json"); got != rec.Body.String() {
				t.Errorf("JSON export differs from the overview:\n%s\n---\n%s", got, rec.Body.String())
			}
			md := export("")
			if got := strings.Contains(md, "Nothing to fix"); got == tc.wantPathsFinding {
				t.Errorf("clean bill: %v with a paths finding: %v\n%s", got, tc.wantPathsFinding, md)
			}
			for _, f := range rep.StrictFindings {
				if !strings.Contains(md, f.Detail) {
					t.Errorf("export is missing the %s finding %q\n%s", f.Category, f.Detail, md)
				}
			}
			if got := strings.Contains(md, "not documented**"); got != (tc.wantLeftOut > 0) {
				t.Errorf("export counts registrations not documented: %v, want %d\n%s", got, tc.wantLeftOut, md)
			}
		})
	}
}

// An operation cut short that matches no route is named by where it is
// registered, a full path. A redacted export is pasted into issues, so it names
// the file from the module root (#1065).
func TestRedactedExportHasNoLocalPath(t *testing.T) {
	dir, err := filepath.Abs("../../testdata/route_table_runtime")
	if err != nil {
		t.Fatal(err)
	}
	s := &UIServer{cfg: &ServerConfig{}, inputDir: dir}
	if code, _, raw := postGenerate(t, s, GenerateRequest{Dir: dir, Limits: TrackerLimits{MaxNodesPerRoute: 1}}); code != http.StatusOK {
		t.Fatalf("status %d: %s", code, raw)
	}
	export := func(query string) string {
		t.Helper()
		rec := httptest.NewRecorder()
		s.handleInsightExport(rec, httptest.NewRequest(http.MethodGet, "/api/insight/export"+query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("export status %d: %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	if md := export(""); !strings.Contains(md, dir) {
		t.Fatalf("the run names no source position, so this test checks nothing:\n%s", md)
	}
	md := export("?redact=1")
	if strings.Contains(md, dir) || !strings.Contains(md, "HandleFunc@main.go:") {
		t.Errorf("redacted export does not name the file from %s:\n%s", dir, md)
	}
}

// A gate of "all" is every category to the server, so the page must expand it
// before asking what is gated: a card that looked "paths" up in ["all"] said
// "passing" beside a failed strict check (#1065). The check is shallow, like
// TestConfigEditorCoversEveryField: no file builds the set from the raw value.
func TestGateIsReadThroughGatedCategories(t *testing.T) {
	for _, name := range []string{"config.js", "insight_overview.js"} {
		source, err := os.ReadFile(filepath.Join("assets", "js", name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(source), "new Set(s.strict") {
			t.Errorf("%s reads s.strict without gatedCategories, which expands \"all\"", name)
		}
		if !strings.Contains(string(source), "gatedCategories(s.strict") {
			t.Errorf("%s does not read the gate through gatedCategories", name)
		}
		if !strings.Contains(string(source), "gated.has(") {
			t.Errorf("%s does not use the set gatedCategories returned", name)
		}
	}
	store, err := os.ReadFile(filepath.Join("assets", "js", "store.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(store), `picked.includes("all") ? categories : picked`) {
		t.Error(`gatedCategories does not expand "all" to every category`)
	}
}

// The Overview carries the unmapped auth middleware of the run it reports on, so
// a tab that did not start that run does not show its own older list (#1058).
func TestOverviewCarriesTheRunsUnresolvedSecurity(t *testing.T) {
	const dir = "../../testdata/middleware_classification"
	// One server for both runs: the second is the other tab's, with a mapping.
	s := &UIServer{cfg: &ServerConfig{}, inputDir: dir}
	for _, tc := range []struct {
		name     string
		mappings []spec.SecurityMapping
		want     bool // authMiddleware is reported
	}{
		{name: "not mapped", want: true},
		{name: "mapped by another tab", mappings: []spec.SecurityMapping{{
			FunctionNameRegex: "^authMiddleware$",
			Schemes:           []spec.SecurityRequirement{{"bearerAuth": {}}},
		}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, resp, raw := postGenerate(t, s, GenerateRequest{
				Dir:              dir,
				SecuritySchemes:  map[string]spec.SecurityScheme{"bearerAuth": {Type: "http", Scheme: "bearer"}},
				SecurityMappings: tc.mappings,
			})
			if code != http.StatusOK {
				t.Fatalf("status %d: %s", code, raw)
			}

			rec := httptest.NewRecorder()
			s.handleInsightOverview(rec, httptest.NewRequest(http.MethodGet, "/api/insight/overview", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("overview status %d: %s", rec.Code, rec.Body.String())
			}
			var rep struct {
				UnresolvedSecurity []spec.MiddlewareRef `json:"unresolvedSecurity"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
				t.Fatal(err)
			}
			if got := slices.ContainsFunc(rep.UnresolvedSecurity, func(m spec.MiddlewareRef) bool { return m.FunctionName == "authMiddleware" }); got != tc.want {
				t.Errorf("overview names authMiddleware: %v, want %v (%+v)", got, tc.want, rep.UnresolvedSecurity)
			}
			// The fixture has others, which stay unmapped in both runs.
			if len(rep.UnresolvedSecurity) == 0 || len(rep.UnresolvedSecurity) != len(resp.UnresolvedSecurity) {
				t.Errorf("overview names %+v, the run's are %+v", rep.UnresolvedSecurity, resp.UnresolvedSecurity)
			}
		})
	}
}

// The page has to read that list from the report, not from the store, which
// holds what this tab's own last run said. Shallow on purpose, like
// TestConfigEditorCoversEveryField.
func TestOverviewPageReadsUnresolvedSecurityFromTheReport(t *testing.T) {
	source, err := os.ReadFile("assets/js/insight_overview.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "unresolvedSecurity: rep.unresolvedSecurity") {
		t.Error("the Overview does not take unresolvedSecurity from the report")
	}
}
