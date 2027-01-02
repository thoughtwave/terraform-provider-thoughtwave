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

# Pattern: a customer-managed IPv6 router for the private VLAN. ThoughtWave
# doesn't manage addressing on the private segment at all -- if you want
# IPv6 on your own VMs there, you bring your own /64 (or a ULA range for a
# fully private setup, as used below) and run your own router advertising
# it via radvd. Every other VM on the same private VLAN picks up an address
# via SLAAC automatically, no ThoughtWave-side configuration required.
#
# This example uses fd00:thoughtwave:1::/64, a Unique Local Address (ULA)
# range -- fine for VM-to-VM traffic on the private segment. Swap in a real
# /64 you own (e.g. routed to you via a BGP tunnel -- see the bgp-tunnel
# example) if you need this traffic to reach the public internet.

resource "thoughtwave_ssh_key" "admin" {
  name       = "ipv6-router-example admin key"
  public_key = file("~/.ssh/id_ed25519.pub")
}

resource "thoughtwave_server" "router" {
  tier           = "nano"
  hostname       = "private-ipv6-router"
  ssh_public_key = thoughtwave_ssh_key.admin.public_key
}

# Picks up a private-VLAN IPv6 address via SLAAC from the router above --
# no static configuration needed on this VM at all.
resource "thoughtwave_server" "client" {
  tier           = "nano"
  hostname       = "ipv6-client-demo"
  ssh_public_key = thoughtwave_ssh_key.admin.public_key
}

resource "null_resource" "configure_router" {
  depends_on = [thoughtwave_server.router]

  connection {
    type        = "ssh"
    host        = thoughtwave_server.router.ipv4
    user        = thoughtwave_server.router.ssh_user
    private_key = file("~/.ssh/id_ed25519")
  }

  provisioner "remote-exec" {
    inline = [
      "PRIV_IF=$(ip -o link show | grep -i '${thoughtwave_server.router.private_mac_address}' | awk -F': ' '{print $2}'); echo \"PRIV_IF=$PRIV_IF\" | sudo tee /tmp/priv_if.env",
      "sudo apt-get update -qq",
      "sudo apt-get install -y -qq radvd",
      ". /tmp/priv_if.env && sudo ip -6 addr add fd00:thoughtwave:1::1/64 dev \"$PRIV_IF\" || true",
      ". /tmp/priv_if.env && sudo ip link set \"$PRIV_IF\" up",
      ". /tmp/priv_if.env && printf 'interface %s {\\n  AdvSendAdvert on;\\n  prefix fd00:thoughtwave:1::/64 {\\n    AdvOnLink on;\\n    AdvAutonomous on;\\n  };\\n};\\n' \"$PRIV_IF\" | sudo tee /etc/radvd.conf > /dev/null",
      "sudo sysctl -w net.ipv6.conf.all.forwarding=1",
      "sudo systemctl enable --now radvd",
    ]
  }
}

# Production note: this VM boots from a shared squashfs image with an
# ephemeral root -- radvd's config here does not survive a rebuild/redeploy
# unless layered through LunarDisk persistence or this provisioner is
# re-run (safe to re-run as written).

output "router_private_mac" {
  value = thoughtwave_server.router.private_mac_address
}

output "private_vlan_tag" {
  value = thoughtwave_server.router.private_vlan_tag
}

output "note" {
  value = "thoughtwave_server.client should pick up an fd00:thoughtwave:1::/64 address via SLAAC once the router's radvd is up -- check with 'ip -6 addr' over SSH."
}
