package core

import (
	_ "embed"
	"runtime"
	"runtime/debug"
	"strings"
)

//go:embed VERSION
var versionFile string

// Version is the release version. internal/core/VERSION is the single source
// of truth: the binary embeds it and tools/Build.ps1 reads the same file.
var Version = strings.TrimSpace(versionFile)

// Build describes how this binary was produced.
type Build struct {
	Version   string `json:"version"`
	Commit    string `json:"commit,omitempty"`
	BuildTime string `json:"buildTime,omitempty"` // commit time (RFC 3339): identical for every rebuild of a commit
	Modified  bool   `json:"modified"`            // built from a tree with uncommitted changes
	Go        string `json:"go"`
	Platform  string `json:"platform"`
	Deps      []Dep  `json:"dependencies"`
}

// Dep is one linked module.
type Dep struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	Sum     string `json:"sum,omitempty"`
}

// BuildInfo reads the version control data the Go toolchain embeds. Commit
// and time are empty when the binary was built outside a git checkout.
func BuildInfo() Build {
	b := Build{Version: Version, Go: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH}
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return b
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			b.Commit = s.Value
		case "vcs.time":
			b.BuildTime = s.Value
		case "vcs.modified":
			b.Modified = s.Value == "true"
		}
	}
	for _, d := range bi.Deps {
		b.Deps = append(b.Deps, Dep{Path: d.Path, Version: d.Version, Sum: d.Sum})
	}
	return b
}

// ShortCommit returns the first 12 characters of the commit, or "unknown".
func (b Build) ShortCommit() string {
	if len(b.Commit) < 12 {
		return "unknown"
	}
	return b.Commit[:12]
}
