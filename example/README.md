# Example

Deploys the local module to an existing EKS cluster named by the Terraform workspace. See [prerequisites](../docs/operations.md#prerequisites). Use a development cluster and valid AWS credentials. Select the correct workspace before planning.

```bash
terraform init
terraform workspace select <cluster-name>
terraform plan -var='image=<published-compatible-image>'
```

Review the plan before applying with the same image argument. The example does not create EKS, cert-manager, Envoy Gateway or the CP ConfigMap.
