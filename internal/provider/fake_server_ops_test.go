package provider

import (
	"fmt"
	"net/http"
	"strings"
)

// fakeIncident is an incident of the fake API. Resolved incidents move from
// the /incidents/active endpoints to /incidents/resolved, where they are
// located by their start time as well as their ID.
type fakeIncident struct {
	data     map[string]any
	updates  []map[string]any
	resolved bool
}

func badRequest(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"code": 1001, "message": msg})
}

// now returns an ISO timestamp that increases by one second per call.
func (f *fakeStatusIQ) now() string {
	f.clock++
	return fmt.Sprintf("2026-12-13T10:%02d:%02d+0000", (f.clock/60)%60, f.clock%60)
}

func (f *fakeStatusIQ) componentRefs(spID string, ids any) []map[string]any {
	out := []map[string]any{}
	list, _ := ids.([]any)
	for _, id := range list {
		cid := fmt.Sprint(id)
		name := ""
		if c, ok := f.comps[cid]; ok {
			name, _ = c["display_name"].(string)
		}
		out = append(out, map[string]any{"component_id": cid, "display_name": name, "statuspage_id": spID})
	}
	return out
}

func (f *fakeStatusIQ) incidentJSON(inc *fakeIncident) map[string]any {
	out := copyMap(inc.data)
	ups := []map[string]any{}
	// The API lists the newest update first.
	for i := len(inc.updates) - 1; i >= 0; i-- {
		ups = append(ups, copyMap(inc.updates[i]))
	}
	out["incident_status_updates"] = ups
	return out
}

func requireKeys(w http.ResponseWriter, body map[string]any, keys ...string) bool {
	for _, k := range keys {
		if _, ok := body[k]; !ok {
			badRequest(w, k+" is mandatory")
			return false
		}
	}
	return true
}

func (f *fakeStatusIQ) addStatusUpdate(inc *fakeIncident, statusID any, desc any) map[string]any {
	u := map[string]any{
		"enc_inc_state_progress_id": fmt.Sprintf("enc-progress-%s-%d", inc.data["incident_id"], len(inc.updates)+1),
		"incident_status_desc":      desc,
		"incident_status_id":        statusID,
		"status_updated_at":         f.now(),
	}
	inc.updates = append(inc.updates, u)
	if fmt.Sprint(statusID) == "14" {
		inc.resolved = true
		inc.data["incident_ended_at"] = u["status_updated_at"]
	}
	return u
}

// startMatches checks the start_date query that locates a resolved incident.
func startMatches(inc *fakeIncident, r *http.Request) bool {
	start := fmt.Sprint(inc.data["incident_start_time"])
	if len(start) > 16 {
		start = start[:16]
	}
	return r.URL.Query().Get("start_date") == start
}

func (f *fakeStatusIQ) handleIncidents(w http.ResponseWriter, r *http.Request, spID string, rest []string, body map[string]any) {
	if len(rest) == 0 || (rest[0] != "active" && rest[0] != "resolved") {
		notFound(w, "URL")
		return
	}
	list := rest[0]

	if len(rest) == 1 {
		if list == "active" && r.Method == http.MethodPost {
			if !requireKeys(w, body, "incident_title", "incident_desc", "incident_start_time", "incident_severity_id", "incident_status_id") {
				return
			}
			id := f.id()
			start := fmt.Sprint(body["incident_start_time"])
			inc := &fakeIncident{data: map[string]any{
				"incident_id": id, "statuspage_id": spID, "enc_inc_id": "enc-inc-" + id, "incident_type": 1,
				"incident_title": body["incident_title"], "incident_desc": body["incident_desc"],
				"incident_severity_id": body["incident_severity_id"], "incident_start_time": start,
				"incident_began_at":            strings.Replace(start, " ", "T", 1) + "+0000",
				"incident_affected_components": f.componentRefs(spID, body["incident_affected_components"]),
			}}
			f.addStatusUpdate(inc, body["incident_status_id"], body["incident_desc"])
			f.incidents[id] = inc
			ok(w, f.incidentJSON(inc))
			return
		}
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"code": 405, "message": "Method not allowed"})
		return
	}

	inc, found := f.incidents[rest[1]]
	if !found || inc.data["statuspage_id"] != spID || inc.resolved != (list == "resolved") {
		notFound(w, "Incident")
		return
	}
	if list == "resolved" && (r.Method == http.MethodGet || r.Method == http.MethodDelete) && !startMatches(inc, r) {
		notFound(w, "Incident")
		return
	}

	switch {
	case len(rest) == 2:
		switch r.Method {
		case http.MethodGet:
			ok(w, f.incidentJSON(inc))
		case http.MethodPut:
			if !requireKeys(w, body, "incident_title", "incident_start_time", "incident_severity_id") {
				return
			}
			inc.data["incident_title"] = body["incident_title"]
			inc.data["incident_severity_id"] = body["incident_severity_id"]
			inc.data["incident_start_time"] = body["incident_start_time"]
			if v, ok := body["incident_affected_components"]; ok {
				inc.data["incident_affected_components"] = f.componentRefs(spID, v)
			}
			ok(w, f.incidentJSON(inc))
		case http.MethodDelete:
			delete(f.incidents, rest[1])
			delete(f.postmortems, rest[1])
			ok(w, f.incidentJSON(inc))
		}
	case len(rest) >= 3 && rest[2] == "incident_status_updates":
		if len(rest) == 3 && r.Method == http.MethodPost && list == "active" {
			if !requireKeys(w, body, "incident_status_id", "update_time") {
				return
			}
			f.lastStatusUpdate = body
			f.addStatusUpdate(inc, body["incident_status_id"], body["incident_status_desc"])
			ok(w, f.incidentJSON(inc))
			return
		}
		if len(rest) == 4 && r.Method == http.MethodPut {
			for _, u := range inc.updates {
				if u["enc_inc_state_progress_id"] == rest[3] {
					if !requireKeys(w, body, "incident_status_id", "update_time") {
						return
					}
					u["incident_status_id"] = body["incident_status_id"]
					u["incident_status_desc"] = body["incident_status_desc"]
					ok(w, copyMap(u))
					return
				}
			}
			notFound(w, "Status update")
			return
		}
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"code": 405, "message": "Method not allowed"})
	case len(rest) == 3 && rest[2] == "postmortem" && list == "resolved":
		f.handlePostmortem(w, r, inc, body)
	default:
		notFound(w, "URL")
	}
}

func (f *fakeStatusIQ) handlePostmortem(w http.ResponseWriter, r *http.Request, inc *fakeIncident, body map[string]any) {
	id := fmt.Sprint(inc.data["incident_id"])
	switch r.Method {
	case http.MethodGet:
		if !startMatches(inc, r) {
			notFound(w, "Incident")
			return
		}
		p, found := f.postmortems[id]
		if !found {
			// The API answers with an empty postmortem.
			ok(w, map[string]any{"body": "", "email_sent_count": "0", "sms_sent_count": "0"})
			return
		}
		ok(w, p)
	case http.MethodPut:
		if !requireKeys(w, body, "body", "incident_start_time") {
			return
		}
		p := map[string]any{"body": body["body"], "email_sent_count": "0", "sms_sent_count": "0", "updated_at": f.now()}
		if body["publish"] == true {
			p["published_at"] = p["updated_at"]
		}
		f.postmortems[id] = p
		ok(w, p)
	case http.MethodDelete:
		if !startMatches(inc, r) {
			notFound(w, "Incident")
			return
		}
		delete(f.postmortems, id)
		ok(w, nil)
	}
}

func (f *fakeStatusIQ) applyMaintenance(m, body map[string]any, spID string) {
	for _, k := range []string{"maintenance_title", "maintenance_desc", "maintenance_freq_id", "maintenance_notify_pref", "timezone"} {
		if v, ok := body[k]; ok {
			m[k] = v
		}
	}
	if fi, ok := body["maintenance_freq_info"].(map[string]any); ok {
		m["maintenance_freq_info"] = fi
		if d, ok := fi["start_date"].(string); ok && d != "" {
			m["maintenance_will_begin_at"] = d + "T" + fmt.Sprint(fi["start_time"]) + ":00+0000"
			m["maintenance_will_end_at"] = fmt.Sprint(fi["end_date"]) + "T" + fmt.Sprint(fi["end_time"]) + ":00+0000"
		}
	}
	if v, ok := body["maintenance_affected_components"]; ok {
		refs := f.componentRefs(spID, v)
		for _, ref := range refs {
			ref["is_site24x7_component"] = false
		}
		m["maintenance_affected_components"] = refs
	}
}

func (f *fakeStatusIQ) handleMaintenance(w http.ResponseWriter, r *http.Request, spID string, rest []string, body map[string]any) {
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodPost:
			if !requireKeys(w, body, "maintenance_title", "maintenance_freq_id", "maintenance_freq_info") {
				return
			}
			id := f.id()
			m := map[string]any{"maintenance_id": id, "statuspage_id": spID, "maintenance_status": "V", "is_site24x7_maintenance": false, "timezone": "GMT"}
			f.applyMaintenance(m, body, spID)
			f.maintenances[id] = m
			ok(w, m)
		case http.MethodGet:
			list := []map[string]any{}
			for _, m := range f.maintenances {
				if m["statuspage_id"] == spID {
					list = append(list, m)
				}
			}
			ok(w, list)
		}
		return
	}
	m, found := f.maintenances[rest[0]]
	if !found || m["statuspage_id"] != spID {
		notFound(w, "Maintenance")
		return
	}
	switch r.Method {
	case http.MethodGet:
		ok(w, m)
	case http.MethodPut:
		if !requireKeys(w, body, "maintenance_title", "maintenance_freq_id") {
			return
		}
		f.applyMaintenance(m, body, spID)
		ok(w, m)
	case http.MethodDelete:
		delete(f.maintenances, rest[0])
		ok(w, m)
	}
}
