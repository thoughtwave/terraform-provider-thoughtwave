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

var _ resource.Resource = &ServerResource{}
var _ resource.ResourceWithImportState = &ServerResource{}

type ServerResource struct {
	client *Client
}

func NewServerResource() resource.Resource {
	return &ServerResource{}
}

type ServerResourceModel struct {
	ID                types.String `tfsdk:"id"`
	Tier              types.String `tfsdk:"tier"`
	Hostname          types.String `tfsdk:"hostname"`
	SshPublicKey      types.String `tfsdk:"ssh_public_key"`
	SshUser           types.String `tfsdk:"ssh_user"`
	DesiredState      types.String `tfsdk:"desired_state"`
	Status            types.String `tfsdk:"status"`
	Ipv4              types.String `tfsdk:"ipv4"`
	Ipv6              types.String `tfsdk:"ipv6"`
	Cores             types.Int64  `tfsdk:"cores"`
	MemoryMb          types.Int64  `tfsdk:"memory_mb"`
	DiskGb            types.Int64  `tfsdk:"disk_gb"`
	CreatedAt         types.String `tfsdk:"created_at"`
	PrivateMacAddress types.String `tfsdk:"private_mac_address"`
	PrivateVlanTag    types.Int64  `tfsdk:"private_vlan_tag"`
}

func (r *ServerResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_server"
}

func (r *ServerResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Provisions a ThoughtWave server VM (squashfs + persistence, cloud-init). " +
			"Charges a real recurring subscription against your account's saved payment method at creation " +
			"-- there must already be a default payment method on file, or creation fails with a clear error " +
			"pointing at https://thoughtwave.com/dashboard/billing. The API has no update endpoint for any " +
			"attribute here, so every attribute forces replacement.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Numeric service id.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"tier": schema.StringAttribute{
				Required:    true,
				Description: "nano ($18/mo) | starter ($35/mo, \"Micro\" in the dashboard) | pro ($60/mo) | enterprise ($110/mo) | enterprise-xl ($200/mo).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"hostname": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Sanitized to [a-zA-Z0-9-], max 64 chars. Defaults to a generated \"srv-xxxxxxxx\" name if omitted.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"ssh_public_key": schema.StringAttribute{
				Optional: true,
				Description: "Installed for ssh_user at first boot, e.g. \"ssh-ed25519 AAAA... comment\". " +
					"Prefer a thoughtwave_ssh_key resource's public_key here over a literal string, so key rotation " +
					"is a single place to change.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"ssh_user": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Sanitized to [a-zA-Z0-9_-], max 32 chars. Defaults to \"ubuntu\".",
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
				Computed: true,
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
			"private_mac_address": schema.StringAttribute{
				Computed: true,
				Description: "MAC address of the second NIC, on your account's private VLAN (isolated to you, " +
					"never exposed to the public internet -- every VM gets one automatically). Reference-only, " +
					"e.g. to target this interface deterministically in your own cloud-init/netplan -- not " +
					"something you configure, and not guaranteed stable across any future rebalancing.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"private_vlan_tag": schema.Int64Attribute{
				Computed:    true,
				Description: "Your account's private VLAN tag. Reference-only (e.g. for your own network diagrams) -- you never configure or act on this directly.",
			},
		},
	}
}

func (r *ServerResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *ServerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ServerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// CreateServer blocks until the VM reaches "running" or "error" (or its
	// own internal timeout) -- apply genuinely waits here, there's no
	// separate "wait for ready" step.
	server, err := r.client.CreateServer(CreateServerRequest{
		Tier:         plan.Tier.ValueString(),
		Hostname:     plan.Hostname.ValueString(),
		SshPublicKey: plan.SshPublicKey.ValueString(),
		SshUser:      plan.SshUser.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to create server", err.Error())
		return
	}

	plan.DesiredState = types.StringValue("running")
	populateServerState(&plan, server)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *ServerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ServerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", state.ID.ValueString(), err))
		return
	}

	server, err := r.client.GetServer(id)
	if err != nil || server == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	// See thoughtwave_vps's Read for why this check can't be folded into the
	// err/nil check above: a destroyed/errored service still answers GET
	// with 200 and that status in the body, never a 404.
	if server.Status == "destroyed" || server.Status == "error" {
		resp.State.RemoveResource(ctx)
		return
	}

	if state.DesiredState.IsNull() || state.DesiredState.IsUnknown() {
		if server.Status == "running" {
			state.DesiredState = types.StringValue("running")
		} else {
			state.DesiredState = types.StringValue("stopped")
		}
	}

	populateServerState(&state, server)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update is reachable for exactly one case: desired_state changed (every
// other attribute forces replacement via RequiresReplace). Reconciles
// against the instance's CURRENT actual status, not the status cached in
// prior state -- the whole point is handling drift Terraform didn't cause
// (e.g. a guest-initiated poweroff). See thoughtwave_vps's Update, same
// logic, duplicated here since the two resources don't share a model type.
func (r *ServerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ServerResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(plan.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", plan.ID.ValueString(), err))
		return
	}

	current, err := r.client.GetServer(id)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read current server status", err.Error())
		return
	}
	if current == nil || current.Status == "destroyed" || current.Status == "error" {
		resp.Diagnostics.AddError(
			"Server no longer exists",
			fmt.Sprintf("server %d is gone -- remove it from state (terraform state rm) or run apply again to recreate it", id),
		)
		return
	}

	wantRunning := plan.DesiredState.ValueString() != "stopped"
	isRunning := current.Status == "running"

	if wantRunning && !isRunning {
		if _, err := r.client.ServiceAction(id, "start"); err != nil {
			resp.Diagnostics.AddError("Failed to start server", err.Error())
			return
		}
	} else if !wantRunning && isRunning {
		if _, err := r.client.ServiceAction(id, "stop"); err != nil {
			resp.Diagnostics.AddError("Failed to stop server", err.Error())
			return
		}
	}

	updated, err := r.client.GetServer(id)
	if err != nil || updated == nil {
		resp.Diagnostics.AddError("Failed to read server after reconciling desired_state", fmt.Sprintf("%v", err))
		return
	}

	populateServerState(&plan, updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *ServerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ServerResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", state.ID.ValueString(), err))
		return
	}

	if err := r.client.DeleteServer(id); err != nil {
		resp.Diagnostics.AddError("Failed to delete server", err.Error())
		return
	}
}

func (r *ServerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.Atoi(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", "expected the numeric service id, e.g. `terraform import thoughtwave_server.example 42`")
		return
	}

	server, err := r.client.GetServer(id)
	if err != nil {
		resp.Diagnostics.AddError("Import failed", err.Error())
		return
	}
	if server == nil {
		resp.Diagnostics.AddError("Import failed", fmt.Sprintf("no server %d found on this account", id))
		return
	}

	var state ServerResourceModel
	// Import can't know which tier was originally selected, or whether an
	// ssh_public_key was supplied -- the API never returns a tier back, and
	// ssh_public_key is write-only at creation. Leave both unset; the next
	// plan will show a diff, which is correct (honest about what's unknown,
	// not a guess), same convention as the BGP tunnel resource's import.
	populateServerState(&state, server)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func populateServerState(state *ServerResourceModel, server *Server) {
	state.ID = types.StringValue(strconv.Itoa(server.ID))
	state.Hostname = types.StringValue(server.Name)
	state.Status = types.StringValue(server.Status)
	state.Ipv4 = types.StringValue(server.Ipv4)
	state.Ipv6 = types.StringValue(server.Ipv6)
	if server.SshUser != "" {
		state.SshUser = types.StringValue(server.SshUser)
	}
	state.Cores = types.Int64Value(int64(server.Cores))
	state.MemoryMb = types.Int64Value(int64(server.MemoryMb))
	state.DiskGb = types.Int64Value(int64(server.DiskGb))
	if server.CreatedAt != "" {
		state.CreatedAt = types.StringValue(server.CreatedAt)
	}
	state.PrivateMacAddress = types.StringValue(server.PrivateMacAddress)
	if server.PrivateVlanTag != nil {
		state.PrivateVlanTag = types.Int64Value(int64(*server.PrivateVlanTag))
	}
}
