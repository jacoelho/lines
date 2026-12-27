// Lines draws a Mermaid diagram as an SVG or PNG image.
//
// Usage:
//
//	lines [-format svg|png] [-o file] [file]
//
// The file "-", which is the default for both input and output, is standard input and standard output.
// Without -format, the extension of the output file selects the format, and standard output gets SVG.
//
// An output file is replaced only when the new image is complete.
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

// standard is the file name that stands for standard input or standard output.
const standard = "-"

type options struct {
	format format
	input  string
	output string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop) // a second signal ends the command also where the first one does not, as in a warning that nobody reads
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
	if err := convert(ctx, o, stdin, stdout, stderr); err != nil {
		fmt.Fprintf(stderr, "lines: %v\n", err)
		return exitFailure
	}
	return exitOK
}

// interruptible returns when ctx ends even while work blocks, as reading a terminal or writing to a pipe does. The
// blocked work then lasts until the process exits.
func interruptible[T any](ctx context.Context, work func() (T, error)) (T, error) {
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1)
	go func() {
		value, err := work()
		done <- result{value, err}
	}()
	select {
	case r := <-done:
		return r.value, r.err
	case <-ctx.Done():
	}
	select {
	case r := <-done:
		return r.value, r.err
	default:
		var none T
		return none, ctx.Err()
	}
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	var o options
	flags := flag.NewFlagSet("lines", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.TextVar(&o.format, "format", format(0), "image `format`, svg or png (default: the extension of -o, or svg)")
	flags.StringVar(&o.output, "o", standard, "output `file`, - for standard output")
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
	o.input = standard
	if flags.NArg() == 1 {
		o.input = flags.Arg(0)
	}
	if o.input == "" || o.output == "" {
		return refuse(errors.New("a file name is empty, want - for standard input or output"))
	}
	if o.format != 0 {
		return o, nil
	}
	if o.output == standard {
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
	text, err := interruptible(ctx, func() (string, error) { return readInput(o.input, stdin) })
	if err != nil {
		return err
	}
	d, err := mermaid.Parse(text, mermaid.Options{})
	if unusable, ok := errors.AsType[*mermaid.IgnoredError](err); ok {
		for _, s := range unusable.Settings {
			fmt.Fprintf(stderr, "lines: warning: setting ignored: %v\n", s)
		}
	} else if err != nil {
		return err
	}
	return draw(ctx, d, o, stdout, stderr)
}

func draw(ctx context.Context, d diagram.Diagram, o options, stdout, stderr io.Writer) error {
	data, err := interruptible(ctx, func() ([]byte, error) { return render(ctx, d, o.format) })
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
	if o.output == standard {
		_, err := interruptible(ctx, func() (int, error) { return stdout.Write(data) })
		return err
	}
	return save(ctx, o.output, data)
}

func readInput(path string, stdin io.Reader) (text string, err error) {
	source := stdin
	if path != standard {
		f, openErr := os.Open(path)
		if openErr != nil {
			return "", openErr
		}
		defer func() { err = errors.Join(err, f.Close()) }()
		source = f
	}
	data, err := io.ReadAll(io.LimitReader(source, mermaid.DefaultMaxBytes+1))
	if err != nil {
		return "", fmt.Errorf("read input: %w", err)
	}
	if len(data) > mermaid.DefaultMaxBytes {
		return "", fmt.Errorf("input is larger than %d bytes", mermaid.DefaultMaxBytes)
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
