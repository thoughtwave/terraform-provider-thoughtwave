variable "hostname" {
  type        = string
  default     = null
  description = "Server hostname, sanitized to [a-zA-Z0-9-], max 64 chars. Defaults to a generated \"srv-xxxxxxxx\" name if omitted. Also used to derive the SSH key name (\"<hostname>-key\") when ssh_key_name is not set."
}

variable "server_tier" {
  type        = string
  default     = "starter"
  description = "starter ($35/mo) | pro ($60/mo) | enterprise ($110/mo) | enterprise-xl ($200/mo)."
}

variable "ssh_user" {
  type        = string
  default     = null
  description = "Sanitized to [a-zA-Z0-9_-], max 32 chars. Defaults to \"ubuntu\" if omitted."
}

variable "ssh_public_key" {
  type        = string
  description = "SSH public key installed on the server at first boot, e.g. \"ssh-ed25519 AAAA... comment\"."
}

variable "ssh_key_name" {
  type        = string
  default     = null
  description = "Display name for the thoughtwave_ssh_key resource this module creates. Defaults to \"<hostname>-key\"."
}

variable "enable_bgp_tunnel" {
  type        = bool
  default     = false
  description = "Whether to also provision a BGP tunnel alongside the server. Off by default since it's a separate recurring charge and requires identity verification (KYC) on the account."
}

variable "bgp_tier" {
  type        = string
  default     = "starter"
  description = "starter ($39/mo) | standard ($79/mo) | pro ($99/mo) | \"24\" ($200/mo) | own-asn ($350/mo). Only used when enable_bgp_tunnel is true."
}

variable "bgp_customer_asn" {
  type        = number
  default     = null
  description = "Your ASN to peer with. Omit for an auto-assigned private ASN (64512-65534 range). Only used when enable_bgp_tunnel is true."
}

variable "bgp_prefixes" {
  type        = list(string)
  default     = []
  description = "IPv4/IPv6 prefixes to announce over the tunnel (up to 25). A prefix with a conflicting signed RPKI ROA is rejected at apply time. Only used when enable_bgp_tunnel is true."
}
