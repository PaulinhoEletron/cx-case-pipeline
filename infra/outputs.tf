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
