package streaming

import "goonhub/internal/playability"

// The playability rule (what browsers play, what a conversion can copy) lives in the
// playability package; these aliases keep the streaming API readable.

// PlaybackMode tells how a scene reaches the browser.
type PlaybackMode = playability.Mode

// PlaybackPlan is the conversion decision for one file.
type PlaybackPlan = playability.Plan

const (
	PlaybackDirect    = playability.ModeDirect
	PlaybackRemux     = playability.ModeRemux
	PlaybackTranscode = playability.ModeTranscode
)

// PlaybackInfo is what the scene API exposes to the player.
type PlaybackInfo struct {
	Mode   PlaybackMode `json:"mode"`
	Reason string       `json:"reason,omitempty"`
	// Whether the server converts files on the fly (admin setting). When false, scenes
	// that are not "direct" can't be played in the browser.
	TranscodeEnabled bool `json:"transcode_enabled"`
	// Mode for a browser that decodes HEVC ("" when the same as Mode): such a browser plays
	// an HEVC MP4 directly and gets other HEVC files remuxed instead of re-encoded. The
	// player asks for that plan with ?hevc=1.
	HEVCMode PlaybackMode `json:"hevc_mode,omitempty"`
}

// PlaybackCaps are the optional browser decoders (see playability.Capabilities).
type PlaybackCaps = playability.Capabilities

// NewPlaybackInfo describes the playback of a file for the player.
func NewPlaybackInfo(storedPath, videoCodec, audioCodec string, transcodeEnabled bool) PlaybackInfo {
	plan := DecidePlayback(storedPath, videoCodec, audioCodec)
	info := PlaybackInfo{Mode: plan.Mode, Reason: plan.Reason, TranscodeEnabled: transcodeEnabled}
	if hevc := DecidePlaybackFor(storedPath, videoCodec, audioCodec, PlaybackCaps{HEVC: true}); hevc.Mode != plan.Mode {
		info.HEVCMode = hevc.Mode
	}
	return info
}

// DecidePlaybackFor is DecidePlayback for a browser with extra decoders.
func DecidePlaybackFor(storedPath, videoCodec, audioCodec string, caps PlaybackCaps) PlaybackPlan {
	return playability.DecideFor(storedPath, videoCodec, audioCodec, caps)
}

// DecidePlayback decides from the container and the stored codecs how the browser gets
// the file (see playability.Decide).
func DecidePlayback(storedPath, videoCodec, audioCodec string) PlaybackPlan {
	return playability.Decide(storedPath, videoCodec, audioCodec)
}

// FullTranscodePlan re-encodes both streams (see playability.FullTranscode).
func FullTranscodePlan() PlaybackPlan {
	return playability.FullTranscode()
}
