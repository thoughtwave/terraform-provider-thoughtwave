output "server_id" {
  value = thoughtwave_server.this.id
}

output "server_hostname" {
  value = thoughtwave_server.this.hostname
}

output "server_status" {
  value = thoughtwave_server.this.status
}

output "server_ipv4" {
  value = thoughtwave_server.this.ipv4
}

output "server_ipv6" {
  value = thoughtwave_server.this.ipv6
}

output "ssh_user" {
  value = thoughtwave_server.this.ssh_user
}

output "ssh_key_fingerprint" {
  value = thoughtwave_ssh_key.this.fingerprint
}

output "bgp_tunnel_id" {
  value       = var.enable_bgp_tunnel ? thoughtwave_bgp_tunnel.this[0].tunnel_id : null
  description = "null when enable_bgp_tunnel = false."
}

output "bgp_wg_public_key" {
  value = var.enable_bgp_tunnel ? thoughtwave_bgp_tunnel.this[0].wg_public_key : null
}

output "bgp_server_endpoint" {
  value = var.enable_bgp_tunnel ? "${thoughtwave_bgp_tunnel.this[0].server_endpoint}:${thoughtwave_bgp_tunnel.this[0].listen_port}" : null
}

output "bgp_tunnel_ip_customer" {
  value = var.enable_bgp_tunnel ? thoughtwave_bgp_tunnel.this[0].tunnel_ip_customer : null
}

output "bgp_state" {
  value       = var.enable_bgp_tunnel ? thoughtwave_bgp_tunnel.this[0].bgp_state : null
  description = "idle until your side of the session comes up -- a tunnel can be status=active with bgp_state=idle. null when enable_bgp_tunnel = false."
}
