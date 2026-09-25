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
	_ datasource.DataSource                     = &componentGroupDataSource{}
	_ datasource.DataSourceWithConfigValidators = &componentGroupDataSource{}
)

func NewComponentGroupDataSource() datasource.DataSource {
	return &componentGroupDataSource{}
}

type componentGroupDataSource struct {
	client *client.Client
}

type componentGroupDataModel struct {
	ID           types.String `tfsdk:"id"`
	StatusPageID types.String `tfsdk:"status_page_id"`
	Name         types.String `tfsdk:"name"`
	Description  types.String `tfsdk:"description"`
	ComponentIDs types.Set    `tfsdk:"component_ids"`
	EncryptedID  types.String `tfsdk:"encrypted_id"`
}

func (d *componentGroupDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_component_group"
}

func (d *componentGroupDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Looks up an existing StatusIQ component group of a status page by `id` or by `name`.",
		Attributes: map[string]schema.Attribute{
			"status_page_id": schema.StringAttribute{
				MarkdownDescription: "ID of the status page the component group belongs to.",
				Required:            true,
			},
			"id": schema.StringAttribute{
				MarkdownDescription: "ID of the component group. Exactly one of `id` or `name` must be set.",
				Optional:            true,
				Computed:            true,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Public name of the component group. Exactly one of `id` or `name` must be set.",
				Optional:            true,
				Computed:            true,
			},
			"description": schema.StringAttribute{MarkdownDescription: "Description of the component group.", Computed: true},
			"component_ids": schema.SetAttribute{
				MarkdownDescription: "IDs of the components that belong to the group.",
				Computed:            true,
				ElementType:         types.StringType,
			},
			"encrypted_id": schema.StringAttribute{MarkdownDescription: "Encrypted component group ID.", Computed: true},
		},
	}
}

func (d *componentGroupDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("name")),
	}
}

func (d *componentGroupDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	d.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func (d *componentGroupDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var cfg componentGroupDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spID := cfg.StatusPageID.ValueString()
	id := cfg.ID.ValueString()
	if cfg.ID.IsNull() {
		groups, err := d.client.ListComponentGroups(ctx, spID)
		if err != nil {
			resp.Diagnostics.AddError("Error listing component groups", err.Error())
			return
		}
		for _, g := range groups {
			if g.DisplayName != cfg.Name.ValueString() {
				continue
			}
			if id != "" {
				resp.Diagnostics.AddError("Multiple component groups found", fmt.Sprintf("More than one component group is named %q; look it up by id instead.", cfg.Name.ValueString()))
				return
			}
			id = string(g.ID)
		}
		if id == "" {
			resp.Diagnostics.AddError("Component group not found", fmt.Sprintf("No component group is named %q in status page %s.", cfg.Name.ValueString(), spID))
			return
		}
	}

	// The list endpoint omits membership, so always fetch the group itself.
	g, err := d.client.GetComponentGroup(ctx, spID, id)
	if err != nil {
		resp.Diagnostics.AddError("Error reading component group", err.Error())
		return
	}

	var m componentGroupModel
	m.StatusPageID = cfg.StatusPageID
	componentGroupFromAPI(&m, g)
	state := componentGroupDataModel{
		ID:           m.ID,
		StatusPageID: cfg.StatusPageID,
		Name:         m.Name,
		Description:  m.Description,
		ComponentIDs: m.ComponentIDs,
		EncryptedID:  m.EncryptedID,
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
