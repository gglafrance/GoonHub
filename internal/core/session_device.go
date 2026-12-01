package core

import "strings"

// Device types of a session (SessionDevice.Type).
const (
	DeviceDesktop = "desktop"
	DeviceMobile  = "mobile"
	DeviceTablet  = "tablet"
	DeviceUnknown = "unknown"
)

// SessionDevice is what a user agent says about the client of a session, for display: a
// best-effort reading of the common browsers and systems, without a user agent database.
type SessionDevice struct {
	Browser string `json:"browser"`
	OS      string `json:"os"`
	Type    string `json:"device_type"`
	// Label is the friendly name: "Firefox on Windows", "Safari on iPhone"...
	Label string `json:"device"`
}

// uaRule maps a user agent token to a name. The first matching rule wins, so the more
// specific tokens come first (Edge and Opera also say Chrome, Chrome also says Safari).
type uaRule struct {
	token string
	name  string
}

var browserRules = []uaRule{
	{"edg/", "Edge"},
	{"edga/", "Edge"},
	{"edgios/", "Edge"},
	{"opr/", "Opera"},
	{"opera", "Opera"},
	{"samsungbrowser/", "Samsung Internet"},
	{"yabrowser/", "Yandex Browser"},
	{"vivaldi/", "Vivaldi"},
	{"brave", "Brave"},
	{"firefox/", "Firefox"},
	{"fxios/", "Firefox"},
	{"crios/", "Chrome"},
	{"chromium/", "Chromium"},
	{"chrome/", "Chrome"},
	{"safari/", "Safari"},
	{"curl/", "curl"},
	{"wget/", "Wget"},
	{"python-requests/", "Python"},
	{"go-http-client/", "Go client"},
	{"okhttp/", "OkHttp"},
}

var osRules = []uaRule{
	{"iphone", "iPhone"},
	{"ipad", "iPad"},
	{"ipod", "iPod"},
	{"android", "Android"},
	{"cros ", "ChromeOS"},
	{"windows phone", "Windows Phone"},
	{"windows", "Windows"},
	{"mac os x", "macOS"},
	{"macintosh", "macOS"},
	{"linux", "Linux"},
	{"freebsd", "FreeBSD"},
}

// ParseUserAgent reads the browser, system and kind of device of a user agent.
func ParseUserAgent(ua string) SessionDevice {
	lower := strings.ToLower(strings.TrimSpace(ua))
	d := SessionDevice{Type: DeviceUnknown}
	if lower == "" {
		d.Label = "Unknown device"
		return d
	}
	for _, r := range browserRules {
		if strings.Contains(lower, r.token) {
			d.Browser = r.name
			break
		}
	}
	for _, r := range osRules {
		if strings.Contains(lower, r.token) {
			d.OS = r.name
			break
		}
	}
	switch {
	case d.OS == "iPad" || strings.Contains(lower, "tablet") ||
		(d.OS == "Android" && !strings.Contains(lower, "mobile")):
		d.Type = DeviceTablet
	case d.OS == "iPhone" || d.OS == "iPod" || d.OS == "Windows Phone" || strings.Contains(lower, "mobi"):
		d.Type = DeviceMobile
	case d.OS != "":
		d.Type = DeviceDesktop
	}
	switch {
	case d.Browser != "" && d.OS != "":
		d.Label = d.Browser + " on " + d.OS
	case d.Browser != "":
		d.Label = d.Browser
	case d.OS != "":
		d.Label = d.OS
	default:
		d.Label = "Unknown device"
	}
	return d
}
