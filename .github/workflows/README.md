# GitHub Actions workflows

[Project overview](../../README.md)

Tests run on pull requests and pushes to main. Go checks include dependency verification, formatting, vet, race tests and executable builds. Terraform checks include formatting, backend-free init and validate. These do not prove cluster deployment or runtime parity. Follow approved action pinning and release conventions.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [tests.yml](tests.yml) | Go and Terraform CI |
| [dependency-review.yml](dependency-review.yml) | Dependency review workflow |
