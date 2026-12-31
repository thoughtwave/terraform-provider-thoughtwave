package provider

import (
	"context"
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &OAuthAppResource{}
var _ resource.ResourceWithImportState = &OAuthAppResource{}

type OAuthAppResource struct {
	client *Client
}

func NewOAuthAppResource() resource.Resource {
	return &OAuthAppResource{}
}

type OAuthAppResourceModel struct {
	ID           types.String `tfsdk:"id"`
	ClientID     types.String `tfsdk:"client_id"`
	ClientSecret types.String `tfsdk:"client_secret"`
	Name         types.String `tfsdk:"name"`
	Description  types.String `tfsdk:"description"`
	RedirectURIs types.List   `tfsdk:"redirect_uris"`
	Scopes       types.String `tfsdk:"scopes"`
	LogoURL      types.String `tfsdk:"logo_url"`
	WebsiteURL   types.String `tfsdk:"website_url"`
	Active       types.Bool   `tfsdk:"active"`
	Trusted      types.Bool   `tfsdk:"trusted"`
	CreatedAt    types.String `tfsdk:"created_at"`
}

func (r *OAuthAppResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_oauth_app"
}

func (r *OAuthAppResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a ThoughtWave OAuth client app (\"Log in with ThoughtWave\" for your own application).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "Numeric ThoughtWave app id (distinct from client_id).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"client_id": schema.StringAttribute{
				Computed:    true,
				Description: "OAuth client_id, used in authorize/token requests.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"client_secret": schema.StringAttribute{
				Computed:    true,
				Sensitive:   true,
				Description: "OAuth client_secret. ThoughtWave returns this ONLY once, at creation (or when rotated out of band) -- Terraform preserves it in state across every later read, since the API never returns it again. If state is lost, the secret is unrecoverable from the API; rotate it via the ThoughtWave dashboard and re-import, or just recreate the app.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "Human-readable app name.",
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "App description.",
			},
			"redirect_uris": schema.ListAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "Allowed OAuth redirect URIs. At least one required.",
			},
			"scopes": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Space-separated OAuth scopes, e.g. \"openid email profile\". Defaults to \"openid profile\".",
			},
			"logo_url": schema.StringAttribute{
				Optional:    true,
				Description: "App logo URL shown on the consent screen.",
			},
			"website_url": schema.StringAttribute{
				Optional:    true,
				Description: "App website URL shown on the consent screen.",
			},
			"active": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Whether the app can currently be used to authenticate. Setting to false (or destroying this resource) deactivates it -- ThoughtWave never hard-deletes an OAuth client, see the Delete behavior note in this provider's README.",
			},
			"trusted": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether this app skips the consent screen. Only ThoughtWave staff can grant this; it can't be set through this resource.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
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

func (r *OAuthAppResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *OAuthAppResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan OAuthAppResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	uris, diags := stringListToSlice(ctx, plan.RedirectURIs)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	app, secret, err := r.client.CreateOAuthApp(CreateOAuthAppRequest{
		Name:         plan.Name.ValueString(),
		Description:  plan.Description.ValueString(),
		RedirectURIs: uris,
		Scopes:       plan.Scopes.ValueString(),
		LogoURL:      plan.LogoURL.ValueString(),
		WebsiteURL:   plan.WebsiteURL.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to create OAuth app", err.Error())
		return
	}

	// If active=false was set in config, the create call can't express that
	// (POST /api/oauth/apps has no active field) -- immediately follow up
	// with an update rather than silently ignoring the requested value.
	if !plan.Active.IsNull() && !plan.Active.IsUnknown() && !plan.Active.ValueBool() {
		inactive := false
		if err := r.client.UpdateOAuthApp(app.ID, UpdateOAuthAppRequest{Active: &inactive}); err != nil {
			resp.Diagnostics.AddError("App created but failed to apply active=false", err.Error())
			return
		}
		app.Active = false
	}

	diags = populateOAuthAppState(ctx, &plan, app)
	resp.Diagnostics.Append(diags...)
	plan.ClientSecret = types.StringValue(secret)

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *OAuthAppResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state OAuthAppResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", state.ID.ValueString(), err))
		return
	}

	app, err := r.client.GetOAuthApp(id)
	if err != nil {
		// The real API has no distinct "not found" error type to check here
		// (see client.go's `do` -- API errors are flattened to strings), so
		// any failure removes the resource from state and lets the next
		// plan recreate it, which is the safe default for drift detection.
		resp.State.RemoveResource(ctx)
		return
	}

	// client_secret is preserved from state -- the API never returns it on
	// read, only at creation/rotation.
	savedSecret := state.ClientSecret
	diags := populateOAuthAppState(ctx, &state, app)
	resp.Diagnostics.Append(diags...)
	state.ClientSecret = savedSecret

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *OAuthAppResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state OAuthAppResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", state.ID.ValueString(), err))
		return
	}

	uris, diags := stringListToSlice(ctx, plan.RedirectURIs)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := plan.Name.ValueString()
	desc := plan.Description.ValueString()
	scopes := plan.Scopes.ValueString()
	logoURL := plan.LogoURL.ValueString()
	websiteURL := plan.WebsiteURL.ValueString()
	active := plan.Active.ValueBool()

	err = r.client.UpdateOAuthApp(id, UpdateOAuthAppRequest{
		Name:         &name,
		Description:  &desc,
		RedirectURIs: uris,
		Scopes:       &scopes,
		LogoURL:      &logoURL,
		WebsiteURL:   &websiteURL,
		Active:       &active,
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to update OAuth app", err.Error())
		return
	}

	app, err := r.client.GetOAuthApp(id)
	if err != nil {
		resp.Diagnostics.AddError("Updated OAuth app but failed to re-read it", err.Error())
		return
	}

	savedSecret := state.ClientSecret
	diags = populateOAuthAppState(ctx, &plan, app)
	resp.Diagnostics.Append(diags...)
	plan.ID = state.ID
	plan.ClientID = state.ClientID
	plan.CreatedAt = state.CreatedAt
	plan.ClientSecret = savedSecret

	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *OAuthAppResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state OAuthAppResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := strconv.Atoi(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid state", fmt.Sprintf("id %q is not numeric: %s", state.ID.ValueString(), err))
		return
	}

	// NOTE: ThoughtWave's DELETE /api/oauth/apps/{id} deactivates the app
	// (active=false) rather than removing the row -- there is no hard-delete
	// in the real API. terraform destroy still removes it from Terraform's
	// state as normal; the app itself just becomes unusable (consent/token
	// requests fail) rather than disappearing from ThoughtWave's database.
	//
	// This used to mean repeated destroy+apply cycles would permanently eat
	// into the account's per-tier app limit, since the limit check counted
	// every row regardless of active status -- confirmed live (2026-12-31)
	// against a real account that hit the limit after 3 destroy/recreate
	// cycles despite having zero actually-active apps. Fixed server-side
	// (the limit check now only counts active=true apps), so this is safe
	// to destroy/recreate repeatedly without exhausting the limit. No
	// client-side change was needed for that fix -- noting it here since
	// it's exactly the kind of thing someone reading this comment would
	// want to know about.
	//
	// If ThoughtWave later adds a real hard-delete endpoint, switch this to
	// call it instead.
	if err := r.client.DeleteOAuthApp(id); err != nil {
		resp.Diagnostics.AddError("Failed to deactivate OAuth app", err.Error())
		return
	}
}

func (r *OAuthAppResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.Atoi(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", "expected the numeric ThoughtWave app id (not client_id), e.g. `terraform import thoughtwave_oauth_app.example 42`")
		return
	}

	app, err := r.client.GetOAuthApp(id)
	if err != nil {
		resp.Diagnostics.AddError("Import failed", err.Error())
		return
	}

	var state OAuthAppResourceModel
	diags := populateOAuthAppState(ctx, &state, app)
	resp.Diagnostics.Append(diags...)
	// client_secret can't be recovered via import -- the API never returns
	// it outside of create/rotate. Leave it empty and warn loudly; the user
	// must rotate the secret (via the dashboard or this resource's rotate
	// capability once called) to get a value Terraform can manage.
	state.ClientSecret = types.StringValue("")
	resp.Diagnostics.Append(diag.NewWarningDiagnostic(
		"client_secret not imported",
		"ThoughtWave never returns an existing OAuth app's client_secret, so it can't be recovered by import. "+
			"client_secret is set to an empty string in state. Rotate the secret via the ThoughtWave dashboard "+
			"(or recreate this resource) to get a real value Terraform can track.",
	))

	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func populateOAuthAppState(ctx context.Context, state *OAuthAppResourceModel, app *OAuthApp) diag.Diagnostics {
	var diags diag.Diagnostics

	state.ID = types.StringValue(strconv.Itoa(app.ID))
	state.ClientID = types.StringValue(app.ClientID)
	state.Name = types.StringValue(app.Name)
	state.Description = types.StringValue(app.Description)
	state.Scopes = types.StringValue(app.Scopes)
	state.LogoURL = stringOrNull(app.LogoURL)
	state.WebsiteURL = stringOrNull(app.WebsiteURL)
	state.Active = types.BoolValue(app.Active)
	state.Trusted = types.BoolValue(app.Trusted)
	if app.CreatedAt != "" {
		state.CreatedAt = types.StringValue(app.CreatedAt)
	}

	uriValues := make([]types.String, len(app.RedirectURIs))
	for i, u := range app.RedirectURIs {
		uriValues[i] = types.StringValue(u)
	}
	list, d := types.ListValueFrom(ctx, types.StringType, uriValues)
	diags.Append(d...)
	state.RedirectURIs = list

	return diags
}

// stringOrNull returns a null String for an empty string rather than an
// empty-string value, matching how logo_url/website_url are optional (no
// default) in the schema.
func stringOrNull(s string) types.String {
	if s == "" {
		return types.StringNull()
	}
	return types.StringValue(s)
}

// A plain []string has no way to represent "unknown" the way types.List does,
// so ElementsAs fails outright if l is unknown -- confirmed live on
// thoughtwave_bgp_tunnel's optional+computed "prefixes" field when a config
// omits it entirely (unknown at Create time, not null, not a concrete list).
// oauth_app's "redirect_uris" never hit this because it's Required, never
// unknown. Unknown or null both mean "nothing to convert" for every caller
// of this helper (Create/Update building an API request body), so both
// return an empty slice rather than erroring.
func stringListToSlice(ctx context.Context, l types.List) ([]string, diag.Diagnostics) {
	if l.IsUnknown() || l.IsNull() {
		return []string{}, nil
	}
	var out []string
	diags := l.ElementsAs(ctx, &out, false)
	return out, diags
}
