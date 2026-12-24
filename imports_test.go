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
	kind := []string{"", "internal/figure", "internal/layout/graph", "internal/validate"}
	image := []string{"", "internal/outline", "internal/typeface", "golang.org/x/image/"}
	allowed := map[string][]string{
		"":          {},
		"flowchart": kind, "class": kind, "state": kind, "entity": kind,
		"sequence": {"", "internal/lettering", "internal/validate"},
		"mermaid":  {"", "flowchart", "sequence", "class", "state", "entity", "golang.org/x/image/colornames"},
		"svg":      image, "png": image,
		"terminal":              {"", "golang.org/x/text/width"},
		"internal/figure":       {"", "internal/layout", "internal/layout/graph", "internal/lettering", "internal/validate"},
		"internal/layout":       {"", "internal/layout/graph", "internal/layout/place", "internal/layout/route", "internal/layout/score"},
		"internal/layout/graph": {""},
		"internal/layout/place": {"", "internal/layout/graph"},
		"internal/layout/route": {"", "internal/layout/graph"},
		"internal/layout/score": {"", "internal/layout/graph"},
		"internal/outline":      {"", "internal/typeface", "golang.org/x/image/"},
		"internal/typeface":     {"", "golang.org/x/image/"},
		"internal/lettering":    {""},
		"internal/validate":     {""},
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
	for _, path := range packages(t)["terminal"].Deps {
		if path == "image" || strings.HasPrefix(path, "image/") || strings.HasPrefix(path, "golang.org/x/image") {
			t.Errorf("terminal depends on %s", path)
		}
	}
}
