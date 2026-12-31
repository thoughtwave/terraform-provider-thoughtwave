package provider

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &PostgresResource{}

type PostgresResource struct {
	client *Client
}

func NewPostgresResource() resource.Resource {
	return &PostgresResource{}
}

type PostgresResourceModel struct {
	ID            types.String `tfsdk:"id"`
	Tier          types.String `tfsdk:"tier"`
	Hostname      types.String `tfsdk:"hostname"`
	AllowedCidrs  types.List   `tfsdk:"allowed_cidrs"`
	AdminUsername types.String `tfsdk:"admin_username"`
	AdminPassword types.String `tfsdk:"admin_password"`
	Port          types.Int64  `tfsdk:"port"`
	Status        types.String `tfsdk:"status"`
	Ipv4          types.String `tfsdk:"ipv4"`
	Ipv6          types.String `tfsdk:"ipv6"`
	Cores         types.Int64  `tfsdk:"cores"`
	MemoryMb      types.Int64  `tfsdk:"memory_mb"`
	DiskGb        types.Int64  `tfsdk:"disk_gb"`
	CreatedAt     types.String `tfsdk:"created_at"`
}

func (r *PostgresResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_postgres"
}

func (r *PostgresResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Provisions a ThoughtWave managed PostgreSQL instance (dedicated VM, TLS-only, " +
			"firewall-enforced IP allowlist). Wallet-metered against your account's prepaid balance, same " +
			"model as thoughtwave_vps/thoughtwave_server -- creation fails with a clear error if the balance " +
			"can't cover at least 24h of runway at the tier's rate.\n\n" +
			"IMPORTANT (as of this resource's first release): the public API this resource calls provisions " +
			"the underlying VM but does not yet install/configure PostgreSQL on it -- that first-boot " +
			"integration is still pending on ThoughtWave's side. Treat this resource as provisioning " +
			"infrastructure, not yet a working database, until that lands.\n\n" +
			"The API has no update endpoint for any attribute here yet (including allowed_cidrs), so every " +
			"attribute forces replacement.",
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
				Description: "starter (1 vCPU/2GB/20GB, ~$0.035/hr) | standard (2 vCPU/4GB/50GB, ~$0.0625/hr) | " +
					"pro (4 vCPU/8GB/100GB, ~$0.11/hr). Deliberately priced above the matching plain-VM tier -- " +
					"that premium is the managed-service value (TLS setup, firewall-enforced CIDR allowlisting).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"hostname": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Sanitized to [a-zA-Z0-9-], max 64 chars. Defaults to a generated \"pg-xxxxxxxx\" name if omitted.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"allowed_cidrs": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Inbound connection allowlist, e.g. [\"203.0.113.0/24\"]. Enforced via a Proxmox " +
					"firewall IN rule on the instance -- fails closed: omitted or empty means NO inbound " +
					"connections are permitted until this is set. Forces replacement to change (no update " +
					"endpoint yet).",
				PlanModifiers: []planmodifier.List{
					listplanmodifier.RequiresReplace(),
				},
			},
			"admin_username": schema.StringAttribute{
				Computed:    true,
				Description: "Always \"twadmin\" currently.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"admin_password": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "Generated once at creation and returned exactly once by the API. Not retrievable again -- if it's lost, the only recovery is destroying and recreating this resource.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"port": schema.Int64Attribute{
				Computed:    true,
				Description: "Always 5432 currently.",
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
		},
	}
}

func (r *PostgresResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *PostgresResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan PostgresResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var cidrs []string
	if !plan.AllowedCidrs.IsNull() && !plan.AllowedCidrs.IsUnknown() {
		resp.Diagnostics.Append(plan.AllowedCidrs.ElementsAs(ctx, &cidrs, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	result, vps, err := r.client.CreatePostgres(CreatePostgresRequest{
		Tier:         plan.Tier.ValueString(),
		Hostname:     plan.Hostname.ValueString(),
		AllowedCidrs: cidrs,
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to create postgres instance", err.Error())
		return
	}

	populatePostgresState(&plan, result, vps)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *PostgresResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state PostgresResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", state.ID.ValueString(), err))
		return
	}

	// Reuses GetVps as-is -- it already hits the generic /api/v1/services/{id}
	// route, which works for any service type. See client.go's comment on
	// CreatePostgres for why Read/Delete don't need their own API calls.
	vps, err := r.client.GetVps(id)
	if err != nil || vps == nil {
		resp.State.RemoveResource(ctx)
		return
	}
	if vps.Status == "destroyed" || vps.Status == "error" {
		resp.State.RemoveResource(ctx)
		return
	}

	state.Status = types.StringValue(vps.Status)
	state.Ipv4 = types.StringValue(vps.Ipv4)
	state.Ipv6 = types.StringValue(vps.Ipv6)
	state.Cores = types.Int64Value(int64(vps.Cores))
	state.MemoryMb = types.Int64Value(int64(vps.MemoryMb))
	state.DiskGb = types.Int64Value(int64(vps.DiskGb))
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *PostgresResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// Unreachable today -- every attribute is RequiresReplace, so Terraform
	// never calls Update for this resource. Present only because the
	// Resource interface requires it.
}

func (r *PostgresResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state PostgresResourceModel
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
		resp.Diagnostics.AddError("Failed to delete postgres instance", err.Error())
		return
	}
}

func populatePostgresState(state *PostgresResourceModel, result *PostgresCreateResult, vps *Vps) {
	state.ID = types.StringValue(strconv.Itoa(result.ServiceID))
	state.Hostname = types.StringValue(vps.Name)
	state.AdminUsername = types.StringValue(result.AdminUsername)
	state.AdminPassword = types.StringValue(result.AdminPassword)
	state.Port = types.Int64Value(int64(result.Port))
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
