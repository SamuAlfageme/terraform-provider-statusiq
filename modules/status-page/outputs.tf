output "status_page_id" {
  description = "ID of the status page."
  value       = statusiq_status_page.this.id
}

output "url" {
  description = "Public URL of the status page."
  value       = statusiq_status_page.this.url
}

output "rss_url" {
  description = "RSS feed of the status page."
  value       = statusiq_status_page.this.rss_url
}

output "component_group_ids" {
  description = "IDs of the component groups, by name."
  value       = { for name, group in statusiq_component_group.this : name => group.id }
}

output "component_ids" {
  description = "IDs of the components, keyed by \"<group>/<component>\"."
  value       = { for key, component in statusiq_component.this : key => component.id }
}

output "automation_emails" {
  description = "Email automation addresses of the components that have email automation enabled."
  value       = { for key, component in statusiq_component.this : key => component.automation_email if component.email_automation }
}
