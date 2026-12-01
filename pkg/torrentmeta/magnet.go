package torrentmeta

import (
	"encoding/base32"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"strings"
)

// Magnet is a parsed magnet link.
type Magnet struct {
	// InfoHashV1 is 40 lowercase hex ("" when the link only has a v2 hash).
	InfoHashV1 string
	// InfoHashV2 is 64 lowercase hex ("" when the link only has a v1 hash).
	InfoHashV2 string
	// Name is the display name (dn).
	Name     string
	Trackers []string
	WebSeeds []string
	Peers    []string
}

// ID returns the qBittorrent id of the torrent the link points to.
func (m *Magnet) ID() string { return ID(m.InfoHashV1, m.InfoHashV2) }

// IsMagnet tells whether s looks like a magnet link.
func IsMagnet(s string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "magnet:?")
}

// ParseMagnet parses a magnet link: xt=urn:btih:<40 hex or 32 base32> and/or
// xt=urn:btmh:1220<64 hex>, dn, tr (several), ws, x.pe. At least one valid hash is required.
func ParseMagnet(uri string) (*Magnet, error) {
	s := strings.TrimSpace(uri)
	if !IsMagnet(s) {
		return nil, fmt.Errorf("torrentmeta: not a magnet link")
	}
	q, err := url.ParseQuery(s[len("magnet:?"):])
	if err != nil {
		return nil, fmt.Errorf("torrentmeta: invalid magnet link: %w", err)
	}
	m := &Magnet{}
	for key, values := range q {
		lk := strings.ToLower(key)
		// xt.1, xt.2 ... are accepted as xt
		if strings.HasPrefix(lk, "xt.") {
			lk = "xt"
		}
		switch lk {
		case "xt":
			for _, v := range values {
				if err := m.addTopic(v); err != nil {
					return nil, err
				}
			}
		case "dn":
			if len(values) > 0 {
				m.Name = values[0]
			}
		case "tr":
			m.Trackers = append(m.Trackers, nonEmpty(values)...)
		case "ws":
			m.WebSeeds = append(m.WebSeeds, nonEmpty(values)...)
		case "x.pe":
			m.Peers = append(m.Peers, nonEmpty(values)...)
		}
	}
	if m.InfoHashV1 == "" && m.InfoHashV2 == "" {
		return nil, fmt.Errorf("torrentmeta: magnet link without a valid info hash")
	}
	return m, nil
}

func (m *Magnet) addTopic(v string) error {
	lv := strings.ToLower(v)
	switch {
	case strings.HasPrefix(lv, "urn:btih:"):
		h := v[len("urn:btih:"):]
		switch len(h) {
		case 40:
			if _, err := hex.DecodeString(h); err != nil {
				return fmt.Errorf("torrentmeta: invalid btih hash")
			}
			m.InfoHashV1 = strings.ToLower(h)
		case 32:
			raw, err := base32.StdEncoding.DecodeString(strings.ToUpper(h))
			if err != nil || len(raw) != 20 {
				return fmt.Errorf("torrentmeta: invalid base32 btih hash")
			}
			m.InfoHashV1 = hex.EncodeToString(raw)
		default:
			return fmt.Errorf("torrentmeta: invalid btih hash length %d", len(h))
		}
	case strings.HasPrefix(lv, "urn:btmh:"):
		h := lv[len("urn:btmh:"):]
		// multihash: 0x12 (sha2-256), 0x20 (32 bytes), then the digest
		if len(h) != 68 || !strings.HasPrefix(h, "1220") {
			return fmt.Errorf("torrentmeta: invalid btmh hash")
		}
		if _, err := hex.DecodeString(h[4:]); err != nil {
			return fmt.Errorf("torrentmeta: invalid btmh hash")
		}
		m.InfoHashV2 = h[4:]
	}
	// other topics (urn:sha1, ...) are ignored
	return nil
}

func nonEmpty(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// TrackerHost returns the host of a tracker announce URL, lowercased, without scheme, port,
// path nor passkey ("" when there is none).
func TrackerHost(announceURL string) string {
	u, err := url.Parse(strings.TrimSpace(announceURL))
	if err != nil || u.Host == "" {
		return ""
	}
	host := u.Hostname()
	if host == "" {
		if h, _, err := net.SplitHostPort(u.Host); err == nil {
			host = h
		}
	}
	return strings.ToLower(host)
}
