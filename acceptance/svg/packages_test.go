package svg_test

import (
	"slices"
	"strings"
	"testing"
)

func TestModuleImportsOnlyStandardAndGolangXPackagesAndHasOneCommand(t *testing.T) {
	const module = "github.com/jacoelho/lines"
	packages := slices.DeleteFunc(goList(t, module+"/..."), func(path string) bool {
		return strings.HasPrefix(path, module+"/acceptance/")
	})
	for _, want := range []string{module + "/diagram", module + "/diagram/flowchart", module + "/render/svg"} {
		if !slices.Contains(packages, want) {
			t.Fatalf("packages of the module are %q, want %s among them", packages, want)
		}
	}
	args := append([]string{"-deps", "-f", "{{.ImportPath}} {{.Standard}} {{.Name}}"}, packages...)
	for _, line := range goList(t, args...) {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			t.Fatalf("go list printed %q, want a path, a flag and a name", line)
		}
		path, standard, name := fields[0], fields[1] == "true", fields[2]
		own := path == module || strings.HasPrefix(path, module+"/")
		if !standard && !own && !strings.HasPrefix(path, "golang.org/x/") {
			t.Errorf("the module needs %s, want only the standard library, itself and golang.org/x/", path)
		}
		if own && name == "main" && path != module+"/cmd/lines" {
			t.Errorf("%s is a command, want only cmd/lines in the module", path)
		}
	}
}
