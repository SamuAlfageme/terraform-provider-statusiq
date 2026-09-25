package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SamuAlfageme/terraform-provider-statusiq/internal/client"
)

var (
	_ resource.Resource                = &componentResource{}
	_ resource.ResourceWithImportState = &componentResource{}
)

func NewComponentResource() resource.Resource {
	return &componentResource{}
}

type componentResource struct {
	client *client.Client
}

type componentModel struct {
	ID                 types.String `tfsdk:"id"`
	StatusPageID       types.String `tfsdk:"status_page_id"`
	Name               types.String `tfsdk:"name"`
	Description        types.String `tfsdk:"description"`
	ComponentGroupID   types.String `tfsdk:"component_group_id"`
	Site24x7Automation types.Bool   `tfsdk:"site24x7_automation"`
	EmailAutomation    types.Bool   `tfsdk:"email_automation"`
	AutomationEmail    types.String `tfsdk:"automation_email"`
	Status             types.Int64  `tfsdk:"status"`
	EncryptedID        types.String `tfsdk:"encrypted_id"`
	URL                types.String `tfsdk:"url"`
}

func (r *componentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_component"
}

func (r *componentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a StatusIQ component: a functional part of your service or infrastructure (a website, an API, a region...) whose status is shown on the status page.\n\n" +
			"Set `site24x7_automation = true` to let Site24x7 monitoring drive the status of the component, and `email_automation = true` to update it by email. " +
			"See the [Linking components to Site24x7 monitors](../guides/site24x7-monitors.md) guide.",
		Attributes: map[string]schema.Attribute{
			"id":             computedString("Unique ID of the component (`component_id`)."),
			"status_page_id": statusPageIDAttribute("component"),
			"name": schema.StringAttribute{
				MarkdownDescription: "Public name of the component.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"description": optionalComputedString("Description of the component shown on the status page."),
			"component_group_id": schema.StringAttribute{
				MarkdownDescription: "ID of the `statusiq_component_group` this component belongs to. Omit to keep the component ungrouped.",
				Optional:            true,
			},
			"site24x7_automation": schema.BoolAttribute{
				MarkdownDescription: "Update the component status automatically from Site24x7 monitoring (StatusIQ automation ID `1`). " +
					"The mapping between Site24x7 monitor states and StatusIQ component statuses is configured on the status page. Defaults to `false`.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
			"email_automation": schema.BoolAttribute{
				MarkdownDescription: "Allow updating the component status and creating incidents by sending emails to `automation_email` (StatusIQ automation ID `2`). Defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"automation_email": schema.StringAttribute{
				MarkdownDescription: "Server-generated address that updates the status of this component when `email_automation` is enabled.",
				Computed:            true,
			},
			"status": schema.Int64Attribute{
				MarkdownDescription: "Current status of the component: `1` Operational, `2` Informational, `3` Degraded Performance, `4` Under Maintenance, `5` Partial Outage, `6` Major Outage. " +
					"This is operational data and is not managed by this resource.",
				Computed: true,
			},
			"encrypted_id": computedString("Encrypted component ID (`enc_component_id`)."),
			"url":          computedString("Public URL of the component details on the status page."),
		},
	}
}

func (r *componentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (m *componentModel) toInput(update bool) client.ComponentInput {
	in := client.ComponentInput{
		DisplayName:      m.Name.ValueString(),
		Description:      optString(m.Description),
		ComponentGroupID: optString(m.ComponentGroupID),
		Automations: []client.AutomationInput{
			{AutomateID: client.AutomateSite24x7, AddAutomation: m.Site24x7Automation.ValueBool()},
			{AutomateID: client.AutomateEmail, AddAutomation: m.EmailAutomation.ValueBool()},
		},
	}
	if update && in.ComponentGroupID == nil {
		// Explicitly remove the component from any group.
		empty := ""
		in.ComponentGroupID = &empty
	}
	return in
}

func (r *componentResource) fromAPI(m *componentModel, c *client.Component) {
	m.ID = types.StringValue(string(c.ID))
	if c.StatusPageID != "" {
		m.StatusPageID = types.StringValue(string(c.StatusPageID))
	}
	m.Name = types.StringValue(c.DisplayName)
	m.Description = types.StringValue(c.Description)
	if g := string(c.ComponentGroupID); g == "" || g == "0" || g == "-1" {
		m.ComponentGroupID = types.StringNull()
	} else {
		m.ComponentGroupID = types.StringValue(g)
	}
	m.Status = types.Int64Value(int64(c.Status))
	m.EncryptedID = types.StringValue(c.EncID)
	m.URL = types.StringValue(r.client.PublicURL(c.Permalink))

	site24x7, email, address := false, false, ""
	for _, a := range c.Automations {
		enabled := a.AddAutomation == nil || *a.AddAutomation
		switch a.AutomateID {
		case client.AutomateSite24x7:
			site24x7 = enabled
		case client.AutomateEmail:
			email = enabled
			if a.AutomateEmailID != "" {
				address = a.AutomateEmailID
			}
		}
	}
	m.Site24x7Automation = types.BoolValue(site24x7)
	m.EmailAutomation = types.BoolValue(email)
	// GET responses omit the automation address; keep the last known one.
	if address != "" || !email {
		m.AutomationEmail = stringOrNull(address)
	} else if m.AutomationEmail.IsUnknown() {
		m.AutomationEmail = types.StringNull()
	}
}

func (r *componentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan componentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	c, err := r.client.CreateComponent(ctx, plan.StatusPageID.ValueString(), plan.toInput(false))
	if err != nil {
		resp.Diagnostics.AddError("Error creating component", err.Error())
		return
	}
	r.fromAPI(&plan, c)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *componentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state componentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	c, err := r.client.GetComponent(ctx, state.StatusPageID.ValueString(), state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading component", err.Error())
		return
	}
	r.fromAPI(&state, c)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *componentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state componentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	c, err := r.client.UpdateComponent(ctx, state.StatusPageID.ValueString(), state.ID.ValueString(), plan.toInput(true))
	if err != nil {
		resp.Diagnostics.AddError("Error updating component", err.Error())
		return
	}
	plan.AutomationEmail = state.AutomationEmail
	r.fromAPI(&plan, c)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *componentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state componentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteComponent(ctx, state.StatusPageID.ValueString(), state.ID.ValueString())
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting component", err.Error())
	}
}

func (r *componentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, err := splitImportID(req.ID, 2, "<status_page_id>/<component_id>")
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("status_page_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}
