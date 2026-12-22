# Standalone validation CLI

[Project overview](../../README.md)

Reads Composer configuration JSON (not an entire Kubernetes policy) from a file or stdin (`-`). Limits input to 2 MiB. Exit 0 means success, 1 means configuration error (stderr diagnostic), 2 means input/usage failure. The worker enforces execution deadlines externally. Run `go build -o bin/validate ./cmd/validate` from the root.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [main.go](main.go) | Input handling, Composer invocation and exit codes |
