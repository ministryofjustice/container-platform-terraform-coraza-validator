# Create a self-signed issuer for the dedicated webhook CA.
resource "kubectl_manifest" "selfsigned_issuer" {
  yaml_body = templatefile(
    "${path.module}/templates/selfsigned-issuer.yaml",
    {
      name      = local.selfsigned_issuer_name
      namespace = var.namespace
    }
  )

  wait_for {
    condition {
      type   = "Ready"
      status = "True"
    }
  }
}

# Generate the CA certificate and corresponding Secret.
resource "kubectl_manifest" "ca_certificate" {
  yaml_body = templatefile(
    "${path.module}/templates/ca-certificate.yaml",
    {
      name        = local.ca_name
      namespace   = var.namespace
      secret_name = local.ca_name
      issuer_name = local.selfsigned_issuer_name
    }
  )

  # Wait until cert-manager has issued the CA certificate.
  wait_for {
    condition {
      type   = "Ready"
      status = "True"
    }
  }

  depends_on = [
    kubectl_manifest.selfsigned_issuer
  ]
}

# Create an Issuer backed by the generated CA.
resource "kubectl_manifest" "ca_issuer" {
  yaml_body = templatefile(
    "${path.module}/templates/ca-issuer.yaml",
    {
      name           = local.ca_name
      namespace      = var.namespace
      ca_secret_name = local.ca_name
    }
  )

  # Ensure the CA-backed issuer is ready before requesting
  # the webhook's HTTPS serving certificate.
  wait_for {
    condition {
      type   = "Ready"
      status = "True"
    }
  }

  depends_on = [
    kubectl_manifest.ca_certificate
  ]
}

# Issue the HTTPS serving certificate.
resource "kubectl_manifest" "serving_certificate" {
  yaml_body = templatefile(
    "${path.module}/templates/serving-certificate.yaml",
    {
      name             = var.name
      namespace        = var.namespace
      secret_name      = local.tls_secret_name
      issuer_name      = local.ca_name
      service_dns_name = local.service_dns_name
    }
  )

  # Do not deploy the webhook until its serving certificate
  # and private key have been provisioned.
  wait_for {
    condition {
      type   = "Ready"
      status = "True"
    }
  }

  depends_on = [
    kubectl_manifest.ca_issuer
  ]
}