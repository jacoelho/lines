package mermaid

import (
	"cmp"
	"iter"
	"regexp"
	"strings"
)

var (
	accessibleTitle       = regexp.MustCompile(`^accTitle\s*:\s*`)
	accessibleDescription = regexp.MustCompile(`^accDescr\s*:\s*`)
	accessibleBlock       = regexp.MustCompile(`^accDescr\s*\{\s*`)
)

// titledLines returns the statements other than titles. The title of the document is complete only after the last one.
func (d *document) titledLines(first *cursor, literal *regexp.Regexp) iter.Seq2[*cursor, error] {
	return func(yield func(*cursor, error) bool) {
		title := d.title
		for line, err := range d.statementLines(first, literal) {
			if err != nil {
				yield(nil, err)
				return
			}
			if line.takeWord("title") {
				d.title = cmp.Or(label(line.rest()), title)
				continue
			}
			if !yield(line, nil) {
				return
			}
		}
	}
}

// statementLines returns the statements other than accessible texts, which it stores in the document as it passes them.
func (d *document) statementLines(first *cursor, literal *regexp.Regexp) iter.Seq2[*cursor, error] {
	return func(yield func(*cursor, error) bool) {
		for line := first; line != nil; line = d.next() {
			if found, err := d.readAccessible(line); err != nil {
				yield(nil, err)
				return
			} else if found {
				continue
			}
			if _, err := line.dropComment(literal); err != nil {
				yield(nil, err)
				return
			}
			if !line.done() && !yield(line, nil) {
				return
			}
		}
	}
}

// statements cuts a line at its semicolons and at its comment, and reads accTitle or accDescr, which reach to the end of
// the line. The literal is that of dropComment, and nil for a kind without comments after text.
func (d *document) statements(line *cursor, n nesting, literal *regexp.Regexp) ([]cursor, error) {
	parts := line.split(n)
	for i, rest := range parts {
		rest.end = line.end
		if found, err := d.readAccessible(&rest); found {
			return parts[:i], err
		}
		if literal == nil {
			continue
		}
		dropped, err := parts[i].dropComment(literal)
		if err != nil {
			return nil, err
		}
		if dropped && parts[i].done() {
			return parts[:i], nil
		}
		if dropped {
			return parts[:i+1], nil
		}
	}
	return parts, nil
}

// readAccessible reads accTitle and accDescr, which every kind has where a statement can start. A description between
// braces takes the lines up to the closing brace.
func (d *document) readAccessible(line *cursor) (found bool, err error) {
	if !strings.HasPrefix(line.rest(), "acc") { // most statements, without the cost of the patterns
		return false, nil
	}
	at := line.at
	switch {
	case line.takeMatch(accessibleTitle) != nil:
		d.accessible.Title = label(line.rest())
		return true, nil
	case line.takeMatch(accessibleDescription) != nil:
		d.accessible.Description = label(line.rest())
		return true, nil
	case line.takeMatch(accessibleBlock) == nil:
		return false, nil
	}
	open := *line
	open.at = at
	var lines []string
	for ; line != nil; line = d.next() {
		text, closed := line.takeUntil("}")
		lines = append(lines, strings.TrimSpace(text))
		if closed {
			d.accessible.Description = label(strings.TrimSpace(strings.Join(lines, "\n")))
			line.take(";")
			return true, line.expectEnd()
		}
	}
	return true, open.unexpected()
}
