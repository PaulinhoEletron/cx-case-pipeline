output "api_id" {
  value = module.api.api_id
}

output "function_name" {
  value = module.api.function_name
}

output "worker_function_name" {
  value = module.worker.function_name
}

output "table_name" {
  value = module.table.name
}

output "queue_url" {
  value = module.queue.url
}

output "acm_validation_records" {
  description = "CNAME records to add in Cloudflare (DNS only) to validate the certificate."
  value = [
    for o in aws_acm_certificate.domain.domain_validation_options : {
      name  = o.resource_record_name
      type  = o.resource_record_type
      value = o.resource_record_value
    }
  ]
}

output "domain_target" {
  description = "CNAME target for the custom domain in Cloudflare (proxied)."
  value       = aws_apigatewayv2_domain_name.domain.domain_name_configuration[0].target_domain_name
}
