// Package version exposes build metadata that is injected at release time.
package version

import (
	"runtime/debug"
	"strings"
)

// Build metadata, overridden with -ldflags at release time.
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
)

// String returns the version plus short commit and date when available.
func String() string {
	v, commit, date := Version, Commit, Date
	if info, ok := debug.ReadBuildInfo(); ok {
		if (v == "dev" || v == "") && info.Main.Version != "" && info.Main.Version != "(devel)" {
			v = info.Main.Version
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				if commit == "" {
					commit = s.Value
				}
			case "vcs.time":
				if date == "" {
					date = s.Value
				}
			}
		}
	}
	if v == "" {
		v = "dev"
	}
	if v[0] >= '0' && v[0] <= '9' {
		v = "v" + v
	}
	if len(commit) > 7 {
		commit = commit[:7]
	}
	if len(date) > 10 {
		date = date[:10]
	}

	var b strings.Builder
	b.WriteString(v)
	switch {
	case commit != "" && date != "":
		b.WriteString(" (" + commit + ", " + date + ")")
	case commit != "":
		b.WriteString(" (" + commit + ")")
	case date != "":
		b.WriteString(" (" + date + ")")
	}
	return b.String()
}
