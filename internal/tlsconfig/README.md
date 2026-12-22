# TLS certificate management

[Project overview](../../README.md)

Loads and checks certificate/key pairs and validity periods. Reloads on full TLS handshakes; retains the last valid certificate if a replacement fails. Logs serial and expiry, not private keys. Does not manage CA rollover.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [certificate.go](certificate.go) | Synchronized certificate loader and validity checks |
| [certificate_test.go](certificate_test.go) | Rotation, fallback and missing initial certificate tests |
