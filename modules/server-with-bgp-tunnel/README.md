# server-with-bgp-tunnel

Provisions a ThoughtWave server VM, optionally registers an SSH key for it,
and optionally attaches a BGP tunnel (WireGuard + BGP session) on the same
apply. Packages the three resources most real deployments reach for together
(`thoughtwave_server`, `thoughtwave_ssh_key`, `thoughtwave_bgp_tunnel`) so
callers don't have to wire them up by hand each time.

Each resource here bills independently and recurringly against the caller's
saved ThoughtWave payment method — this module doesn't change that, it just
provisions them together.

## Usage

```hcl
module "edge_node" {
  source = "../../modules/server-with-bgp-tunnel"

  name           = "edge-lax-01"
  server_tier    = "pro"
  ssh_public_key = file("~/.ssh/id_ed25519.pub")

  enable_bgp_tunnel = true
  bgp_tunnel_tier   = "standard"
  customer_asn      = 65001
  bgp_prefixes      = ["203.0.113.0/24"]
}

output "edge_node_ipv4" {
  value = module.edge_node.ipv4
}

output "edge_node_bgp_peer_key" {
  value = module.edge_node.bgp_wg_public_key
}
```

Server-only, no tunnel:

```hcl
module "basic_server" {
  source = "../../modules/server-with-bgp-tunnel"

  name           = "worker-01"
  server_tier    = "starter"
  ssh_public_key = file("~/.ssh/id_ed25519.pub")
}
```

See `variables.tf` for the full set of inputs and `outputs.tf` for what
each apply returns.
