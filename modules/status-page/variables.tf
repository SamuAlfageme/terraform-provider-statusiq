variable "name" {
  description = "Public name of the status page."
  type        = string
}

variable "description" {
  description = "Description of the status page."
  type        = string
  default     = null
}

variable "company_name" {
  description = "Legal name of your organization, used in notification emails."
  type        = string
  default     = null
}

variable "website_url" {
  description = "URL visitors are sent to when clicking the status page logo."
  type        = string
  default     = null
}

variable "notification_from_email" {
  description = "Sender address of notification emails, e.g. \"Acme Updates <noreply@acme.example>\"."
  type        = string
  default     = null
}

variable "support_email" {
  description = "Address receiving subscriber replies."
  type        = string
  default     = null
}

variable "footer" {
  description = "Optional footer of the status page."
  type = object({
    content          = string
    background_color = optional(string)
    color            = optional(string)
    text_align       = optional(string)
  })
  default = null
}

variable "component_groups" {
  description = <<-EOT
    Components to publish, keyed by component group name. Each component is created
    in its group. Use the group name "" for components that should not be grouped.
  EOT
  type = map(object({
    description = optional(string)
    components = map(object({
      description         = optional(string)
      site24x7_automation = optional(bool, false)
      email_automation    = optional(bool, false)
    }))
  }))
  default = {}
}
