package provider

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"time"
	_ "time/tzdata" // time zones for update timestamps, whatever the host has installed

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SamuAlfageme/terraform-provider-statusiq/internal/client"
)

var (
	_ resource.Resource                   = &incidentResource{}
	_ resource.ResourceWithImportState    = &incidentResource{}
	_ resource.ResourceWithValidateConfig = &incidentResource{}
	_ resource.ResourceWithModifyPlan     = &incidentResource{}
)

// apiTimeLayout is the "yyyy-MM-dd HH:mm:ss" format of incident request times.
const apiTimeLayout = "2006-01-02 15:04:05"

var apiTimeRegexp = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} ([01]\d|2[0-3]):[0-5]\d:[0-5]\d$`)

func NewIncidentResource() resource.Resource {
	return &incidentResource{}
}

type incidentResource struct {
	client *client.Client
	// now is the clock used for update timestamps; tests may replace it.
	now func() time.Time
}

type incidentModel struct {
	ID             types.String `tfsdk:"id"`
	StatusPageID   types.String `tfsdk:"status_page_id"`
	Title          types.String `tfsdk:"title"`
	Severity       types.String `tfsdk:"severity"`
	Components     types.Set    `tfsdk:"components"`
	StartTime      types.String `tfsdk:"start_time"`
	Timezone       types.String `tfsdk:"timezone"`
	NotifyEmail    types.Bool   `tfsdk:"notify_email"`
	NotifySMS      types.Bool   `tfsdk:"notify_sms"`
	OnDestroy      types.String `tfsdk:"on_destroy"`
	ResolveMessage types.String `tfsdk:"resolve_message"`
	Updates        types.List   `tfsdk:"update"`
	State          types.String `tfsdk:"state"`
	Resolved       types.Bool   `tfsdk:"resolved"`
	EncryptedID    types.String `tfsdk:"encrypted_id"`
}

type incidentUpdateModel struct {
	ID          types.String `tfsdk:"id"`
	State       types.String `tfsdk:"state"`
	Message     types.String `tfsdk:"message"`
	Private     types.Bool   `tfsdk:"private"`
	NotifyEmail types.Bool   `tfsdk:"notify_email"`
	NotifySMS   types.Bool   `tfsdk:"notify_sms"`
	PostedAt    types.String `tfsdk:"posted_at"`
}

var incidentUpdateAttrTypes = map[string]attr.Type{
	"id":           types.StringType,
	"state":        types.StringType,
	"message":      types.StringType,
	"private":      types.BoolType,
	"notify_email": types.BoolType,
	"notify_sms":   types.BoolType,
	"posted_at":    types.StringType,
}

func (r *incidentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_incident"
}

func (r *incidentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Publishes an incident on a StatusIQ status page, together with its status updates.\n\n" +
			"Each `update` block is one status update that customers see. The first block opens the incident; " +
			"to post a new update, append a block at the end. Posted updates can be corrected in place, " +
			"but they cannot be removed or reordered, so that the history customers saw cannot be rewritten by accident. " +
			"An update with `state = \"resolved\"` resolves the incident, and must be the last block.\n\n" +
			"By default, destroying the resource resolves the incident instead of deleting it (see `on_destroy`). " +
			"Requires the `StatusPages.Operations.All` OAuth scope.",
		Attributes: map[string]schema.Attribute{
			"id":             computedString("Unique ID of the incident (`incident_id`)."),
			"status_page_id": statusPageIDAttribute("incident"),
			"title": schema.StringAttribute{
				MarkdownDescription: "Title of the incident, shown to customers.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"severity": schema.StringAttribute{
				MarkdownDescription: "Severity of the incident: `degraded_performance`, `partial_outage` or `major_outage`.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf(sortedKeys(client.IncidentSeverities)...)},
			},
			"components": schema.SetAttribute{
				MarkdownDescription: "IDs of the affected components.",
				ElementType:         types.StringType,
				Required:            true,
				Validators:          []validator.Set{setvalidator.SizeAtLeast(1)},
			},
			"start_time": schema.StringAttribute{
				MarkdownDescription: "When the incident began, as `YYYY-MM-DD HH:MM:SS` in `timezone`. Defaults to the time the incident is created.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Validators:          []validator.String{stringvalidator.RegexMatches(apiTimeRegexp, "must be formatted as YYYY-MM-DD HH:MM:SS")},
			},
			"timezone": schema.StringAttribute{
				MarkdownDescription: "Time zone of `start_time` and of the update timestamps, as an IANA name such as `Europe/Zurich`. Defaults to `UTC`.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("UTC"),
			},
			"notify_email": schema.BoolAttribute{
				MarkdownDescription: "Notify email subscribers of each new update, unless the update sets its own `notify_email`. Defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"notify_sms": schema.BoolAttribute{
				MarkdownDescription: "Notify SMS subscribers of each new update, unless the update sets its own `notify_sms`. Defaults to `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"on_destroy": schema.StringAttribute{
				MarkdownDescription: "What destroying the resource does: `resolve` posts a final resolved update (with `resolve_message`) and keeps the incident in the status page history; " +
					"`delete` deletes the incident from StatusIQ. Defaults to `resolve`.",
				Optional:   true,
				Computed:   true,
				Default:    stringdefault.StaticString("resolve"),
				Validators: []validator.String{stringvalidator.OneOf("resolve", "delete")},
			},
			"resolve_message": schema.StringAttribute{
				MarkdownDescription: "Message of the resolved update posted when the resource is destroyed with `on_destroy = \"resolve\"`.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("This incident has been resolved."),
			},
			"state": schema.StringAttribute{
				MarkdownDescription: "Current state of the incident, from its latest update.",
				Computed:            true,
			},
			"resolved": schema.BoolAttribute{
				MarkdownDescription: "Whether the incident is resolved.",
				Computed:            true,
			},
			"encrypted_id": computedString("Encrypted incident ID (`enc_inc_id`)."),
		},
		Blocks: map[string]schema.Block{
			"update": schema.ListNestedBlock{
				MarkdownDescription: "A status update, oldest first. At least one is required.",
				Validators:          []validator.List{listvalidator.SizeAtLeast(1)},
				NestedObject: schema.NestedBlockObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: "ID of the posted update (`enc_inc_state_progress_id`).",
							Computed:            true,
						},
						"state": schema.StringAttribute{
							MarkdownDescription: "State of the incident at this update: `acknowledged`, `investigating`, `identified`, `observing` or `resolved`.",
							Required:            true,
							Validators:          []validator.String{stringvalidator.OneOf(sortedKeys(client.IncidentStates)...)},
						},
						"message": schema.StringAttribute{
							MarkdownDescription: "Text of the update, shown to customers.",
							Required:            true,
							Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
						},
						"private": schema.BoolAttribute{
							MarkdownDescription: "Post the update as a private note, visible to your team only. Not allowed on the first update. Defaults to `false`.",
							Optional:            true,
						},
						"notify_email": schema.BoolAttribute{
							MarkdownDescription: "Override the incident's `notify_email` for this update.",
							Optional:            true,
						},
						"notify_sms": schema.BoolAttribute{
							MarkdownDescription: "Override the incident's `notify_sms` for this update.",
							Optional:            true,
						},
						"posted_at": schema.StringAttribute{
							MarkdownDescription: "When the update was posted, in ISO 8601 format.",
							Computed:            true,
						},
					},
				},
			},
		},
	}
}

func (r *incidentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
	if r.now == nil {
		r.now = time.Now
	}
}

func getUpdates(ctx context.Context, l types.List, diags *diag.Diagnostics) []incidentUpdateModel {
	var out []incidentUpdateModel
	if l.IsNull() || l.IsUnknown() {
		return out
	}
	diags.Append(l.ElementsAs(ctx, &out, false)...)
	return out
}

func updatesList(ctx context.Context, updates []incidentUpdateModel, diags *diag.Diagnostics) types.List {
	l, d := types.ListValueFrom(ctx, types.ObjectType{AttrTypes: incidentUpdateAttrTypes}, updates)
	diags.Append(d...)
	return l
}

func (r *incidentResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m incidentModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	updates := getUpdates(ctx, m.Updates, &resp.Diagnostics)
	for i, u := range updates {
		if i == 0 && u.Private.ValueBool() {
			resp.Diagnostics.AddAttributeError(path.Root("update").AtListIndex(0).AtName("private"), "First update cannot be private",
				"The first update opens the incident on the public status page, so it cannot be a private note.")
		}
		if u.State.ValueString() == "resolved" && i < len(updates)-1 {
			resp.Diagnostics.AddAttributeError(path.Root("update").AtListIndex(i).AtName("state"), "Update after resolution",
				"An update with state \"resolved\" resolves the incident and must be the last update. StatusIQ does not accept new updates on resolved incidents.")
		}
	}
}

// ModifyPlan refuses to remove posted updates, and carries the computed
// values of posted updates over to the plan.
func (r *incidentResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state incidentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() || plan.Updates.IsUnknown() {
		return
	}
	planned := getUpdates(ctx, plan.Updates, &resp.Diagnostics)
	posted := getUpdates(ctx, state.Updates, &resp.Diagnostics)
	if len(planned) < len(posted) {
		resp.Diagnostics.AddAttributeError(path.Root("update"), "Posted updates cannot be removed",
			fmt.Sprintf("The incident has %d posted updates, but the configuration has %d. Updates that customers have seen cannot be removed; "+
				"correct an update in place instead, or post a new one at the end.", len(posted), len(planned)))
		return
	}
	if state.Resolved.ValueBool() && len(planned) > len(posted) {
		resp.Diagnostics.AddAttributeError(path.Root("update"), "Incident is resolved",
			"StatusIQ does not accept new updates on a resolved incident. Open a new incident instead.")
		return
	}
	for i := range planned {
		if i < len(posted) {
			planned[i].ID = posted[i].ID
			planned[i].PostedAt = posted[i].PostedAt
		} else {
			planned[i].ID = types.StringUnknown()
			planned[i].PostedAt = types.StringUnknown()
		}
	}
	plan.Updates = updatesList(ctx, planned, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("update"), plan.Updates)...)
}

func boolPtr(b bool) *bool { return &b }

// effectiveNotify returns the update's own setting, or the incident's.
func effectiveNotify(own, incident types.Bool) *bool {
	if !own.IsNull() && !own.IsUnknown() {
		return boolPtr(own.ValueBool())
	}
	return boolPtr(incident.ValueBool())
}

func (r *incidentResource) location(m *incidentModel) (*time.Location, error) {
	tz := m.Timezone.ValueString()
	if tz == "" || tz == "GMT" {
		return time.UTC, nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("unknown time zone %q: %w", tz, err)
	}
	return loc, nil
}

func (m *incidentModel) toInput(ctx context.Context) client.IncidentInput {
	return client.IncidentInput{
		Title:              m.Title.ValueString(),
		StartTime:          m.StartTime.ValueString(),
		Timezone:           m.Timezone.ValueString(),
		SeverityID:         client.IncidentSeverities[m.Severity.ValueString()],
		AffectedComponents: setStrings(ctx, m.Components),
	}
}

// postedTime converts the ISO time of a posted update to the request format.
func postedTime(iso string, loc *time.Location) string {
	for _, layout := range []string{"2006-01-02T15:04:05-0700", time.RFC3339} {
		if t, err := time.Parse(layout, iso); err == nil {
			return t.In(loc).Format(apiTimeLayout)
		}
	}
	return ""
}

func sortedStatusUpdates(x *client.Incident) []client.IncidentStatusUpdate {
	out := append([]client.IncidentStatusUpdate(nil), x.StatusUpdates...)
	sort.SliceStable(out, func(i, j int) bool {
		ti, ei := time.Parse("2006-01-02T15:04:05-0700", out[i].UpdatedAt)
		tj, ej := time.Parse("2006-01-02T15:04:05-0700", out[j].UpdatedAt)
		if ei != nil || ej != nil {
			return out[i].UpdatedAt < out[j].UpdatedAt
		}
		return ti.Before(tj)
	})
	return out
}

// fromAPI refreshes the model from the API. Updates already in the model are
// refreshed by ID; with none in the model (after an import), all are loaded.
func (m *incidentModel) fromAPI(ctx context.Context, x *client.Incident, resolved bool, diags *diag.Diagnostics) {
	m.ID = types.StringValue(string(x.ID))
	if x.StatusPageID != "" {
		m.StatusPageID = types.StringValue(string(x.StatusPageID))
	}
	m.Title = types.StringValue(x.Title)
	if s := client.NameForID(client.IncidentSeverities, int(x.SeverityID)); s != "" {
		m.Severity = types.StringValue(s)
	}
	comps := make([]string, 0, len(x.AffectedComponents))
	for _, c := range x.AffectedComponents {
		comps = append(comps, string(c.ComponentID))
	}
	m.Components = stringSet(comps)
	m.EncryptedID = types.StringValue(x.EncID)

	server := sortedStatusUpdates(x)
	byID := map[string]client.IncidentStatusUpdate{}
	for _, u := range server {
		byID[u.ID] = u
	}
	updates := getUpdates(ctx, m.Updates, diags)
	if len(updates) == 0 {
		for _, s := range server {
			updates = append(updates, incidentUpdateModel{
				ID: types.StringValue(s.ID), Message: types.StringValue(s.Description),
				State:   types.StringValue(client.NameForID(client.IncidentStates, int(s.StatusID))),
				Private: types.BoolNull(), NotifyEmail: types.BoolNull(), NotifySMS: types.BoolNull(),
				PostedAt: stringOrNull(s.UpdatedAt),
			})
		}
	} else {
		for i, u := range updates {
			s, ok := byID[u.ID.ValueString()]
			if !ok {
				continue
			}
			updates[i].Message = types.StringValue(s.Description)
			if name := client.NameForID(client.IncidentStates, int(s.StatusID)); name != "" {
				updates[i].State = types.StringValue(name)
			}
			updates[i].PostedAt = stringOrNull(s.UpdatedAt)
		}
	}
	m.Updates = updatesList(ctx, updates, diags)

	latest := ""
	if len(server) > 0 {
		latest = client.NameForID(client.IncidentStates, int(server[len(server)-1].StatusID))
	}
	m.State = stringOrNull(latest)
	m.Resolved = types.BoolValue(resolved || latest == "resolved")
}

// get reads an incident, whether it is still active or already resolved.
func (r *incidentResource) get(ctx context.Context, m *incidentModel) (*client.Incident, bool, error) {
	sp, id := m.StatusPageID.ValueString(), m.ID.ValueString()
	x, err := r.client.GetActiveIncident(ctx, sp, id)
	if err == nil {
		return x, false, nil
	}
	if !client.IsNotFound(err) || m.StartTime.IsNull() || m.StartTime.IsUnknown() {
		return nil, false, err
	}
	x, err = r.client.GetResolvedIncident(ctx, sp, id, m.StartTime.ValueString())
	return x, true, err
}

// postUpdates posts the updates from index `from` onwards and records their IDs.
func (r *incidentResource) postUpdates(ctx context.Context, m *incidentModel, updates []incidentUpdateModel, from int, loc *time.Location) error {
	for i := from; i < len(updates); i++ {
		u := updates[i]
		known := map[string]bool{}
		for _, p := range updates[:i] {
			known[p.ID.ValueString()] = true
		}
		x, err := r.client.AddIncidentStatusUpdate(ctx, m.StatusPageID.ValueString(), m.ID.ValueString(), client.IncidentStatusUpdateInput{
			StatusID:    client.IncidentStates[u.State.ValueString()],
			Description: u.Message.ValueString(),
			UpdateTime:  r.now().In(loc).Format(apiTimeLayout),
			Timezone:    m.Timezone.ValueString(),
			IsPrivate:   boolPtr(u.Private.ValueBool()),
			NotifyEmail: effectiveNotify(u.NotifyEmail, m.NotifyEmail),
			NotifySMS:   effectiveNotify(u.NotifySMS, m.NotifySMS),
		})
		if err != nil {
			return fmt.Errorf("posting update %d (%s): %w", i+1, u.State.ValueString(), err)
		}
		for _, s := range sortedStatusUpdates(x) {
			if !known[s.ID] {
				updates[i].ID = types.StringValue(s.ID)
				updates[i].PostedAt = stringOrNull(s.UpdatedAt)
			}
		}
	}
	return nil
}

func (r *incidentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan incidentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	loc, err := r.location(&plan)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("timezone"), "Invalid time zone", err.Error())
		return
	}
	if plan.StartTime.IsNull() || plan.StartTime.IsUnknown() {
		plan.StartTime = types.StringValue(r.now().In(loc).Format(apiTimeLayout))
	}
	updates := getUpdates(ctx, plan.Updates, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	first := updates[0]
	in := plan.toInput(ctx)
	in.Description = optString(first.Message)
	status := client.IncidentStates[first.State.ValueString()]
	in.StatusID = &status
	in.NotifyEmail = effectiveNotify(first.NotifyEmail, plan.NotifyEmail)
	in.NotifySMS = effectiveNotify(first.NotifySMS, plan.NotifySMS)
	x, err := r.client.CreateIncident(ctx, plan.StatusPageID.ValueString(), in)
	if err != nil {
		resp.Diagnostics.AddError("Error creating incident", err.Error())
		return
	}
	plan.ID = types.StringValue(string(x.ID))
	if s := sortedStatusUpdates(x); len(s) > 0 {
		updates[0].ID = types.StringValue(s[0].ID)
		updates[0].PostedAt = stringOrNull(s[0].UpdatedAt)
	}

	// Save the incident before posting further updates, so a failure
	// part-way does not orphan it.
	postErr := r.postUpdates(ctx, &plan, updates, 1, loc)
	plan.Updates = updatesList(ctx, updates, &resp.Diagnostics)
	if postErr == nil {
		var resolved bool
		x, resolved, err = r.get(ctx, &plan)
		if err != nil {
			resp.Diagnostics.AddError("Error reading incident", err.Error())
		} else {
			plan.fromAPI(ctx, x, resolved, &resp.Diagnostics)
		}
	} else {
		resp.Diagnostics.AddError("Error posting incident update", postErr.Error())
		plan.State = types.StringNull()
		plan.Resolved = types.BoolValue(false)
		plan.EncryptedID = types.StringValue(x.EncID)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *incidentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state incidentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, resolved, err := r.get(ctx, &state)
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading incident", err.Error())
		return
	}
	if state.StartTime.IsNull() || state.StartTime.IsUnknown() {
		if loc, lerr := r.location(&state); lerr == nil {
			state.StartTime = stringOrNull(postedTime(x.BeganAt, loc))
		}
	}
	state.fromAPI(ctx, x, resolved, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *incidentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state incidentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	loc, err := r.location(&plan)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("timezone"), "Invalid time zone", err.Error())
		return
	}
	sp, id := state.StatusPageID.ValueString(), state.ID.ValueString()
	resolved := state.Resolved.ValueBool()
	plan.ID = state.ID

	if !plan.Title.Equal(state.Title) || !plan.Severity.Equal(state.Severity) || !plan.Components.Equal(state.Components) ||
		!plan.StartTime.Equal(state.StartTime) || !plan.Timezone.Equal(state.Timezone) {
		if _, err := r.client.UpdateIncident(ctx, sp, id, resolved, plan.toInput(ctx)); err != nil {
			resp.Diagnostics.AddError("Error updating incident", err.Error())
			return
		}
	}

	updates := getUpdates(ctx, plan.Updates, &resp.Diagnostics)
	posted := getUpdates(ctx, state.Updates, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	for i := range posted {
		if updates[i].State.Equal(posted[i].State) && updates[i].Message.Equal(posted[i].Message) {
			continue
		}
		_, err := r.client.UpdateIncidentStatusUpdate(ctx, sp, id, resolved, posted[i].ID.ValueString(), client.IncidentStatusUpdateInput{
			StatusID:    client.IncidentStates[updates[i].State.ValueString()],
			Description: updates[i].Message.ValueString(),
			UpdateTime:  postedTime(posted[i].PostedAt.ValueString(), loc),
			Timezone:    plan.Timezone.ValueString(),
		})
		if err != nil {
			resp.Diagnostics.AddError("Error correcting incident update", fmt.Sprintf("update %d: %s", i+1, err))
			return
		}
	}
	postErr := r.postUpdates(ctx, &plan, updates, len(posted), loc)
	plan.Updates = updatesList(ctx, updates, &resp.Diagnostics)
	if postErr != nil {
		resp.Diagnostics.AddError("Error posting incident update", postErr.Error())
	}

	x, nowResolved, err := r.get(ctx, &plan)
	if err != nil {
		resp.Diagnostics.AddError("Error reading incident", err.Error())
		plan.State, plan.Resolved, plan.EncryptedID = state.State, state.Resolved, state.EncryptedID
	} else {
		plan.fromAPI(ctx, x, nowResolved, &resp.Diagnostics)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *incidentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state incidentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	sp, id := state.StatusPageID.ValueString(), state.ID.ValueString()

	if state.OnDestroy.ValueString() == "delete" {
		err := r.client.DeleteIncident(ctx, sp, id, state.Resolved.ValueBool(), state.StartTime.ValueString(), true)
		if err != nil && !client.IsNotFound(err) {
			resp.Diagnostics.AddError("Error deleting incident", err.Error())
		}
		return
	}
	if state.Resolved.ValueBool() {
		return
	}
	loc, err := r.location(&state)
	if err != nil {
		loc = time.UTC
	}
	_, err = r.client.AddIncidentStatusUpdate(ctx, sp, id, client.IncidentStatusUpdateInput{
		StatusID:    client.IncidentStateResolved,
		Description: state.ResolveMessage.ValueString(),
		UpdateTime:  r.now().In(loc).Format(apiTimeLayout),
		Timezone:    state.Timezone.ValueString(),
		IsPrivate:   boolPtr(false),
		NotifyEmail: boolPtr(state.NotifyEmail.ValueBool()),
		NotifySMS:   boolPtr(state.NotifySMS.ValueBool()),
	})
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error resolving incident", err.Error())
	}
}

func (r *incidentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, err := splitImportID(req.ID, 2, "<status_page_id>/<incident_id>")
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("status_page_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("timezone"), "UTC")...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("notify_email"), false)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("notify_sms"), false)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("on_destroy"), "resolve")...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("resolve_message"), "This incident has been resolved.")...)
}
