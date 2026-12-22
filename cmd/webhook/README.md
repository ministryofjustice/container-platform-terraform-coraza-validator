# Admission HTTPS server

[Project overview](../../README.md)

Listens on :8443, delegates compilation to localhost:8080, loads TLS from /certs and uses the certificate loader for renewal. /validate handles admission, /healthz checks the server and /readyz checks worker readiness. Does not mount CP rules.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [main.go](main.go) | HTTP routing, remote validator, TLS and server timeouts |
