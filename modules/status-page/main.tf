resource "statusiq_status_page" "this" {
  name                    = var.name
  description             = var.description
  company_name            = var.company_name
  website_url             = var.website_url
  notification_from_email = var.notification_from_email
  support_email           = var.support_email
  footer                  = var.footer
}

resource "statusiq_component_group" "this" {
  for_each = { for name, group in var.component_groups : name => group if name != "" }

  status_page_id = statusiq_status_page.this.id
  name           = each.key
  description    = each.value.description
}

locals {
  components = merge([
    for group_name, group in var.component_groups : {
      for name, component in group.components : "${group_name}/${name}" => merge(component, {
        name  = name
        group = group_name
      })
    }
  ]...)
}

resource "statusiq_component" "this" {
  for_each = local.components

  status_page_id      = statusiq_status_page.this.id
  component_group_id  = each.value.group == "" ? null : statusiq_component_group.this[each.value.group].id
  name                = each.value.name
  description         = each.value.description
  site24x7_automation = each.value.site24x7_automation
  email_automation    = each.value.email_automation
}
