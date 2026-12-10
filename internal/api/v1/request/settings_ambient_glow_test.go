package request

import (
	"encoding/json"
	"strings"
	"testing"
)

// ambient_glow is optional in PUT: a client that does not send it keeps the current value (nil).
func TestUpdateAllSettingsRequest_AmbientGlowOptional(t *testing.T) {
	on, off := true, false
	tests := []struct {
		body string
		want *bool
	}{
		{`{}`, nil},
		{`{"ambient_glow": true}`, &on},
		{`{"ambient_glow": false}`, &off},
	}
	for _, tt := range tests {
		t.Run(tt.body, func(t *testing.T) {
			var req UpdateAllSettingsRequest
			if err := json.Unmarshal([]byte(tt.body), &req); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if (req.AmbientGlow == nil) != (tt.want == nil) || (tt.want != nil && *req.AmbientGlow != *tt.want) {
				t.Fatalf("got %v, want %v", req.AmbientGlow, tt.want)
			}
		})
	}
}

func TestDecodePatchSettingsRequest_AmbientGlow(t *testing.T) {
	req, err := DecodePatchSettingsRequest(strings.NewReader(`{"ambient_glow": false}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if req.AmbientGlow == nil || *req.AmbientGlow || req.ScrubberWheel != nil {
		t.Fatalf("unexpected request: %+v", req)
	}

	tests := []struct {
		body string
		want string
	}{
		{`{"ambient_glow": null}`, `"ambient_glow" cannot be null`},
		{`{"ambient_glow": "off"}`, `invalid value for "ambient_glow": expected bool`},
	}
	for _, tt := range tests {
		t.Run(tt.body, func(t *testing.T) {
			_, err := DecodePatchSettingsRequest(strings.NewReader(tt.body))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want an error containing %q", err, tt.want)
			}
		})
	}
}
