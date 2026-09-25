package provider

import (
	"context"
	"errors"
	"net/http"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SamuAlfageme/terraform-provider-statusiq/internal/client"
)

var (
	_ resource.Resource                = &statusPageResource{}
	_ resource.ResourceWithImportState = &statusPageResource{}
)

func NewStatusPageResource() resource.Resource {
	return &statusPageResource{}
}

type statusPageResource struct {
	client *client.Client
}

type footerModel struct {
	Content         types.String `tfsdk:"content"`
	BackgroundColor types.String `tfsdk:"background_color"`
	Color           types.String `tfsdk:"color"`
	TextAlign       types.String `tfsdk:"text_align"`
}

type statusPageModel struct {
	ID                    types.String `tfsdk:"id"`
	Name                  types.String `tfsdk:"name"`
	Description           types.String `tfsdk:"description"`
	CompanyName           types.String `tfsdk:"company_name"`
	WebsiteURL            types.String `tfsdk:"website_url"`
	NotificationFromEmail types.String `tfsdk:"notification_from_email"`
	SupportEmail          types.String `tfsdk:"support_email"`
	Footer                *footerModel `tfsdk:"footer"`
	EncryptedID           types.String `tfsdk:"encrypted_id"`
	URL                   types.String `tfsdk:"url"`
	RSSURL                types.String `tfsdk:"rss_url"`
}

func (r *statusPageResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_status_page"
}

func optionalComputedString(desc string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: desc,
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
}

func computedString(desc string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: desc,
		Computed:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
	}
}

func (r *statusPageResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a StatusIQ status page: the public page where you publish the current status of your services to customers and end users.\n\n" +
			"~> **Note:** The public StatusIQ API does not document an endpoint for deleting status pages. On destroy, the provider attempts the deletion and, " +
			"if the API refuses it, removes the page from the state and emits a warning so that you can delete it from the StatusIQ web client.",
		Attributes: map[string]schema.Attribute{
			"id": computedString("Unique ID of the status page (`statuspage_id`)."),
			"name": schema.StringAttribute{
				MarkdownDescription: "Public name of the status page.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"description":             optionalComputedString("Description of the status page highlighting its purpose."),
			"company_name":            optionalComputedString("Legal name of your organization, used in the subject line of notification emails."),
			"website_url":             optionalComputedString("URL visitors are redirected to when clicking the status page logo or banner."),
			"notification_from_email": optionalComputedString("Address from which notification emails are sent to subscribers, e.g. `Acme Updates <noreply@acme.com>`."),
			"support_email":           optionalComputedString("Address that receives subscriber replies to notification emails."),
			"footer": schema.SingleNestedAttribute{
				MarkdownDescription: "Footer displayed on the status page.",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"content": schema.StringAttribute{
						MarkdownDescription: "Footer content (Markdown supported by StatusIQ).",
						Required:            true,
					},
					"background_color": schema.StringAttribute{
						MarkdownDescription: "Footer background color, e.g. `#FFFFFF`.",
						Optional:            true,
					},
					"color": schema.StringAttribute{
						MarkdownDescription: "Footer text color, e.g. `#000000`.",
						Optional:            true,
					},
					"text_align": schema.StringAttribute{
						MarkdownDescription: "Footer text alignment: `left`, `center` or `right`.",
						Optional:            true,
						Validators:          []validator.String{stringvalidator.OneOf("left", "center", "right")},
					},
				},
			},
			"encrypted_id": computedString("Encrypted status page ID (`enc_statuspage_id`) used in public URLs."),
			"url":          computedString("Public URL of the status page."),
			"rss_url":      computedString("URL of the RSS feed of the status page."),
		},
	}
}

func (r *statusPageResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (m *statusPageModel) toInput() client.StatusPageInput {
	in := client.StatusPageInput{
		DisplayName:             m.Name.ValueString(),
		Description:             optString(m.Description),
		CompanyName:             optString(m.CompanyName),
		WebsiteURL:              optString(m.WebsiteURL),
		NotificationFromEmailID: optString(m.NotificationFromEmail),
		SupportEmailID:          optString(m.SupportEmail),
	}
	if m.Footer != nil {
		in.Footer = &client.Footer{
			Content: m.Footer.Content.ValueString(),
			Style: &client.FooterStyle{
				BackgroundColor: m.Footer.BackgroundColor.ValueString(),
				Color:           m.Footer.Color.ValueString(),
				TextAlign:       m.Footer.TextAlign.ValueString(),
			},
		}
	} else {
		// Clear any footer previously set.
		in.Footer = &client.Footer{Content: ""}
	}
	return in
}

func (r *statusPageResource) fromAPI(m *statusPageModel, sp *client.StatusPage) {
	m.ID = types.StringValue(string(sp.ID))
	m.Name = types.StringValue(sp.DisplayName)
	m.Description = types.StringValue(sp.Description)
	m.CompanyName = types.StringValue(sp.CompanyName)
	m.WebsiteURL = types.StringValue(sp.WebsiteURL)
	m.NotificationFromEmail = types.StringValue(sp.NotificationFromEmailID)
	m.SupportEmail = types.StringValue(sp.SupportEmailID)
	m.EncryptedID = types.StringValue(sp.EncID)
	m.URL = types.StringValue(r.client.PublicURL(sp.Permalink))
	m.RSSURL = types.StringValue(r.client.PublicURL(sp.RSSPermalink))

	if sp.Footer == nil || sp.Footer.Content == "" {
		m.Footer = nil
		return
	}
	f := &footerModel{Content: types.StringValue(sp.Footer.Content)}
	var style client.FooterStyle
	if sp.Footer.Style != nil {
		style = *sp.Footer.Style
	}
	// Only surface style values the practitioner manages, or that differ from
	// the API defaults, to avoid perpetual diffs on server-side defaults.
	prev := m.Footer
	f.BackgroundColor = styleValue(style.BackgroundColor, prevOrNull(prev, func(p *footerModel) types.String { return p.BackgroundColor }))
	f.Color = styleValue(style.Color, prevOrNull(prev, func(p *footerModel) types.String { return p.Color }))
	f.TextAlign = styleValue(style.TextAlign, prevOrNull(prev, func(p *footerModel) types.String { return p.TextAlign }))
	m.Footer = f
}

func prevOrNull(prev *footerModel, get func(*footerModel) types.String) types.String {
	if prev == nil {
		return types.StringNull()
	}
	return get(prev)
}

// styleValue keeps a null style attribute null when the practitioner did not
// configure it, regardless of the default the API fills in.
func styleValue(apiValue string, prev types.String) types.String {
	if prev.IsNull() {
		return types.StringNull()
	}
	return stringOrNull(apiValue)
}

func (r *statusPageResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan statusPageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := plan.toInput()
	if plan.Footer == nil {
		in.Footer = nil
	}
	sp, err := r.client.CreateStatusPage(ctx, in)
	if err != nil {
		resp.Diagnostics.AddError("Error creating status page", err.Error())
		return
	}
	r.fromAPI(&plan, sp)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *statusPageResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state statusPageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	sp, err := r.client.GetStatusPage(ctx, state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading status page", err.Error())
		return
	}
	r.fromAPI(&state, sp)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *statusPageResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state statusPageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	in := plan.toInput()
	if plan.Footer == nil && state.Footer == nil {
		in.Footer = nil
	}
	sp, err := r.client.UpdateStatusPage(ctx, state.ID.ValueString(), in)
	if err != nil {
		resp.Diagnostics.AddError("Error updating status page", err.Error())
		return
	}
	plan.ID = state.ID
	r.fromAPI(&plan, sp)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *statusPageResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state statusPageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id := state.ID.ValueString()
	err := r.client.DeleteStatusPage(ctx, id)
	if err == nil {
		return
	}

	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || (apiErr.StatusCode != http.StatusNotFound && apiErr.StatusCode != http.StatusMethodNotAllowed) {
		resp.Diagnostics.AddError("Error deleting status page", err.Error())
		return
	}

	// The endpoint may be unsupported. Check whether the page still exists.
	if _, getErr := r.client.GetStatusPage(ctx, id); client.IsNotFound(getErr) {
		return
	}
	resp.Diagnostics.AddWarning("Status page not deleted",
		"The StatusIQ API did not allow deleting status page "+id+" ("+err.Error()+"). "+
			"It has been removed from the state; delete it manually from the StatusIQ web client if it is no longer needed.")
}

func (r *statusPageResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
