package mermaid

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/jacoelho/lines/diagram"

	"github.com/jacoelho/lines/internal/limit"
)

type ignoredErrors []*Error

func (errs *ignoredErrors) add(err *Error) {
	*errs = append(*errs, err)
}

// document is a Mermaid source split into its settings and statements. Comments are left out.
type document struct {
	src       source
	title     string
	kind      string
	afterKind cursor
	body      []cursor // by line, empty ones too, which count in the text of a note
	settings  []setting
	edges     edgeCount
	ignored   *ignoredErrors // what the readers of styles cannot use

	accessible diagram.Accessible
}

// next takes the next line of the body, and returns nil after the last one.
func (d *document) next() *cursor {
	if len(d.body) == 0 {
		return nil
	}
	line := &d.body[0]
	d.body = d.body[1:]
	return line
}

func (d *document) readBody(statement func(*cursor) error) error {
	for line := d.next(); line != nil; line = d.next() {
		if err := statement(line); err != nil {
			return err
		}
	}
	return nil
}

func (d *document) expectEmptyHeader(literal *regexp.Regexp) error {
	header := d.afterKind
	return header.expectOnlyComment(literal)
}

// joinNext adds the next line to a statement with a text that goes on there. It refuses to when a comment stands between
// the two, because that is no part of the text.
func (d *document) joinNext(line *cursor) bool {
	next := d.next()
	if next == nil || strings.Contains(string(d.src[line.end:next.at]), "%%") {
		return false
	}
	*line = line.through(*next)
	return true
}

func (d *document) joinUntil(line *cursor, ends func(string) bool) bool {
	for last := line.rest(); !ends(last); {
		at := line.end
		if !d.joinNext(line) {
			return false
		}
		last = string(line.src[at:line.end])
	}
	return true
}

func (d *document) resume(c *cursor) {
	end := c.end
	if len(d.body) > 0 {
		end = min(end, d.body[0].start)
	}
	c.at = end
}

type edgeCount struct{ read, most int }

func (n *edgeCount) add() error {
	n.read++
	return limit.Edges(n.read, n.most)
}

const byteOrderMark = "\xef\xbb\xbf"

func readDocument(src source) (document, error) {
	at := offset(0)
	if strings.HasPrefix(string(src), byteOrderMark) {
		at = offset(len(byteOrderMark))
	}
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
	doc := document{src: src, settings: settings, afterKind: lines[0], body: lines[1:], ignored: new(ignoredErrors)}
	doc.kind = doc.afterKind.takeWhile(func(r rune) bool { return !unicode.IsSpace(r) && r != ';' })
	return doc, nil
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

	valueAt offset // of the first character of the value

	unread bool // the value is a list or a text of several lines, which only a setting without effect can have
}

func (s setting) name() string { return strings.Join(s.path, ".") }

// choice is a setting that changes what a diagram says, with the meaning of each value it can have.
type choice[T any] struct {
	name      string
	values    map[string]T
	otherwise T
}

func (c choice[T]) accepts(s setting) bool {
	_, known := c.values[s.value]
	return known && s.name() == c.name
}

func (c choice[T]) lastOf(settings []setting) T {
	found := c.otherwise
	for _, s := range settings {
		if s.name() == c.name {
			found = c.values[s.value]
		}
	}
	return found
}

// configure reads the title, and refuses a setting that would change what a diagram of this kind says.
func (d *document) configure(g grammar) error {
	for _, s := range d.settings {
		path, _ := g.scope(s)
		switch name := s.name(); {
		case g.ignores(s):
		case len(path) > 0 && ofTheme(path):
		case s.unread:
			return d.src.refuseSetting(s)
		case name == "title":
			d.title = s.value
		case name == "config" && s.value == "":
		case g.accepts != nil && g.accepts(s):
		default:
			return d.src.refuseSetting(s)
		}
	}
	return nil
}

func (s source) refuseSetting(refused setting) *Error {
	return s.fail(Unsupported, refused.at, s.lineAround(refused.at))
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
	at = nextLine(src, first)
	closing := at
	for ; int(closing) < len(src); closing = nextLine(src, closing) {
		if line := lineFrom(src, closing); line.rest() == "---" && line.at-closing <= opening.at-first {
			break
		}
	}
	settings, err := readSettings(src, at, closing)
	if err != nil {
		return nil, 0, err
	}
	if int(closing) >= len(src) {
		return nil, 0, opening.unexpected()
	}
	return settings, nextLine(src, closing), nil
}

func readSettings(src source, at, closing offset) ([]setting, error) {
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
	for ; at < closing; at = nextLine(src, at) {
		line := lineFrom(src, at)
		if onlyComment(&line) {
			continue
		}
		in := indent(line.at - at)
		if n := len(open); n > 0 && !open[n-1].used {
			last := &open[n-1]
			item := in >= last.indent && (line.rest() == "-" || strings.HasPrefix(line.rest(), "- "))
			if item || last.setting.unread && in > last.indent {
				last.setting.unread = true
				continue
			}
		}
		closeTo(in)
		s := setting{at: line.at}
		if len(open) > 0 {
			open[len(open)-1].used = true
			s.path = slices.Clone(open[len(open)-1].setting.path)
		}
		key, err := readKey(&line)
		if err != nil {
			return nil, err
		}
		s.path = append(s.path, key)
		switch {
		case onlyComment(&line):
			open = append(open, level{indent: in, setting: s})
		case blockText.MatchString(line.rest()):
			s.unread = true
			open = append(open, level{indent: in, setting: s})
		case strings.ContainsAny(line.rest()[:1], "[{"):
			value := newCursor(src, line.at, closing)
			inner, err := s.read(&value)
			if err != nil {
				return nil, err
			}
			settings = append(settings, inner...)
			at = value.at
			if after := lineFrom(src, at); !onlyComment(&after) {
				return nil, after.unexpected()
			}
		default:
			if err := s.readScalar(&line); err != nil {
				return nil, err
			}
			settings = append(settings, s)
		}
	}
	closeTo(0)
	return settings, nil
}

// blockText starts a text that takes the lines below it.
var blockText = regexp.MustCompile(`^[|>][-+0-9]*(?:\s+#.*)?$`)

func skipList(c *cursor) error {
	open := *c
	for depth := 0; !c.done(); {
		sign := c.takeByte()
		switch sign {
		case '[':
			depth++
		case ']':
			depth--
		}
		if depth == 0 {
			return nil
		}
		if !strings.ContainsRune("[]{},: \t\n", rune(sign)) {
			continue
		}
		c.skipComments()
		if rest := c.rest(); strings.ContainsRune("[{,:", rune(sign)) && (strings.HasPrefix(rest, `"`) || strings.HasPrefix(rest, "'")) {
			if _, err := takeString(c); err != nil {
				return err
			}
		}
	}
	return open.unexpected()
}

// skipComments skips the space and the comments before the next value.
func (c *cursor) skipComments() {
	for c.skipSpace(); strings.HasPrefix(c.rest(), "#"); c.skipSpace() {
		c.takeWhile(func(r rune) bool { return r != '\n' })
	}
}

// onlyComment reports whether a line of settings has nothing left but a comment.
func onlyComment(c *cursor) bool { return c.done() || strings.HasPrefix(c.rest(), "#") }

// readScalar reads a plain or quoted value and drops a comment after it.
func (s *setting) readScalar(c *cursor) error {
	first := c.rest()[:1]
	if strings.ContainsAny(first, "\"'") {
		if err := s.readValue(c); err != nil {
			return err
		}
		c.skipSpace()
		if !onlyComment(c) {
			return c.unexpected()
		}
		return nil
	}
	if strings.ContainsAny(first, "|>&*!") {
		return c.refuse()
	}
	value, _, _ := strings.Cut(c.rest(), " #")
	s.valueAt = c.at
	s.value = strings.TrimSpace(value)
	return nil
}

var plainKey = regexp.MustCompile(`^[\pL\pN_.-][^:#,"'{}\[\]\n]*`)

func readKey(c *cursor) (string, error) {
	key, err := readName(c)
	if err == nil {
		c.skipSpace()
	}
	return key, err
}

// readName takes a key and its colon.
func readName(c *cursor) (string, error) {
	var key string
	if rest := c.rest(); strings.HasPrefix(rest, `"`) || strings.HasPrefix(rest, "'") {
		quoted, err := takeString(c)
		if err != nil {
			return "", err
		}
		key = quoted
	} else {
		if m := c.takeMatch(plainKey); m != nil {
			key = strings.TrimSpace(m[0])
		}
	}
	c.skipSpace()
	if key == "" || !c.take(":") {
		return "", c.unexpected()
	}
	return key, nil
}

var (
	doubleQuoted = regexp.MustCompile(`^"((?:[^"\\]|\\.)*)"`)
	singleQuoted = regexp.MustCompile(`^'((?:[^']|'')*)'`)
	unescape     = strings.NewReplacer(`\"`, `"`, `\\`, `\`)
)

func takeString(c *cursor) (string, error) {
	if m := c.takeMatch(doubleQuoted); m != nil {
		return unescape.Replace(m[1]), nil
	}
	if m := c.takeMatch(singleQuoted); m != nil {
		return strings.ReplaceAll(m[1], "''", "'"), nil
	}
	return "", c.unexpected()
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
	name := c.takeWhile(unicode.IsLetter)
	c.skipSpace()
	switch {
	case name == "wrap" && c.done():
		return []setting{{path: []string{"config", "wrap"}, value: "true", at: whole.at}}, end, nil
	case name != "init" && name != "initialize":
		return nil, 0, whole.refuse()
	}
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
		c.skipComments()
		if c.take("}") {
			return settings, nil
		}
		s := setting{at: c.at}
		key, err := readKey(c)
		if err != nil {
			return nil, err
		}
		s.path = append(slices.Clone(path), key)
		inner, err := s.read(c)
		if err != nil {
			return nil, err
		}
		settings = append(settings, inner...)
		c.skipComments()
		if !c.take(",") && !strings.HasPrefix(c.rest(), "}") {
			return nil, c.unexpected()
		}
	}
}

// joinObject extends a line to the closing brace of the object after its last ID, which can be some lines below.
func (d *document) joinObject(line *cursor) {
	var scan objectScan
	scan.line(line.rest())
	d.joinRest(line, scan)
}

// joinOpened is joinObject for a line that has come to the object.
func (d *document) joinOpened(line *cursor) {
	scan := objectScan{open: true, before: '{'}
	scan.line(strings.TrimPrefix(line.rest(), "@{"))
	d.joinRest(line, scan)
}

func (d *document) joinRest(line *cursor, scan objectScan) {
	for scan.open {
		next := d.next()
		if next == nil {
			return
		}
		*line = line.through(*next)
		scan.take('\n')
		scan.line(next.rest())
	}
}

// objectScan finds the end of an object that follows an ID. A quote opens a text only where a key or a value starts,
// so it can also be part of a plain value.
type objectScan struct {
	open    bool
	lines   bool // a line has ended in the object, outside of a text
	quote   byte
	before  byte // the last character that is no space
	escaped bool
}

func (s *objectScan) line(text string) {
	if !s.open {
		s.quote, s.before = 0, 0
	}
	for i := range len(text) {
		if !s.open && s.quote == 0 && text[i] == '{' && i > 1 && text[i-1] == '@' && text[i-2] != ' ' {
			s.open, s.before = true, '{'
			continue
		}
		s.take(text[i])
	}
}

func (s *objectScan) take(b byte) {
	switch {
	case s.escaped:
		s.escaped = false
	case s.quote == '"' && b == '\\':
		s.escaped = true
	case s.quote != 0:
		if b == s.quote {
			s.quote = 0
		}
	case !s.open:
		if b == '"' {
			s.quote = b
		}
	case (b == '"' || b == '\'') && strings.IndexByte("{:,\n", s.before) >= 0:
		s.quote = b
	case b == '}':
		s.open = false
	case b == '\n':
		s.lines, s.before = true, b
	case b != ' ' && b != '\t' && b != '\r':
		s.before = b
	}
}

var (
	fieldOfLine   = regexp.MustCompile("^[^\\s,}\"'\\[{][^,}\\n]*")
	fieldOnItsOwn = regexp.MustCompile("^[^\\s,}\"'\\[{][^}\\n]*")
	blankToEnd    = regexp.MustCompile(`^[ \t\r]*\n`)
)

// fieldValues says which values an object can have.
type fieldValues int

const (
	onlyScalars fieldValues = iota
	allValues               // also lists and what takes the lines below a key, which are marked as unread
)

// readFields reads the object that follows a node, an edge or a card. Commas are between its fields, or line ends
// when it has more than one line.
func readFields(c *cursor, values fieldValues) ([]setting, error) {
	if !c.take("{") {
		return nil, c.unexpected()
	}
	plain := fieldOfLine
	scan := objectScan{open: true, before: '{'}
	for rest := c.rest(); scan.open && !scan.lines && rest != ""; rest = rest[1:] {
		scan.take(rest[0])
	}
	if scan.lines {
		plain = fieldOnItsOwn
	}
	var fields []setting
	for {
		c.skipSpace()
		for strings.HasPrefix(c.rest(), "%%") {
			c.takeWhile(func(r rune) bool { return r != '\n' })
			c.skipSpace()
		}
		if c.take("}") {
			return fields, nil
		}
		f := setting{at: c.at}
		key, err := readName(c)
		if err != nil {
			return nil, err
		}
		f.path = []string{key}
		if values == allValues {
			skipped, err := f.skipNested(c)
			if err != nil {
				return nil, err
			}
			if skipped {
				fields = append(fields, f)
				continue
			}
		}
		if blankToEnd.MatchString(c.rest()) {
			fields = append(fields, f)
			continue
		}
		c.skipSpace()
		f.valueAt = c.at
		if m := c.takeMatch(plain); m != nil {
			f.value = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[0]), ","))
		} else if f.value, err = takeString(c); err != nil {
			return nil, err
		}
		if strings.HasPrefix(f.value, "`") && values == onlyScalars {
			return nil, c.src.fail(Unsupported, f.valueAt, f.value)
		}
		fields = append(fields, f)
		c.skipSpace()
		c.take(",")
	}
}

// skipNested skips a list between brackets, or what takes the lines below the key of a field, when there is one.
func (s *setting) skipNested(c *cursor) (skipped bool, err error) {
	first, below, more := strings.Cut(c.rest(), "\n")
	switch text := strings.TrimSpace(first); {
	case strings.HasPrefix(text, "["):
		c.skipSpace()
		err = skipList(c)
	case more && (text == "" || blockText.MatchString(text)):
		at := c.at + offset(len(first)+1)
		for line := range strings.Lines(below) {
			written := newCursor(c.src, at, at+offset(len(line)))
			column := c.src.column(written.at) - c.src.column(s.at)
			item := strings.HasPrefix(written.rest(), "- ")
			if !written.done() && (written.rest()[0] == '}' || column < 0 || column == 0 && !item) {
				break
			}
			s.unread = s.unread || !written.done()
			at += offset(len(line))
		}
		c.at = min(at, c.end)
		return s.unread, nil
	default:
		return false, nil
	}
	s.unread = true
	c.skipSpace()
	c.take(",")
	return true, err
}

// read returns the setting with its value, or the settings of an object.
func (s setting) read(c *cursor) ([]setting, error) {
	if strings.HasPrefix(c.rest(), "{") {
		return readObject(c, s.path)
	}
	err := s.readValue(c)
	return []setting{s}, err
}

func (s *setting) readValue(c *cursor) (err error) {
	switch rest := c.rest(); {
	case strings.HasPrefix(rest, `"`), strings.HasPrefix(rest, "'"):
		s.valueAt = c.at + 1
		s.value, err = takeString(c)
		return err
	case strings.HasPrefix(rest, "["):
		s.unread = true
		return skipList(c)
	}
	s.valueAt = c.at
	s.value = c.takeWhile(func(r rune) bool { return r != ',' && r != '}' && !unicode.IsSpace(r) })
	if s.value == "" {
		return c.unexpected()
	}
	return nil
}
