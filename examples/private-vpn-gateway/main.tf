terraform {
  required_providers {
    thoughtwave = {
      source = "thoughtwave/thoughtwave"
    }
    null = {
      source = "hashicorp/null"
    }
  }
}

provider "thoughtwave" {}

# Pattern: a customer's own WireGuard VPN bridged onto their private VLAN.
# ThoughtWave's private networking is deliberately L2-only with no
# ThoughtWave-managed routing -- if you want to reach your VMs' private
# segment from outside (your laptop, an office, another cloud), you bring
# your own gateway VM and do the NAT/VPN yourself, same as you would on any
# other provider's VPC. This example stands up one gateway VM with
# WireGuard + NAT, and a peer VM reachable only through it.
#
# NOTE: "Pico" instances are not yet exposed as a separate Terraform
# resource -- this example uses the smallest Server VM tier (nano) as a
# stand-in. The private-networking mechanism is identical regardless of
# tier or product, so this pattern applies unchanged once Pico has its own
# resource.

resource "thoughtwave_ssh_key" "admin" {
  name       = "vpn-gateway-example admin key"
  public_key = file("~/.ssh/id_ed25519.pub")
}

resource "thoughtwave_server" "gateway" {
  tier           = "nano"
  hostname       = "vpn-gateway"
  ssh_public_key = thoughtwave_ssh_key.admin.public_key
}

# A peer instance with no public-facing service of its own -- reachable
# only via the gateway's WireGuard tunnel + the shared private VLAN.
resource "thoughtwave_server" "private_peer" {
  tier           = "nano"
  hostname       = "private-peer"
  ssh_public_key = thoughtwave_ssh_key.admin.public_key
}

resource "null_resource" "configure_gateway" {
  depends_on = [thoughtwave_server.gateway]

  connection {
    type        = "ssh"
    host        = thoughtwave_server.gateway.ipv4
    user        = thoughtwave_server.gateway.ssh_user
    private_key = file("~/.ssh/id_ed25519")
  }

  provisioner "remote-exec" {
    inline = [
      "PRIV_IF=$(ip -o link show | grep -i '${thoughtwave_server.gateway.private_mac_address}' | awk -F': ' '{print $2}'); echo \"PRIV_IF=$PRIV_IF\" | sudo tee /tmp/priv_if.env",
      "sudo apt-get update -qq",
      "sudo apt-get install -y -qq wireguard",
      "wg genkey | sudo tee /etc/wireguard/privatekey | wg pubkey | sudo tee /etc/wireguard/publickey",
      ". /tmp/priv_if.env && sudo ip addr add 10.77.0.1/24 dev \"$PRIV_IF\" || true",
      ". /tmp/priv_if.env && sudo ip link set \"$PRIV_IF\" up",
      "printf '[Interface]\\nAddress = 10.66.0.1/24\\nListenPort = 51820\\nPrivateKey = %s\\nPostUp = sysctl -w net.ipv4.ip_forward=1; iptables -t nat -A POSTROUTING -s 10.66.0.0/24 -o %s -j MASQUERADE\\nPostDown = iptables -t nat -D POSTROUTING -s 10.66.0.0/24 -o %s -j MASQUERADE\\n' \"$(sudo cat /etc/wireguard/privatekey)\" \"$PRIV_IF\" \"$PRIV_IF\" | sudo tee /etc/wireguard/wg0.conf > /dev/null",
      "sudo systemctl enable --now wg-quick@wg0",
      "echo 'Add your own laptop/office peer with: sudo wg set wg0 peer <client-pubkey> allowed-ips 10.66.0.2/32'",
    ]
  }
}

# Production note: this VM boots from a shared squashfs image with an
# ephemeral root -- the WireGuard key pair and config generated here do not
# survive a rebuild/redeploy unless layered through LunarDisk persistence
# or regenerated on every apply (this provisioner is safe to re-run, but
# will rotate keys each time -- pin a key via a Terraform variable instead
# if you need it stable across applies).

output "gateway_private_mac" {
  value = thoughtwave_server.gateway.private_mac_address
}

output "private_peer_ipv4_public" {
  description = "The peer's only public-facing address -- it has no exposed service; reach it via the gateway's WireGuard tunnel and the shared private VLAN instead."
  value       = thoughtwave_server.private_peer.ipv4
}

output "private_vlan_tag" {
  value = thoughtwave_server.gateway.private_vlan_tag
}
