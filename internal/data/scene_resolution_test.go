package data

import "testing"

func TestResolutionSide(t *testing.T) {
	cases := []struct {
		name          string
		width, height int
		want          int
	}{
		{"landscape 1080p", 1920, 1080, 1080},
		{"portrait 1080p", 1080, 1920, 1080},
		{"portrait 4K", 2160, 3840, 2160},
		{"square", 1080, 1080, 1080},
		{"unknown width", 0, 1920, 1920},
		{"unknown frame", 0, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolutionSide(tc.width, tc.height); got != tc.want {
				t.Fatalf("ResolutionSide(%d, %d) = %d, want %d", tc.width, tc.height, got, tc.want)
			}
			s := Scene{Width: tc.width, Height: tc.height}
			if got := s.ResolutionSide(); got != tc.want {
				t.Fatalf("Scene.ResolutionSide() = %d, want %d", got, tc.want)
			}
		})
	}
}
