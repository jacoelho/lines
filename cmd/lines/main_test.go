package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jacoelho/lines/diagram"
)

const source = "flowchart LR\n  A[Read] --> B[Render]\n"

func checkImage(t *testing.T, format string, data []byte) {
	t.Helper()
	switch format {
	case "png":
		if _, err := png.Decode(bytes.NewReader(data)); err != nil {
			t.Errorf("output is no PNG: %v", err)
		}
	case "svg":
		var root struct {
			XMLName xml.Name `xml:"svg"`
		}
		if err := xml.Unmarshal(data, &root); err != nil {
			t.Errorf("output is no SVG: %v", err)
		}
	default:
		t.Fatalf("unknown format %q", format)
	}
}

func TestDrawsToStandardOutput(t *testing.T) {
	input := filepath.Join(t.TempDir(), "in.mmd")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		args   []string
		stdin  string
		format string
	}{
		"exact input limit":      {nil, source + "%%" + strings.Repeat("x", 50000-len(source)-2), "svg"},
		"standard input":         {nil, source, "svg"},
		"dash as standard input": {[]string{"-format", "png", "-"}, source, "png"},
		"dash as output":         {[]string{"-o", "-"}, source, "svg"},
		"file":                   {[]string{"-format", "png", input}, "", "png"},
		"file as svg":            {[]string{"-format", "svg", input}, "", "svg"},
	} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(t.Context(), test.args, strings.NewReader(test.stdin), &stdout, &stderr); code != 0 {
				t.Fatalf("exit status %d: %s", code, &stderr)
			}
			checkImage(t, test.format, stdout.Bytes())
		})
	}
}

func TestDrawsToFile(t *testing.T) {
	for name, test := range map[string]struct {
		file   string
		args   []string
		format string
	}{
		"extension selects svg":  {"out.svg", nil, "svg"},
		"extension selects png":  {"out.PNG", nil, "png"},
		"flag without extension": {"out", []string{"-format", "png"}, "png"},
		"format in capitals":     {"out", []string{"-format", "SVG"}, "svg"},
		"flag beats extension":   {"out.svg", []string{"-format", "png"}, "png"},
	} {
		t.Run(name, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), test.file)
			var stdout, stderr bytes.Buffer
			if code := run(t.Context(), append(test.args, "-o", output), strings.NewReader(source), &stdout, &stderr); code != 0 {
				t.Fatalf("exit status %d: %s", code, &stderr)
			}
			if stdout.Len() != 0 {
				t.Errorf("standard output has %d bytes, want none", stdout.Len())
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			checkImage(t, test.format, data)
			info, err := os.Stat(output)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got&0o077 != 0 {
				t.Errorf("output has mode %v, want no access for others", got)
			}
		})
	}
}

func TestReportsFailure(t *testing.T) {
	directory := t.TempDir()
	for name, test := range map[string]struct {
		args  []string
		stdin string
		code  int
		want  string
	}{
		"bad diagram":                       {nil, "flowchart LR\n  A[Read", 1, "2"},
		"input too large":                   {nil, source + strings.Repeat("%% comment\n", 5_000), 1, "input is larger than 50000 bytes"},
		"empty input name":                  {[]string{""}, source, 2, "file name is empty"},
		"empty output name":                 {[]string{"-o", ""}, source, 2, "file name is empty"},
		"empty output name beside a format": {[]string{"-format", "svg", "-o", ""}, source, 2, "file name is empty"},
		"output is a directory":             {[]string{"-format", "svg", "-o", directory}, source, 1, directory},
		"missing input":                     {[]string{filepath.Join(directory, "none.mmd")}, "", 1, "none.mmd"},
		"unwritable output":                 {[]string{"-o", filepath.Join(directory, "none", "out.svg")}, source, 1, "out.svg"},
		"unknown format":                    {[]string{"-format", "gif"}, source, 2, "gif"},
		"unknown extension":                 {[]string{"-o", filepath.Join(directory, "out.gif")}, source, 2, "gif"},
		"unknown flag":                      {[]string{"-unknown"}, source, 2, "unknown"},
		"two inputs":                        {[]string{"a.mmd", "b.mmd"}, source, 2, "b.mmd"},
	} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(t.Context(), test.args, strings.NewReader(test.stdin), &stdout, &stderr); code != test.code {
				t.Errorf("exit status %d, want %d", code, test.code)
			}
			if stdout.Len() != 0 {
				t.Errorf("standard output has %d bytes, want none", stdout.Len())
			}
			if test.code == exitUsage && !strings.Contains(stderr.String(), "usage: lines") {
				t.Errorf("usage missing from %q", &stderr)
			}
			if !strings.Contains(stderr.String(), test.want) {
				t.Errorf("standard error %q does not mention %q", &stderr, test.want)
			}
		})
	}
}

func TestHelpSucceeds(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), []string{"-h"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Errorf("exit status %d, want 0", code)
	}
	for _, text := range []string{"usage: lines", "-format format", "-o file", "standard output"} {
		if !strings.Contains(stderr.String(), text) {
			t.Errorf("help %q is missing %q", &stderr, text)
		}
	}
}

func TestCancellationEndsBlockedRead(t *testing.T) {
	stdin, writer := io.Pipe()
	defer writer.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var stdout, stderr bytes.Buffer
	if code := run(ctx, nil, stdin, &stdout, &stderr); code != 1 {
		t.Errorf("exit status %d, want 1", code)
	}
}

func TestCancellationEndsBlockedWrite(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader, stdout := io.Pipe()
	defer reader.Close()
	done := make(chan int, 1)
	go func() { done <- run(ctx, nil, strings.NewReader(source), stdout, io.Discard) }()
	if _, err := reader.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case code := <-done:
		if code != 1 {
			t.Errorf("exit status %d, want 1", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the command still waits for its output 10 s after cancellation")
	}
}

func TestMessagesEscapeControlCharactersOfTheDiagram(t *testing.T) {
	var stderr bytes.Buffer
	run(t.Context(), []string{"-format", "png"}, strings.NewReader("classDiagram\nclass `A\x1b[31m`\n"), io.Discard, &stderr)
	if got := stderr.String(); strings.Contains(got, "\x1b") || !strings.Contains(got, `A\x1b[31m`) {
		t.Errorf("standard error is %q, want the ID with its escape character spelled out", got)
	}
}

type defective struct{}

func (defective) Arrange(context.Context, diagram.Medium, diagram.Options) (diagram.Scene, error) {
	return diagram.Scene{
		Size:    diagram.Size{Width: 10, Height: 10},
		Defects: []diagram.Defect{{Kind: diagram.EdgeThroughBox, IDs: []string{"a", "b"}}, {Kind: diagram.EdgesOverlap, IDs: []string{"c", "d"}}},
	}, nil
}

func TestDefectsAreWarningsBesideACompleteImage(t *testing.T) {
	for name, f := range map[string]format{"svg": formatSVG, "png": formatPNG} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := draw(t.Context(), defective{}, options{format: f, output: standard}, &stdout, &stderr); err != nil {
				t.Fatal(err)
			}
			checkImage(t, name, stdout.Bytes())
			if want := "lines: warning: edge \"a\" runs through box \"b\"\nlines: warning: edges \"c\" and \"d\" overlap\n"; stderr.String() != want {
				t.Errorf("standard error is %q, want %q", &stderr, want)
			}
		})
	}
}

func TestIgnoredSettingIsAWarningBesideACompleteImage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	text := "---\nconfig:\n  theme: drak\n---\n" + source
	if code := run(t.Context(), nil, strings.NewReader(text), &stdout, &stderr); code != 0 {
		t.Fatalf("exit status %d: %s", code, &stderr)
	}
	checkImage(t, "svg", stdout.Bytes())
	if want := "lines: warning: setting ignored: line 3, column 10: not supported: \"drak\"\n"; stderr.String() != want {
		t.Errorf("standard error is %q, want %q", &stderr, want)
	}
}

type cancelling struct{ cancel context.CancelFunc }

func (c cancelling) Arrange(context.Context, diagram.Medium, diagram.Options) (diagram.Scene, error) {
	c.cancel()
	return diagram.Scene{Size: diagram.Size{Width: 10, Height: 10}}, nil
}

func TestCancellationBeforeTheWriteKeepsTheOldFile(t *testing.T) {
	output := filepath.Join(t.TempDir(), "out.png")
	if err := os.WriteFile(output, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	err := draw(ctx, cancelling{cancel}, options{format: formatPNG, output: output}, io.Discard, io.Discard)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got error %v, want context.Canceled", err)
	}
	if data, err := os.ReadFile(output); err != nil || string(data) != "old" {
		t.Errorf("the file holds %d bytes (error %v), want its old content", len(data), err)
	}
}
