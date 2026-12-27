// Lines draws a Mermaid diagram as an SVG or PNG image.
//
// Usage:
//
//	lines [-format svg|png] [-o file] [file]
//
// It reads standard input when no file, or "-", is given, and writes to standard output without -o, or with -o "-".
// Without -format, the extension of the output file selects the format, and standard output gets SVG.
//
// The exit status is 0 on success, 1 when the diagram cannot be read, drawn or written, and 2 for wrong arguments.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/mermaid"
	"github.com/jacoelho/lines/render/png"
	"github.com/jacoelho/lines/render/svg"
)

const (
	exitOK = iota
	exitFailure
	exitUsage
)

const maxInputBytes = 50_000

type options struct {
	format format
	input  string
	output string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	o, err := parseOptions(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return exitUsage
	}
	if err := interruptible(ctx, func() error { return convert(ctx, o, stdin, stdout, stderr) }); err != nil {
		fmt.Fprintf(stderr, "lines: %v\n", err)
		return exitFailure
	}
	return exitOK
}

// interruptible returns when ctx ends even while work blocks, as reading a terminal or writing to a pipe does. The
// blocked work then lasts until the process exits.
func interruptible(ctx context.Context, work func() error) error {
	done := make(chan error, 1)
	go func() { done <- work() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	select {
	case err := <-done:
		return err
	default:
		return ctx.Err()
	}
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	var o options
	flags := flag.NewFlagSet("lines", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.TextVar(&o.format, "format", format(0), "image `format`, svg or png (default: the extension of -o, or svg)")
	flags.StringVar(&o.output, "o", "", "output `file` (default: standard output)")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: lines [-format svg|png] [-o file] [file]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	refuse := func(err error) (options, error) {
		fmt.Fprintf(stderr, "lines: %v\n", err)
		flags.Usage()
		return options{}, err
	}
	if flags.NArg() > 1 {
		return refuse(fmt.Errorf("want at most one input file after the flags, got %q", flags.Args()))
	}
	o.input = flags.Arg(0)
	if o.input == "-" {
		o.input = ""
	}
	if o.output == "-" {
		o.output = ""
	}
	if o.format != 0 {
		return o, nil
	}
	if o.output == "" {
		o.format = formatSVG
		return o, nil
	}
	extension := strings.TrimPrefix(filepath.Ext(o.output), ".")
	if err := o.format.UnmarshalText([]byte(extension)); err != nil {
		return refuse(fmt.Errorf("extension of %s: %w", o.output, err))
	}
	return o, nil
}

func convert(ctx context.Context, o options, stdin io.Reader, stdout, stderr io.Writer) error {
	text, err := readInput(o.input, stdin)
	if err != nil {
		return err
	}
	d, err := mermaid.Parse(text, mermaid.Options{MaxBytes: maxInputBytes})
	if err != nil {
		return err
	}
	return draw(ctx, d, o, stdout, stderr)
}

func draw(ctx context.Context, d diagram.Diagram, o options, stdout, stderr io.Writer) error {
	data, err := render(ctx, d, o.format)
	if unclear, ok := errors.AsType[*diagram.DefectsError](err); ok {
		for _, defect := range unclear.Defects {
			fmt.Fprintf(stderr, "lines: warning: %v\n", defect)
		}
	} else if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.output == "" {
		_, err := stdout.Write(data)
		return err
	}
	return os.WriteFile(o.output, data, 0o600)
}

func readInput(path string, stdin io.Reader) (text string, err error) {
	source := stdin
	if path != "" {
		f, openErr := os.Open(path)
		if openErr != nil {
			return "", openErr
		}
		defer func() { err = errors.Join(err, f.Close()) }()
		source = f
	}
	// One byte above the limit lets mermaid.Parse refuse the text as too large.
	data, err := io.ReadAll(io.LimitReader(source, maxInputBytes+1))
	if err != nil {
		return "", fmt.Errorf("read input: %w", err)
	}
	return string(data), nil
}

func render(ctx context.Context, d diagram.Diagram, f format) ([]byte, error) {
	switch f {
	case formatSVG:
		image, err := svg.Render(ctx, d, svg.Options{})
		return image.Data, err
	case formatPNG:
		image, err := png.Render(ctx, d, png.Options{})
		return image.Data, err
	}
	return nil, fmt.Errorf("unknown image format %d", int(f))
}
