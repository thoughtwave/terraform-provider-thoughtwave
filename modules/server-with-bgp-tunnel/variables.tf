variable "name" {
  type        = string
  description = "Hostname for the server, and the basis for the SSH key's label if one is created."
}

variable "server_tier" {
  type        = string
  description = "starter ($35/mo) | pro ($60/mo) | enterprise ($110/mo) | enterprise-xl ($200/mo)."
  default     = "starter"
}

variable "ssh_public_key" {
  type        = string
  description = "Public key material installed on the server at first boot, e.g. \"ssh-ed25519 AAAA... comment\". Omit to provision with no SSH key access."
  default     = null
}

variable "ssh_user" {
  type        = string
  description = "User the SSH key is installed for. Defaults to \"ubuntu\" if omitted."
  default     = null
}

variable "enable_bgp_tunnel" {
  type        = bool
  description = "Whether to also provision a BGP tunnel (WireGuard + BGP session) alongside the server."
  default     = false
}

variable "bgp_tunnel_tier" {
  type        = string
  description = "starter ($39/mo, 50Mbps) | standard ($79/mo, 200Mbps) | pro ($99/mo, 1Gbps) | \"24\" ($200/mo) | own-asn ($350/mo). Only used if enable_bgp_tunnel is true."
  default     = "starter"
}

variable "customer_asn" {
  type        = number
  description = "Your ASN to peer with over the BGP tunnel. Omit for an auto-assigned private ASN (64512-65534). Only used if enable_bgp_tunnel is true."
  default     = null
}

variable "bgp_prefixes" {
  type        = list(string)
  description = "IPv4/IPv6 prefixes to announce over the BGP tunnel. A prefix with a conflicting signed RPKI ROA is rejected at apply time. Only used if enable_bgp_tunnel is true."
  default     = null
}
