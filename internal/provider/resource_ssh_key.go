package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &SshKeyResource{}
var _ resource.ResourceWithImportState = &SshKeyResource{}

type SshKeyResource struct {
	client *Client
}

func NewSshKeyResource() resource.Resource {
	return &SshKeyResource{}
}

type SshKeyResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Name        types.String `tfsdk:"name"`
	PublicKey   types.String `tfsdk:"public_key"`
	Fingerprint types.String `tfsdk:"fingerprint"`
	CreatedAt   types.String `tfsdk:"created_at"`
}

func (r *SshKeyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_ssh_key"
}

func (r *SshKeyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an SSH public key on your ThoughtWave account, used for server VM access.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Numeric key id.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Label shown in the dashboard.",
				PlanModifiers: []planmodifier.String{
					// No update endpoint exists for this resource at all
					// (ThoughtWave has GET/POST /api/ssh-keys and DELETE
					// /api/ssh-keys/{id}, nothing else) -- a key IS its
					// public key material, so even relabeling goes through
					// delete+recreate rather than a partial update.
					stringplanmodifier.RequiresReplace(),
				},
			},
			"public_key": schema.StringAttribute{
				Required:    true,
				Description: "The public key material, e.g. \"ssh-ed25519 AAAA... comment\".",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"fingerprint": schema.StringAttribute{
				Computed:    true,
				Description: "SHA256 fingerprint, matching `ssh-keygen -lf`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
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

func (r *SshKeyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *SshKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan SshKeyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Trim only what goes to the API -- state/plan keeps the literal config
	// value untouched. public_key is Required (not Computed), so Terraform
	// enforces that the post-apply state exactly equals the planned value;
	// since the planned value is always re-derived from the config
	// expression (e.g. file("~/.ssh/id_ed25519.pub"), which always includes
	// the trailing newline every real key file ends with), trimming it here
	// would create state that disagrees with the *next* plan's config value
	// too -- a perpetual "replace this resource" diff, not just a one-time
	// apply error. The API itself trims before storing, so the trimmed
	// value only needs to exist on the wire, never in Terraform state.
	created, err := r.client.CreateSshKey(plan.Name.ValueString(), strings.TrimSpace(plan.PublicKey.ValueString()))
	if err != nil {
		resp.Diagnostics.AddError("Failed to create SSH key", err.Error())
		return
	}

	key, err := r.client.GetSshKey(created.ID)
	if err != nil || key == nil {
		msg := "key not found immediately after creation"
		if err != nil {
			msg = err.Error()
		}
		resp.Diagnostics.AddError("SSH key created but failed to read it back", msg)
		return
	}

	populateSshKeyState(&plan, key)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *SshKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state SshKeyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", state.ID.ValueString(), err))
		return
	}

	key, err := r.client.GetSshKey(id)
	if err != nil || key == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	populateSshKeyState(&state, key)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Update is never actually reachable -- both name and public_key force
// replacement -- but the interface requires implementing it.
func (r *SshKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan SshKeyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *SshKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state SshKeyResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", state.ID.ValueString(), err))
		return
	}

	if err := r.client.DeleteSshKey(id); err != nil {
		resp.Diagnostics.AddError("Failed to delete SSH key", err.Error())
		return
	}
}

func (r *SshKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.Atoi(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", "expected the numeric key id, e.g. `terraform import thoughtwave_ssh_key.example 42`")
		return
	}

	key, err := r.client.GetSshKey(id)
	if err != nil {
		resp.Diagnostics.AddError("Import failed", err.Error())
		return
	}
	if key == nil {
		resp.Diagnostics.AddError("Import failed", fmt.Sprintf("no SSH key %d found on this account", id))
		return
	}

	var state SshKeyResourceModel
	populateSshKeyState(&state, key)
	// Import is the one path with no config-sourced value to preserve --
	// there's nothing else to fall back on, so this takes the API's
	// (trimmed) value directly. The next plan will show a diff against
	// whatever's in the importing config, which is correct: Terraform
	// doesn't know what config the caller intends to pair this import
	// with.
	state.PublicKey = types.StringValue(key.PublicKey)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

// Deliberately does NOT set state.PublicKey -- see Create's comment and
// ImportState's override of it. public_key is Required+RequiresReplace, so
// its state must always equal the literal config value already carried in
// whatever SshKeyResourceModel is passed in here (from Plan on Create, or
// from the existing State on Read); reconciling it from the API's
// (whitespace-trimmed) response would disagree with the next plan's
// config-derived value and loop forever on RequiresReplace.
func populateSshKeyState(state *SshKeyResourceModel, key *SshKey) {
	state.ID = types.StringValue(strconv.Itoa(key.ID))
	state.Name = types.StringValue(key.Name)
	state.Fingerprint = types.StringValue(key.Fingerprint)
	if key.CreatedAt != "" {
		state.CreatedAt = types.StringValue(key.CreatedAt)
	}
}
