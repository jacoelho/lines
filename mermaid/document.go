package mermaid

import (
	"slices"
	"strings"
	"unicode"

	"github.com/jacoelho/lines/sequence"
)

// document is a Mermaid source split into its settings and statements. Comments are left out.
type document struct {
	src       source
	title     string
	kind      string
	afterKind cursor
	body      []cursor // by line, empty ones too, which count in the text of a note
	edges     edgesLeft
	rows      sequence.Rows
}

type edgesLeft int

func (l *edgesLeft) spend(c *cursor) error {
	if *l <= 0 {
		return c.src.fail(TooLarge, c.start, c.statement())
	}
	*l--
	return nil
}

const byteOrderMark = "\xef\xbb\xbf"

func readDocument(src source) (document, error) {
	at := offset(0)
	if strings.HasPrefix(string(src), byteOrderMark) {
		at = offset(len(byteOrderMark))
	}
	doc := document{src: src, rows: sequence.TopAndBottom}
	settings, at, err := readFrontMatter(src, at)
	if err != nil {
		return document{}, err
	}
	var lines []cursor
	for int(at) < len(src) {
		line := lineFrom(src, at)
		switch rest := line.rest(); {
		case strings.HasPrefix(rest, "%%{"):
			directive, end, err := readDirective(src, line.at)
			if err != nil {
				return document{}, err
			}
			settings = append(settings, directive...)
			at = end
			continue
		case (rest != "" || len(lines) > 0) && !strings.HasPrefix(rest, "%%"):
			lines = append(lines, line)
		}
		at = nextLine(src, at)
	}
	if len(lines) == 0 {
		return document{}, src.fail(Syntax, offset(len(src)), "")
	}
	doc.afterKind, doc.body = lines[0], lines[1:]
	doc.kind = doc.afterKind.takeWhile(func(r rune) bool { return !unicode.IsSpace(r) && r != ';' })
	return doc, doc.configure(settings)
}

func lineFrom(src source, at offset) cursor {
	line, _, _ := strings.Cut(string(src[at:]), "\n")
	return newCursor(src, at, at+offset(len(line)))
}

func nextLine(src source, at offset) offset {
	if n := strings.IndexByte(string(src[at:]), '\n'); n >= 0 {
		return at + offset(n) + 1
	}
	return offset(len(src))
}

type setting struct {
	path  []string
	value string
	at    offset
}

func (d *document) configure(settings []setting) error {
	for _, s := range settings {
		switch path := strings.Join(s.path, "."); {
		case path == "title":
			d.title = s.value
		case path == "config" && s.value == "":
		case path == "config.sequence" && s.value == "" && d.kind == sequenceKind:
		case path == "config.sequence.mirrorActors" && s.value == "true" && d.kind == sequenceKind:
			d.rows = sequence.TopAndBottom
		case path == "config.sequence.mirrorActors" && s.value == "false" && d.kind == sequenceKind:
			d.rows = sequence.TopOnly
		default:
			return d.src.fail(Unsupported, s.at, d.src.lineAround(s.at))
		}
	}
	return nil
}

type indent int

// readFrontMatter reads the block between two lines of three dashes. It knows the part of YAML that
// Mermaid needs: nested keys, each with a value on its line.
func readFrontMatter(src source, at offset) ([]setting, offset, error) {
	first := at
	opening := lineFrom(src, first)
	for int(first) < len(src) && opening.done() {
		first = nextLine(src, first)
		opening = lineFrom(src, first)
	}
	if opening.rest() != "---" {
		return nil, at, nil
	}
	type level struct {
		indent  indent
		setting setting
		used    bool
	}
	var settings []setting
	var open []level
	closeTo := func(in indent) {
		for len(open) > 0 && open[len(open)-1].indent >= in {
			if last := open[len(open)-1]; !last.used {
				settings = append(settings, last.setting)
			}
			open = open[:len(open)-1]
		}
	}
	for at = nextLine(src, first); int(at) < len(src); at = nextLine(src, at) {
		line := lineFrom(src, at)
		if line.rest() == "---" {
			closeTo(0)
			return settings, nextLine(src, at), nil
		}
		if onlyComment(&line) {
			continue
		}
		in := indent(line.at - at)
		closeTo(in)
		s := setting{at: line.at}
		if len(open) > 0 {
			open[len(open)-1].used = true
			s.path = slices.Clone(open[len(open)-1].setting.path)
		}
		key, err := readKey(&line)
		if err != nil {
			return nil, 0, err
		}
		s.path = append(s.path, key)
		switch {
		case onlyComment(&line):
			open = append(open, level{indent: in, setting: s})
		case strings.HasPrefix(line.rest(), "{"):
			inner, err := readObject(&line, s.path)
			if err != nil {
				return nil, 0, err
			}
			if err := line.expectEnd(); err != nil {
				return nil, 0, err
			}
			settings = append(settings, inner...)
		default:
			if s.value, err = readScalar(&line); err != nil {
				return nil, 0, err
			}
			settings = append(settings, s)
		}
	}
	return nil, 0, opening.unexpected()
}

// onlyComment reports whether a line of settings has nothing left but a comment.
func onlyComment(c *cursor) bool { return c.done() || strings.HasPrefix(c.rest(), "#") }

// readScalar reads a plain or quoted value and drops a comment after it.
func readScalar(c *cursor) (string, error) {
	first := c.rest()[:1]
	if first == `"` || first == "'" {
		value, err := takeString(c)
		if err != nil {
			return "", err
		}
		c.skipSpace()
		if !onlyComment(c) {
			return "", c.unexpected()
		}
		return value, nil
	}
	if strings.ContainsAny(first, "|>&*![") {
		return "", c.refuse()
	}
	value, _, _ := strings.Cut(c.rest(), " #")
	return strings.TrimSpace(value), nil
}

func readKey(c *cursor) (string, error) {
	var key string
	if rest := c.rest(); strings.HasPrefix(rest, `"`) || strings.HasPrefix(rest, "'") {
		quoted, err := takeString(c)
		if err != nil {
			return "", err
		}
		key = quoted
	} else {
		key = c.takeWhile(isNameRune)
	}
	c.skipSpace()
	if key == "" || !c.take(":") {
		return "", c.unexpected()
	}
	c.skipSpace()
	return key, nil
}

func takeString(c *cursor) (string, error) {
	open := *c
	quote := c.rest()[:1]
	c.take(quote)
	value, closed := c.takeUntil(quote)
	if !closed {
		return "", open.unexpected()
	}
	return value, nil
}

// readDirective reads %%{init: {...}}%%, which may cover several lines, and returns the offset after it.
func readDirective(src source, at offset) ([]setting, offset, error) {
	const closing = "}%%"
	whole := lineFrom(src, at)
	length := strings.Index(string(src[at:]), closing)
	if length < 0 {
		return nil, 0, whole.unexpected()
	}
	end := at + offset(length+len(closing))
	c := newCursor(src, at+offset(len("%%{")), end-offset(len(closing)))
	if name := c.takeWhile(unicode.IsLetter); name != "init" && name != "initialize" {
		return nil, 0, whole.refuse()
	}
	c.skipSpace()
	if !c.take(":") {
		return nil, 0, c.unexpected()
	}
	c.skipSpace()
	settings, err := readObject(&c, []string{"config"})
	if err != nil {
		return nil, 0, err
	}
	return settings, end, c.expectEnd()
}

// readObject reads JSON as Mermaid does: keys may stand without quotes, and quotes may be single.
func readObject(c *cursor, path []string) ([]setting, error) {
	if !c.take("{") {
		return nil, c.unexpected()
	}
	var settings []setting
	for {
		c.skipSpace()
		if c.take("}") {
			return settings, nil
		}
		s := setting{at: c.at}
		key, err := readKey(c)
		if err != nil {
			return nil, err
		}
		s.path = append(slices.Clone(path), key)
		if strings.HasPrefix(c.rest(), "{") {
			inner, err := readObject(c, s.path)
			if err != nil {
				return nil, err
			}
			settings = append(settings, inner...)
		} else {
			if s.value, err = readValue(c); err != nil {
				return nil, err
			}
			settings = append(settings, s)
		}
		c.skipSpace()
		if !c.take(",") && !strings.HasPrefix(c.rest(), "}") {
			return nil, c.unexpected()
		}
	}
}

func readValue(c *cursor) (string, error) {
	switch rest := c.rest(); {
	case strings.HasPrefix(rest, `"`), strings.HasPrefix(rest, "'"):
		return takeString(c)
	case strings.HasPrefix(rest, "["):
		return "", c.src.fail(Unsupported, c.at, rest)
	}
	value := c.takeWhile(func(r rune) bool { return r != ',' && r != '}' && !unicode.IsSpace(r) })
	if value == "" {
		return "", c.unexpected()
	}
	return value, nil
}
