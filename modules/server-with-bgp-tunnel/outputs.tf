output "server_id" {
  value       = thoughtwave_server.this.id
  description = "Numeric service id of the provisioned server."
}

output "ipv4" {
  value       = thoughtwave_server.this.ipv4
  description = "The server's public IPv4 address."
}

output "ipv6" {
  value       = thoughtwave_server.this.ipv6
  description = "The server's public IPv6 address."
}

output "ssh_user" {
  value       = thoughtwave_server.this.ssh_user
  description = "SSH user configured on the server."
}

output "bgp_tunnel_id" {
  value       = var.enable_bgp_tunnel ? thoughtwave_bgp_tunnel.this[0].tunnel_id : null
  description = "Tunnel id, if enable_bgp_tunnel was true."
}

output "bgp_wg_public_key" {
  value       = var.enable_bgp_tunnel ? thoughtwave_bgp_tunnel.this[0].wg_public_key : null
  description = "Server-side WireGuard public key for the BGP tunnel, if enable_bgp_tunnel was true. Needed to configure the customer-side WireGuard peer."
}

output "bgp_server_endpoint" {
  value       = var.enable_bgp_tunnel ? thoughtwave_bgp_tunnel.this[0].server_endpoint : null
  description = "WireGuard endpoint to connect to, if enable_bgp_tunnel was true."
}
