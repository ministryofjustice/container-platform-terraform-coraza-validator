# Validation implementations

[Project overview](../../README.md)

WAFValidator is the context-aware interface. The admission server uses RemoteValidator; the worker wraps ProcessValidator in LimitedValidator; the CLI uses ComposerValidator. Compiler output is bounded, not sanitised. Upstream Composer loading is reused; the local JSON adapter must track upstream changes.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [validator.go](validator.go) | Shared context-aware interface |
| [composer.go](composer.go) | Composer adapter, CRS selection, metrics and metadata checks |
| [errors.go](errors.go) | Error categories and typed diagnostics |
| [limited.go](limited.go) | Non-queuing concurrency limiter |
| [process.go](process.go) | Subprocess execution, cancellation and bounded stderr |
| [remote.go](remote.go) | Local HTTP client and error mapping |
| [composer_test.go](composer_test.go) | Configuration and cancellation regression tests |
| [cache_test.go](cache_test.go) | Included-file change observation (not proof of live cache reuse) |
| [benchmark_test.go](benchmark_test.go) | In-process compilation benchmarks, not end-to-end subprocess timings |
| [limited_test.go](limited_test.go) | Concurrency, slot release and cancellation tests |
| [process_test.go](process_test.go) | Exit codes, diagnostic limits and deadline tests |
| [remote_test.go](remote_test.go) | HTTP response mapping, diagnostics and cancellation tests |

## Capacity and scaling

See [Scaling and capacity management](../../docs/operations.md#scaling-and-capacity-management) for replica sizing, resource allocation, concurrency tuning and timeout coordination. The current per-worker concurrency limit is two; changing it requires rebuilding the shared image.
