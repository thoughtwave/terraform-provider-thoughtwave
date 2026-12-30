terraform {
  required_providers {
    thoughtwave = {
      source = "thoughtwave/thoughtwave"
    }
  }
}

# api_key reads from THOUGHTWAVE_API_KEY if not set here.
# Get a key at https://thoughtwave.com/developers/api-keys
provider "thoughtwave" {}

resource "thoughtwave_oauth_app" "example" {
  name          = "Example App"
  description   = "Managed by Terraform"
  redirect_uris = ["https://example.com/auth/callback"]
  scopes        = "openid email profile"
  website_url   = "https://example.com"
}

output "client_id" {
  value = thoughtwave_oauth_app.example.client_id
}

# Marked sensitive by the provider schema -- `terraform output client_secret`
# still shows it on request, but it won't print in a normal plan/apply.
output "client_secret" {
  value     = thoughtwave_oauth_app.example.client_secret
  sensitive = true
}
