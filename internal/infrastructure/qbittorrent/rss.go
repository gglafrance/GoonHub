package qbittorrent

import "encoding/json"

// rssRuleAlias has the fields of RSSRule without its methods (avoids recursion).
type rssRuleAlias RSSRule

// rssRuleKnownKeys are the JSON keys mapped to RSSRule fields.
var rssRuleKnownKeys = []string{
	"enabled", "mustContain", "mustNotContain", "useRegex", "episodeFilter", "smartFilter",
	"previouslyMatchedEpisodes", "affectedFeeds", "ignoreDays", "lastMatch", "addPaused",
	"assignedCategory", "savePath", "torrentParams",
}

// MarshalJSON writes the known fields over the unknown ones kept in Extra.
func (r RSSRule) MarshalJSON() ([]byte, error) {
	known, err := json.Marshal(rssRuleAlias(r))
	if err != nil {
		return nil, err
	}
	if len(r.Extra) == 0 {
		return known, nil
	}
	out := make(map[string]any, len(r.Extra)+len(rssRuleKnownKeys))
	for k, v := range r.Extra {
		out[k] = v
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(known, &fields); err != nil {
		return nil, err
	}
	for k, v := range fields {
		out[k] = v
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads the known fields and keeps the other keys in Extra.
func (r *RSSRule) UnmarshalJSON(data []byte) error {
	var a rssRuleAlias
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	var all map[string]any
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	for _, k := range rssRuleKnownKeys {
		delete(all, k)
	}
	a.Extra = nil
	if len(all) > 0 {
		a.Extra = all
	}
	*r = RSSRule(a)
	return nil
}
