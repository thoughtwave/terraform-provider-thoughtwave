# terraform-provider-thoughtwave

A Terraform provider for managing resources on the ThoughtWave platform
(thoughtwave.com). Resources: `thoughtwave_oauth_app` (manage "Log in with
ThoughtWave" OAuth clients as code), `thoughtwave_bgp_tunnel` (provision
and manage BGP tunnels as code), and `thoughtwave_ssh_key` (manage SSH keys
used for server VM access).

## Why this exists

ThoughtWave's OAuth app management (`/api/oauth/apps`) was session-cookie-only
until this provider was built -- no API key path at all, which made it
unusable for Terraform (or any other non-interactive client). That's now
fixed (see `site/src/app/api/oauth/apps/route.ts` and
`site/src/app/api/oauth/apps/[id]/route.ts` -- both accept `Authorization:
Bearer twk_...` now, same as every other `/api/v1/*` route).

## Install

```
go build -o terraform-provider-thoughtwave .
```

For local development against an unreleased build, `make dev-override`
writes a `.terraformrc` pointing `registry.terraform.io/thoughtwave/thoughtwave`
at your locally-built binary -- see the GNUmakefile. **Skip `terraform init`
entirely** while a dev override is active; Terraform will tell you this too
if you try.

## Use

```hcl
terraform {
  required_providers {
    thoughtwave = {
      source = "thoughtwave/thoughtwave"
    }
  }
}

provider "thoughtwave" {
  # api_key also reads from THOUGHTWAVE_API_KEY -- get one at
  # https://thoughtwave.com/developers/api-keys
}

resource "thoughtwave_oauth_app" "my_app" {
  name          = "My App"
  redirect_uris = ["https://myapp.com/auth/callback"]
  scopes        = "openid email profile"
}

output "client_id" {
  value = thoughtwave_oauth_app.my_app.client_id
}
```

## `thoughtwave_oauth_app` -- things that aren't obvious from the schema alone

- **`client_secret` is write-once.** ThoughtWave returns it only at creation
  (or when rotated) -- Terraform preserves whatever value it first saw across
  every later `Read`, since the API itself never returns it again. If state
  is lost, the real secret is gone; there's no way to recover it short of
  rotating (which invalidates the old one) or recreating the app.
- **Import can't recover `client_secret` either**, for the same reason --
  `terraform import thoughtwave_oauth_app.x <numeric id>` sets it to an empty
  string and emits a warning. You'll want to rotate it (via the dashboard)
  right after importing if this resource needs to actually authenticate
  anything.
- **Import uses the numeric app id, not `client_id`.** `GET
  /api/oauth/apps/{id}` and friends are keyed by a separate internal integer,
  which this provider surfaces as `id`. Find it via the dashboard or `GET
  /api/oauth/apps` (lists both).
- **Destroy deactivates, it doesn't delete.** ThoughtWave's `DELETE
  /api/oauth/apps/{id}` sets `active=false` rather than removing the row --
  there's no hard-delete in the real API today. `terraform destroy` still
  removes it from Terraform's state as normal; the app becomes unusable
  (consent/token requests fail) but the row persists server-side. If
  ThoughtWave adds a real hard-delete later, swap `DeleteOAuthApp` in
  `internal/provider/client.go` to call it instead.
- **`trusted` can't be set through this resource** -- only ThoughtWave staff
  can grant an app the "skip consent screen" flag. It's `Computed`-only here.

## `thoughtwave_bgp_tunnel` -- things that aren't obvious from the schema alone

```hcl
resource "thoughtwave_bgp_tunnel" "my_tunnel" {
  tier          = "starter"            # starter | standard | pro | "24" | own-asn
  customer_asn  = 65001                # optional -- omit for an auto-assigned private ASN
  prefixes      = ["203.0.113.0/24"]   # optional, default []
}
```

- **Charges a real recurring subscription at creation**, synchronously,
  off-session, against the account's saved default payment method -- the
  same bar thoughtwave.com's own checkout already applies to BGP products,
  not a new policy. `apply` fails with a clear error if there's no payment
  method on file or the charge fails; nothing gets provisioned in that case.
- **`id` is `"<service_id>:<tunnel_id>"`**, not a single opaque ID -- the
  real API has no single tunnel-id-only read endpoint, only
  `GET /api/services/{serviceId}/bgp` (which returns every sibling tunnel on
  that service, up to 5). Import with
  `terraform import thoughtwave_bgp_tunnel.x <service_id>:<tunnel_id>`.
- **`prefixes` can be rejected at apply time (400), not silently
  filtered.** Any prefix with a signed RPKI ROA naming a *different* ASN as
  the authorized origin fails the whole create/update -- the one real hard
  gate in this feature (everything else, including whether the ASN itself
  is verified via PeeringDB, is advisory-only by design on the ThoughtWave
  side, see `lib/bgp/verify.ts`'s header comment in the main site repo).
- **Destroy can fail with a clear, actionable error if this is the only
  tunnel on the subscription.** ThoughtWave has no subscription-cancellation
  API at all today (checked across the whole site, not just BGP) -- removing
  the last tunnel on a plan is blocked server-side rather than left in a
  confusing half-active state. The error tells you to cancel from the
  dashboard and then `terraform state rm` this resource. Adding a sibling
  tunnel first (a second `thoughtwave_bgp_tunnel` resource) and destroying
  that one instead works fine, since removal only fails on the *last*
  tunnel.
- **`customer_asn` cannot be set to ThoughtWave's own server ASN**
  (iBGP would grant materially more trust than a normal customer session) --
  the API itself returns 403 for this, not a client-side check in this
  provider.
- **`tier` forces replacement if changed** (`RequiresReplace`) -- there's no
  "upgrade in place" endpoint for the base subscription tier, only for
  `commit_mbps` within a tier's pool (which this resource does support
  updating in place).

## Registry publishing (not done yet)

This provider isn't published to registry.terraform.io yet. That needs,
roughly:
1. A GPG key for signing releases (`gpg --full-generate-key`, then add the
   public key under the `thoughtwave` namespace at
   registry.terraform.io/settings/gpg-keys).
2. `goreleaser` wired up (`.goreleaser.yml` + a GitHub Actions workflow) to
   cut signed, versioned releases on tag push -- see HashiCorp's
   [terraform-provider-scaffolding-framework](https://github.com/hashicorp/terraform-provider-scaffolding-framework)
   for the standard release pipeline to copy.
3. `tfplugindocs generate` for registry-formatted docs (a `docs/` dir this
   repo doesn't have yet).
4. A public GitHub repo at `github.com/thoughtwave/terraform-provider-thoughtwave`,
   then "Publish provider" at registry.terraform.io/publish/provider.

None of that is code work specific to the `thoughtwave_oauth_app` resource --
it's the same pipeline `terraform-provider-stratum` will eventually need too,
so it's worth building once and reusing, not duplicating per-provider.
