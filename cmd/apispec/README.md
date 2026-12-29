# APISpec CLI Tool

The APISpec CLI tool is the main command-line interface for generating OpenAPI specifications from Go code. It analyzes your Go project, detects web frameworks, and generates comprehensive OpenAPI 3.1 specifications.

## Features

- **Automated OpenAPI Generation**: Generate OpenAPI 3.1 specs from real Go code
- **Framework Detection**: Automatically detects Gin, Echo, Chi, Fiber, Gorilla Mux, httprouter, and net/http
- **Call Graph Analysis**: Builds call graphs to resolve handlers, parameters, and responses
- **Type Resolution**: Resolves aliases, enums, and generic types
- **Validator Tag Support**: Reads the common go-playground/validator tags ([the list](../../docs/CAPABILITIES.md#examples))
- **Performance Profiling**: Built-in CPU, memory, and trace profiling
- **Configurable Limits**: Fine-tune analysis for large codebases

## Quick Start

### Installation

```bash
# Homebrew (macOS and Linux)
brew install ehabterra/tap/apispec

# Or via Go
go install github.com/ehabterra/apispec/cmd/apispec@latest

# Or build from source
git clone https://github.com/ehabterra/apispec.git
cd apispec
make build
```

More ways to install: [docs/INSTALLATION.md](../../docs/INSTALLATION.md).

### Basic Usage

The examples run `./apispec`, the binary that `make build` leaves in the
repository. An installed one is just `apispec`.

```bash
# Generate OpenAPI spec from current directory
./apispec --output openapi.yaml

# Generate with call graph diagram
./apispec --output openapi.yaml --diagram diagram.html

# Analyze another directory; options work before and after it
./apispec ./myproject --output openapi.yaml --strict

# Generate with custom configuration
./apispec --config my-config.yaml --output openapi.yaml

# Performance profiling for large projects
./apispec --output openapi.yaml --cpu-profile --mem-profile
```

## Command Line Options

| Flag | Description | Default |
|------|-------------|---------|
| `--output`, `-o` | Output file for the OpenAPI spec; the extension decides the format (`.yaml`, `.yml` or `.json`) | standard output, as JSON |
| `--dir`, `-d` | Directory to parse for Go files | `.` (current dir) |
| `--config`, `-c` | Path to custom config YAML | `""` |
| `--diagram`, `-g` | Save call graph as HTML | `""` |
| `--write-metadata`, `-w` | Write metadata.yaml to disk | `false` |
| `--version`, `-V` | Show version information | `false` |
| `--cpu-profile` | Enable CPU profiling | `false` |
| `--mem-profile` | Enable memory profiling | `false` |
| `--skip-cgo` | Skip CGO packages during analysis | `true` |
| `--strict[=categories]` | Fail the run (exit `3`) on a quality shortfall instead of exiting `0`. Categories: `security`, `paths`, `schemas`, `truncation`, `packages` — see [docs/TOOLS.md](../../docs/TOOLS.md) | off |

This is a selection. Every flag is in [docs/TOOLS.md](../../docs/TOOLS.md#full-flag-reference).

## Examples

```bash
# Basic OpenAPI generation
./apispec --output openapi.yaml

# Generate with diagram and metadata
./apispec --output openapi.yaml --diagram diagram.html --write-metadata

# Analyze specific directory with custom limits
./apispec --dir ./myproject --output openapi.yaml --max-nodes 100000

# Performance analysis
./apispec --output openapi.yaml --cpu-profile --mem-profile --trace-profile

# Show version information
./apispec --version

# CI: fail the build when apispec reports unread auth or an unread path
./apispec --output openapi.yaml --strict=security,paths
```

## Configuration

Most projects need none. A YAML file passed with `--config` is merged over the
detected defaults; [docs/CONFIGURATION.md](../../docs/CONFIGURATION.md) describes every key.

## Framework Support

Gin, Echo (v4 and v5), Chi, Fiber (v2 and v3), Gorilla Mux, httprouter and
`net/http`. The [support matrix](../../README.md#framework-support) says what is read
for each, [CAPABILITIES.md](../../docs/CAPABILITIES.md) gives the details, and
[LIMITATIONS.md](../../docs/LIMITATIONS.md) lists what is not read.

## Output Formats

- **JSON**: with an `--output` file ending in `.json`, and on standard output
- **YAML**: with an `--output` file ending in `.yaml`
- **HTML Diagram**: Interactive call graph visualization
- **Metadata**: Detailed analysis data in YAML format

## Performance Considerations

For large codebases, consider these optimizations:

- The analysis is bounded by default. A lower limit does not only save time: it
  can remove routes or their details from the spec. See
  [docs/PERFORMANCE.md](../../docs/PERFORMANCE.md) before you change one
- Raise `--max-nodes` when the run warns that the walk was truncated
- Leave out packages you don't need with `--exclude-package`. Routes registered in
  an excluded package are missing from the spec, so check that it has none
- Use profiling flags to identify bottlenecks

## Troubleshooting

### Common Issues

1. **Build errors**: packages that use CGO are skipped by default (`--skip-cgo`)
2. **Slow runs or high memory**: see [docs/PERFORMANCE.md](../../docs/PERFORMANCE.md)
3. **Empty output or a missing route**: see [docs/DEBUGGING.md](../../docs/DEBUGGING.md)

### Debug Mode

```bash
# Generate metadata for debugging
./apispec --output openapi.yaml --write-metadata

# Enable profiling
./apispec --output openapi.yaml --cpu-profile --mem-profile
```

## Related Tools

- **[apidiag](../apidiag/README.md)**: Interactive web-based diagram server
- **[Main Documentation](../../README.md)**: Complete project documentation

## License

Apache License 2.0 - See [LICENSE](../../LICENSE) for details.
