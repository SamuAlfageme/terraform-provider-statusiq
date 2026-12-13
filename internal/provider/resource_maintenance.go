package provider

import (
	"context"
	"fmt"
	"regexp"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/SamuAlfageme/terraform-provider-statusiq/internal/client"
)

var (
	_ resource.Resource                   = &maintenanceResource{}
	_ resource.ResourceWithImportState    = &maintenanceResource{}
	_ resource.ResourceWithValidateConfig = &maintenanceResource{}
)

var (
	dateRegexp  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	clockRegexp = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

func NewMaintenanceResource() resource.Resource {
	return &maintenanceResource{}
}

type maintenanceResource struct {
	client *client.Client
}

type maintenanceModel struct {
	ID              types.String `tfsdk:"id"`
	StatusPageID    types.String `tfsdk:"status_page_id"`
	Title           types.String `tfsdk:"title"`
	Description     types.String `tfsdk:"description"`
	Frequency       types.String `tfsdk:"frequency"`
	Timezone        types.String `tfsdk:"timezone"`
	StartDate       types.String `tfsdk:"start_date"`
	EndDate         types.String `tfsdk:"end_date"`
	StartTime       types.String `tfsdk:"start_time"`
	EndTime         types.String `tfsdk:"end_time"`
	DayOfMonth      types.Int64  `tfsdk:"day_of_month"`
	WeekOfMonth     types.Int64  `tfsdk:"week_of_month"`
	StartDay        types.String `tfsdk:"start_day"`
	EndDay          types.String `tfsdk:"end_day"`
	DurationMinutes types.Int64  `tfsdk:"duration_minutes"`
	Components      types.Set    `tfsdk:"components"`
	NotifyEmail     types.Set    `tfsdk:"notify_email"`
	NotifySMS       types.Set    `tfsdk:"notify_sms"`
	Status          types.String `tfsdk:"status"`
	BeginsAt        types.String `tfsdk:"begins_at"`
	EndsAt          types.String `tfsdk:"ends_at"`
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func notifyMomentsAttribute(channel string) schema.SetAttribute {
	return schema.SetAttribute{
		MarkdownDescription: fmt.Sprintf("When to notify %s subscribers. Any of `now`, `24h_before`, `1h_before`, `at_start` and `at_end`. Defaults to no notifications.", channel),
		ElementType:         types.StringType,
		Optional:            true,
		Computed:            true,
		Default:             setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{})),
		Validators:          []validator.Set{setvalidator.ValueStringsAre(stringvalidator.OneOf(sortedKeys(client.MaintenanceNotifyKeys)...))},
	}
}

func (r *maintenanceResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_maintenance"
}

func (r *maintenanceResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	days := sortedKeys(client.Weekdays)
	resp.Schema = schema.Schema{
		MarkdownDescription: "Schedules a maintenance window on a StatusIQ status page, so that customers know in advance when components will be under maintenance.\n\n" +
			"Which schedule attributes are needed depends on `frequency`:\n\n" +
			"| `frequency` | Required attributes |\n|---|---|\n" +
			"| `once` | `start_date`, `start_time`, `end_date`, `end_time` |\n" +
			"| `daily` | `start_time`, `end_time` |\n" +
			"| `weekly` | `start_day`, `start_time`, `end_day`, `end_time` |\n" +
			"| `monthly_by_date` | `day_of_month`, `start_time`, `duration_minutes` |\n" +
			"| `monthly_by_day` | `week_of_month`, `start_day`, `start_time`, `duration_minutes` |\n\n" +
			"Times are local to `timezone`. Requires the `StatusPages.Operations.All` OAuth scope.",
		Attributes: map[string]schema.Attribute{
			"id":             computedString("Unique ID of the maintenance (`maintenance_id`)."),
			"status_page_id": statusPageIDAttribute("maintenance"),
			"title": schema.StringAttribute{
				MarkdownDescription: "Title of the maintenance, shown to customers.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "What is being done and what customers can expect during the maintenance.",
				Optional:            true,
			},
			"frequency": schema.StringAttribute{
				MarkdownDescription: "How often the maintenance happens: `once`, `daily`, `weekly`, `monthly_by_date` or `monthly_by_day`.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.OneOf(sortedKeys(client.MaintenanceFrequencies)...)},
			},
			"timezone": schema.StringAttribute{
				MarkdownDescription: "Time zone of the schedule, as an IANA name such as `Europe/Zurich`. Defaults to `UTC`.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("UTC"),
			},
			"start_date": schema.StringAttribute{
				MarkdownDescription: "First day of a `once` maintenance, as `YYYY-MM-DD`.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.RegexMatches(dateRegexp, "must be a date formatted as YYYY-MM-DD")},
			},
			"end_date": schema.StringAttribute{
				MarkdownDescription: "Last day of a `once` maintenance, as `YYYY-MM-DD`.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.RegexMatches(dateRegexp, "must be a date formatted as YYYY-MM-DD")},
			},
			"start_time": schema.StringAttribute{
				MarkdownDescription: "Start time, as `HH:MM` in 24-hour format.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.RegexMatches(clockRegexp, "must be a time formatted as HH:MM")},
			},
			"end_time": schema.StringAttribute{
				MarkdownDescription: "End time, as `HH:MM` in 24-hour format. Required unless `frequency` is `monthly_by_date` or `monthly_by_day`, which use `duration_minutes`.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.RegexMatches(clockRegexp, "must be a time formatted as HH:MM")},
			},
			"day_of_month": schema.Int64Attribute{
				MarkdownDescription: "Day of the month of a `monthly_by_date` maintenance.",
				Optional:            true,
				Validators:          []validator.Int64{int64validator.Between(1, 31)},
			},
			"week_of_month": schema.Int64Attribute{
				MarkdownDescription: "Week of the month of a `monthly_by_day` maintenance, from `1` (first) to `4` (fourth).",
				Optional:            true,
				Validators:          []validator.Int64{int64validator.Between(1, 4)},
			},
			"start_day": schema.StringAttribute{
				MarkdownDescription: "Day of the week on which a `weekly` or `monthly_by_day` maintenance starts, such as `sunday`.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.OneOf(days...)},
			},
			"end_day": schema.StringAttribute{
				MarkdownDescription: "Day of the week on which a `weekly` maintenance ends.",
				Optional:            true,
				Validators:          []validator.String{stringvalidator.OneOf(days...)},
			},
			"duration_minutes": schema.Int64Attribute{
				MarkdownDescription: "Length of a monthly maintenance, in minutes. Must be less than 1440.",
				Optional:            true,
				Validators:          []validator.Int64{int64validator.Between(1, 1439)},
			},
			"components": schema.SetAttribute{
				MarkdownDescription: "IDs of the components under maintenance.",
				ElementType:         types.StringType,
				Required:            true,
				Validators:          []validator.Set{setvalidator.SizeAtLeast(1)},
			},
			"notify_email": notifyMomentsAttribute("email"),
			"notify_sms":   notifyMomentsAttribute("SMS"),
			"status": schema.StringAttribute{
				MarkdownDescription: "Current status: `scheduled`, `in_progress`, `completed` or `deactivated`.",
				Computed:            true,
			},
			"begins_at": schema.StringAttribute{
				MarkdownDescription: "Start of the next maintenance window, in ISO 8601 format.",
				Computed:            true,
			},
			"ends_at": schema.StringAttribute{
				MarkdownDescription: "End of the next maintenance window, in ISO 8601 format.",
				Computed:            true,
			},
		},
	}
}

// requiredByFrequency lists the schedule attributes each frequency needs.
var requiredByFrequency = map[string][]string{
	"once":            {"start_date", "end_date", "end_time"},
	"daily":           {"end_time"},
	"weekly":          {"start_day", "end_day", "end_time"},
	"monthly_by_date": {"day_of_month", "duration_minutes"},
	"monthly_by_day":  {"week_of_month", "start_day", "duration_minutes"},
}

func (m *maintenanceModel) scheduleAttrs() map[string]attr.Value {
	return map[string]attr.Value{
		"start_date": m.StartDate, "end_date": m.EndDate, "end_time": m.EndTime,
		"day_of_month": m.DayOfMonth, "week_of_month": m.WeekOfMonth,
		"start_day": m.StartDay, "end_day": m.EndDay, "duration_minutes": m.DurationMinutes,
	}
}

func (r *maintenanceResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var m maintenanceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() || m.Frequency.IsUnknown() || m.Frequency.IsNull() {
		return
	}
	freq := m.Frequency.ValueString()
	needed := map[string]bool{}
	for _, a := range requiredByFrequency[freq] {
		needed[a] = true
	}
	for name, v := range m.scheduleAttrs() {
		if v.IsUnknown() {
			continue
		}
		if needed[name] && v.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Missing schedule attribute",
				fmt.Sprintf("%q is required when frequency is %q.", name, freq))
		}
		if !needed[name] && !v.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Unexpected schedule attribute",
				fmt.Sprintf("%q is not used when frequency is %q.", name, freq))
		}
	}
	if freq == "once" && !m.StartDate.IsNull() && !m.StartDate.IsUnknown() && !m.EndDate.IsNull() && !m.EndDate.IsUnknown() &&
		m.StartDate.ValueString()+" "+m.StartTime.ValueString() >= m.EndDate.ValueString()+" "+m.EndTime.ValueString() &&
		!m.StartTime.IsUnknown() && !m.EndTime.IsUnknown() {
		resp.Diagnostics.AddAttributeError(path.Root("end_date"), "Maintenance ends before it starts",
			"The end date and time must be after the start date and time.")
	}
}

func (r *maintenanceResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFromProviderData(req.ProviderData, &resp.Diagnostics)
}

func optIntPtr(v types.Int64) *int {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	i := int(v.ValueInt64())
	return &i
}

func optDayPtr(v types.String) *int {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	d := client.Weekdays[v.ValueString()]
	return &d
}

func setStrings(ctx context.Context, s types.Set) []string {
	out := []string{}
	if s.IsNull() || s.IsUnknown() {
		return out
	}
	_ = s.ElementsAs(ctx, &out, false)
	sort.Strings(out)
	return out
}

func (m *maintenanceModel) toInput(ctx context.Context) client.MaintenanceInput {
	in := client.MaintenanceInput{
		Title:       m.Title.ValueString(),
		Description: m.Description.ValueStringPointer(),
		FrequencyID: client.MaintenanceFrequencies[m.Frequency.ValueString()],
		FreqInfo: client.MaintenanceFreqInfo{
			StartDate:        m.StartDate.ValueString(),
			EndDate:          m.EndDate.ValueString(),
			StartTime:        m.StartTime.ValueString(),
			EndTime:          m.EndTime.ValueString(),
			MonthlyStartDate: optIntPtr(m.DayOfMonth),
			StartWeek:        optIntPtr(m.WeekOfMonth),
			Duration:         optIntPtr(m.DurationMinutes),
			StartDay:         optDayPtr(m.StartDay),
			EndDay:           optDayPtr(m.EndDay),
		},
		NotifyPref:         map[string]bool{},
		Timezone:           m.Timezone.ValueString(),
		AffectedComponents: setStrings(ctx, m.Components),
	}
	for _, k := range client.MaintenanceNotifyKeys {
		in.NotifyPref[k[0]] = false
		in.NotifyPref[k[1]] = false
	}
	for _, moment := range setStrings(ctx, m.NotifyEmail) {
		in.NotifyPref[client.MaintenanceNotifyKeys[moment][0]] = true
	}
	for _, moment := range setStrings(ctx, m.NotifySMS) {
		in.NotifyPref[client.MaintenanceNotifyKeys[moment][1]] = true
	}
	if in.Description == nil {
		// Send an empty description so that removing it clears it.
		empty := ""
		in.Description = &empty
	}
	return in
}

func stringSet(values []string) types.Set {
	elems := make([]attr.Value, 0, len(values))
	for _, v := range values {
		elems = append(elems, types.StringValue(v))
	}
	return types.SetValueMust(types.StringType, elems)
}

func flexIntValue(v *client.FlexInt) types.Int64 {
	if v == nil {
		return types.Int64Null()
	}
	return types.Int64Value(int64(*v))
}

func dayName(v *client.FlexInt) types.String {
	if v == nil {
		return types.StringNull()
	}
	for name, id := range client.Weekdays {
		if int64(id) == int64(*v) {
			return types.StringValue(name)
		}
	}
	return types.StringNull()
}

func (m *maintenanceModel) fromAPI(x *client.Maintenance) {
	m.ID = types.StringValue(string(x.ID))
	if x.StatusPageID != "" {
		m.StatusPageID = types.StringValue(string(x.StatusPageID))
	}
	m.Title = types.StringValue(x.Title)
	if x.Description != "" || !m.Description.IsNull() {
		m.Description = types.StringValue(x.Description)
	}
	freq := client.NameForID(client.MaintenanceFrequencies, int(x.FrequencyID))
	if freq != "" {
		m.Frequency = types.StringValue(freq)
	}
	if x.Timezone != "" {
		m.Timezone = types.StringValue(x.Timezone)
	}

	// Only keep the schedule attributes that the frequency uses, so that
	// defaults returned by the API for the others do not show up as changes.
	needed := map[string]bool{}
	for _, a := range requiredByFrequency[freq] {
		needed[a] = true
	}
	str := func(name string, v types.String) types.String {
		if needed[name] {
			return v
		}
		return types.StringNull()
	}
	num := func(name string, v types.Int64) types.Int64 {
		if needed[name] {
			return v
		}
		return types.Int64Null()
	}
	fi := x.FreqInfo
	m.StartDate = str("start_date", stringOrNull(fi.StartDate))
	m.EndDate = str("end_date", stringOrNull(fi.EndDate))
	m.EndTime = str("end_time", stringOrNull(fi.EndTime))
	m.DayOfMonth = num("day_of_month", flexIntValue(fi.MonthlyStartDate))
	m.WeekOfMonth = num("week_of_month", flexIntValue(fi.StartWeek))
	m.StartDay = str("start_day", dayName(fi.StartDay))
	m.EndDay = str("end_day", dayName(fi.EndDay))
	m.DurationMinutes = num("duration_minutes", flexIntValue(fi.Duration))
	if fi.StartTime != "" {
		m.StartTime = types.StringValue(fi.StartTime)
	}

	comps := make([]string, 0, len(x.AffectedComponents))
	for _, c := range x.AffectedComponents {
		comps = append(comps, string(c.ComponentID))
	}
	m.Components = stringSet(comps)

	if x.NotifyPref != nil {
		var email, sms []string
		for moment, keys := range client.MaintenanceNotifyKeys {
			if x.NotifyPref[keys[0]] {
				email = append(email, moment)
			}
			if x.NotifyPref[keys[1]] {
				sms = append(sms, moment)
			}
		}
		m.NotifyEmail = stringSet(email)
		m.NotifySMS = stringSet(sms)
	}

	if s, ok := client.MaintenanceStatuses[x.Status]; ok {
		m.Status = types.StringValue(s)
	} else {
		m.Status = stringOrNull(x.Status)
	}
	m.BeginsAt = stringOrNull(x.BeginsAt)
	m.EndsAt = stringOrNull(x.EndsAt)
}

func (r *maintenanceResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan maintenanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.CreateMaintenance(ctx, plan.StatusPageID.ValueString(), plan.toInput(ctx))
	if err != nil {
		resp.Diagnostics.AddError("Error scheduling maintenance", err.Error())
		return
	}
	plan.fromAPI(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *maintenanceResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state maintenanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.GetMaintenance(ctx, state.StatusPageID.ValueString(), state.ID.ValueString())
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading maintenance", err.Error())
		return
	}
	state.fromAPI(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *maintenanceResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state maintenanceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	x, err := r.client.UpdateMaintenance(ctx, state.StatusPageID.ValueString(), state.ID.ValueString(), plan.toInput(ctx))
	if err != nil {
		resp.Diagnostics.AddError("Error updating maintenance", err.Error())
		return
	}
	plan.fromAPI(x)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *maintenanceResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state maintenanceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeleteMaintenance(ctx, state.StatusPageID.ValueString(), state.ID.ValueString())
	if err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Error deleting maintenance", err.Error())
	}
}

func (r *maintenanceResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts, err := splitImportID(req.ID, 2, "<status_page_id>/<maintenance_id>")
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("status_page_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
}
