# Kubernetes YAML templates

[Project overview](../README.md)

Terraform renders these with templatefile and applies them using alekc/kubectl. They are not standalone manifests. The module waits for certificates, Deployment readiness and CA injection. Keep template variables aligned with the corresponding Terraform resource.

## Files and directories

| Path | Responsibility |
| --- | --- |
| [selfsigned-issuer.yaml](selfsigned-issuer.yaml) | Internal self-signed issuer |
| [ca-certificate.yaml](ca-certificate.yaml) | Dedicated CA certificate |
| [ca-issuer.yaml](ca-issuer.yaml) | Issuer backed by CA Secret |
| [serving-certificate.yaml](serving-certificate.yaml) | Service DNS serving certificate |
| [deployment.yaml](deployment.yaml) | Two containers, one image, probes, resources and separate mounts |
| [service.yaml](service.yaml) | Internal HTTPS Service |
| [webhook.yaml](webhook.yaml) | Cluster-wide admission registration by default |
| [pdb.yaml](pdb.yaml) | Voluntary disruption protection |
