# Validation fixtures

[Project overview](../README.md)

Synthetic JSON configurations for local CLI and container smoke tests. They are not Kubernetes policies. From the repository root, run `go run ./cmd/validate testdata/valid.json`. For valid-cp.json mount the cp directory at /etc/coraza/cp in the container. Never add real credentials or sensitive application data.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [valid.json](valid.json) | Valid bundled CRS configuration |
| [valid-cp.json](valid-cp.json) | Valid configuration with CP include |
| [invalid-action.json](invalid-action.json) | Invalid IP collection SecAction; expected compilation failure |
| [cp/](cp/README.md) | Synthetic CP include fixture |
