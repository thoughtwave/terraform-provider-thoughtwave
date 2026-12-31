package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &BgpTunnelResource{}
var _ resource.ResourceWithImportState = &BgpTunnelResource{}

type BgpTunnelResource struct {
	client *Client
}

func NewBgpTunnelResource() resource.Resource {
	return &BgpTunnelResource{}
}

type BgpTunnelResourceModel struct {
	ID                types.String `tfsdk:"id"` // "<serviceId>:<tunnelId>" -- see idFor/parseID below
	ServiceID         types.Int64  `tfsdk:"service_id"`
	TunnelID          types.Int64  `tfsdk:"tunnel_id"`
	Tier              types.String `tfsdk:"tier"`
	CustomerAsn       types.Int64  `tfsdk:"customer_asn"`
	Prefixes          types.List   `tfsdk:"prefixes"`
	ServerAsn         types.Int64  `tfsdk:"server_asn"`
	WgPublicKey       types.String `tfsdk:"wg_public_key"`
	CustomerPublicKey types.String `tfsdk:"customer_public_key"`
	TunnelIpServer    types.String `tfsdk:"tunnel_ip_server"`
	TunnelIpCustomer  types.String `tfsdk:"tunnel_ip_customer"`
	ListenPort        types.Int64  `tfsdk:"listen_port"`
	ServerEndpoint    types.String `tfsdk:"server_endpoint"`
	CommitMbps        types.Int64  `tfsdk:"commit_mbps"`
	Status            types.String `tfsdk:"status"`
	BgpState          types.String `tfsdk:"bgp_state"`
}

func idFor(serviceID, tunnelID int) string {
	return fmt.Sprintf("%d:%d", serviceID, tunnelID)
}

func parseID(id string) (serviceID, tunnelID int, err error) {
	var s, t int
	n, err := fmt.Sscanf(id, "%d:%d", &s, &t)
	if err != nil || n != 2 {
		return 0, 0, fmt.Errorf("expected \"<serviceId>:<tunnelId>\", got %q", id)
	}
	return s, t, nil
}

func (r *BgpTunnelResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_bgp_tunnel"
}

func (r *BgpTunnelResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a ThoughtWave BGP tunnel (WireGuard + BGP session). " +
			"Charges a real recurring subscription against your account's saved payment method at creation.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "\"<service_id>:<tunnel_id>\" -- the API has no single tunnel-id-only read endpoint.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"service_id": schema.Int64Attribute{
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"tunnel_id": schema.Int64Attribute{
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"tier": schema.StringAttribute{
				Required:    true,
				Description: "starter ($39/mo, 50Mbps) | standard ($79/mo, 200Mbps) | pro ($99/mo, 1Gbps) | \"24\" ($200/mo) | own-asn ($350/mo)",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			// customer_asn/prefixes/customer_public_key/commit_mbps are all
			// Optional+Computed and all need UseStateForUnknown: without it,
			// omitting one of these from config makes Terraform treat it as
			// unknown on every plan (not "same as last time"), and Update()
			// then sees plan != state and fires a spurious API call with the
			// zero value -- confirmed live (2026-12-30): a real apply that
			// only changed customer_asn/customer_public_key still fired an
			// unwanted bandwidth-update call with commitMbps=0, because
			// commit_mbps (omitted from that config) had no such modifier
			// and read as unknown, and the resulting 400 ("commitMbps
			// required") failed the WHOLE apply even though the fields the
			// user actually meant to change had already succeeded.
			"customer_asn": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Description: "Your ASN to peer with. Omit for an auto-assigned private ASN (64512-65534). Changing this updates the live BGP session, no replacement needed.",
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"prefixes": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Description: "IPv4/IPv6 prefixes to announce. A prefix with a conflicting signed RPKI ROA is rejected (400) rather than silently skipped.",
				PlanModifiers: []planmodifier.List{
					listplanmodifier.UseStateForUnknown(),
				},
			},
			"customer_public_key": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Your WireGuard public key (generate your own keypair with `wg genkey | wg pubkey`, never submit a private key here or anywhere). Omit to have ThoughtWave auto-generate a keypair for you -- convenient, but means ThoughtWave holds your tunnel's private key. Supplying your own means ThoughtWave never sees it. Changing this updates the live WireGuard peer config, no replacement needed.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"server_asn": schema.Int64Attribute{
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"wg_public_key": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"tunnel_ip_server": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"tunnel_ip_customer": schema.StringAttribute{
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"listen_port": schema.Int64Attribute{
				Computed: true,
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"server_endpoint": schema.StringAttribute{
				Computed: true,
			},
			"commit_mbps": schema.Int64Attribute{
				Optional:    true,
				Computed:    true,
				Description: "Bandwidth commit in Mbps. Shared pool across sibling tunnels on the same subscription, see the tier description.",
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"status": schema.StringAttribute{
				Computed: true,
			},
			"bgp_state": schema.StringAttribute{
				Computed:    true,
				Description: "Live BGP session state: idle/connect/active/established/error. Reflects reality, not just provisioning status -- a tunnel can be status=active with bgp_state=idle if the customer hasn't configured their side yet.",
			},
		},
	}
}

func (r *BgpTunnelResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *BgpTunnelResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan BgpTunnelResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	prefixes, diags := stringListToSlice(ctx, plan.Prefixes)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CreateBgpTunnel(CreateBgpTunnelRequest{
		Tier:              plan.Tier.ValueString(),
		CustomerAsn:       int(plan.CustomerAsn.ValueInt64()),
		Prefixes:          prefixes,
		CustomerPublicKey: plan.CustomerPublicKey.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to create BGP tunnel", err.Error())
		return
	}

	tunnel, err := r.client.GetBgpTunnel(created.ServiceID, created.TunnelID)
	if err != nil || tunnel == nil {
		msg := "tunnel not found immediately after creation"
		if err != nil {
			msg = err.Error()
		}
		resp.Diagnostics.AddError("BGP tunnel created but failed to read it back", msg)
		return
	}

	diags = populateBgpTunnelState(ctx, &plan, created.ServiceID, tunnel)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *BgpTunnelResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state BgpTunnelResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	serviceID, tunnelID, err := parseID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", err.Error())
		return
	}

	tunnel, err := r.client.GetBgpTunnel(serviceID, tunnelID)
	if err != nil || tunnel == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	diags := populateBgpTunnelState(ctx, &state, serviceID, tunnel)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *BgpTunnelResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state BgpTunnelResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	serviceID, tunnelID, err := parseID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", err.Error())
		return
	}

	if plan.CustomerAsn.ValueInt64() != state.CustomerAsn.ValueInt64() {
		if err := r.client.UpdateBgpTunnelAsn(serviceID, tunnelID, int(plan.CustomerAsn.ValueInt64())); err != nil {
			resp.Diagnostics.AddError("Failed to update ASN", err.Error())
			return
		}
	}

	planPrefixes, diags := stringListToSlice(ctx, plan.Prefixes)
	resp.Diagnostics.Append(diags...)
	statePrefixes, diags := stringListToSlice(ctx, state.Prefixes)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !stringSlicesEqual(planPrefixes, statePrefixes) {
		if err := r.client.UpdateBgpTunnelPrefixes(serviceID, tunnelID, planPrefixes); err != nil {
			resp.Diagnostics.AddError("Failed to update prefixes", err.Error())
			return
		}
	}

	if plan.CustomerPublicKey.ValueString() != "" && plan.CustomerPublicKey.ValueString() != state.CustomerPublicKey.ValueString() {
		if err := r.client.UpdateBgpTunnelCustomerKey(serviceID, tunnelID, plan.CustomerPublicKey.ValueString()); err != nil {
			resp.Diagnostics.AddError("Failed to update WireGuard public key", err.Error())
			return
		}
	}

	if plan.CommitMbps.ValueInt64() != state.CommitMbps.ValueInt64() {
		if err := r.client.UpdateBgpTunnelBandwidth(serviceID, tunnelID, int(plan.CommitMbps.ValueInt64())); err != nil {
			resp.Diagnostics.AddError("Failed to update bandwidth", err.Error())
			return
		}
	}

	tunnel, err := r.client.GetBgpTunnel(serviceID, tunnelID)
	if err != nil || tunnel == nil {
		msg := "tunnel not found after update"
		if err != nil {
			msg = err.Error()
		}
		resp.Diagnostics.AddError("Updated BGP tunnel but failed to re-read it", msg)
		return
	}

	diags = populateBgpTunnelState(ctx, &plan, serviceID, tunnel)
	resp.Diagnostics.Append(diags...)
	plan.ID = state.ID
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *BgpTunnelResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state BgpTunnelResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	serviceID, tunnelID, err := parseID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", err.Error())
		return
	}

	err = r.client.RemoveBgpTunnel(serviceID, tunnelID)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.StatusCode == 409 {
			// This is the only tunnel on the subscription. The real API has
			// no subscription-cancellation endpoint at all today (checked,
			// not assumed) -- this is a genuine current limitation, not a
			// bug in this provider. Surface it plainly rather than retry
			// or silently succeed.
			resp.Diagnostics.AddError(
				"Cannot remove the only tunnel on this subscription via the API",
				"ThoughtWave has no subscription-cancellation API yet -- cancel this BGP subscription from "+
					"https://thoughtwave.com/dashboard, then run `terraform state rm` on this resource. "+
					"(Original error: "+apiErr.Error()+")",
			)
			return
		}
		resp.Diagnostics.AddError("Failed to remove BGP tunnel", err.Error())
		return
	}
}

func (r *BgpTunnelResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	serviceID, tunnelID, err := parseID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", "expected \"<service_id>:<tunnel_id>\", e.g. `terraform import thoughtwave_bgp_tunnel.example 123:456`")
		return
	}

	tunnel, err := r.client.GetBgpTunnel(serviceID, tunnelID)
	if err != nil {
		resp.Diagnostics.AddError("Import failed", err.Error())
		return
	}
	if tunnel == nil {
		resp.Diagnostics.AddError("Import failed", fmt.Sprintf("no tunnel %d found on service %d", tunnelID, serviceID))
		return
	}

	var state BgpTunnelResourceModel
	// Import can't know which tier/price was originally selected -- leave
	// it unset. terraform plan will show a tier diff on the next plan,
	// which is correct (imported state is honest about what's unknown,
	// not a guess).
	diags := populateBgpTunnelState(ctx, &state, serviceID, tunnel)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func populateBgpTunnelState(ctx context.Context, state *BgpTunnelResourceModel, serviceID int, tunnel *BgpTunnel) diag.Diagnostics {
	var diags diag.Diagnostics

	state.ID = types.StringValue(idFor(serviceID, tunnel.ID))
	state.ServiceID = types.Int64Value(int64(serviceID))
	state.TunnelID = types.Int64Value(int64(tunnel.ID))
	state.CustomerAsn = types.Int64Value(int64(tunnel.CustomerAsn))
	state.ServerAsn = types.Int64Value(int64(tunnel.ServerAsn))
	state.WgPublicKey = types.StringValue(tunnel.WgPublicKey)
	state.CustomerPublicKey = types.StringValue(tunnel.CustomerPublicKey)
	state.TunnelIpServer = types.StringValue(tunnel.TunnelIpServer)
	state.TunnelIpCustomer = types.StringValue(tunnel.TunnelIpCustomer)
	state.ListenPort = types.Int64Value(int64(tunnel.ListenPort))
	state.ServerEndpoint = types.StringValue(tunnel.ServerEndpoint)
	state.CommitMbps = types.Int64Value(int64(tunnel.CommitMbps))
	state.Status = types.StringValue(tunnel.Status)
	state.BgpState = types.StringValue(tunnel.BgpState)

	prefixValues := make([]types.String, len(tunnel.AnnouncedPrefixes))
	for i, p := range tunnel.AnnouncedPrefixes {
		prefixValues[i] = types.StringValue(p)
	}
	list, d := types.ListValueFrom(ctx, types.StringType, prefixValues)
	diags.Append(d...)
	state.Prefixes = list

	return diags
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]int, len(a))
	for _, v := range a {
		seen[v]++
	}
	for _, v := range b {
		seen[v]--
	}
	for _, c := range seen {
		if c != 0 {
			return false
		}
	}
	return true
}
