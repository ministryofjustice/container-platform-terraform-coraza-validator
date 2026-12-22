# Operations and deployment

[Back to project overview](../README.md)

Commands assume the relevant repository or Terraform configuration root unless stated otherwise.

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

Review the plan before applying. Installation registers the webhook automatically after the validator Deployment and Service are ready. Verify admission after installation. For upgrades, review any resource replacements and preserve service availability.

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

See [variables.tf](../variables.tf) for validation constraints. Separate resource allocations allow tuning the compiler independently of the HTTPS server.

Outputs: `namespace`, `deployment_name`, `service_name`, `service_dns_name`, `webhook_configuration_name`, `tls_secret_name` (resource names only, not private keys).

### Verify installation

```bash
kubectl rollout status deployment/coraza-validator -n envoy-gateway-system
kubectl get pods -n envoy-gateway-system -l app=coraza-validator
kubectl get issuers,certificates -n envoy-gateway-system
kubectl get validatingwebhookconfiguration coraza-validator -o json | jq '.webhooks[] | {name, failurePolicy, namespaceSelector, caBundlePresent: ((.clientConfig.caBundle // "") | length > 0)}'
```

Expect two ready containers per pod, ready certificates and a populated CA bundle. Test valid and invalid policies using server-side dry runs in an unlabelled development namespace. Verify installation and upgrades in a development cluster before production rollout.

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

Use the previous known-good compatible image for a reviewed rollback. Do not disable fail-closed validation as a routine troubleshooting step; any emergency bypass needs explicit operational approval and subsequent policy review. Monitor ready replicas, restarts, certificate expiry and worker durations. Dedicated Prometheus metrics and alerts are not currently provided.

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

The per-worker limit is currently a Go constant in [cmd/worker/main.go](../cmd/worker/main.go):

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

### Terraform files

| File | Responsibility |
| --- | --- |
| [main.tf](../main.tf) | Shared names, ports and mount paths |
| [certificates.tf](../certificates.tf) | Issuers, CA and serving certificate readiness |
| [deployment.tf](../deployment.tf) | Deployment and rollout wait |
| [service.tf](../service.tf) | Internal HTTPS Service |
| [webhook.tf](../webhook.tf) | Admission registration and CA injection wait |
| [pdb.tf](../pdb.tf) | Optional PodDisruptionBudget |
| [variables.tf](../variables.tf) | Module inputs and constraints |
| [outputs.tf](../outputs.tf) | Resource identifiers |
| [versions.tf](../versions.tf) | Provider source declaration |

See [architecture](architecture.md) for TLS lifecycle and security limitations.
