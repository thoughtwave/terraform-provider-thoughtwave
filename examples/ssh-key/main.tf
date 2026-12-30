terraform {
  required_providers {
    thoughtwave = {
      source = "thoughtwave/thoughtwave"
    }
  }
}

provider "thoughtwave" {}

resource "thoughtwave_ssh_key" "deploy" {
  name       = "CI deploy key"
  public_key = file("~/.ssh/id_ed25519.pub")
}
