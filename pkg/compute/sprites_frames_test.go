package compute

import (
	"errors"
	"testing"

	"goonhub/pkg/ffmpeg"
)

func TestKeptSpriteFrames(t *testing.T) {
	fail := errors.New("no frame")
	cases := []struct {
		name    string
		errs    []error
		want    int
		wantErr bool
	}{
		{"all extracted", []error{nil, nil, nil}, 3, false},
		{"failures at the end are dropped", []error{nil, nil, fail, fail}, 2, false},
		{"one failure at the end", []error{nil, nil, nil, fail}, 3, false},
		{"a failure before a good frame fails", []error{nil, fail, nil, fail}, 0, true},
		{"a first frame failure fails", []error{fail, nil}, 0, true},
		{"no frame at all fails", []error{fail, fail}, 0, true},
		{"no frame to extract", []error{}, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := keptSpriteFrames(tc.errs)
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("got %d, %v; want %d, error %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}

func TestSpriteDuration(t *testing.T) {
	cases := []struct {
		m    ffmpeg.VideoMetadata
		want int
	}{
		{ffmpeg.VideoMetadata{Duration: 80.99, VideoDuration: 77.97}, 77},
		{ffmpeg.VideoMetadata{Duration: 80.99}, 80},
		{ffmpeg.VideoMetadata{Duration: 60.5, VideoDuration: 61.2}, 60},
	}
	for _, tc := range cases {
		if got := spriteDuration(&tc.m); got != tc.want {
			t.Fatalf("spriteDuration(%+v) = %d, want %d", tc.m, got, tc.want)
		}
	}
}
