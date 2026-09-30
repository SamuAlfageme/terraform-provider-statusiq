package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/boolvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SamuAlfageme/terraform-provider-statusiq/internal/client"
)

var (
	_ resource.Resource                = &site24x7ImportResource{}
	_ resource.ResourceWithImportState = &site24x7ImportResource{}
)

const (
	site24x7ImportKindMonitor      = "monitor"
	site24x7ImportKindMonitorGroup = "monitor_group"

	site24x7ImportDefaultCreateTimeout = 10 * time.Minute
)

// site24x7ImportPollInterval is how often Create checks whether the
// asynchronous import has finished. Tests shorten it.
var site24x7ImportPollInterval = 5 * time.Second

func NewSite24x7ImportResource() resource.Resource {
	return &site24x7ImportResource{}
}

type site24x7ImportResource struct {
	client *client.Client
}

type site24x7ImportModel struct {
	ID                   types.String   `tfsdk:"id"`
	StatusPageID         types.String   `tfsdk:"status_page_id"`
	MonitorID            types.String   `tfsdk:"monitor_id"`
	MonitorGroupID       types.String   `tfsdk:"monitor_group_id"`
	ImportHealthCheck    types.Bool     `tfsdk:"import_health_check"`
	SyncWithMonitorGroup types.Bool     `tfsdk:"sync_with_monitor_group"`
	ComponentGroupID     types.String   `tfsdk:"component_group_id"`
	ComponentIDs         types.Set      `tfsdk:"component_ids"`
	Timeouts             timeouts.Value `tfsdk:"timeouts"`
}

func (m *site24x7ImportModel) kind() (string, string) {
	if !m.MonitorGroupID.IsNull() {
		return site24x7ImportKindMonitorGroup, m.MonitorGroupID.ValueString()
	}
	return site24x7ImportKindMonitor, m.MonitorID.ValueString()
}

// requiresReplaceUnlessImported forces replacement when an import option
// changes, except right after `tofu import`, where the value is unknown to
// the API and is only recorded.
func requiresReplaceUnlessImported() planmodifier.Bool {
	return boolplanmodifier.RequiresReplaceIf(
		func(_ context.Context, req planmodifier.BoolRequest, resp *boolplanmodifier.RequiresReplaceIfFuncResponse) {
			resp.RequiresReplace = !req.StateValue.IsNull()
		},
		"Changing this value re-imports the resources.",
		"Changing this value re-imports the resources.",
	)
}

func (r *site24x7ImportResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_site24x7_import"
}

func (r *site24x7ImportResource) Schema(ctx context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Imports a Site24x7 monitor or monitor group into a status page, like **Add Component → Import resources from Site24x7** in the web client. " +
			"A monitor becomes a component, and a monitor group becomes a component group with one component per monitor. " +
			"The imported components are linked to their monitors, so Site24x7 drives their status.\n\n" +
			"The import runs asynchronously in StatusIQ, so creating this resource waits until the components show up (see `timeouts`). " +
			"Destroying it deletes the imported component or component group, including its components.\n\n" +
			"~> This uses an endpoint that the public StatusIQ API does not document, and it needs the `Site24x7.Admin.Read` OAuth scope. " +
			"Some monitor types (vCenter, Domain Expiry, Amazon, Brand Reputation, RUM and Malware Scan) cannot be imported.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Identifier of the import, `<status_page_id>/monitor/<monitor_id>` or `<status_page_id>/monitor_group/<monitor_group_id>`.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status_page_id": statusPageIDAttribute("imported resources"),
			"monitor_id": schema.StringAttribute{
				MarkdownDescription: "ID of the Site24x7 monitor to import as a component. Exactly one of `monitor_id` and `monitor_group_id` must be set. Changing this forces a new resource to be created.",
				Optional:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators: []validator.String{
					stringvalidator.LengthAtLeast(1),
					stringvalidator.ExactlyOneOf(path.MatchRoot("monitor_id"), path.MatchRoot("monitor_group_id")),
				},
			},
			"monitor_group_id": schema.StringAttribute{
				MarkdownDescription: "ID of the Site24x7 monitor group to import as a component group. Exactly one of `monitor_id` and `monitor_group_id` must be set. Changing this forces a new resource to be created.",
				Optional:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"import_health_check": schema.BoolAttribute{
				MarkdownDescription: "Import the health check status of the monitor group (*Import health check status of monitor groups* in the web client). " +
					"Only valid with `monitor_group_id`. Defaults to `false`. Changing this forces a new resource to be created.",
				Optional:      true,
				Computed:      true,
				Default:       booldefault.StaticBool(false),
				PlanModifiers: []planmodifier.Bool{requiresReplaceUnlessImported()},
				Validators:    []validator.Bool{boolvalidator.ConflictsWith(path.MatchRoot("monitor_id"))},
			},
			"sync_with_monitor_group": schema.BoolAttribute{
				MarkdownDescription: "Keep the component group in sync with the monitor group, so StatusIQ adds and removes components when monitors join or leave the group " +
					"(*Sync Monitor Group with Component Group* in the web client). Only valid with `monitor_group_id`. Defaults to `false`. Changing this forces a new resource to be created.",
				Optional:      true,
				Computed:      true,
				Default:       booldefault.StaticBool(false),
				PlanModifiers: []planmodifier.Bool{requiresReplaceUnlessImported()},
				Validators:    []validator.Bool{boolvalidator.ConflictsWith(path.MatchRoot("monitor_id"))},
			},
			"component_group_id": computedString("ID of the component group created from the monitor group. Null when importing a single monitor."),
			"component_ids": schema.SetAttribute{
				MarkdownDescription: "IDs of the components linked to the imported monitor, or of the members of the imported component group. " +
					"With `sync_with_monitor_group = true`, StatusIQ changes the members over time, so do not manage these components with `statusiq_component`.",
				Computed:    true,
				ElementType: types.StringType,
			},
		},
		Blocks: map[string]schema.Block{
			"timeouts": timeouts.Block(ctx, timeouts.Opts{
				Create:            true,
				CreateDescription: "How long to wait for StatusIQ to finish the import. Defaults to `10m`.",
			}),
		},
	}
}

func (r *site24x7ImportResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

// findSite24x7Import looks up what an import produced. It returns found=false
// when nothing linked to the Site24x7 ID exists on the page (yet).
func (r *site24x7ImportResource) findSite24x7Import(ctx context.Context, m *site24x7ImportModel) (bool, error) {
	spID := m.StatusPageID.ValueString()
	kind, s247ID := m.kind()

	var groupID types.String
	ids := []string{}
	if kind == site24x7ImportKindMonitorGroup {
		groups, err := r.client.ListComponentGroups(ctx, spID)
		if err != nil {
			return false, err
		}
		for _, g := range groups {
			if string(g.Site24x7MonitorGroupID) != s247ID {
				continue
			}
			groupID = types.StringValue(string(g.ID))
			for _, id := range g.Components {
				ids = append(ids, string(id))
			}
			break
		}
		if groupID.IsNull() {
			return false, nil
		}
	} else {
		groupID = types.StringNull()
		comps, err := r.client.ListComponents(ctx, spID)
		if err != nil {
			return false, err
		}
		for _, c := range comps {
			for _, a := range c.Automations {
				if string(a.Site24x7MonitorID) == s247ID {
					ids = append(ids, string(c.ID))
					break
				}
			}
		}
		if len(ids) == 0 {
			return false, nil
		}
	}

	m.ID = types.StringValue(spID + "/" + kind + "/" + s247ID)
	m.ComponentGroupID = groupID
	m.ComponentIDs, _ = types.SetValueFrom(ctx, types.StringType, ids)
	return true, nil
}

func (r *site24x7ImportResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan site24x7ImportModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	timeout, diags := plan.Timeouts.Create(ctx, site24x7ImportDefaultCreateTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	kind, s247ID := plan.kind()
	in := client.Site24x7ImportInput{
		StatusPageID:         plan.StatusPageID.ValueString(),
		ImportHealthCheck:    plan.ImportHealthCheck.ValueBool(),
		SyncWithMonitorGroup: plan.SyncWithMonitorGroup.ValueBool(),
	}
	if kind == site24x7ImportKindMonitorGroup {
		in.MonitorGroupIDs = []string{s247ID}
	} else {
		in.MonitorIDs = []string{s247ID}
	}
	if err := r.client.ImportSite24x7Resources(ctx, in); err != nil {
		resp.Diagnostics.AddError("Error importing Site24x7 resources",
			err.Error()+"\n\nThe OAuth token needs the Site24x7.Admin.Read scope in addition to the StatusIQ scopes.")
		return
	}

	// The import is asynchronous: wait until its result shows up.
	deadline := time.Now().Add(timeout)
	for {
		found, err := r.findSite24x7Import(ctx, &plan)
		if err != nil {
			resp.Diagnostics.AddError("Error reading imported Site24x7 resources", err.Error())
			return
		}
		if found {
			break
		}
		if time.Now().After(deadline) {
			resp.Diagnostics.AddError("Timed out waiting for the Site24x7 import",
				fmt.Sprintf("StatusIQ accepted the import of Site24x7 %s %s, but nothing linked to it appeared on status page %s within %s. "+
					"Check that the ID exists and that its monitor type can be imported. "+
					"Importing is idempotent, so running apply again resumes waiting without creating duplicates.",
					kind, s247ID, in.StatusPageID, timeout))
			return
		}
		select {
		case <-ctx.Done():
			resp.Diagnostics.AddError("Error waiting for the Site24x7 import", ctx.Err().Error())
			return
		case <-time.After(site24x7ImportPollInterval):
		}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *site24x7ImportResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state site24x7ImportModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	found, err := r.findSite24x7Import(ctx, &state)
	if client.IsNotFound(err) || (err == nil && !found) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading imported Site24x7 resources", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update only runs after `tofu import`, to record the import options; any
// other change forces replacement.
func (r *site24x7ImportResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state site24x7ImportModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.ID = state.ID
	plan.ComponentGroupID = state.ComponentGroupID
	plan.ComponentIDs = state.ComponentIDs
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *site24x7ImportResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state site24x7ImportModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	spID := state.StatusPageID.ValueString()
	if !state.ComponentGroupID.IsNull() {
		err := r.client.DeleteComponentGroup(ctx, spID, state.ComponentGroupID.ValueString(), true)
		if err != nil && !client.IsNotFound(err) {
			resp.Diagnostics.AddError("Error deleting imported component group", err.Error())
		}
		return
	}

	var ids []string
	resp.Diagnostics.Append(state.ComponentIDs.ElementsAs(ctx, &ids, false)...)
	for _, id := range ids {
		if err := r.client.DeleteComponent(ctx, spID, id); err != nil && !client.IsNotFound(err) {
			resp.Diagnostics.AddError("Error deleting imported component", err.Error())
		}
	}
}

func (r *site24x7ImportResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	const format = "<status_page_id>/monitor/<monitor_id> or <status_page_id>/monitor_group/<monitor_group_id>"
	parts, err := splitImportID(req.ID, 3, format)
	if err == nil && parts[1] != site24x7ImportKindMonitor && parts[1] != site24x7ImportKindMonitorGroup {
		err = fmt.Errorf("unexpected import identifier %q, expected format %s", req.ID, format)
	}
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}

	attr := "monitor_id"
	if parts[1] == site24x7ImportKindMonitorGroup {
		attr = "monitor_group_id"
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("status_page_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(attr), parts[2])...)
}
