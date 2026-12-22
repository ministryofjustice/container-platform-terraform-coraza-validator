# Executable entry points

[Project overview](../README.md)

The same image contains all three binaries. Kubernetes selects the command; the CLI is also usable independently.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [validate/](validate/README.md) | Standalone compiler CLI |
| [webhook/](webhook/README.md) | HTTPS admission server |
| [worker/](worker/README.md) | Local compilation service |
