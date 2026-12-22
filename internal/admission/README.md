# Admission handling

[Project overview](../../README.md)

Checks request resource and operation, extracts all matching configurations and validates them within a shared four-second context. Preserves request UID and detailed denial reason. Infrastructure failures use HTTP 503/504, allowing Kubernetes failurePolicy to decide. Logs request identity and outcomes.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [handler.go](handler.go) | AdmissionReview decoding, validation and response |
| [handler_test.go](handler_test.go) | Admission decisions, multiple modules, shared deadlines, cancellation and diagnostics |
