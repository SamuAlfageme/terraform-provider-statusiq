package provider

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SamuAlfageme/terraform-provider-statusiq/internal/client"
)

var (
	_ resource.Resource                = &postmortemResource{}
	_ resource.ResourceWithImportState = &postmortemResource{}
)

func NewIncidentPostmortemResource() resource.Resource {
	return &postmortemResource{}
}

type postmortemResource struct {
	client *client.Client
}

type postmortemModel struct {
	ID                types.String `tfsdk:"id"`
	StatusPageID      types.String `tfsdk:"status_page_id"`
	IncidentID        types.String `tfsdk:"incident_id"`
	IncidentStartTime types.String `tfsdk:"incident_start_time"`
	Body              types.String `tfsdk:"body"`
	Publish           types.Bool   `tfsdk:"publish"`
	NotifyEmail       types.Bool   `tfsdk:"notify_email"`
	NotifySMS         types.Bool   `tfsdk:"notify_sms"`
	PublishedAt       types.String `tfsdk:"published_at"`
}

func (r *postmortemResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_incident_postmortem"
}

func (r *postmortemResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Writes the postmortem of a resolved StatusIQ incident: the root cause, the fix, and what prevents it from happening again.\n\n" +
			"Keep the text in a Markdown file next to the configuration and load it with `file()`, so that reviewers comment on prose. " +
			"Set `publish = false` to save the postmortem as a draft. The incident must be resolved first.\n\n" +
			"Requires the `StatusPages.Operations.All` OAuth scope.",
		Attributes: map[string]schema.Attribute{
			"id":             computedString("ID of the postmortem. It is the incident ID."),
			"status_page_id": statusPageIDAttribute("incident"),
			"incident_id": schema.StringAttribute{
				MarkdownDescription: "ID of the resolved incident. Changing this forces a new resource to be created.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"incident_start_time": schema.StringAttribute{
				MarkdownDescription: "Start time of the incident, as `YYYY-MM-DD HH:MM[:SS]`. The API uses it, with the ID, to locate resolved incidents. " +
					"Use the `start_time` of the `statusiq_incident`. Changing this forces a new resource to be created.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    []validator.String{stringvalidator.LengthAtLeast(16)},
			},
			"body": schema.StringAttribute{
				MarkdownDescription: "Text of the postmortem.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"publish": schema.BoolAttribute{
				MarkdownDescription: "Publish the postmortem on the status page. `false` saves it as a draft. Defaults to `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"notify_email": schema.BoolAttribute{
				MarkdownDescription: "Notify email subscribers when the postmortem is written or changed. Defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"notify_sms": schema.BoolAttribute{
				MarkdownDescription: "Notify SMS subscribers when the postmortem is written or changed. Defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"published_at": schema.StringAttribute{
				MarkdownDescription: "When the postmortem was published, in ISO 8601 format. Empty for a draft.",
				Computed:            true,
			},
		},
	}
}

func (r *postmortemResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (m *postmortemModel) fromAPI(p *client.Postmortem) {
	m.ID = m.IncidentID
	// Keep the configured text unless the server copy really differs, so
	// that whitespace normalization does not show up as a change.
	if strings.TrimSpace(p.Body) != strings.TrimSpace(m.Body.ValueString()) {
		m.Body = types.StringValue(p.Body)
	}
	m.PublishedAt = stringOrNull(p.PublishedAt)
}

func (r *postmortemResource) put(ctx context.Context, m *postmortemModel) (*client.Postmortem, error) {
	return r.client.PutPostmortem(ctx, m.StatusPageID.ValueString(), m.IncidentID.ValueString(), client.PostmortemInput{
		Body:              m.Body.ValueString(),
		IncidentStartTime: m.IncidentStartTime.ValueString(),
		Publish:           m.Publish.ValueBool(),
		NotifyEmail:       boolPtr(m.NotifyEmail.ValueBool()),
		NotifySMS:         boolPtr(m.NotifySMS.ValueBool()),
	})
}

func (r *postmortemResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan postmortemModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.put(ctx, &plan)
	if err != nil {
		resp.Diagnostics.AddError("Error writing postmortem", err.Error()+"\n\nThe incident must be resolved before its postmortem can be written.")
		return
	}
	plan.fromAPI(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *postmortemResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state postmortemModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.client.GetPostmortem(ctx, state.StatusPageID.ValueString(), state.IncidentID.ValueString(), state.IncidentStartTime.ValueString())
	if client.IsNotFound(err) || (err == nil && p.Body == "") {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading postmortem", err.Error())
		return
	}
	state.fromAPI(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *postmortemResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan postmortemModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	p, err := r.put(ctx, &plan)
	if err != nil {
		resp.Diagnostics.AddError("Error updating postmortem", err.Error())
		return
	}
	plan.fromAPI(p)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *postmortemResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state postmortemModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeletePostmortem(ctx, state.StatusPageID.ValueString(), state.IncidentID.ValueString(), state.IncidentStartTime.ValueString())
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting postmortem", err.Error())
	}
}

func (r *postmortemResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, err := splitImportID(req.ID, 3, "<status_page_id>/<incident_id>/<incident_start_time>")
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("status_page_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("incident_id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("incident_start_time"), parts[2])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("publish"), true)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("notify_email"), false)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("notify_sms"), false)...)
}
