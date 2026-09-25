package client

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// FlexString decodes both JSON strings and numbers. StatusIQ IDs are documented
// as strings but some endpoints return them as numbers.
type FlexString string

func (f *FlexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		*f = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = FlexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = FlexString(n.String())
	return nil
}

// FlexInt decodes both JSON numbers and numeric strings.
type FlexInt int64

func (f *FlexInt) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		*f = 0
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		if s == "" {
			*f = 0
			return nil
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return err
		}
		*f = FlexInt(n)
		return nil
	}
	var n int64
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = FlexInt(n)
	return nil
}

// Automation IDs (see "Automate Ids" in the API constants).
const (
	AutomateSite24x7 = 1
	AutomateEmail    = 2
)

// Component statuses (see "Component Status" in the API constants).
const (
	ComponentStatusOperational         = 1
	ComponentStatusInformational       = 2
	ComponentStatusDegradedPerformance = 3
	ComponentStatusUnderMaintenance    = 4
	ComponentStatusPartialOutage       = 5
	ComponentStatusMajorOutage         = 6
)
