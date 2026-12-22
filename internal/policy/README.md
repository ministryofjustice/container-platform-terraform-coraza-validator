# Policy extraction

[Project overview](../../README.md)

Decodes only the fields needed from EnvoyExtensionPolicy. The singular dynamicModule field is an array. Selects composer/coraza-waf entries, rejects missing/null matching config and preserves raw JSON. Other filters are outside scope.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [policy.go](policy.go) | Minimal resource representation and extraction |
| [policy_test.go](policy_test.go) | Extraction regression test |
