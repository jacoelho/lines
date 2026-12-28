package lines_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const module = "github.com/jacoelho/lines"

type listed struct {
	ImportPath string   `json:"ImportPath"`
	Imports    []string `json:"Imports"`
	Deps       []string `json:"Deps"`
}

func packages(t *testing.T) map[string]listed {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "list", "-json=ImportPath,Imports,Deps", "./...").Output()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]listed{}
	for d := jsontext.NewDecoder(bytes.NewReader(out)); ; {
		var p listed
		if err := json.UnmarshalDecode(d, &p); errors.Is(err, io.EOF) {
			return found
		} else if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimPrefix(strings.TrimPrefix(p.ImportPath, module), "/")
		if !strings.HasPrefix(name, "acceptance") {
			found[name] = p
		}
	}
}

func standard(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

func TestPackagesImportOnlyWhatTheArchitectureAllows(t *testing.T) {
	kind := []string{"diagram", "internal/figure", "internal/layout/graph", "internal/validate"}
	image := []string{"diagram", "internal/outline", "internal/typeface", "golang.org/x/image/"}
	allowed := map[string][]string{
		"":                  {},
		"diagram":           {},
		"diagram/flowchart": kind, "diagram/class": kind, "diagram/state": kind, "diagram/entity": kind,
		"diagram/requirement": kind, "diagram/usecase": kind,
		"diagram/architecture": append([]string{"internal/limit", "internal/tracks"}, kind...),
		"diagram/swimlane":     append([]string{"diagram/flowchart", "internal/lettering", "internal/limit", "internal/tracks"}, kind...),
		"diagram/block":        append([]string{"diagram/flowchart", "internal/lettering", "internal/limit", "internal/tracks"}, kind...),
		"diagram/c4":           append([]string{"internal/lettering", "internal/limit", "internal/tracks"}, kind...),
		"diagram/pie":          {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/xychart":      {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/sankey":       {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/timeline":     {"diagram", "internal/columns", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/journey":      {"diagram", "internal/columns", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/kanban":       {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/packet":       {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/treeview":     {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/eventmodel":   {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/gantt":        {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/quadrant":     {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/radar":        {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/treemap":      {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/venn":         {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/mindmap":      {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/ishikawa":     {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/cynefin":      {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/gitgraph":     {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/wardley":      {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/railroad":     {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"diagram/sequence":     {"diagram", "internal/lettering", "internal/limit", "internal/validate"},
		"mermaid": {
			"diagram", "diagram/flowchart", "diagram/sequence", "diagram/class", "diagram/state", "diagram/entity", "diagram/pie", "diagram/xychart",
			"diagram/sankey", "diagram/timeline", "diagram/journey", "diagram/kanban", "diagram/packet", "diagram/treeview", "diagram/eventmodel", "diagram/gantt",
			"diagram/quadrant", "diagram/radar", "diagram/treemap", "diagram/venn", "diagram/mindmap", "diagram/ishikawa", "diagram/cynefin", "diagram/gitgraph",
			"diagram/wardley", "diagram/railroad", "diagram/requirement", "diagram/usecase", "diagram/architecture", "diagram/swimlane", "diagram/block", "diagram/c4",
			"internal/limit", "golang.org/x/image/colornames",
		},
		"render/svg": image, "render/png": append([]string{"internal/limit"}, image...),
		"cmd/lines":             {"diagram", "mermaid", "render/svg", "render/png"},
		"render/terminal":       {"diagram", "internal/limit", "golang.org/x/text/width"},
		"internal/columns":      {"diagram", "internal/lettering"},
		"internal/figure":       {"diagram", "internal/layout", "internal/layout/graph", "internal/lettering", "internal/limit", "internal/validate"},
		"internal/layout":       {"diagram", "internal/layout/graph", "internal/layout/place", "internal/layout/route", "internal/layout/score"},
		"internal/layout/graph": {"diagram"},
		"internal/layout/place": {"diagram", "internal/layout/graph", "internal/limit"},
		"internal/layout/route": {"diagram", "internal/layout/graph", "internal/limit"},
		"internal/layout/score": {"diagram", "internal/layout/graph"},
		"internal/outline":      {"diagram", "internal/typeface", "golang.org/x/image/"},
		"internal/tracks":       {"internal/layout/graph"},
		"internal/typeface":     {"diagram", "golang.org/x/image/"},
		"internal/lettering":    {"diagram"},
		"internal/limit":        {"diagram"},
		"internal/validate":     {"diagram"},
	}
	for name, p := range packages(t) {
		rule, known := allowed[name]
		if !known {
			t.Errorf("package %q has no rule", name)
			continue
		}
		for _, path := range p.Imports {
			local := strings.TrimPrefix(strings.TrimPrefix(path, module), "/")
			if !standard(path) && !slices.ContainsFunc(rule, func(r string) bool {
				return local == r || strings.HasSuffix(r, "/") && strings.HasPrefix(local, r)
			}) {
				t.Errorf("package %q imports %s", name, path)
			}
		}
	}
}

func TestTerminalOutputLinksNoFontOrImageCode(t *testing.T) {
	terminal, found := packages(t)["render/terminal"]
	if !found {
		t.Fatal("no package render/terminal")
	}
	for _, path := range terminal.Deps {
		if path == "image" || strings.HasPrefix(path, "image/") || strings.HasPrefix(path, "golang.org/x/image") {
			t.Errorf("terminal depends on %s", path)
		}
	}
}
