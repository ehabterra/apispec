# APISpec Generator Package

The `generator` package provides a simple, public API to generate OpenAPI specifications from Go project directories.

## Basic Usage

```go
package main

import (
	"fmt"

	"github.com/ehabterra/apispec/generator"
)

func main() {
	// nil: detect the framework and use its defaults.
	gen := generator.NewGenerator(nil)

	openapi, err := gen.GenerateFromDirectory("./my-api")
	if err != nil {
		panic(err)
	}

	fmt.Printf("Generated API with %d paths\n", len(openapi.Paths))
}
```

## Using Custom Configuration

Start from the defaults of your framework and layer your own YAML over them, as
the CLI does with `--config`. The keys are in
[docs/CONFIGURATION.md](../docs/CONFIGURATION.md).

```go
package main

import (
	"fmt"

	"github.com/ehabterra/apispec/generator"
	"github.com/ehabterra/apispec/spec"
)

func main() {
	cfg, err := spec.ApplyAPISpecConfigYAML([]byte(`
info:
  title: My Custom API
  version: 2.0.0
naming:
  operationId: method-path
  schemaNames: short
`), spec.DefaultChiConfig())
	if err != nil {
		panic(err)
	}

	openapi, err := generator.NewGenerator(cfg).GenerateFromDirectory("./my-api")
	if err != nil {
		panic(err)
	}

	fmt.Printf("%s v%s: %d paths\n", openapi.Info.Title, openapi.Info.Version, len(openapi.Paths))
}
```

Use `spec.LoadAPISpecConfigOnto(path, base)` for a file.

## What the run could not read

After a run, the generator says what is missing from the document:
`UnresolvedPaths()`, `UnknownPrefixes()`, `TruncatedOperations()`, `ThinOperations()`, `UnresolvedRefs()`
and `PathParamMismatches()`. Check them before you publish the result; the shapes
that nothing reports are in [docs/LIMITATIONS.md](../docs/LIMITATIONS.md).

## Error Handling

The generator returns descriptive errors for common issues:

- Invalid directories
- Missing Go modules
- Syntax errors in Go code
- Configuration file issues

## Integration

This package is designed to work seamlessly with the main `apispec` CLI tool and can be used as a library in your own Go applications.
