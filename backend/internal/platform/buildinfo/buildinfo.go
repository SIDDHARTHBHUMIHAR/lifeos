// Package buildinfo carries the release version stamped in at build time:
//
//	go build -ldflags "-X github.com/siddharth/lifeos/backend/internal/platform/buildinfo.Version=v1.2.3"
package buildinfo

// Version is "dev" for local builds, a release tag (v1.2.3) or a commit SHA from CI.
var Version = "dev"
