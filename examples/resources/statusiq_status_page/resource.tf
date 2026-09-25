resource "statusiq_status_page" "acme" {
  name                    = "Acme Status"
  description             = "Real-time operational status of Acme services."
  company_name            = "Acme Corporation"
  website_url             = "https://www.acme.example"
  notification_from_email = "Acme Updates <noreply@acme.example>"
  support_email           = "support@acme.example"

  footer = {
    content          = "Questions? Contact **support@acme.example**"
    background_color = "#FFFFFF"
    color            = "#000000"
    text_align       = "center"
  }
}

output "status_page_url" {
  value = statusiq_status_page.acme.url
}
