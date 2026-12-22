# Container Platform Coraza validator

[![Ministry of Justice Repository Compliance Badge](https://github-community.service.justice.gov.uk/repository-standards/api/container-platform-terraform-coraza-validator/badge)](https://github-community.service.justice.gov.uk/repository-standards/container-platform-terraform-coraza-validator)

A Kubernetes admission validator and Terraform module that checks Coraza web application firewall (WAF) configurations before they reach the shared Envoy Gateway on Container Platform (CP).

## Why this project exists

Application teams can configure their own WAF rules through Envoy Gateway. A mistake in one team's configuration can cause the shared gateway to reject a configuration update, potentially affecting other teams and delaying unrelated changes. Kubernetes resource schema validation alone cannot establish whether the WAF can actually load its rules.

The validator moves this check earlier: when a team creates or updates a policy, it attempts to construct the WAF using the same upstream Composer loading functionality used by Envoy. Invalid configurations are rejected before they are stored, with a compiler diagnostic that helps the team correct the problem without relying on platform support.

The objective is to reduce the blast radius of configuration mistakes, improve developer feedback and protect shared infrastructure. The validator does not inspect live application traffic or replace the WAF itself.

## Key concepts

| Term | Meaning |
| --- | --- |
| Envoy Gateway | Manages the shared Envoy traffic proxy using Kubernetes Gateway API resources. |
| Built On Envoy (BOE) Composer | Envoy dynamic module that provides extensions including the Coraza WAF. |
| Coraza | WAF engine that loads and executes SecLang rules. |
| OWASP CRS | Community-maintained collection of attack detection rules. |
| Admission webhook | Kubernetes extension that checks proposed resource changes before persistence. |
| CP configuration | Platform-managed rules and exclusions supplied through `coraza-cp.conf`. |

## Architecture

```mermaid
flowchart TD
    A[Application team: Terraform, GitOps or kubectl] --> K[Kubernetes API server]
    K -->|HTTPS AdmissionReview| S[Validator Service: 443]
    subgraph P[Validator pod - two containers, one image]
        H[Webhook /webhook: 8443]
        W[Worker /worker: localhost 8080]
        C[Short-lived /validate process]
        H -->|Configuration JSON| W
        W -->|stdin| C
        C --> B[BOE Composer / Coraza / CRS]
        B -->|Load result| C
        C -->|Exit code and bounded diagnostic| W
        W -->|HTTP result| H
    end
    S --> H
    T[TLS Secret] --> H
    F[CP ConfigMap] --> W
    H -->|Admission decision| K
    K -->|Allowed: persist policy| E[Envoy Gateway reconciliation]
    K -->|Denied: compiler reason| A
```

The Deployment runs two replicas by default. Each pod contains two containers using the same versioned image, with different entry points. The worker launches a fresh compiler subprocess for each configuration. The validator is in the Kubernetes configuration path, not the application request path.

### Design decisions

| Decision | Rationale and trade-off |
| --- | --- |
| Reuse Composer WAF construction | Checks complete configuration loading, including includes and rule compilation, rather than maintaining a separate SecLang parser. |
| Local Composer JSON adapter | Upstream parser is not exported in the pinned version; local checks must be kept aligned. |
| Separate webhook and worker containers | TLS private key is mounted only in the webhook. This is not a complete sandbox. |
| Short-lived compiler process | Enables termination on cancellation or timeout; loses cross-request WAF cache reuse. |
| One image, three executables | Simplifies builds, scanning and releases; supports standalone CLI use. |
| Fail closed by default | Prevents matching policies being admitted when validation is unavailable; creates an availability dependency. |
| Internal CA managed by cert-manager | Avoids custom certificate management and external CA dependencies. |
| Terraform and YAML templates | Fits CP infrastructure conventions and makes Kubernetes resources readable. |

### TLS and installation sequence

Kubernetes admission requires HTTPS. A cert-manager SelfSigned Issuer creates a dedicated self-signed CA; a CA-backed Issuer signs the webhook serving certificate for `<name>.<namespace>.svc`. The API server trusts that CA via the webhook `caBundle`. No public DNS, Let's Encrypt or external CA is required.

```mermaid
flowchart LR
    I[SelfSigned Issuer] --> C[CA Certificate]
    C --> J[CA Issuer]
    J --> T[Serving Certificate]
    T --> D[Deployment ready]
    S[Service created] --> V[Register webhook]
    D --> V
    V --> A[Wait for CA injection]
```

Terraform waits for issuer and certificate readiness, Deployment rollout and a non-empty injected CA bundle. A single apply is intended to complete installation; there is no manual bootstrap flag. CA injection occurs after registration, so matching requests may briefly fail during installation. A non-empty bundle is not proof of end-to-end connectivity or correct trust: verify admission after installation. The webhook reloads certificates on full TLS handshakes and retains the previous valid pair during transient replacement errors. CA rollover remains a separate operational responsibility.

## Validation scope and behaviour

The webhook matches namespaced `gateway.envoyproxy.io/v1alpha1` `EnvoyExtensionPolicy` CREATE and UPDATE requests across all namespaces by default. It extracts every `spec.dynamicModule` entry with `name: composer` and `filterName: coraza-waf`. Policies without those entries pass without compilation. Missing/null matching configuration and empty directives are rejected. All matching configurations must pass.

| Outcome | Webhook response | Effect with default failure policy |
| --- | --- | --- |
| Valid configuration or no matching module | HTTP 200, allowed | Request can proceed |
| Invalid configuration | HTTP 200, denied with status 422 | Request rejected with diagnostic |
| Worker busy/unavailable | HTTP 503 | Request fails closed |
| Timeout/cancellation | HTTP 504 | Request fails closed |

`Ignore` permits requests when the webhook fails, not when it explicitly denies a policy. Other admission controllers can still reject an allowed request.

| Limit | Current implementation |
| --- | --- |
| Concurrent compilations | 2 per worker, no waiting queue |
| Individual compilation | 3 seconds |
| Shared admission validation deadline | 4 seconds |
| API server webhook timeout | 5 seconds by default |
| Startup compilation | 60 seconds per CRS bundle, sequential |
| Admission body / worker configuration | 2 MiB each |
| Captured compiler stderr | 8 KiB plus truncation marker |
| Internal error response | 64 KiB |

The Go deadlines are fixed in source. Changing the Terraform webhook timeout does not change them. Benchmark representative configurations under realistic CPU and memory limits before broad rollout.

## For application teams

Example policy (adapt namespace, name and route to your application):

```yaml
apiVersion: gateway.envoyproxy.io/v1alpha1
kind: EnvoyExtensionPolicy
metadata:
  name: application-waf
  namespace: example
spec:
  targetRefs:
    - group: gateway.networking.k8s.io
      kind: HTTPRoute
      name: application
  dynamicModule:
    - name: composer
      filterName: coraza-waf
      config:
        crs_version: lts
        directives:
          - Include @coraza.conf
          - SecRuleEngine On
          - Include @crs-setup.conf
          - Include @owasp_crs/*.conf
          - Include /etc/coraza/cp/coraza-cp.conf
```

Save as `policy.yaml` and test without persisting it:

```bash
kubectl apply --dry-run=server -f policy.yaml
```

An invalid rule can produce a denial such as `Coraza WAF validation failed: Coraza WAF configuration failed to load: ... invalid arguments, expected collection TX`. Correct the rule and retry. A busy, timeout or unavailable error is an operational failure rather than proof that your rule is invalid; retry cautiously and contact CP if it persists.

Cluster-wide validation does **not** make Coraza, CRS or the CP include mandatory. Existing policies are not automatically revalidated. Successful compilation does not guarantee effective attack detection or successful Envoy reconciliation.

## For platform engineers

### Prerequisites

- Kubernetes cluster with Envoy Gateway CRDs and compatible Composer runtime.
- Operational cert-manager, including CA injector.
- Existing target namespace and ConfigMap `coraza-cp-config` containing key `coraza-cp.conf`; the worker mounts it at `/etc/coraza/cp`.
- API server connectivity to the validator Service, registry access and permissions to manage the module resources (including cluster-scoped webhook configuration).
- Terraform with the `alekc/kubectl` provider configured for the target cluster. This repository does not currently constrain provider or Terraform versions; verify support for `wait_for` with the selected version.
- A built, published image matching the deployed Composer version.

### Terraform usage

```hcl
module "coraza_validator" {
  source = "./modules/coraza-validator" # Local checkout of this repository

  namespace = "envoy-gateway-system"
  image     = "<registry>/<image>:<published-version>"
}
```

Replace the image placeholder and use the actual module checkout path. For a remote module, use the repository Git URL with a verified release tag or commit. Prefer a multi-architecture index digest for production images. Ensure the namespace, ConfigMap and cert-manager are ready before the module is applied; use explicit dependencies when they are managed in the same Terraform configuration.

```bash
terraform init
terraform plan
terraform apply
```

Review the plan first. For upgrades from an older counted `webhook[0]` resource, inspect state/address changes before applying; the current module does not include a moved block. Do not destroy an active validator to test fresh installation.

### Inputs

| Input | Type | Default |
| --- | --- | --- |
| `name` | string | `coraza-validator` |
| `namespace` | string | Required |
| `image` | string | Required |
| `replicas` | number | `2` |
| `coraza_cp_configmap_name` | string | `coraza-cp-config` |
| `webhook_failure_policy` | string | `Fail` |
| `webhook_timeout_seconds` | number | `5` |
| `namespace_selector` | map(string) | `{}` (all namespaces) |
| `resources` | object (requests/limits maps) | CPU 100m/1, memory 128Mi/512Mi |
| `worker_resources` | object (requests/limits maps) | CPU 100m/1, memory 128Mi/512Mi |
| `pod_disruption_budget_enabled` | bool | `true` |

See [variables.tf](variables.tf) for validation constraints. Separate resource allocations allow tuning the compiler independently of the HTTPS server.

Outputs: `namespace`, `deployment_name`, `service_name`, `service_dns_name`, `webhook_configuration_name`, `tls_secret_name` (resource names only, not private keys).

### Verify installation

```bash
kubectl rollout status deployment/coraza-validator -n envoy-gateway-system
kubectl get pods -n envoy-gateway-system -l app=coraza-validator
kubectl get issuers,certificates -n envoy-gateway-system
kubectl get validatingwebhookconfiguration coraza-validator -o json | jq '.webhooks[] | {name, failurePolicy, namespaceSelector, caBundlePresent: ((.clientConfig.caBundle // "") | length > 0)}'
```

Expect two ready containers per pod, ready certificates and a populated CA bundle. Test valid and invalid policies using server-side dry runs in an unlabelled development namespace. Test fresh installation separately from upgrades.

### Operations and troubleshooting

```bash
kubectl logs -n envoy-gateway-system -l app=coraza-validator -c validator --tail=100
kubectl logs -n envoy-gateway-system -l app=coraza-validator -c worker --tail=100
kubectl top pods -n envoy-gateway-system -l app=coraza-validator --containers
```

| Symptom | Check |
| --- | --- |
| Worker not ready | Both CRS startup checks, CP ConfigMap mount, compiler exit and resource limits. |
| TLS verification failure | Serving certificate DNS, validity, CA bundle, Service endpoints and API server reachability. |
| Busy / timeout | Compilation duration, CPU throttling, memory and concurrent requests. |
| Invalid configuration | Returned compiler diagnostic; verify same includes and versions in Envoy. |
| Image startup failure | Image availability, executable architecture and container command. |

Use the previous known-good compatible image for a reviewed rollback. Do not disable fail-closed validation as a routine troubleshooting step; any emergency bypass needs explicit operational approval and subsequent policy review. Monitor ready replicas, restarts, certificate expiry and worker durations. Dedicated Prometheus metrics/alerts are not implemented in this snapshot.

### Scaling and capacity management

The validator processes policy creation and updates, not application HTTP traffic. Capacity depends on policy submission volume and rule complexity. WAF compilation is CPU- and memory-intensive, particularly when loading OWASP CRS alongside custom rules.

| Setting | Default |
| --- | --- |
| Replicas | 2 |
| Concurrent compilations per worker | 2 |
| Theoretical simultaneous compilations across ready replicas | 4 |
| Compilation deadline | 3 seconds |
| Overall admission deadline | 4 seconds |
| Kubernetes webhook timeout | 5 seconds |
| Worker CPU request / limit | 100m / 1 core |
| Worker memory request / limit | 128Mi / 512Mi |

The theoretical concurrency is the number of ready replicas multiplied by the per-worker limit. Actual throughput depends on request distribution, resources and compilation complexity.

#### Horizontal scaling

Increase the Terraform `replicas` input to increase aggregate capacity and availability:

```hcl
replicas = 3
```

Three ready replicas provide up to six simultaneous compilation slots. Prefer horizontal scaling for sustained saturation when individual compilations already complete comfortably within their deadline. Review node capacity, pod placement and disruption budgets.

#### Vertical scaling

Increase `worker_resources` when individual compilations are slow or memory constrained. For example:

```hcl
worker_resources = {
  requests = {
    cpu    = "500m"
    memory = "256Mi"
  }
  limits = {
    cpu    = "2"
    memory = "1Gi"
  }
}
```

These values are illustrative, not benchmarked production recommendations. The separate `resources` input controls the HTTPS webhook container; increasing it does not directly increase compilation capacity.

#### Compilation concurrency

The per-worker limit is currently a Go constant in [cmd/worker/main.go](cmd/worker/main.go):

```go
maxConcurrentValidations = 2
```

Changing this requires rebuilding, publishing and deploying the shared image. There is currently no Terraform input or environment variable for this setting. Consider making it configurable if operational demand warrants it.

Each compilation runs in a fresh subprocess and constructs its own WAF. Increasing concurrency without sufficient CPU and memory can increase latency, timeouts and OOM kills. Reducing concurrency may help when memory is constrained.

#### Choosing the right adjustment

| Symptom | Suggested action |
| --- | --- |
| Frequent worker busy responses | Check request distribution and increase replicas if saturation is sustained. |
| Slow individual compilations | Review rule complexity, CPU allocation and throttling. |
| Worker OOM kills | Review memory limits and reduce concurrency or increase memory. |
| Spare CPU and memory but persistent saturation | Benchmark higher per-worker concurrency. |
| Insufficient availability during node disruption | Review replicas, placement and disruption budget. |
| Legitimate configurations exceed deadlines | Review resources and coordinate all timeout settings. |

Use worker duration logs, admission decisions, pod restart counts and `kubectl top pods --containers` to assess capacity. Dedicated Prometheus instrumentation is planned, not currently implemented. Benchmark representative LTS and latest CRS configurations, including concurrent server-side dry runs in an isolated development environment.

Keep the compilation deadline shorter than the overall admission deadline, which should leave sufficient time before the Kubernetes webhook timeout. All configurations in one policy share the overall admission budget. Changing only the Terraform webhook timeout does not change the Go deadlines.

The default failure policy is `Fail`: saturation or unavailability can block matching policy submissions across the cluster. Capacity changes should be reviewed and tested before production rollout. Existing application traffic is not routed through the validator.

## Development and testing

Pinned dependencies (see [go.mod](go.mod)):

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

## Security boundaries and limitations

The worker has no TLS Secret or service account token, runs as a different non-root UID, drops capabilities, uses RuntimeDefault seccomp and a read-only root filesystem with bounded writable temporary storage. The webhook also runs non-root with restricted privileges. Containers share a pod network namespace. The compiler subprocess shares worker resources and filesystem; process termination is not a sandbox.

Composer v0.17.0 permits local filesystem resolution. Raw compiler diagnostics are returned for normal configuration errors (bounded but not sanitised), and may reveal accessible file contents or internal paths. Internal tenancy alone does not eliminate this risk. Restrict access to sensitive data, review allowed directives, filesystem and network access in both worker and Envoy, and complete a security review before broad production use. Do not submit secrets in policy directives. Unexpected process failures are reported generically. Kubernetes audit and client logs may retain returned diagnostics.

The validator does not check all existing policies when CP configuration changes, guarantee that runtime files match worker files, enforce mandatory WAF usage, or validate other extension types. It does not guarantee protection against every gateway failure. CA rotation, sustained load testing and runtime parity remain operational concerns.

## Repository guide

| Location | Purpose |
| --- | --- |
| [cmd/](cmd/README.md) | Executable entry points |
| [internal/](internal/README.md) | Application packages and tests |
| [templates/](templates/README.md) | Kubernetes resource templates |
| [testdata/](testdata/README.md) | Example compiler configurations |
| [.github/](.github/README.md) | Ownership, dependency updates and CI |
| `*.tf` | Terraform module resources, inputs and outputs |
| `Dockerfile` | Multi-stage, multi-architecture image build |
| `go.mod`, `go.sum` | Go dependency declarations and checksums |

### Terraform files

| File | Responsibility |
| --- | --- |
| [main.tf](main.tf) | Shared names, ports and mount paths |
| [certificates.tf](certificates.tf) | Issuers, CA and serving certificate readiness |
| [deployment.tf](deployment.tf) | Deployment and rollout wait |
| [service.tf](service.tf) | Internal HTTPS Service |
| [webhook.tf](webhook.tf) | Admission registration and CA injection wait |
| [pdb.tf](pdb.tf) | Optional PodDisruptionBudget |
| [variables.tf](variables.tf) | Module inputs and constraints |
| [outputs.tf](outputs.tf) | Resource identifiers |
| [versions.tf](versions.tf) | Provider source declaration |

## Roadmap and ownership

Next work: automated image publishing and release controls, operational monitoring, runtime parity and performance verification, filesystem/network restrictions and coordinated CA rollover. Global CP configuration compatibility validation is deferred. Longer term, pursue an upstream reusable Composer validation API and restricted filesystem support to reduce the local adapter maintenance burden.

Repository ownership is declared in [.github/CODEOWNERS](.github/CODEOWNERS). Follow [Ministry of Justice repository standards](https://github-community.service.justice.gov.uk/repository-standards/guidance). Upstream references: [Built On Envoy](https://github.com/tetratelabs/built-on-envoy), [Coraza](https://github.com/corazawaf/coraza), [OWASP CRS](https://coreruleset.org/), [Kubernetes admission webhooks](https://kubernetes.io/docs/reference/access-authn-authz/extensible-admission-controllers/), [cert-manager](https://cert-manager.io/).

## Licence

[MIT](LICENSE).
