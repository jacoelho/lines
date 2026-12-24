package main

import (
	"fmt"
	"runtime/debug"
	"slices"
	"strings"
)

var captureEngines = []string{"lines", "tala", "tala_orthogonal"}

// selectNames validates the complete request before any layouts or artifact
// writes. It preserves explicit order; the caller still visits fixtures in
// their defined order so selecting a subset cannot reorder their output.
func selectNames(raw, kind string, allowed []string, emptyMeansAll bool) ([]string, error) {
	if raw == "" && emptyMeansAll {
		return slices.Clone(allowed), nil
	}
	var selected []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			return nil, fmt.Errorf("empty %s name in selection %q", kind, raw)
		}
		if !slices.Contains(allowed, name) {
			return nil, fmt.Errorf("unknown %s %q (available: %s)", kind, name, strings.Join(allowed, ","))
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate %s %q", kind, name)
		}
		seen[name] = true
		selected = append(selected, name)
	}
	return selected, nil
}

type provenance struct {
	linesRevision    string
	revisionSource   string
	buildVCSRevision string
	buildVCSModified *bool
}

func currentProvenance(override string) provenance {
	info, _ := debug.ReadBuildInfo()
	return resolveProvenance(override, info)
}

// resolveProvenance never substitutes the frozen study revision for a build
// without VCS information. An explicit override records its origin separately
// from the build's VCS revision and dirty status.
func resolveProvenance(override string, info *debug.BuildInfo) provenance {
	p := provenance{linesRevision: "unknown", revisionSource: "unknown"}
	if info != nil {
		for _, setting := range info.Settings {
			switch setting.Key {
			case "vcs.revision":
				p.buildVCSRevision = setting.Value
			case "vcs.modified":
				if setting.Value == "true" || setting.Value == "false" {
					modified := setting.Value == "true"
					p.buildVCSModified = &modified
				}
			}
		}
	}
	if override != "" {
		p.linesRevision, p.revisionSource = override, "flag"
	} else if p.buildVCSRevision != "" {
		p.linesRevision, p.revisionSource = p.buildVCSRevision, "build_vcs"
	}
	return p
}
