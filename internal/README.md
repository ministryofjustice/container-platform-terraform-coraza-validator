# Internal application packages

[Project overview](../README.md)

These Go packages separate Kubernetes integration from compilation and TLS. Go internal package rules restrict imports to the parent module tree.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [admission/](admission/README.md) | Admission request handling |
| [policy/](policy/README.md) | Policy extraction |
| [tlsconfig/](tlsconfig/README.md) | Certificate loading and renewal |
| [validator/](validator/README.md) | Validation implementations and tests |
