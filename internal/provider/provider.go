package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = &ThoughtwaveProvider{}
var _ provider.ProviderWithFunctions = &ThoughtwaveProvider{}

type ThoughtwaveProvider struct {
	version string
}

type ThoughtwaveProviderModel struct {
	APIURL types.String `tfsdk:"api_url"`
	APIKey types.String `tfsdk:"api_key"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &ThoughtwaveProvider{version: version}
	}
}

func (p *ThoughtwaveProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "thoughtwave"
	resp.Version = p.version
}

func (p *ThoughtwaveProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage resources on the ThoughtWave platform (thoughtwave.com).",
		Attributes: map[string]schema.Attribute{
			"api_url": schema.StringAttribute{
				Description: "ThoughtWave API base URL. Defaults to THOUGHTWAVE_API_URL env var, then https://thoughtwave.com.",
				Optional:    true,
			},
			"api_key": schema.StringAttribute{
				Description: "ThoughtWave API key (twk_...). Defaults to THOUGHTWAVE_API_KEY env var. Get one from https://thoughtwave.com/developers/api-keys.",
				Optional:    true,
				Sensitive:   true,
			},
		},
	}
}

func (p *ThoughtwaveProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config ThoughtwaveProviderModel
	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	apiURL := os.Getenv("THOUGHTWAVE_API_URL")
	if !config.APIURL.IsNull() && !config.APIURL.IsUnknown() {
		apiURL = config.APIURL.ValueString()
	}
	if apiURL == "" {
		apiURL = "https://thoughtwave.com"
	}

	apiKey := os.Getenv("THOUGHTWAVE_API_KEY")
	if !config.APIKey.IsNull() && !config.APIKey.IsUnknown() {
		apiKey = config.APIKey.ValueString()
	}
	if apiKey == "" {
		resp.Diagnostics.AddError(
			"Missing ThoughtWave API Key",
			"Set api_key in the provider block or THOUGHTWAVE_API_KEY env var. "+
				"Get one from https://thoughtwave.com/developers/api-keys.",
		)
		return
	}

	client := NewClient(apiURL, apiKey)
	resp.DataSourceData = client
	resp.ResourceData = client
}

func (p *ThoughtwaveProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewOAuthAppResource,
		NewBgpTunnelResource,
		NewSshKeyResource,
		NewServerResource,
		NewVpsResource,
		NewPostgresResource,
	}
}

func (p *ThoughtwaveProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{}
}

func (p *ThoughtwaveProvider) Functions(_ context.Context) []func() function.Function {
	return []func() function.Function{}
}
