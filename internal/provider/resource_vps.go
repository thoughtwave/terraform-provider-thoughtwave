package provider

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &VpsResource{}
var _ resource.ResourceWithImportState = &VpsResource{}

type VpsResource struct {
	client *Client
}

func NewVpsResource() resource.Resource {
	return &VpsResource{}
}

type VpsResourceModel struct {
	ID           types.String `tfsdk:"id"`
	Tier         types.String `tfsdk:"tier"`
	Hostname     types.String `tfsdk:"hostname"`
	SshPublicKey types.String `tfsdk:"ssh_public_key"`
	DesiredState types.String `tfsdk:"desired_state"`
	Status       types.String `tfsdk:"status"`
	Ipv4         types.String `tfsdk:"ipv4"`
	Ipv6         types.String `tfsdk:"ipv6"`
	Cores        types.Int64  `tfsdk:"cores"`
	MemoryMb     types.Int64  `tfsdk:"memory_mb"`
	DiskGb       types.Int64  `tfsdk:"disk_gb"`
	CreatedAt    types.String `tfsdk:"created_at"`
}

func (r *VpsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_vps"
}

func (r *VpsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Provisions a ThoughtWave ServiGrid VPS (diskless, netboot-provisioned Alpine Linux, " +
			"dedicated IPv6/64 + outbound NAT44 IPv4). Wallet-metered against your account's prepaid balance " +
			"-- there's no upfront charge, creation fails with a clear error if the balance can't cover at " +
			"least 24h of runway at the tier's rate. The API has no update endpoint for any attribute here, " +
			"so every attribute forces replacement.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Numeric service id.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"tier": schema.StringAttribute{
				Required: true,
				Description: "ephemeral ($0.005/hr, 1 vCPU/256MB, no persistent storage, wiped on destroy) | " +
					"persistent ($0.005/hr, 1 vCPU/512MB, LunarDisk-backed SSH key persistence) | " +
					"ephemeral-medium ($0.01/hr, 2 vCPU/512MB, no persistent storage) | " +
					"persistent-medium ($0.01/hr, 2 vCPU/1024MB, LunarDisk-backed).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"hostname": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Sanitized to [a-zA-Z0-9-], max 64 chars. Defaults to a generated \"vps-xxxxxxxx\" name if omitted.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"ssh_public_key": schema.StringAttribute{
				Optional: true,
				Description: "Installed for root at boot (ServiGrid's guest account is always root -- there is " +
					"no ssh_user choice here), e.g. \"ssh-ed25519 AAAA... comment\". Prefer a thoughtwave_ssh_key " +
					"resource's public_key here over a literal string, so key rotation is a single place to change.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"desired_state": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Description: "running | stopped. Defaults to \"running\". Unlike every other attribute here, " +
					"changing this does NOT force replacement -- apply reconciles it against whatever the " +
					"instance's actual status is via POST /services/{id}/action (start/stop), same as a real " +
					"cloud provider's instance_state. This is what lets `terraform apply` bring an instance that " +
					"stopped outside Terraform's knowledge (e.g. a guest-initiated poweroff) back to running, " +
					"instead of the only option being a full destroy+recreate.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "provisioning | running | stopped | error | destroyed.",
			},
			"ipv4": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"ipv6": schema.StringAttribute{
				Computed:    true,
				Description: "Dedicated /64 from the vps64 pool.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"cores": schema.Int64Attribute{
				Computed:    true,
				Description: "Set by tier.",
			},
			"memory_mb": schema.Int64Attribute{
				Computed:    true,
				Description: "Set by tier.",
			},
			"disk_gb": schema.Int64Attribute{
				Computed:    true,
				Description: "Set by tier.",
			},
			"created_at": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *VpsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *Client, got %T", req.ProviderData))
		return
	}
	r.client = client
}

func (r *VpsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan VpsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// CreateVps blocks until the guest reaches "running" or "error" (or its
	// own internal timeout) -- apply genuinely waits here, there's no
	// separate "wait for ready" step.
	vps, err := r.client.CreateVps(CreateVpsRequest{
		Tier:         plan.Tier.ValueString(),
		Hostname:     plan.Hostname.ValueString(),
		SshPublicKey: plan.SshPublicKey.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to create vps", err.Error())
		return
	}

	plan.DesiredState = types.StringValue("running")
	populateVpsState(&plan, vps)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *VpsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state VpsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", state.ID.ValueString(), err))
		return
	}

	vps, err := r.client.GetVps(id)
	if err != nil || vps == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	// A destroyed/errored service still answers GET with 200 and that status
	// in the body -- it's never a 404 -- so this has to be checked explicitly,
	// not just inferred from the err/nil check above. Without this, a service
	// destroyed by something other than Terraform (e.g. the metering watchdog
	// on insufficient balance) would sit in state forever showing
	// status="destroyed" with every subsequent `apply` a silent no-op, since
	// nothing else here would ever flag a difference worth reconciling.
	if vps.Status == "destroyed" || vps.Status == "error" {
		resp.State.RemoveResource(ctx)
		return
	}

	// Default desired_state from actual status when it's not already known
	// (right after import, there's no prior state to carry forward from).
	if state.DesiredState.IsNull() || state.DesiredState.IsUnknown() {
		if vps.Status == "running" {
			state.DesiredState = types.StringValue("running")
		} else {
			state.DesiredState = types.StringValue("stopped")
		}
	}

	populateVpsState(&state, vps)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update is reachable for exactly one case: desired_state changed (every
// other attribute forces replacement via RequiresReplace, so Terraform
// would never call Update for those -- it destroys and recreates instead).
// Reconciles against the instance's CURRENT actual status, not the status
// cached in prior state, since the whole point is handling drift Terraform
// didn't cause (e.g. a guest-initiated poweroff).
func (r *VpsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan VpsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", plan.ID.ValueString(), err))
		return
	}

	current, err := r.client.GetVps(id)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read current vps status", err.Error())
		return
	}
	if current == nil || current.Status == "destroyed" || current.Status == "error" {
		resp.Diagnostics.AddError(
			"VPS no longer exists",
			fmt.Sprintf("vps %d is gone (status=%q) -- remove it from state (terraform state rm) or run apply again to recreate it", id, func() string {
				if current == nil {
					return "not found"
				}
				return current.Status
			}()),
		)
		return
	}

	wantRunning := plan.DesiredState.ValueString() != "stopped"
	isRunning := current.Status == "running"

	if wantRunning && !isRunning {
		if _, err := r.client.ServiceAction(id, "start"); err != nil {
			resp.Diagnostics.AddError("Failed to start vps", err.Error())
			return
		}
	} else if !wantRunning && isRunning {
		if _, err := r.client.ServiceAction(id, "stop"); err != nil {
			resp.Diagnostics.AddError("Failed to stop vps", err.Error())
			return
		}
	}

	updated, err := r.client.GetVps(id)
	if err != nil || updated == nil {
		resp.Diagnostics.AddError("Failed to read vps after reconciling desired_state", fmt.Sprintf("%v", err))
		return
	}

	populateVpsState(&plan, updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *VpsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state VpsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", state.ID.ValueString(), err))
		return
	}

	if err := r.client.DeleteVps(id); err != nil {
		resp.Diagnostics.AddError("Failed to delete vps", err.Error())
		return
	}
}

func (r *VpsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.Atoi(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", "expected the numeric service id, e.g. `terraform import thoughtwave_vps.example 42`")
		return
	}

	vps, err := r.client.GetVps(id)
	if err != nil {
		resp.Diagnostics.AddError("Import failed", err.Error())
		return
	}
	if vps == nil {
		resp.Diagnostics.AddError("Import failed", fmt.Sprintf("no vps %d found on this account", id))
		return
	}

	var state VpsResourceModel
	// Import can't know which tier was originally selected, or whether an
	// ssh_public_key was supplied -- the API never returns a tier back, and
	// ssh_public_key is write-only at creation. Leave both unset; the next
	// plan will show a diff, which is correct (honest about what's unknown,
	// not a guess), same convention as the Server resource's import.
	populateVpsState(&state, vps)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func populateVpsState(state *VpsResourceModel, vps *Vps) {
	state.ID = types.StringValue(strconv.Itoa(vps.ID))
	state.Hostname = types.StringValue(vps.Name)
	state.Status = types.StringValue(vps.Status)
	state.Ipv4 = types.StringValue(vps.Ipv4)
	state.Ipv6 = types.StringValue(vps.Ipv6)
	state.Cores = types.Int64Value(int64(vps.Cores))
	state.MemoryMb = types.Int64Value(int64(vps.MemoryMb))
	state.DiskGb = types.Int64Value(int64(vps.DiskGb))
	if vps.CreatedAt != "" {
		state.CreatedAt = types.StringValue(vps.CreatedAt)
	}
}
