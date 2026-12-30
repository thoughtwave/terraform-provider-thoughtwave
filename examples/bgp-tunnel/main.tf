terraform {
  required_providers {
    thoughtwave = {
      source = "thoughtwave/thoughtwave"
    }
  }
}

# api_key reads from THOUGHTWAVE_API_KEY if not set here.
# Get a key (with the bgp:provision and bgp:manage scopes) at
# https://thoughtwave.com/developers/api-keys
provider "thoughtwave" {}

resource "thoughtwave_bgp_tunnel" "example" {
  tier          = "starter"            # starter | standard | pro | "24" | own-asn
  customer_asn  = 65001                # optional -- omit for an auto-assigned private ASN
  prefixes      = ["203.0.113.0/24"]   # optional -- a prefix with a conflicting signed RPKI
                                        # ROA is rejected (400) at apply time, not silently skipped
}

output "wg_public_key" {
  value = thoughtwave_bgp_tunnel.example.wg_public_key
}

output "server_endpoint" {
  value = "${thoughtwave_bgp_tunnel.example.server_endpoint}:${thoughtwave_bgp_tunnel.example.listen_port}"
}

output "tunnel_ip_customer" {
  value = thoughtwave_bgp_tunnel.example.tunnel_ip_customer
}

output "bgp_state" {
  # idle until your side of the session comes up -- see bgp_state's schema
  # description. A tunnel can be status=active with bgp_state=idle.
  value = thoughtwave_bgp_tunnel.example.bgp_state
}
