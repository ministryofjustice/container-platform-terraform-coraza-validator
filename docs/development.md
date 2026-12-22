# Development and maintenance

[Back to project overview](../README.md)

Run development commands from the repository root.

## Development and testing

Pinned dependencies (see [go.mod](../go.mod)):

| Component | Version |
| --- | --- |
| Go | 1.27.5 |
| Composer | v0.17.0 |
| Coraza | v3.8.1 |
| OWASP CRS LTS (default) | v4.25.2 |
| OWASP CRS latest | v4.31.0 |

Keep Composer and its resolved dependencies aligned with the Envoy data plane. The local adapter checks modes, metrics, metadata and field types but is not a substitute for full runtime parity testing.

```bash
go mod verify
go vet ./...
go test -race ./...
go build -o bin/validate ./cmd/validate
./bin/validate testdata/valid.json
./bin/validate testdata/invalid-action.json # expected exit 1
cat testdata/valid.json | ./bin/validate -
```

For CP include tests, use the container with the fixture mounted at the expected absolute path. Build and publish one image for both architectures (replace registry and tag; use an approved registry):

```bash
IMAGE="<registry>/<image>:<new-version>"
docker buildx build --platform linux/amd64,linux/arm64 -t "$IMAGE" --push .
docker buildx imagetools inspect "$IMAGE"
docker run --rm --network none --entrypoint /validate \
  -v "$PWD/testdata:/testdata:ro" \
  -v "$PWD/testdata/cp:/etc/coraza/cp:ro" \
  "$IMAGE" /testdata/valid-cp.json
```

The Dockerfile defaults to Go 1.27.5; `--build-arg GO_VERSION=...` overrides it. Use a fresh immutable release tag. CI currently checks Go formatting, dependencies, vet, race tests and builds, plus Terraform formatting/init/validate. Automated image publishing is planned, not present.

## Repository guide

| Location | Purpose |
| --- | --- |
| [cmd/](../cmd/README.md) | Executable entry points |
| [internal/](../internal/README.md) | Application packages and tests |
| [templates/](../templates/README.md) | Kubernetes resource templates |
| [testdata/](../testdata/README.md) | Example compiler configurations |
| [.github/](../.github/) | Ownership, dependency updates and CI (see automation below) |
| `*.tf` | Terraform module resources, inputs and outputs |
| `Dockerfile` | Multi-stage, multi-architecture image build |
| `go.mod`, `go.sum` | Go dependency declarations and checksums |

## Repository governance and automation

| File | Responsibility |
| --- | --- |
| [.github/CODEOWNERS](../.github/CODEOWNERS) | Repository ownership: cloud-platform-engineers |
| [.github/dependabot.yml](../.github/dependabot.yml) | Weekly Terraform and GitHub Actions dependency checks |
| [.github/workflows/tests.yml](../.github/workflows/tests.yml) | Go and Terraform CI |
| [.github/workflows/dependency-review.yml](../.github/workflows/dependency-review.yml) | Dependency review |

Tests run on pull requests and pushes to main. Go checks include dependency verification, formatting, vet, race tests and executable builds. Terraform checks include formatting, backend-free init and validate. These checks do not prove cluster deployment or runtime parity. Follow approved action pinning and release conventions. Automated image publishing is planned.

## Roadmap and ownership

Planned improvements include automated image publishing and release controls, operational monitoring, runtime parity and performance verification, filesystem and network restrictions, and coordinated CA rollover. Validation of global CP configuration changes against existing application policies is outside the current scope. [BOE PR #798](https://github.com/tetratelabs/built-on-envoy/pull/798) proposes a reusable upstream Composer validation API to reduce duplicated configuration parsing. The proposal is under upstream review.

Repository ownership is declared in [.github/CODEOWNERS](../.github/CODEOWNERS). Follow [Ministry of Justice repository standards](https://github-community.service.justice.gov.uk/repository-standards/guidance). Upstream references: [Built On Envoy](https://github.com/tetratelabs/built-on-envoy), [Coraza](https://github.com/corazawaf/coraza), [OWASP CRS](https://coreruleset.org/), [Kubernetes admission webhooks](https://kubernetes.io/docs/reference/access-authn-authz/extensible-admission-controllers/), [cert-manager](https://cert-manager.io/).

See [operations](operations.md) for Terraform inputs and scaling.

## Release management

Use independent release identifiers: `vX.Y.Z` for Terraform module releases and `image-vX.Y.Z` for image source tags (proposed publishing convention). Image registry tags use `X.Y.Z`. Module releases follow the platform release process; image publishing automation is not yet implemented.

For Terraform-only changes, test and release the module without rebuilding the image. For application, dependency or Dockerfile changes, test and publish a new image, verify both architectures, and test the module with that image before releasing a compatible module revision. Record the tested image tag and index digest in module release notes. Once an approved image is published, a module default can pin that image; until then `image` is required. Never overwrite a published version.

Example (illustrative): module `v0.1.0` uses image `0.3.3`; module `v0.1.1` can use the same image; module `v0.1.2` may adopt image `0.3.4`. Roll back to a tested compatible pair.
