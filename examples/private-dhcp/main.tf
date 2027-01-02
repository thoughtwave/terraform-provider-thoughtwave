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

# Demonstrates private networking: every server VM gets a second NIC on
# your account's private VLAN automatically (net2 inside Proxmox, visible
# here as private_mac_address/private_vlan_tag). ThoughtWave does not manage
# addressing on this segment at all -- you bring your own IPs, your own
# DHCP, your own protocols. This example runs a DHCP server on that private
# interface so other VMs on the same VLAN can pick up addresses automatically
# instead of being statically configured.

resource "thoughtwave_ssh_key" "admin" {
  name       = "dhcp-example admin key"
  public_key = file("~/.ssh/id_ed25519.pub")
}

resource "thoughtwave_server" "dhcp_server" {
  tier           = "nano"
  hostname       = "private-dhcp"
  ssh_public_key = thoughtwave_ssh_key.admin.public_key
}

# Any other VM on your account lands on the same private VLAN tag
# automatically -- there's nothing to configure to "join" it.
resource "thoughtwave_server" "client" {
  tier           = "nano"
  hostname       = "dhcp-client-demo"
  ssh_public_key = thoughtwave_ssh_key.admin.public_key
}

resource "null_resource" "configure_dhcp" {
  depends_on = [thoughtwave_server.dhcp_server]

  connection {
    type        = "ssh"
    host        = thoughtwave_server.dhcp_server.ipv4
    user        = thoughtwave_server.dhcp_server.ssh_user
    private_key = file("~/.ssh/id_ed25519")
  }

  provisioner "remote-exec" {
    inline = [
      # Resolve the private interface by MAC rather than assuming an
      # interface name -- robust to any future PCI/enumeration change.
      "PRIV_IF=$(ip -o link show | grep -i '${thoughtwave_server.dhcp_server.private_mac_address}' | awk -F': ' '{print $2}'); echo \"PRIV_IF=$PRIV_IF\" | sudo tee /tmp/priv_if.env",
      "sudo apt-get update -qq",
      "sudo apt-get install -y -qq isc-dhcp-server",
      "printf 'default-lease-time 600;\\nmax-lease-time 7200;\\nsubnet 10.99.0.0 netmask 255.255.255.0 {\\n  range 10.99.0.50 10.99.0.200;\\n  option routers 10.99.0.1;\\n  option domain-name-servers 1.1.1.1, 8.8.8.8;\\n}\\n' | sudo tee /etc/dhcp/dhcpd.conf > /dev/null",
      ". /tmp/priv_if.env && sudo ip addr add 10.99.0.1/24 dev \"$PRIV_IF\" || true",
      ". /tmp/priv_if.env && sudo ip link set \"$PRIV_IF\" up",
      ". /tmp/priv_if.env && printf 'INTERFACESv4=\"%s\"\\n' \"$PRIV_IF\" | sudo tee /etc/default/isc-dhcp-server > /dev/null",
      "sudo systemctl restart isc-dhcp-server",
      "sudo systemctl enable isc-dhcp-server",
    ]
  }
}

# Production note: this VM boots from a shared squashfs image with an
# ephemeral root -- packages installed via remote-exec do not survive a
# rebuild/redeploy unless layered through LunarDisk persistence. For a
# durable DHCP server, bake this into your own image or re-run this
# provisioner on every apply (it's idempotent as written).

output "dhcp_server_private_mac" {
  value = thoughtwave_server.dhcp_server.private_mac_address
}

output "private_vlan_tag" {
  value = thoughtwave_server.dhcp_server.private_vlan_tag
}
