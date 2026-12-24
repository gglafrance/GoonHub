package request

type ExtractThumbnailRequest struct {
	// A pointer: 0, the first frame, is a valid timecode
	Timecode *float64 `json:"timecode" binding:"required,min=0"`
}
