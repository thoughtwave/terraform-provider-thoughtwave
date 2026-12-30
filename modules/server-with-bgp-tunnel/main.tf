terraform {
  required_providers {
    thoughtwave = {
      source = "thoughtwave/thoughtwave"
    }
  }
}

# Registers the key on the account for dashboard visibility/management.
# The server resource below gets the same public_key material directly
# (POST /api/v1/server takes the raw string, not a key id -- there's no
# thoughtwave_ssh_key data source in this provider to look one up by id),
# so this resource and the server's ssh_public_key are two independent
# uses of the one string the caller supplies, not a dependency.
resource "thoughtwave_ssh_key" "this" {
  count = var.ssh_public_key != null ? 1 : 0

  name       = "${var.name}-key"
  public_key = var.ssh_public_key
}

resource "thoughtwave_server" "this" {
  tier           = var.server_tier
  hostname       = var.name
  ssh_public_key = var.ssh_public_key
  ssh_user       = var.ssh_user
}

resource "thoughtwave_bgp_tunnel" "this" {
  count = var.enable_bgp_tunnel ? 1 : 0

  tier         = var.bgp_tunnel_tier
  customer_asn = var.customer_asn
  prefixes     = var.bgp_prefixes
}
