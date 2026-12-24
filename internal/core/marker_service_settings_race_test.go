package core

import (
	"sync"
	"testing"

	"goonhub/internal/data"
)

// An administrator saves the quality settings while the workers make thumbnails and previews:
// run with -race.
func TestMarkerServiceSettings_ConcurrentUse(t *testing.T) {
	svc, markers, scenes := newTestMarkerService(t)
	svc.markerThumbnailDir = t.TempDir()
	markers.EXPECT().GetBySceneWithoutAnimatedThumbnail(uint(2)).Return([]data.UserSceneMarker{{ID: 5, SceneID: 2}}, nil).AnyTimes()
	scenes.EXPECT().GetByID(uint(2)).Return(&data.Scene{ID: 2}, nil).AnyTimes()

	configs := []ProcessingQualityConfig{
		{ScenePreviewEnabled: true, ScenePreviewSegments: 4, ScenePreviewSegmentDuration: 1, MarkerThumbnailType: "static", MarkerAnimatedDuration: 4, MarkerPreviewCRF: 24, ScenePreviewCRF: 24},
		{ScenePreviewEnabled: true, ScenePreviewSegments: 8, ScenePreviewSegmentDuration: 2, MarkerThumbnailType: "animated", MarkerAnimatedDuration: 8, MarkerPreviewCRF: 28, ScenePreviewCRF: 28},
	}
	svc.ApplyQualityConfig(configs[0])

	var wg sync.WaitGroup
	run := func(step func(i int)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				step(i)
			}
		}()
	}
	run(func(i int) { svc.ApplyQualityConfig(configs[i%2]) })
	run(func(int) { svc.makeThumbnail(&data.UserSceneMarker{ID: 5, SceneID: 2}, &data.Scene{ID: 2}) })
	run(func(int) { _, _ = svc.GetMarkerThumbnailType(), svc.GetScenePreviewEnabled() })
	run(func(int) {
		plan, err := svc.PrepareAnimatedThumbnails(2, "")
		if err != nil || plan == nil || plan.Params.Preview == nil || len(plan.Params.Markers) != 1 {
			t.Errorf("plan: %+v %v", plan, err)
			return
		}
		// All the settings of a plan come from the same configuration
		p := plan.Params
		if p.MarkerCRF != p.Preview.CRF || p.Markers[0].DurationSec != p.Preview.Segments || float64(p.Preview.Segments) != 4*p.Preview.SegmentDuration {
			t.Errorf("mixed settings: %+v %+v", p, p.Preview)
		}
	})
	wg.Wait()
}
