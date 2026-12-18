package handler

import "testing"

func TestValidateForceTarget(t *testing.T) {
	tests := []struct {
		phase, target string
		ok            bool
	}{
		{"sprites", "", true},
		{"animated_thumbnails", "both", true},
		{"animated_thumbnails", "full", false},
		{"integrity", "quick", true},
		{"integrity", "full", true},
		{"integrity", "deep", false},
		{"integrity", "markers", false},
		{"metadata", "full", false},
	}
	for _, tt := range tests {
		if err := validateForceTarget(tt.phase, tt.target); (err == nil) != tt.ok {
			t.Errorf("validateForceTarget(%q, %q) = %v, want ok=%v", tt.phase, tt.target, err, tt.ok)
		}
	}
}
