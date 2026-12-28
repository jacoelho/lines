package mermaid

import (
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type source string

// offset counts bytes from the start of the source.
type offset int

func (s source) fail(r Reason, at offset, text string) *Error {
	return &Error{Reason: r, Line: strings.Count(string(s[:at]), "\n") + 1, Column: s.column(at), Text: text}
}

// column counts the characters from the start of the line, from 1.
func (s source) column(at offset) int {
	before := string(s[:at])
	return utf8.RuneCountInString(before[strings.LastIndexByte(before, '\n')+1:]) + 1
}

// lineAround returns the line that holds at, without the space around it.
func (s source) lineAround(at offset) string {
	line, _, _ := strings.Cut(string(s[at:]), "\n")
	start := strings.LastIndexByte(string(s[:at]), '\n') + 1
	return strings.TrimSpace(string(s[start:at]) + line)
}

// cursor reads one statement of the source from left to right.
type cursor struct {
	src            source
	start, at, end offset
}

// newCursor covers the source between two offsets, without the space at both ends.
func newCursor(src source, start, end offset) cursor {
	text := string(src[start:end])
	start += offset(len(text) - len(strings.TrimLeftFunc(text, unicode.IsSpace)))
	end = max(start, end-offset(len(text)-len(strings.TrimRightFunc(text, unicode.IsSpace))))
	return cursor{src: src, start: start, at: start, end: end}
}

func (c *cursor) rest() string      { return string(c.src[c.at:c.end]) }
func (c *cursor) statement() string { return string(c.src[c.start:c.end]) }
func (c *cursor) done() bool        { return c.at >= c.end }

// unexpected reports what stands at the cursor as an error in the grammar.
func (c *cursor) unexpected() *Error { return c.src.fail(Syntax, c.at, c.rest()) }

// unsupported reports what stands at the cursor as Mermaid that is not supported.
func (c *cursor) unsupported() *Error { return c.src.fail(Unsupported, c.at, c.rest()) }

// refuse reports the whole statement as one that is not supported.
func (c *cursor) refuse() *Error { return c.src.fail(Unsupported, c.start, c.statement()) }

func (c *cursor) takeBytes(n int) string {
	text := c.rest()[:n]
	c.at += offset(n)
	return text
}

func (c *cursor) takeByte() byte {
	return c.takeBytes(1)[0]
}

func (c cursor) through(last cursor) cursor {
	c.end = last.end
	return c
}

func (c *cursor) takeRest() string {
	return c.takeBytes(len(c.rest()))
}

func (c *cursor) nextStatement() {
	c.skipSpace()
	c.start = c.at
}

func (c cursor) whole() cursor {
	c.at = c.start
	return c
}

func (c *cursor) invalidStatement() *Error {
	return c.src.fail(Syntax, c.start, c.statement())
}

func (c *cursor) skipSpace() {
	rest := c.rest()
	c.at += offset(len(rest) - len(strings.TrimLeftFunc(rest, unicode.IsSpace)))
}

func (c *cursor) take(token string) bool {
	if !strings.HasPrefix(c.rest(), token) {
		return false
	}
	c.at += offset(len(token))
	return true
}

// takeWord takes a keyword that ends at a space or at the end of the statement, and the space after it.
func (c *cursor) takeWord(word string) bool {
	rest, found := strings.CutPrefix(c.rest(), word)
	next, _ := utf8.DecodeRuneInString(rest)
	if !found || rest != "" && !unicode.IsSpace(next) {
		return false
	}
	c.at += offset(len(word))
	c.skipSpace()
	return true
}

func (c *cursor) takeWhile(accept func(rune) bool) string {
	rest := c.rest()
	n := strings.IndexFunc(rest, func(r rune) bool { return !accept(r) })
	if n < 0 {
		n = len(rest)
	}
	return c.takeBytes(n)
}

func (c *cursor) takeMatch(p *regexp.Regexp) []string {
	m := p.FindStringSubmatch(c.rest())
	if m != nil {
		c.at += offset(len(m[0]))
	}
	return m
}

// takeUntil takes the text before the closing token, and the token.
func (c *cursor) takeUntil(closing string) (text string, found bool) {
	text, _, found = strings.Cut(c.rest(), closing)
	if found {
		c.at += offset(len(text) + len(closing))
	}
	return text, found
}

// takeQuoted takes a text between double quotes when one starts here.
func (c *cursor) takeQuoted() (text string, found bool, err error) {
	open := *c
	if !c.take(`"`) {
		return "", false, nil
	}
	text, closed := c.takeUntil(`"`)
	if !closed {
		return "", false, open.unexpected()
	}
	if strings.HasPrefix(text, "`") {
		return "", false, c.src.fail(Unsupported, open.at, `"`+text+`"`)
	}
	return label(text), true, nil
}

func (c *cursor) expectOnlyComment(literal *regexp.Regexp) error {
	if _, err := c.dropComment(literal); err != nil {
		return err
	}
	return c.expectEnd()
}

// beforeComment is the literal of a kind where %% is text only between quotes.
var beforeComment = regexp.MustCompile(`^(?:"[^"]*"|[^"%]|%[^%])*`)

// dropComment ends a statement before the %% that follows its text, and reports whether there was one. In what the
// given pattern matches at the start of the statement, %% is text. It refuses a directive there, which would otherwise be
// lost as a comment.
func (c *cursor) dropComment(literal *regexp.Regexp) (dropped bool, err error) {
	text := *c
	if !strings.Contains(c.rest(), "%%") {
		return false, nil
	}
	text.takeMatch(literal)
	written, comment, found := strings.Cut(text.rest(), "%%")
	if !found {
		return false, nil
	}
	end := text.at + offset(len(written))
	if strings.HasPrefix(comment, "{") {
		return false, c.src.fail(Unsupported, end, "%%"+comment)
	}
	*c = newCursor(c.src, c.at, end)
	return true, nil
}

var wholeCode = regexp.MustCompile(`^#\w+;`)

// atRemark reports whether the rest is a comment in a kind where one also starts with a single sign.
func (c *cursor) atRemark() bool {
	rest := c.rest()
	if strings.HasPrefix(rest, "#") {
		return !wholeCode.MatchString(rest)
	}
	return strings.HasPrefix(rest, "%") && !strings.HasPrefix(rest, "%{") && !strings.HasPrefix(rest, "%%{")
}

func (c *cursor) expectEnd() error {
	c.skipSpace()
	if !c.done() {
		return c.unexpected()
	}
	return nil
}

var (
	lineBreak = regexp.MustCompile(`(?i)[ \t]*<br[ \t]*/?>[ \t]*`)
	charCode  = regexp.MustCompile(`#(\w+);`)
)

// label turns written text into the text to draw: <br> starts a line and #quot; or #35; is a character.
func label(written string) string {
	text := strings.TrimSpace(written)
	if strings.Contains(text, "<") {
		text = lineBreak.ReplaceAllString(text, "\n")
	}
	return characters(text)
}

// characters replaces codes such as #quot; and #35; by their characters.
func characters(text string) string {
	if !strings.Contains(text, "#") {
		return text
	}
	return charCode.ReplaceAllStringFunc(text, func(code string) string {
		if character, ok := decode(code); ok {
			return character
		}
		return code
	})
}

func decode(code string) (character string, ok bool) {
	name := code[1 : len(code)-1]
	entity := "&" + name + ";"
	if name[0] >= '0' && name[0] <= '9' {
		entity = "&#" + name + ";"
	}
	character = html.UnescapeString(entity)
	if len(character) > 1 && strings.HasSuffix(character, ";") {
		// Only the start of the name is a character, as in §ion;.
		return "", false
	}
	return character, true
}

// nesting says whether a semicolon inside quotes, brackets or bars belongs to the text there.
type nesting int

const (
	flatText nesting = iota
	nestedText
)

// split cuts a line into statements at its semicolons.
func (c cursor) split(n nesting) []cursor {
	var parts []cursor
	text := c.rest()
	start, depth := 0, 0
	var quoted, barred bool
	cut := func(end int) {
		if part := newCursor(c.src, c.at+offset(start), c.at+offset(end)); !part.done() {
			parts = append(parts, part)
		}
	}
	for i := range len(text) {
		switch b := text[i]; {
		case b == ';':
			if quoted || barred || depth > 0 || endsCharCode(text[start:i+1]) {
				continue
			}
			cut(i)
			start = i + 1
		case n == flatText:
		case b == '"':
			quoted = !quoted
		case quoted:
		case b == '|':
			barred = !barred
		case b == '[' || b == '(' || b == '{':
			depth++
		case (b == ']' || b == ')' || b == '}') && depth > 0:
			depth--
		}
	}
	cut(len(text))
	return parts
}

var (
	lastCharCode   = regexp.MustCompile(`#\w+;$`)
	styleStatement = regexp.MustCompile(`^\s*(style|classDef|linkStyle)\s`)
)

// endsCharCode tells #35; from a colour at the end of a style, such as #900;.
func endsCharCode(text string) bool {
	code := lastCharCode.FindString(text[max(0, strings.LastIndexByte(text, '#')):])
	if code == "" || styleStatement.MatchString(text) {
		return false
	}
	_, ok := decode(code)
	return ok
}
