# container-platform-terraform-coraza-validator

[![Ministry of Justice Repository Compliance Badge](https://github-community.service.justice.gov.uk/repository-standards/api/container-platform-terraform-coraza-validator/badge)](https://github-community.service.justice.gov.uk/repository-standards/container-platform-terraform-coraza-validator)

Terraform module that deploys a Kubernetes admission webhook to validate Coraza WAF (Web Application Firewall) configurations before they reach the shared Envoy Gateway.

Invalid WAF rules can cause Envoy to reject configuration updates, potentially affecting other application teams. The validator checks whether the WAF can load its configuration and returns actionable errors to the policy author. It does not inspect live application traffic.

## What this module creates

- A Deployment with two replicas by default, each running a webhook and compilation worker from the same multi-architecture image.
- An HTTPS Service and a cluster-scoped ValidatingWebhookConfiguration for CREATE and UPDATE of EnvoyExtensionPolicy resources.
- Dedicated cert-manager issuers and certificates for internal TLS, with serving certificate renewal supported.
- An optional PodDisruptionBudget when more than one replica is configured.

Namespaced resources are created in the specified namespace. Validation applies to all namespaces by default, but only matching Composer Coraza configurations are compiled. See [Architecture](docs/architecture.md) for design and security boundaries.

## Usage

Install cert-manager and Envoy Gateway first, and ensure the target namespace and CP ConfigMap exist. See [container-platform-terraform-gateway-api](https://github.com/ministryofjustice/container-platform-terraform-gateway-api) and the [deployment prerequisites](docs/operations.md#prerequisites).

```hcl
module "coraza_validator" {
  source = "github.com/ministryofjustice/container-platform-terraform-coraza-validator?ref=<tag-or-sha>"

  namespace = "envoy-gateway-system"
  image     = "<registry>/<image>:<published-version>"

  # Optional
  # replicas                 = 2
  # coraza_cp_configmap_name = "coraza-cp-config"
  # webhook_failure_policy  = "Fail"
  # webhook_timeout_seconds = 5
}
```

Replace the placeholders with a released module reference and a compatible published image. See the [runnable example](example/README.md). Install one validator per cluster unless deliberately configuring separate admission scopes.

## Inputs

| Name | Description | Type | Default | Required |
|------|-------------|------|---------|----------|
| `name` | Kubernetes resource name prefix | `string` | `"coraza-validator"` | No |
| `namespace` | Existing deployment namespace | `string` | n/a | Yes |
| `image` | Compatible validator image | `string` | n/a | Yes |
| `replicas` | Validator pod count | `number` | `2` | No |
| `coraza_cp_configmap_name` | Existing CP rules ConfigMap | `string` | `"coraza-cp-config"` | No |
| `webhook_failure_policy` | Behaviour on webhook failure | `string` | `"Fail"` | No |
| `webhook_timeout_seconds` | API server webhook timeout | `number` | `5` | No |
| `namespace_selector` | Namespace label selector | `map(string)` | `{}` (all namespaces) | No |
| `resources` | Webhook CPU and memory requests and limits | `object({requests=map(string), limits=map(string)})` | CPU 100m/1; memory 128Mi/512Mi | No |
| `worker_resources` | Worker CPU and memory requests and limits | `object({requests=map(string), limits=map(string)})` | CPU 100m/1; memory 128Mi/512Mi | No |
| `pod_disruption_budget_enabled` | Create PDB for multiple replicas | `bool` | `true` | No |

See [variables.tf](variables.tf) for constraints and [scaling guidance](docs/operations.md#scaling-and-capacity-management).

## Outputs

| Name | Description |
|------|-------------|
| `namespace` | Deployment namespace |
| `deployment_name` | Validator Deployment name |
| `service_name` | Validator Service name |
| `service_dns_name` | Internal Service DNS name |
| `webhook_configuration_name` | ValidatingWebhookConfiguration name |
| `tls_secret_name` | Serving certificate Secret name |

## Versioning

The Terraform module and validator image are independently versioned. Pin the module by release tag or commit SHA and use a compatible image tag or multi-architecture index digest. Terraform-only changes do not require a new image. See [release management](docs/development.md#release-management).

## Documentation

| Document | Description |
|---|---|
| [Architecture](docs/architecture.md) | Design, diagrams, validation flow, TLS and security |
| [Operations](docs/operations.md) | Deployment, policy examples, scaling and troubleshooting |
| [Development](docs/development.md) | Testing, builds, release management and upstream work |
| [Executables](cmd/README.md) | Webhook, worker and CLI |
| [Internal packages](internal/README.md) | Implementation and tests |
| [Templates](templates/README.md) | Kubernetes manifests |
| [Test fixtures](testdata/README.md) | Example configurations |

Validation is not a sandbox or a guarantee of successful Envoy reconciliation. Review [security limitations](docs/architecture.md#security-boundaries-and-limitations) before production rollout.

## License

[MIT License](LICENSE)
