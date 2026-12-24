package core

import (
	"runtime/debug"
	"sync"
)

// Version is the GoonHub version, set at build time with
// -ldflags "-X goonhub/internal/core.Version=<version>". Empty: the VCS revision of the
// build, else "dev".
var Version = ""

var appVersion = sync.OnceValue(func() string {
	if Version != "" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return s.Value[:7]
			}
		}
	}
	return "dev"
})

// AppVersion returns the running GoonHub version (audit "system.started", webhooks).
func AppVersion() string {
	return appVersion()
}
