# Architecture

[Back to project overview](../README.md)

## Key concepts

| Term | Meaning |
| --- | --- |
| Envoy Gateway | Manages the shared Envoy traffic proxy using Kubernetes Gateway API resources. |
| Built On Envoy (BOE) Composer | Envoy dynamic module that provides extensions including the Coraza WAF. |
| Coraza | WAF engine that loads and executes SecLang rules. |
| OWASP CRS | Community-maintained collection of attack detection rules. |
| Admission webhook | Kubernetes extension that checks proposed resource changes before persistence. |
| CP configuration | Platform-managed rules and exclusions supplied through `coraza-cp.conf`. |

## Overview

![High-level validation flow](diagrams/overview.svg)

## Architecture

![Architecture showing admission requests, the validator pod and admission outcomes](diagrams/architecture.svg)

[Diagram source (Graphviz)](diagrams/architecture.dot).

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

Terraform waits for issuer and certificate readiness, Deployment rollout and a non-empty injected CA bundle. Installation is designed to complete in a single Terraform apply once the prerequisites are available. CA injection occurs after registration, so matching requests may briefly fail during installation. A non-empty bundle is not proof of end-to-end connectivity or correct trust: verify admission after installation. The webhook reloads certificates on full TLS handshakes and retains the previous valid pair during transient replacement errors. CA rollover remains a separate operational responsibility.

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

## Security boundaries and limitations

The worker has no TLS Secret or service account token, runs as a different non-root UID, drops capabilities, uses RuntimeDefault seccomp and a read-only root filesystem with bounded writable temporary storage. The webhook also runs non-root with restricted privileges. Containers share a pod network namespace. The compiler subprocess shares worker resources and filesystem; process termination is not a sandbox.

Composer v0.17.0 permits local filesystem resolution. Raw compiler diagnostics are returned for normal configuration errors (bounded but not sanitised), and may reveal accessible file contents or internal paths. Internal tenancy alone does not eliminate this risk. Restrict access to sensitive data, review allowed directives, filesystem and network access in both worker and Envoy, and complete a security review before broad production use. Do not submit secrets in policy directives. Unexpected process failures are reported generically. Kubernetes audit and client logs may retain returned diagnostics.

The validator does not check all existing policies when CP configuration changes, guarantee that runtime files match worker files, enforce mandatory WAF usage, or validate other extension types. It does not guarantee protection against every gateway failure. CA rotation, sustained load testing and runtime parity remain operational concerns.

See [operations](operations.md) for deployment and capacity management, and [development](development.md) for runtime parity testing.
