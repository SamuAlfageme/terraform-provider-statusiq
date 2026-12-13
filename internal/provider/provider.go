// Package provider implements the StatusIQ OpenTofu/Terraform provider.
package provider

import (
	"context"
	"os"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SamuAlfageme/terraform-provider-statusiq/internal/client"
)

var _ provider.Provider = &statusIQProvider{}

type statusIQProvider struct {
	version string
}

type providerModel struct {
	DataCenter       types.String `tfsdk:"data_center"`
	APIBaseURL       types.String `tfsdk:"api_base_url"`
	AccountsBaseURL  types.String `tfsdk:"accounts_base_url"`
	ClientID         types.String `tfsdk:"client_id"`
	ClientSecret     types.String `tfsdk:"client_secret"`
	RefreshToken     types.String `tfsdk:"refresh_token"`
	AccessToken      types.String `tfsdk:"access_token"`
	ZAAID            types.String `tfsdk:"zaaid"`
	MSPCustomerZAAID types.String `tfsdk:"msp_customer_zaaid"`
	MaxRetries       types.Int64  `tfsdk:"max_retries"`
}

// New returns a provider factory.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &statusIQProvider{version: version}
	}
}

func (p *statusIQProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "statusiq"
	resp.Version = p.version
}

func (p *statusIQProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage [StatusIQ](https://www.site24x7.com/statusiq/) (by Site24x7) status pages, components and component groups as code.",
		Attributes: map[string]schema.Attribute{
			"data_center": schema.StringAttribute{
				MarkdownDescription: "StatusIQ/Zoho data center of your account: `us`, `eu`, `in`, `au` or `cn`. Selects both the API and the Zoho Accounts endpoints. Defaults to `us`. Can be set with the `STATUSIQ_DATA_CENTER` environment variable.",
				Optional:            true,
				Validators: []validator.String{
					stringvalidator.OneOf("us", "eu", "in", "au", "cn"),
				},
			},
			"api_base_url": schema.StringAttribute{
				MarkdownDescription: "Override the StatusIQ API root URL (e.g. `https://www.site24x7.com/sp/api`). Takes precedence over `data_center`. Can be set with `STATUSIQ_API_BASE_URL`.",
				Optional:            true,
			},
			"accounts_base_url": schema.StringAttribute{
				MarkdownDescription: "Override the Zoho Accounts root URL used to mint access tokens (e.g. `https://accounts.zoho.com`). Takes precedence over `data_center`. Can be set with `STATUSIQ_ACCOUNTS_BASE_URL`.",
				Optional:            true,
			},
			"client_id": schema.StringAttribute{
				MarkdownDescription: "Zoho OAuth client ID (from a Self Client in the Zoho API console). Can be set with `STATUSIQ_CLIENT_ID`.",
				Optional:            true,
			},
			"client_secret": schema.StringAttribute{
				MarkdownDescription: "Zoho OAuth client secret. Can be set with `STATUSIQ_CLIENT_SECRET`.",
				Optional:            true,
				Sensitive:           true,
			},
			"refresh_token": schema.StringAttribute{
				MarkdownDescription: "Zoho OAuth refresh token. Access tokens are minted and renewed from it automatically. Can be set with `STATUSIQ_REFRESH_TOKEN`.",
				Optional:            true,
				Sensitive:           true,
			},
			"access_token": schema.StringAttribute{
				MarkdownDescription: "A pre-issued Zoho OAuth access token. Access tokens expire after one hour, so prefer the refresh token flow for anything but short-lived runs. Can be set with `STATUSIQ_ACCESS_TOKEN`.",
				Optional:            true,
				Sensitive:           true,
			},
			"zaaid": schema.StringAttribute{
				MarkdownDescription: "Business Unit account ID. When set, requests act on that Business Unit (sent as the `zaaid` cookie). Can be set with `STATUSIQ_ZAAID`.",
				Optional:            true,
			},
			"msp_customer_zaaid": schema.StringAttribute{
				MarkdownDescription: "MSP customer account ID. When set, requests act on that MSP customer (sent as the `mc_zaaid` cookie). Can be set with `STATUSIQ_MSP_CUSTOMER_ZAAID`.",
				Optional:            true,
			},
			"max_retries": schema.Int64Attribute{
				MarkdownDescription: "Maximum number of retries for rate-limited (HTTP 429) or server error (HTTP 5xx) responses. Defaults to `3`.",
				Optional:            true,
			},
		},
	}
}

func stringOrEnv(v types.String, env string) string {
	if !v.IsNull() && !v.IsUnknown() {
		return v.ValueString()
	}
	return os.Getenv(env)
}

func (p *statusIQProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for attr, v := range map[string]types.String{
		"client_id": cfg.ClientID, "client_secret": cfg.ClientSecret, "refresh_token": cfg.RefreshToken,
		"access_token": cfg.AccessToken, "data_center": cfg.DataCenter,
	} {
		if v.IsUnknown() {
			resp.Diagnostics.AddAttributeError(path.Root(attr), "Unknown provider configuration value",
				"The provider cannot be configured with a value that is only known after apply. Set it statically or through the environment.")
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}

	dcName := stringOrEnv(cfg.DataCenter, "STATUSIQ_DATA_CENTER")
	if dcName == "" {
		dcName = "us"
	}
	dc, ok := client.DataCenters[dcName]
	if !ok {
		resp.Diagnostics.AddAttributeError(path.Root("data_center"), "Invalid data center",
			"data_center must be one of us, eu, in, au, cn; got "+strconv.Quote(dcName))
		return
	}

	apiBase := stringOrEnv(cfg.APIBaseURL, "STATUSIQ_API_BASE_URL")
	if apiBase == "" {
		apiBase = dc.APIBaseURL
	}
	accountsBase := stringOrEnv(cfg.AccountsBaseURL, "STATUSIQ_ACCOUNTS_BASE_URL")
	if accountsBase == "" {
		accountsBase = dc.AccountsBaseURL
	}

	maxRetries := 3
	if !cfg.MaxRetries.IsNull() && !cfg.MaxRetries.IsUnknown() {
		maxRetries = int(cfg.MaxRetries.ValueInt64())
	}

	c, err := client.New(client.Config{
		APIBaseURL:       apiBase,
		AccountsBaseURL:  accountsBase,
		ClientID:         stringOrEnv(cfg.ClientID, "STATUSIQ_CLIENT_ID"),
		ClientSecret:     stringOrEnv(cfg.ClientSecret, "STATUSIQ_CLIENT_SECRET"),
		RefreshToken:     stringOrEnv(cfg.RefreshToken, "STATUSIQ_REFRESH_TOKEN"),
		AccessToken:      stringOrEnv(cfg.AccessToken, "STATUSIQ_ACCESS_TOKEN"),
		ZAAID:            stringOrEnv(cfg.ZAAID, "STATUSIQ_ZAAID"),
		MSPCustomerZAAID: stringOrEnv(cfg.MSPCustomerZAAID, "STATUSIQ_MSP_CUSTOMER_ZAAID"),
		MaxRetries:       maxRetries,
		UserAgent:        "terraform-provider-statusiq/" + p.version,
	})
	if err != nil {
		resp.Diagnostics.AddError("Invalid StatusIQ provider configuration",
			err.Error()+"\n\nConfigure client_id, client_secret and refresh_token (or STATUSIQ_CLIENT_ID, STATUSIQ_CLIENT_SECRET and STATUSIQ_REFRESH_TOKEN), or an access_token.")
		return
	}

	resp.ResourceData = c
	resp.DataSourceData = c
}

func (p *statusIQProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewStatusPageResource,
		NewComponentGroupResource,
		NewComponentResource,
		NewSite24x7ImportResource,
		NewMaintenanceResource,
		NewIncidentResource,
		NewIncidentPostmortemResource,
	}
}

func (p *statusIQProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewStatusPageDataSource,
		NewComponentGroupDataSource,
	}
}
