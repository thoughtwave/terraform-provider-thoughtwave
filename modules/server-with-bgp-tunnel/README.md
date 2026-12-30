# server-with-bgp-tunnel

Stands up a ThoughtWave server VM with an SSH key attached, and optionally a
BGP tunnel alongside it. Packages the common "give me a box with network
presence" pattern as one module instead of three separate resource blocks.

The server and the BGP tunnel are **not linked at the API level** — they're
two independent subscriptions bundled here for convenience because they're
often provisioned together, not because ThoughtWave models them as one unit.

## Usage

```hcl
module "server" {
  source = "github.com/thoughtwave/terraform-provider-thoughtwave//modules/server-with-bgp-tunnel"

  hostname       = "edge-01"
  server_tier    = "pro"
  ssh_public_key = file("~/.ssh/id_ed25519.pub")

  enable_bgp_tunnel = true
  bgp_tier          = "standard"
  bgp_prefixes      = ["203.0.113.0/24"]
}

output "server_ipv4" {
  value = module.server.server_ipv4
}

output "bgp_wg_config_hint" {
  value = module.server.enable_bgp_tunnel ? "peer ${module.server.bgp_server_endpoint}" : null
}
```

Server-only (no BGP tunnel — the default):

```hcl
module "server" {
  source         = "github.com/thoughtwave/terraform-provider-thoughtwave//modules/server-with-bgp-tunnel"
  hostname       = "worker-01"
  ssh_public_key = file("~/.ssh/id_ed25519.pub")
}
```

## Requirements

A ThoughtWave API key (`THOUGHTWAVE_API_KEY` env var, or configured on the
`thoughtwave` provider block in the root module) with a default payment
method on file — both the server and, if enabled, the BGP tunnel charge a
real recurring subscription synchronously at creation. BGP tunnels also
require identity verification (KYC) on the account.

See [variables.tf](./variables.tf) for all inputs and [outputs.tf](./outputs.tf)
for everything returned.
