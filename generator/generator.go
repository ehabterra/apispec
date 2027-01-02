// Copyright 2025 Ehab Terra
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

// Package generator provides a simple, public API to generate OpenAPI specs
// from a Go project directory, matching the usage shown in README.
package generator

import (
	"context"
	"fmt"
	"time"

	"github.com/ehabterra/apispec/internal/engine"
	"github.com/ehabterra/apispec/internal/guard"
	intspec "github.com/ehabterra/apispec/internal/spec"
	"github.com/ehabterra/apispec/spec"
)

// Generator encapsulates configuration and limits for generation.
type Generator struct {
	config *spec.APISpecConfig
	engine *engine.Engine

	timeout   time.Duration
	maxMemory uint64
	progress  func(stage string, elapsed, timeout time.Duration)
}

// StoppedError is the error of a generation that was cancelled or passed a
// limit: which, and in what stage. No document comes with it.
type StoppedError = guard.Error

// The reasons of a StoppedError.
const (
	Cancelled   = guard.Cancelled
	TimeLimit   = guard.TimeLimit
	MemoryLimit = guard.MemoryLimit
)

// SetProgress sets what is told of a generation that takes more than a minute:
// the stage it is in, the time since it began and its time limit, which is
// negative when there is none. It is told again when the stage changes and every
// five minutes, on a goroutine of its own. The generation does not wait for it,
// so one report may still arrive just after it has returned. Nothing is printed
// without it.
func (g *Generator) SetProgress(told func(stage string, elapsed, timeout time.Duration)) {
	g.progress = told
}

// SetLimits bounds the time and the memory (live heap and stacks of the
// process, in bytes) of each generation that follows. Zero is the default, 15
// minutes and three quarters of the machine's memory; a negative timeout and
// math.MaxUint64 of memory are no limit.
func (g *Generator) SetLimits(timeout time.Duration, maxMemory uint64) {
	g.timeout, g.maxMemory = timeout, maxMemory
}

// NewGenerator creates a new Generator. If cfg is nil, a framework will be detected
// during generation and a default config will be used.
func NewGenerator(cfg *spec.APISpecConfig) *Generator {
	engineConfig := engine.DefaultEngineConfig()

	// If a config is provided, set it directly in the engine config
	if cfg != nil {
		engineConfig.APISpecConfig = cfg
	}

	return &Generator{
		config: cfg,
		engine: engine.NewEngine(engineConfig),
	}
}

// GenerateFromDirectory analyzes the Go module that contains dir and returns an OpenAPI spec.
func (g *Generator) GenerateFromDirectory(dir string) (*spec.OpenAPISpec, error) {
	return g.GenerateFromDirectoryContext(context.Background(), dir)
}

// GenerateFromDirectoryContext is GenerateFromDirectory that can be cancelled.
// A cancelled generation returns a *StoppedError that matches the context's
// error.
func (g *Generator) GenerateFromDirectoryContext(ctx context.Context, dir string) (*spec.OpenAPISpec, error) {
	if dir == "" {
		return nil, fmt.Errorf("directory path is required")
	}

	// Create a new engine config for this generation
	engineConfig := engine.DefaultEngineConfig()
	engineConfig.InputDir = dir
	engineConfig.Context = ctx
	engineConfig.Timeout, engineConfig.MaxMemory = g.timeout, g.maxMemory
	engineConfig.OnProgress = g.progress

	// Pass the APISpecConfig directly to the engine
	if g.config != nil {
		engineConfig.APISpecConfig = g.config
	}

	// Create a new engine instance for this generation
	genEngine := engine.NewEngine(engineConfig)
	g.engine = genEngine

	return genEngine.GenerateOpenAPI()
}

// PathParamMismatches returns map-key path-variable reads (e.g.
// mux.Vars(r)["userId"]) from the most recent GenerateFromDirectory whose key
// matches no route placeholder — a likely typo. Empty when none or before any
// generation.
func (g *Generator) PathParamMismatches() []intspec.PathParamMismatch {
	if g.engine == nil {
		return nil
	}
	return g.engine.GetPathParamMismatches()
}

// UnresolvedPaths returns the registrations the last generation left out of the
// document because their path is built at runtime — a route table, or a house
// router that carries the pattern on an object (issue #428). Non-empty means the
// spec is missing endpoints that exist in the code, which is what a placeholder
// path like `/{Method} {Path}` used to hide.
func (g *Generator) UnresolvedPaths() []intspec.UnresolvedPathRoute {
	if g.engine == nil {
		return nil
	}
	return g.engine.GetUnresolvedPaths()
}

// UnknownPrefixes returns the documented routes whose path may lack a prefix,
// because the router they are registered on could not be found (issue #999).
func (g *Generator) UnknownPrefixes() []intspec.UnresolvedPathRoute {
	if g.engine == nil {
		return nil
	}
	return g.engine.GetUnknownPrefixes()
}

// TruncatedOperations returns the endpoints an expansion limit cut short in the
// last generation. Non-empty means those operations are documented with less
// than the code supports — a missing parameter or response rather than a
// missing endpoint, which is why nothing in the document itself says so.
func (g *Generator) TruncatedOperations() []intspec.TruncatedOperation {
	if g.engine == nil {
		return nil
	}
	return g.engine.GetTruncatedOperations()
}

// ThinOperations returns the responses that came out with no schema — content
// present, nothing under it. This is what an expansion limit costs when it costs
// anything, and the number to read a refused-copy count against: millions of
// refused copies are routinely harmless, and a handful can delete a body.
func (g *Generator) ThinOperations() []intspec.ThinOperation {
	if g.engine == nil {
		return nil
	}
	return g.engine.GetThinOperations()
}

// UnresolvedRefs returns the $refs the last generation could not satisfy, after
// they were repaired with a placeholder. Non-empty means the document loads but
// some type resolved to nothing useful — the actionable fix is usually
// registering it under externalTypes (issue #327).
func (g *Generator) UnresolvedRefs() []intspec.UnresolvedRef {
	if g.engine == nil {
		return nil
	}
	return g.engine.GetUnresolvedRefs()
}
