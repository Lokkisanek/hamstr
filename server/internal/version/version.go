// Package version holds build information injected at link time.
package version

// These values are overridden at build time with -ldflags, for example:
//
//	go build -ldflags "-X github.com/Lokkisanek/hamstr/server/internal/version.Version=v0.1.0"
var (
	Version = "dev"
	Commit  = "unknown"
)
