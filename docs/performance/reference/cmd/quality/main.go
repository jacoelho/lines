package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"
)

func main() {
	out := flag.String("output", "", "combined JSON output; empty writes stdout")
	dir := flag.String("artifacts", "", "directory for individual records and native capture files")
	selected := flag.String("cases", "", "comma-separated exact case names; empty captures all")
	engines := flag.String("engines", "lines,tala,tala_orthogonal", "comma-separated engines")
	revision := flag.String("lines-revision", "", "Lines revision override; defaults to build VCS revision, or unknown")
	timeout := flag.Duration("timeout", 30*time.Second, "deadline for each layout and geometry export")
	fans := flag.Bool("fans", false, "capture the separate fan calibration suite")
	list := flag.Bool("list", false, "list fixture names without running layouts")
	flag.Parse()
	if flag.NArg() != 0 {
		fail(fmt.Errorf("unexpected positional arguments: %q", flag.Args()))
	}
	if *timeout <= 0 {
		fail(errors.New("timeout must be positive"))
	}
	allFixtures := fixtures()
	if *fans {
		allFixtures = fanFixtures()
	}
	caseNames := make([]string, len(allFixtures))
	for i, f := range allFixtures {
		caseNames[i] = f.Name
	}
	selectedCases, err := selectNames(*selected, "case", caseNames, true)
	if err != nil {
		fail(err)
	}
	selectedEngines, err := selectNames(*engines, "engine", captureEngines, false)
	if err != nil {
		fail(err)
	}
	build := currentProvenance(*revision)
	if *dir != "" {
		for _, name := range []string{"records", "native"} {
			if err := os.MkdirAll(filepath.Join(*dir, name), 0755); err != nil {
				fail(err)
			}
		}
	}
	var captures []capture
	failures := 0
	for _, f := range allFixtures {
		if !slices.Contains(selectedCases, f.Name) {
			continue
		}
		if *list {
			fmt.Println(f.Name)
			continue
		}
		for _, engine := range selectedEngines {
			fmt.Fprintf(os.Stderr, "Capturing %s / %s\n", f.Name, engine)
			c := newCapture(f, engine, build)
			ctx, cancel := context.WithTimeout(context.Background(), *timeout)
			files, err := captureSafely(ctx, f, engine, &c)
			cancel()
			if err == nil {
				err = validateCapture(f, c)
				if err != nil {
					c.ErrorStage = "capture_validation"
				}
			}
			if err != nil {
				c.Status, c.Error = "error", err.Error()
				if errors.Is(err, context.DeadlineExceeded) {
					c.Status = "timeout"
				}
				// A failed record retains its input but publishes no apparently valid layout.
				c.Nodes, c.Edges = []node{}, []edge{}
				failures++
				fmt.Fprintf(os.Stderr, "  %s: %s\n", c.Status, err)
			} else {
				fmt.Fprintf(os.Stderr, "  ok: %d nodes, %d edges, %d warnings\n", len(c.Nodes), len(c.Edges), len(c.Warnings))
			}
			if *dir != "" {
				stem := engine + "__" + f.Name
				if err == nil {
					c.Metadata.NativeArtifact = "native/" + stem + ".json"
					if err := writeJSON(filepath.Join(*dir, c.Metadata.NativeArtifact), files.Data); err != nil {
						fail(err)
					}
					c.Metadata.NativeImage = "native/" + stem + "." + files.Extension
					if err := os.WriteFile(filepath.Join(*dir, c.Metadata.NativeImage), files.Image, 0644); err != nil {
						fail(err)
					}
				}
				if err := writeJSON(filepath.Join(*dir, "records", stem+".json"), c); err != nil {
					fail(err)
				}
			}
			captures = append(captures, c)
		}
	}
	if *list {
		return
	}
	if len(captures) == 0 {
		fail(errors.New("no matching cases"))
	}
	if *out == "" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(captures); err != nil {
			fail(err)
		}
	} else if err := writeJSON(*out, captures); err != nil {
		fail(err)
	}
	fmt.Fprintf(os.Stderr, "Captured %d records, %d failures\n", len(captures), failures)
	if failures > 0 {
		os.Exit(1)
	}
}

func captureSafely(ctx context.Context, f fixture, engine string, c *capture) (files nativeFiles, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			c.ErrorStage = "panic"
			err = fmt.Errorf("capture panicked: %v", recovered)
		}
	}()
	if engine == "lines" {
		return captureLines(ctx, f, c)
	}
	return captureTALA(ctx, f, engine, c)
}

func validateCapture(f fixture, c capture) error {
	if len(c.Nodes) != len(f.Nodes) || len(c.Edges) != len(f.Edges) {
		return fmt.Errorf("lost topology: %d/%d nodes, %d/%d edges", len(c.Nodes), len(f.Nodes), len(c.Edges), len(f.Edges))
	}
	finite := func(p point) bool {
		return !math.IsNaN(p.X) && !math.IsNaN(p.Y) && !math.IsInf(p.X, 0) && !math.IsInf(p.Y, 0)
	}
	for _, n := range c.Nodes {
		if !finite(point{n.X, n.Y}) || !finite(point{n.Width, n.Height}) || n.Width <= 0 || n.Height <= 0 || len(n.BoundaryPoints) < 4 {
			return fmt.Errorf("node %s has invalid bounds or no native outline", n.ID)
		}
		if n.Label != "" && (n.LabelBox == nil || len(n.TextRuns) == 0) {
			return fmt.Errorf("node %s has no captured text placement", n.ID)
		}
	}
	for _, e := range c.Edges {
		if len(e.Points) < 2 || len(e.RenderPath) < 2 || !finite(e.TailAttachment) || !finite(e.HeadAttachment) {
			return fmt.Errorf("edge %s has missing path or attachment geometry", e.ID)
		}
		if e.IsCurve && (len(e.Points)-1)%3 != 0 {
			return fmt.Errorf("edge %s has invalid cubic controls", e.ID)
		}
		for _, p := range e.Points {
			if !finite(p) {
				return fmt.Errorf("edge %s has nonfinite geometry", e.ID)
			}
		}
		if e.Label != "" && (e.LabelBox == nil || len(e.TextRuns) == 0) {
			return fmt.Errorf("edge %s has no captured text placement", e.ID)
		}
		for _, m := range []marker{e.TailMarker, e.HeadMarker} {
			if m.Kind != "none" && m.Kind != "" && (len(m.Marks) == 0 || m.Bounds == nil) {
				return fmt.Errorf("edge %s has no captured paint for %s marker", e.ID, m.Kind)
			}
		}
	}
	return nil
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0644)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}
