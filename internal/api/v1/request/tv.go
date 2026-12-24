package request

import (
	"goonhub/internal/core"
	"goonhub/internal/data"
)

// TV channel requests (docs/TV_CHANNELS.md).

// TVChannelRequest creates, changes or previews a channel: the fields given replace the stored
// ones. Seed comes from a preview, to save the schedule it showed.
type TVChannelRequest struct {
	Name        *string                `json:"name"`
	Number      *int                   `json:"number"`
	Description *string                `json:"description"`
	Icon        *string                `json:"icon"`
	Color       *string                `json:"color"`
	Enabled     *bool                  `json:"enabled"`
	Chat        *bool                  `json:"chat_enabled"`
	Reactions   *bool                  `json:"reactions_enabled"`
	Audience    *string                `json:"audience"`
	Roles       *[]string              `json:"roles"`
	Rules       *data.TVRules          `json:"rules"`
	Slots       *[]data.TVSlot         `json:"slots"`
	Options     *data.TVChannelOptions `json:"options"`
	Seed        *int64                 `json:"seed"`
}

// Input is the request for the service.
func (r TVChannelRequest) Input() core.TVChannelInput {
	return core.TVChannelInput{
		Name: r.Name, Number: r.Number, Description: r.Description, Icon: r.Icon, Color: r.Color, Enabled: r.Enabled,
		ChatEnabled: r.Chat, ReactionsEnabled: r.Reactions,
		Audience: r.Audience, Roles: r.Roles, Rules: r.Rules, Slots: r.Slots, Options: r.Options, Seed: r.Seed,
	}
}

// TVTemplateRequest is POST .../channels/from-template.
type TVTemplateRequest struct {
	Template string `json:"template"`
}

// TVOrderRequest is PUT .../channels/order: every channel in its new order; renumber also
// numbers them one after the other.
type TVOrderRequest struct {
	IDs      []uint `json:"ids"`
	Renumber bool   `json:"renumber"`
}

// TVRegenerateRequest is POST .../channels/:id/regenerate: the seed of a preview (optional).
type TVRegenerateRequest struct {
	Seed *int64 `json:"seed"`
}

// TVTabRequest names the tab watching (POST /tv/channels/:id/heartbeat, POST /tv/leave).
type TVTabRequest struct {
	TabID string `json:"tab_id"`
}

// TVChatRequest is POST /tv/channels/:id/chat.
type TVChatRequest struct {
	Text string `json:"text"`
}

// TVReactionRequest names a reaction: an emoji, or :name: of an emote of the server.
type TVReactionRequest struct {
	Emoji string `json:"emoji"`
}

// TVWatchRequest is POST /tv/channels/:id/watch: seconds watched of a scene.
type TVWatchRequest struct {
	SceneID  uint `json:"scene_id"`
	Duration int  `json:"duration"`
}
