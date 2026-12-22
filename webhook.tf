resource "kubectl_manifest" "webhook" {
  yaml_body = templatefile(
    "${path.module}/templates/webhook.yaml",
    {
      name               = var.name
      namespace          = var.namespace
      webhook_name       = local.webhook_name
      failure_policy     = var.webhook_failure_policy
      timeout_seconds    = var.webhook_timeout_seconds
      namespace_selector = var.namespace_selector
      service_port       = local.service_port
    }
  )

  # cert-manager owns the injected CA bundle.
  # Avoid treating certificate injection as Terraform drift.
  ignore_fields = [
    "webhooks.0.clientConfig.caBundle"
  ]

  # Wait for cert-manager to inject a non-empty CA bundle
  # before considering webhook registration complete.
  wait_for {
    field {
      key        = "webhooks.[0].clientConfig.caBundle"
      value      = ".+"
      value_type = "regex"
    }
  }

  # Register admission only after the validator Deployment
  # has rolled out and its Service has been created.
  depends_on = [
    kubectl_manifest.deployment,
    kubectl_manifest.service
  ]
}