package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SamuAlfageme/terraform-provider-statusiq/internal/client"
)

var (
	_ datasource.DataSource                     = &statusPageDataSource{}
	_ datasource.DataSourceWithConfigValidators = &statusPageDataSource{}
)

func NewStatusPageDataSource() datasource.DataSource {
	return &statusPageDataSource{}
}

type statusPageDataSource struct {
	client *client.Client
}

type statusPageDataModel struct {
	ID                    types.String `tfsdk:"id"`
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	CompanyName           types.String `tfsdk:"company_name"`
	WebsiteURL            types.String `tfsdk:"website_url"`
	NotificationFromEmail types.String `tfsdk:"notification_from_email"`
	SupportEmail          types.String `tfsdk:"support_email"`
	EncryptedID           types.String `tfsdk:"encrypted_id"`
	URL                   types.String `tfsdk:"url"`
	RSSURL                types.String `tfsdk:"rss_url"`
}

func (d *statusPageDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_status_page"
}

func (d *statusPageDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	computed := func(desc string) schema.StringAttribute {
		return schema.StringAttribute{MarkdownDescription: desc, Computed: true}
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up an existing StatusIQ status page by `id` or by `name`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "ID of the status page. Exactly one of `id` or `name` must be set.",
				Optional:            true,
				Computed:            true,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Public name of the status page. Exactly one of `id` or `name` must be set. The lookup fails if several status pages share the name.",
				Optional:            true,
				Computed:            true,
			},
			"description":             computed("Description of the status page."),
			"company_name":            computed("Legal name of the organization."),
			"website_url":             computed("URL of the organization website."),
			"notification_from_email": computed("Sender address of notification emails."),
			"support_email":           computed("Address receiving subscriber replies."),
			"encrypted_id":            computed("Encrypted status page ID."),
			"url":                     computed("Public URL of the status page."),
			"rss_url":                 computed("URL of the RSS feed of the status page."),
		},
	}
}

func (d *statusPageDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("name")),
	}
}

func (d *statusPageDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (d *statusPageDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg statusPageDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var sp *client.StatusPage
	if !cfg.ID.IsNull() {
		var err error
		sp, err = d.client.GetStatusPage(ctx, cfg.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error reading status page", err.Error())
			return
		}
	} else {
		pages, err := d.client.ListStatusPages(ctx)
		if err != nil {
			resp.Diagnostics.AddError("Error listing status pages", err.Error())
			return
		}
		for i := range pages {
			if pages[i].DisplayName != cfg.Name.ValueString() {
				continue
			}
			if sp != nil {
				resp.Diagnostics.AddError("Multiple status pages found", fmt.Sprintf("More than one status page is named %q; look it up by id instead.", cfg.Name.ValueString()))
				return
			}
			sp = &pages[i]
		}
		if sp == nil {
			resp.Diagnostics.AddError("Status page not found", fmt.Sprintf("No status page is named %q.", cfg.Name.ValueString()))
			return
		}
	}

	state := statusPageDataModel{
		ID:                    types.StringValue(string(sp.ID)),
		Name:                  types.StringValue(sp.DisplayName),
		Description:           types.StringValue(sp.Description),
		CompanyName:           types.StringValue(sp.CompanyName),
		WebsiteURL:            types.StringValue(sp.WebsiteURL),
		NotificationFromEmail: types.StringValue(sp.NotificationFromEmailID),
		SupportEmail:          types.StringValue(sp.SupportEmailID),
		EncryptedID:           types.StringValue(sp.EncID),
		URL:                   types.StringValue(d.client.PublicURL(sp.Permalink)),
		RSSURL:                types.StringValue(d.client.PublicURL(sp.RSSPermalink)),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
