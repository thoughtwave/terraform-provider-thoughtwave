terraform {
  required_providers {
    thoughtwave = {
      source = "thoughtwave/thoughtwave"
    }
  }
}

resource "thoughtwave_ssh_key" "this" {
  name       = coalesce(var.ssh_key_name, var.hostname != null ? "${var.hostname}-key" : null, "server-with-bgp-tunnel-key")
  public_key = var.ssh_public_key
}

resource "thoughtwave_server" "this" {
  tier           = var.server_tier
  hostname       = var.hostname
  ssh_user       = var.ssh_user
  ssh_public_key = thoughtwave_ssh_key.this.public_key
}

# Not attached to the server in any way at the API level -- a BGP tunnel is
# its own independent service/subscription, routed to whatever customer
# network the tunnel_ip_customer/wg config ends up configured on. Bundled
# here only because "server + BGP-peered network presence" is a common
# pairing, not because the API models them as linked.
resource "thoughtwave_bgp_tunnel" "this" {
  count = var.enable_bgp_tunnel ? 1 : 0

  tier         = var.bgp_tier
  customer_asn = var.bgp_customer_asn
  prefixes     = var.bgp_prefixes
}
