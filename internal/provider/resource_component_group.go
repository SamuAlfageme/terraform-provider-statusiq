package provider

import (
	"context"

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
	_ resource.Resource                = &componentGroupResource{}
	_ resource.ResourceWithImportState = &componentGroupResource{}
)

func NewComponentGroupResource() resource.Resource {
	return &componentGroupResource{}
}

type componentGroupResource struct {
	client *client.Client
}

type componentGroupModel struct {
	ID                        types.String `tfsdk:"id"`
	StatusPageID              types.String `tfsdk:"status_page_id"`
	Name                      types.String `tfsdk:"name"`
	Description               types.String `tfsdk:"description"`
	DeleteComponentsOnDestroy types.Bool   `tfsdk:"delete_components_on_destroy"`
	ComponentIDs              types.Set    `tfsdk:"component_ids"`
	EncryptedID               types.String `tfsdk:"encrypted_id"`
}

func statusPageIDAttribute(what string) schema.StringAttribute {
	return schema.StringAttribute{
		MarkdownDescription: "ID of the status page the " + what + " belongs to. Changing this forces a new resource to be created.",
		Required:            true,
		PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
		Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
	}
}

func (r *componentGroupResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_component_group"
}

func (r *componentGroupResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a StatusIQ component group. Component groups bundle related components together so that the status page is easier to consume for end users. " +
			"Components are added to a group from the `statusiq_component` resource through its `component_group_id` attribute.",
		Attributes: map[string]schema.Attribute{
			"id":             computedString("Unique ID of the component group (`componentgroup_id`)."),
			"status_page_id": statusPageIDAttribute("component group"),
			"name": schema.StringAttribute{
				MarkdownDescription: "Public name of the component group.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"description": optionalComputedString("Description of the component group."),
			"delete_components_on_destroy": schema.BoolAttribute{
				MarkdownDescription: "Whether destroying the group also deletes its member components in StatusIQ. When `false` (the default), components are kept and only unassociated from the group.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"component_ids": schema.SetAttribute{
				MarkdownDescription: "IDs of the components that currently belong to the group.",
				Computed:            true,
				ElementType:         types.StringType,
			},
			"encrypted_id": computedString("Encrypted component group ID (`enc_componentgroup_id`)."),
		},
	}
}

func (r *componentGroupResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func componentGroupFromAPI(m *componentGroupModel, g *client.ComponentGroup) {
	m.ID = types.StringValue(string(g.ID))
	if g.StatusPageID != "" {
		m.StatusPageID = types.StringValue(string(g.StatusPageID))
	}
	m.Name = types.StringValue(g.DisplayName)
	m.Description = types.StringValue(g.Description)
	m.EncryptedID = types.StringValue(g.EncID)

	ids := make([]string, 0, len(g.Components))
	for _, id := range g.Components {
		ids = append(ids, string(id))
	}
	m.ComponentIDs, _ = types.SetValueFrom(context.Background(), types.StringType, ids)
}

func (r *componentGroupResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan componentGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spID := plan.StatusPageID.ValueString()
	in := client.ComponentGroupInput{DisplayName: plan.Name.ValueString(), Description: optString(plan.Description)}
	g, err := r.client.CreateComponentGroup(ctx, spID, in)
	if err != nil {
		resp.Diagnostics.AddError("Error creating component group", err.Error())
		return
	}

	// The create endpoint only documents the display name; set the description with an update if needed.
	if in.Description != nil && g.Description != *in.Description {
		g, err = r.client.UpdateComponentGroup(ctx, spID, string(g.ID), in)
		if err != nil {
			resp.Diagnostics.AddError("Error setting component group description", err.Error())
			return
		}
	}

	componentGroupFromAPI(&plan, g)
	// Membership is only returned by the GET endpoint.
	if full, err := r.client.GetComponentGroup(ctx, spID, plan.ID.ValueString()); err == nil {
		componentGroupFromAPI(&plan, full)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *componentGroupResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state componentGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	g, err := r.client.GetComponentGroup(ctx, state.StatusPageID.ValueString(), state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading component group", err.Error())
		return
	}
	componentGroupFromAPI(&state, g)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *componentGroupResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state componentGroupModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spID := state.StatusPageID.ValueString()
	in := client.ComponentGroupInput{DisplayName: plan.Name.ValueString(), Description: optString(plan.Description)}
	if _, err := r.client.UpdateComponentGroup(ctx, spID, state.ID.ValueString(), in); err != nil {
		resp.Diagnostics.AddError("Error updating component group", err.Error())
		return
	}
	g, err := r.client.GetComponentGroup(ctx, spID, state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading component group after update", err.Error())
		return
	}
	componentGroupFromAPI(&plan, g)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *componentGroupResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state componentGroupModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeleteComponentGroup(ctx, state.StatusPageID.ValueString(), state.ID.ValueString(), state.DeleteComponentsOnDestroy.ValueBool())
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting component group", err.Error())
	}
}

func (r *componentGroupResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, err := splitImportID(req.ID, 2, "<status_page_id>/<component_group_id>")
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("status_page_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("delete_components_on_destroy"), false)...)
}
