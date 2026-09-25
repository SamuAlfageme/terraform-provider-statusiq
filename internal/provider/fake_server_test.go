package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeStatusIQ is a minimal in-memory implementation of the StatusIQ API used
// by the unit tests. It mimics the documented request/response shapes.
type fakeStatusIQ struct {
	t      *testing.T
	mu     sync.Mutex
	nextID int
	pages  map[string]map[string]any
	comps  map[string]map[string]any // component_id -> component
	groups map[string]map[string]any // componentgroup_id -> group
	// allowPageDelete toggles support for the undocumented DELETE /statuspages/{id}.
	allowPageDelete bool
	// lastDeleteComponents records the delete_components query parameter of the last group deletion.
	lastDeleteComponents string
}

func newFakeStatusIQ(t *testing.T) (*fakeStatusIQ, *httptest.Server) {
	f := &fakeStatusIQ{
		t: t, nextID: 1000,
		pages: map[string]map[string]any{}, comps: map[string]map[string]any{}, groups: map[string]map[string]any{},
		allowPageDelete: true,
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeStatusIQ) id() string {
	f.nextID++
	return fmt.Sprintf("12341234%d", f.nextID)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func ok(w http.ResponseWriter, data any) {
	writeJSON(w, http.StatusOK, map[string]any{"code": 0, "message": "success", "data": data})
}

func notFound(w http.ResponseWriter, what string) {
	writeJSON(w, http.StatusNotFound, map[string]any{"code": 1002, "message": what + " does not exist."})
}

func copyMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (f *fakeStatusIQ) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if r.URL.Path == "/oauth/v2/token" {
		writeJSON(w, http.StatusOK, map[string]any{"access_token": "test-token", "expires_in": 3600})
		return
	}
	if r.Header.Get("Authorization") != "Zoho-oauthtoken test-token" {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"code": 401, "message": "Invalid OAuth token"})
		return
	}

	var body map[string]any
	if r.Body != nil && (r.Method == http.MethodPost || r.Method == http.MethodPut) {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}

	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/sp/api"), "/"), "/")
	if len(parts) == 0 || parts[0] != "statuspages" {
		notFound(w, "URL")
		return
	}

	switch {
	case len(parts) == 1:
		f.handlePages(w, r, body)
	case len(parts) == 2:
		f.handlePage(w, r, parts[1], body)
	case len(parts) >= 3 && parts[2] == "components":
		if _, ok := f.pages[parts[1]]; !ok {
			notFound(w, "Status page")
			return
		}
		f.handleComponents(w, r, parts[1], parts[3:], body)
	case len(parts) >= 3 && parts[2] == "component_groups":
		if _, ok := f.pages[parts[1]]; !ok {
			notFound(w, "Status page")
			return
		}
		f.handleGroups(w, r, parts[1], parts[3:], body)
	default:
		notFound(w, "URL")
	}
}

func (f *fakeStatusIQ) handlePages(w http.ResponseWriter, r *http.Request, body map[string]any) {
	switch r.Method {
	case http.MethodGet:
		list := []map[string]any{}
		for _, p := range f.pages {
			list = append(list, p)
		}
		ok(w, list)
	case http.MethodPost:
		id := f.id()
		p := map[string]any{
			"statuspage_id":              id,
			"statuspage_desc":            "",
			"company_name":               "Default Company",
			"website_url":                "",
			"notification_from_email_id": "",
			"support_email_id":           "",
			"enc_statuspage_id":          "enc-" + id,
			"sp_permalink":               "/sp/pv/enc-" + id,
			"sp_rss_permalink":           "/sp/pv/rss/enc-" + id,
			"footer":                     map[string]any{"content": "", "style": map[string]any{"background-color": "#FFFFFF", "color": "#000000", "text-align": "left"}},
		}
		f.applyPage(p, body)
		f.pages[id] = p
		ok(w, p)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"code": 405, "message": "Method not allowed"})
	}
}

func (f *fakeStatusIQ) applyPage(p, body map[string]any) {
	for _, k := range []string{"statuspage_display_name", "statuspage_desc", "company_name", "website_url", "notification_from_email_id", "support_email_id"} {
		if v, ok := body[k]; ok {
			p[k] = v
		}
	}
	if footer, ok := body["footer"].(map[string]any); ok {
		cur := p["footer"].(map[string]any)
		cur["content"] = footer["content"]
		style := cur["style"].(map[string]any)
		if s, ok := footer["style"].(map[string]any); ok {
			for k, v := range s {
				style[k] = v
			}
		}
	}
}

func (f *fakeStatusIQ) handlePage(w http.ResponseWriter, r *http.Request, id string, body map[string]any) {
	p, found := f.pages[id]
	if !found {
		notFound(w, "Status page")
		return
	}
	switch r.Method {
	case http.MethodGet:
		ok(w, p)
	case http.MethodPut:
		f.applyPage(p, body)
		ok(w, p)
	case http.MethodDelete:
		if !f.allowPageDelete {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"code": 405, "message": "Method not allowed"})
			return
		}
		delete(f.pages, id)
		ok(w, nil)
	}
}

func (f *fakeStatusIQ) groupMembers(gid string) []string {
	members := []string{}
	for cid, c := range f.comps {
		if c["componentgroup_id"] == gid {
			members = append(members, cid)
		}
	}
	return members
}

func (f *fakeStatusIQ) applyComponent(c, body map[string]any) {
	for _, k := range []string{"display_name", "desc", "componentgroup_id"} {
		if v, ok := body[k]; ok {
			c[k] = v
		}
	}
	if autos, ok := body["status_update_automation_info"].([]any); ok {
		out := []map[string]any{}
		for _, a := range autos {
			am := a.(map[string]any)
			if am["add_automation"] == true {
				entry := map[string]any{"automate_id": am["automate_id"]}
				if am["automate_id"] == float64(2) {
					entry["automate_emailid"] = "component+" + c["component_id"].(string) + "@site24xsignals.com"
				}
				out = append(out, entry)
			}
		}
		c["status_update_automation_info"] = out
	}
}

func (f *fakeStatusIQ) handleComponents(w http.ResponseWriter, r *http.Request, spID string, rest []string, body map[string]any) {
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodPost:
			id := f.id()
			c := map[string]any{
				"component_id": id, "statuspage_id": spID, "componentgroup_id": "", "desc": "",
				"co_permalink": "/sp/pv/enc-" + spID + "#/components/enc-" + id, "enc_component_id": "enc-" + id,
				"component_status": 1,
			}
			f.applyComponent(c, body)
			f.comps[id] = c
			ok(w, c)
		case http.MethodGet:
			list := []map[string]any{}
			for _, c := range f.comps {
				if c["statuspage_id"] == spID {
					list = append(list, c)
				}
			}
			ok(w, list)
		}
		return
	}

	c, found := f.comps[rest[0]]
	if !found || c["statuspage_id"] != spID {
		notFound(w, "Component")
		return
	}
	switch r.Method {
	case http.MethodGet:
		// GET responses carry add_automation flags rather than the email address, as documented.
		out := copyMap(c)
		autos := []map[string]any{}
		for _, a := range c["status_update_automation_info"].([]map[string]any) {
			autos = append(autos, map[string]any{"automate_id": a["automate_id"], "add_automation": true})
		}
		out["status_update_automation_info"] = autos
		ok(w, out)
	case http.MethodPut:
		f.applyComponent(c, body)
		ok(w, c)
	case http.MethodDelete:
		delete(f.comps, rest[0])
		ok(w, c)
	}
}

func (f *fakeStatusIQ) handleGroups(w http.ResponseWriter, r *http.Request, spID string, rest []string, body map[string]any) {
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodPost:
			id := f.id()
			// Like the real API, creation only honours the display name.
			g := map[string]any{
				"componentgroup_id": id, "statuspage_id": spID,
				"componentgroup_display_name": body["componentgroup_display_name"],
				"componentgroup_desc":         "", "enc_componentgroup_id": "enc-" + id,
			}
			f.groups[id] = g
			ok(w, g)
		case http.MethodGet:
			list := []map[string]any{}
			for _, g := range f.groups {
				if g["statuspage_id"] == spID {
					list = append(list, g)
				}
			}
			ok(w, list)
		}
		return
	}

	g, found := f.groups[rest[0]]
	if !found || g["statuspage_id"] != spID {
		notFound(w, "Component group")
		return
	}
	switch r.Method {
	case http.MethodGet:
		out := copyMap(g)
		out["componentgroup_components"] = f.groupMembers(rest[0])
		ok(w, out)
	case http.MethodPut:
		for _, k := range []string{"componentgroup_display_name", "componentgroup_desc"} {
			if v, ok := body[k]; ok {
				g[k] = v
			}
		}
		ok(w, g)
	case http.MethodDelete:
		f.lastDeleteComponents = r.URL.Query().Get("delete_components")
		for cid, c := range f.comps {
			if c["componentgroup_id"] == rest[0] {
				if r.URL.Query().Get("delete_components") == "true" {
					delete(f.comps, cid)
				} else {
					c["componentgroup_id"] = ""
				}
			}
		}
		delete(f.groups, rest[0])
		ok(w, g)
	}
}
