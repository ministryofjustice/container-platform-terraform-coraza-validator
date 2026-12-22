# Compilation worker

[Project overview](../../README.md)

Listens on 127.0.0.1:8080. Checks LTS and latest CRS with CP rules before serving. Limits concurrency to two, runs /validate with a three-second deadline and returns HTTP status plus JSON diagnostics for invalid configuration. `/worker healthcheck` supports exec probes. No TLS Secret is mounted.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [main.go](main.go) | Startup checks, local HTTP protocol, subprocess delegation and probes |

## Capacity and scaling

See [Scaling and capacity management](../../docs/operations.md#scaling-and-capacity-management) for replica sizing, resource allocation, concurrency tuning and timeout coordination. The current per-worker concurrency limit is two; changing it requires rebuilding the shared image.
