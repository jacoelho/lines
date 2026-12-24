package main

import (
	"os"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"
)

func TestSelectNamesRejectsIncompleteRequests(t *testing.T) {
	allowed := []string{"chain_8", "diamond_4"}
	for _, tc := range []struct {
		name, raw, wantError string
	}{
		{"unknown after valid", "chain_8,misspelled", "unknown case"},
		{"unknown before valid", "misspelled,chain_8", "unknown case"},
		{"duplicate", "chain_8,chain_8", "duplicate case"},
		{"duplicate with whitespace", "chain_8, chain_8 ", "duplicate case"},
		{"empty first", ",chain_8", "empty case"},
		{"empty last", "chain_8,", "empty case"},
		{"whitespace only", " ", "empty case"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := selectNames(tc.raw, "case", allowed, true)
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("selectNames(%q) error = %v, want %s", tc.raw, err, tc.wantError)
			}
			if got != nil {
				t.Fatalf("invalid request returned a partial selection: %v", got)
			}
		})
	}
	for _, raw := range []string{"", "lines,lines", "lines,missing", "lines,"} {
		if got, err := selectNames(raw, "engine", captureEngines, false); err == nil || got != nil {
			t.Errorf("invalid engine selection %q = %v, %v", raw, got, err)
		}
	}
}

func TestSelectNamesPreservesExplicitOrderAndDefaults(t *testing.T) {
	allowed := []string{"chain_8", "diamond_4"}
	got, err := selectNames(" diamond_4 , chain_8 ", "case", allowed, true)
	if err != nil || !reflect.DeepEqual(got, []string{"diamond_4", "chain_8"}) {
		t.Fatalf("explicit selection = %v, %v", got, err)
	}
	got, err = selectNames("", "case", allowed, true)
	if err != nil || !reflect.DeepEqual(got, allowed) {
		t.Fatalf("default selection = %v, %v", got, err)
	}
	got[0] = "changed"
	if allowed[0] != "chain_8" {
		t.Fatal("default selection aliases the fixture registry")
	}
}

func TestResolveProvenance(t *testing.T) {
	const built = "0123456789abcdef0123456789abcdef01234567"
	for _, tc := range []struct {
		name, override string
		info           *debug.BuildInfo
		revision       string
		source         string
		buildRevision  string
		modified       *bool
	}{
		{name: "unavailable", revision: "unknown", source: "unknown"},
		{name: "unstamped", info: &debug.BuildInfo{}, revision: "unknown", source: "unknown"},
		{name: "clean build", info: buildInfo(built, "false"), revision: built, source: "build_vcs", buildRevision: built, modified: new(false)},
		{name: "dirty build", info: buildInfo(built, "true"), revision: built, source: "build_vcs", buildRevision: built, modified: new(true)},
		{name: "override with build evidence", override: "declared-revision", info: buildInfo(built, "true"), revision: "declared-revision", source: "flag", buildRevision: built, modified: new(true)},
		{name: "override without build evidence", override: "declared-revision", revision: "declared-revision", source: "flag"},
		{name: "explicit unknown", override: "unknown", info: buildInfo(built, "false"), revision: "unknown", source: "flag", buildRevision: built, modified: new(false)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveProvenance(tc.override, tc.info)
			if got.linesRevision != tc.revision || got.revisionSource != tc.source || got.buildVCSRevision != tc.buildRevision || !reflect.DeepEqual(got.buildVCSModified, tc.modified) {
				t.Fatalf("provenance = %#v; want revision=%q source=%q build=%q modified=%v", got, tc.revision, tc.source, tc.buildRevision, tc.modified)
			}
			c := newCapture(basic("provenance", "down", 1), "lines", got)
			if c.Metadata.LinesRevision != tc.revision || c.Metadata.RevisionSource != tc.source || c.Metadata.BuildRevision != tc.buildRevision || !reflect.DeepEqual(c.Metadata.BuildModified, tc.modified) {
				t.Fatal("capture metadata did not preserve provenance")
			}
			linesSources := 0
			for _, source := range c.Metadata.Sources {
				if strings.HasPrefix(source, "https://github.com/jacoelho/lines/blob/") {
					linesSources++
					if !strings.Contains(source, "/blob/"+tc.revision+"/") {
						t.Fatalf("source %q does not identify revision %q", source, tc.revision)
					}
				}
			}
			if tc.revision == "unknown" && linesSources != 0 || tc.revision != "unknown" && linesSources != 2 {
				t.Fatalf("revision %q has %d versioned Lines source links", tc.revision, linesSources)
			}
		})
	}
}

func TestCapturesNameTheD2VersionOfTheModule(t *testing.T) {
	mod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mod), "github.com/d2lang/d2 "+d2Module+"\n") {
		t.Errorf("go.mod does not require D2 %s", d2Module)
	}
	if !strings.HasSuffix(d2Module, "-"+d2Revision[:12]) {
		t.Errorf("D2 version %s is not revision %s", d2Module, d2Revision)
	}
}

func buildInfo(revision, modified string) *debug.BuildInfo {
	return &debug.BuildInfo{Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: revision}, {Key: "vcs.modified", Value: modified}}}
}
