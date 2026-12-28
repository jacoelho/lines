package mermaid

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/railroad"
	"github.com/jacoelho/lines/internal/limit"
)

// railroadNotation is one of the ways to write a grammar. Its patterns match at the start of a text.
type railroadNotation struct {
	blank, name, text *regexp.Regexp
	sign              *regexp.Regexp // between a name and its expression
	special           *regexp.Regexp // with the text to show as its group, nil for none
	brackets          string         // that open a part of an expression
	or                string         // between the expressions of a choice
	expression        func(*railroadReader) (railroad.Expression, error)
	item              func(*railroadReader) (railroad.Expression, error) // of a sequence
}

const (
	railroadBlank    = `^(?:\s+|%%\{(?s:.*?)\}%%|%%[^\n]*`
	railroadComment  = `|/\*(?s:.*?)\*/`
	railroadName     = `^[A-Za-z_][A-Za-z0-9_-]*`
	railroadStrings  = `^(?:"((?s:[^"\\]|\\.)*)"|'((?s:[^'\\]|\\.)*)')`
	railroadAnything = "any character"
)

var (
	// railroadEBNF reads the notations of the W3C and of ISO 14977.
	railroadEBNF = railroadNotation{
		blank: regexp.MustCompile(railroadBlank + railroadComment + `|\(\*(?s:.*?)\*\))`),
		name:  regexp.MustCompile(railroadName), text: regexp.MustCompile(railroadStrings), sign: regexp.MustCompile(`^(?:::)?=`),
		special: regexp.MustCompile(`^\?(\s*[^?\s;][^?;]*)\?`), brackets: "([{", or: "|",
		expression: (*railroadReader).choice, item: (*railroadReader).itemOfEBNF,
	}
	// railroadABNF reads the notation of RFC 5234, in which a semicolon with a text after it starts a comment.
	railroadABNF = railroadNotation{
		blank: regexp.MustCompile(railroadBlank + `|;[ \t\r]*\S[^\n]*)`),
		name:  regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*`), text: regexp.MustCompile(`^"([^"]*)"`), sign: regexp.MustCompile(`^=`),
		special: regexp.MustCompile(`^(%[xXdDbB][0-9A-Fa-f]+(?:[-.][0-9A-Fa-f]+)*)`), brackets: "([", or: "/",
		expression: (*railroadReader).choice, item: (*railroadReader).itemOfABNF,
	}
	railroadPEG = railroadNotation{
		blank: regexp.MustCompile(railroadBlank + `|#[^\n]*)`),
		name:  regexp.MustCompile(railroadName), text: regexp.MustCompile(railroadStrings), sign: regexp.MustCompile(`^<-`),
		special: regexp.MustCompile(`^(\.)`), brackets: "(", or: "/",
		expression: (*railroadReader).choice, item: (*railroadReader).itemOfPEG,
	}
	// railroadCalls writes each expression as the call of a function.
	railroadCalls = railroadNotation{
		blank: regexp.MustCompile(railroadBlank + railroadComment + ")"),
		name:  regexp.MustCompile(railroadName), text: regexp.MustCompile(railroadStrings), sign: regexp.MustCompile(`^=`),
		expression: (*railroadReader).call,
	}

	railroadEscape = regexp.MustCompile(`(?s)\\.`)
	railroadCount  = regexp.MustCompile(`^(?:(\d*)\*(\d*)|(\d+))`)
)

var railroadLooks = []string{
	"compactMode", "padding", "verticalSeparation", "horizontalSeparation", "arcRadius", "showMarkers", "markerRadius", "strokeWidth",
	"terminalFill", "terminalStroke", "terminalTextColor", "nonTerminalFill", "nonTerminalStroke", "nonTerminalTextColor", "lineColor",
	"markerFill", "commentFill", "commentStroke", "commentTextColor", "specialFill", "specialStroke", "ruleNameColor",
}

func railroadGrammar(n railroadNotation) grammar {
	return grammar{section: "railroad", looks: railroadLooks, read: func(doc document) (diagram.Diagram, error) { return readRailroad(doc, n) }}
}

// railroadReader reads all the text after the keyword as one statement, because a rule can take several lines.
type railroadReader struct {
	cursor
	railroadNotation
	levels int
	ahead  bool // in what only looks ahead, which is shown as it is written
}

func readRailroad(doc document, n railroadNotation) (diagram.Diagram, error) {
	d := railroad.Diagram{}
	r := railroadReader{cursor: newCursor(doc.src, doc.afterKind.at, offset(len(doc.src))), railroadNotation: n}
	title, err := r.head(&doc)
	if err != nil {
		return nil, err
	}
	for !r.done() {
		rule, err := r.rule()
		if err != nil {
			return nil, err
		}
		d.Rules = append(d.Rules, rule)
		if err := r.skip(); err != nil {
			return nil, err
		}
	}
	if len(d.Rules) == 0 {
		return nil, doc.src.fail(Syntax, doc.afterKind.start, doc.kind)
	}
	d.Title, d.Accessible = cmp.Or(title, doc.title), doc.accessible
	return d, nil
}

// head reads the titles and the description before the first rule.
func (r *railroadReader) head(doc *document) (title string, err error) {
	for {
		if err := r.skip(); err != nil {
			return "", err
		}
		for len(doc.body) > 0 && doc.body[0].start <= r.at {
			doc.next()
		}
		line := lineFrom(r.src, r.at)
		found, err := doc.readAccessible(&line)
		if err != nil {
			return "", err
		}
		if !found {
			if !line.takeWord("title") || r.sign.MatchString(line.rest()) {
				return title, nil
			}
			if _, err := line.dropComment(beforeComment); err != nil {
				return "", err
			}
			if title = line.rest(); len(title) > 1 && (title[0] == '"' || title[0] == '\'') && title[len(title)-1] == title[0] {
				title = title[1 : len(title)-1]
			}
			title = label(title)
		}
		r.at = r.end
		if len(doc.body) > 0 {
			r.at = min(r.end, doc.body[0].start)
		}
	}
}

// unexpected reports the line from the cursor on, because the statement can be long.
func (r *railroadReader) unexpected() *Error {
	line, _, _ := strings.Cut(r.rest(), "\n")
	return r.src.fail(Syntax, r.at, strings.TrimSpace(line))
}

// skip takes blanks and comments. It refuses a directive after other text, which would otherwise be lost as a comment.
func (r *railroadReader) skip() error {
	for {
		start := r.at
		if r.takeMatch(r.blank) == nil {
			return nil
		}
		if strings.HasPrefix(string(r.src[start:]), "%%{") && !strings.HasPrefix(r.src.lineAround(start), "%%{") {
			return r.src.fail(Unsupported, start, string(r.src[start:r.at]))
		}
	}
}

// expect takes a sign after blanks.
func (r *railroadReader) expect(sign string) error {
	if err := r.skip(); err != nil {
		return err
	}
	if !r.take(sign) {
		return r.unexpected()
	}
	return nil
}

func (r *railroadReader) rule() (railroad.Rule, error) {
	start := *r
	name := r.takeMatch(r.name)
	if name == nil || r.or == "" && railroadCall(name[0]) {
		return railroad.Rule{}, start.unexpected()
	}
	if err := r.skip(); err != nil {
		return railroad.Rule{}, err
	}
	if r.takeMatch(r.sign) == nil {
		return railroad.Rule{}, r.unexpected()
	}
	expr, err := r.expression(r)
	if err != nil {
		return railroad.Rule{}, err
	}
	return railroad.Rule{Name: name[0], Expr: expr}, r.expect(";")
}

// enter counts the levels of a part in brackets, which is read by recursion.
func (r *railroadReader) enter() error {
	r.levels++
	return limit.Check(diagram.Levels, r.levels, railroad.MaxLevels)
}

func (r *railroadReader) choice() (railroad.Expression, error) {
	if err := r.enter(); err != nil {
		return nil, err
	}
	var all railroad.Choice
	for {
		one, err := r.sequence()
		if err != nil {
			return nil, err
		}
		all = append(all, one)
		if !r.take(r.or) {
			break
		}
	}
	r.levels--
	if len(all) == 1 {
		return all[0], nil
	}
	return all, nil
}

// sequence reads items up to a sign that ends them, and the blanks before it.
func (r *railroadReader) sequence() (railroad.Expression, error) {
	var all railroad.Sequence
	for {
		if err := r.skip(); err != nil {
			return nil, err
		}
		item, err := r.item(r)
		if err != nil {
			return nil, err
		}
		all = append(all, item)
		if err := r.skip(); err != nil {
			return nil, err
		}
		if r.or == "|" && r.take(",") {
			continue
		}
		if r.done() || strings.ContainsAny(r.rest()[:1], ";)]}"+r.or) {
			break
		}
	}
	if len(all) == 1 {
		return all[0], nil
	}
	return all, nil
}

// primary reads a text, a name, a special expression or a part in brackets.
func (r *railroadReader) primary() (railroad.Expression, error) {
	if m := r.takeMatch(r.text); m != nil {
		text := strings.Join(m[1:], "")
		if len(m) > 2 {
			text = unescapeRailroad(text)
		}
		return railroad.Terminal{Text: characters(text)}, nil
	}
	if m := r.takeMatch(r.name); m != nil {
		return railroad.Nonterminal{Name: m[0]}, nil
	}
	start := r.at
	if m := r.takeMatch(r.special); m != nil {
		if m[1] == "." {
			return railroad.Special{Text: railroadAnything}, nil
		}
		text := label(m[1])
		if strings.TrimSpace(text) == "" {
			return nil, r.src.fail(Unsupported, start, m[0])
		}
		return railroad.Special{Text: text}, nil
	}
	if r.done() || !strings.Contains(r.brackets, r.rest()[:1]) {
		return nil, r.unexpected()
	}
	open := r.rest()[:1]
	r.take(open)
	inner, err := r.choice()
	if err != nil {
		return nil, err
	}
	closing := ")"
	switch open {
	case "[":
		inner, closing = railroad.Repeat{Expr: inner, Max: 1}, "]"
	case "{":
		inner, closing = railroad.Repeat{Expr: inner}, "}"
	}
	if err := r.expect(closing); err != nil {
		return nil, err
	}
	return inner, nil
}

func unescapeRailroad(text string) string {
	return railroadEscape.ReplaceAllStringFunc(text, func(escaped string) string {
		switch escaped {
		case `\n`:
			return "\n"
		case `\r`:
			return "\r"
		case `\t`:
			return "\t"
		}
		return escaped[1:]
	})
}

// suffix takes one of ?, * and +, and returns what it makes of an expression.
func (r *railroadReader) suffix(e railroad.Expression) (repeated railroad.Expression, found bool) {
	switch {
	case r.take("?"):
		return railroad.Repeat{Expr: e, Max: 1}, true
	case r.take("*"):
		return railroad.Repeat{Expr: e}, true
	case r.take("+"):
		return railroad.Repeat{Expr: e, Min: 1}, true
	}
	return e, false
}

// itemOfEBNF reads a primary and the signs after it. A question mark after a blank can also start a special expression,
// which is the next item.
func (r *railroadReader) itemOfEBNF() (railroad.Expression, error) {
	e, err := r.primary()
	if err != nil {
		return nil, err
	}
	for {
		touching := r.at
		if err := r.skip(); err != nil {
			return nil, err
		}
		if r.at > touching && r.special.MatchString(r.rest()) {
			return e, nil
		}
		var found bool
		if e, found = r.suffix(e); found {
			continue
		}
		if !r.take("-") {
			return e, nil
		}
		if err := r.skip(); err != nil {
			return nil, err
		}
		start := r.at
		if _, err := r.primary(); err != nil {
			return nil, err
		}
		e = railroad.Sequence{e, railroad.Special{Text: "except " + r.written(start)}}
	}
}

func (r *railroadReader) itemOfABNF() (railroad.Expression, error) {
	start := *r
	m := r.takeMatch(railroadCount)
	if m == nil {
		return r.primary()
	}
	least, most := cmp.Or(m[1], m[3], "0"), cmp.Or(m[2], m[3])
	var repeat railroad.Repeat
	var err error
	if repeat.Min, err = strconv.Atoi(least); err != nil {
		return nil, r.src.fail(Unsupported, start.at, m[0])
	}
	if most != "" {
		if repeat.Max, err = strconv.Atoi(most); err != nil || repeat.Max == 0 || repeat.Max < repeat.Min {
			return nil, r.src.fail(Unsupported, start.at, m[0])
		}
	}
	if err := r.skip(); err != nil {
		return nil, err
	}
	if repeat.Expr, err = r.primary(); err != nil {
		return nil, err
	}
	if repeat.Min == 1 && repeat.Max == 1 {
		return repeat.Expr, nil
	}
	return repeat, nil
}

// itemOfPEG reads a primary with at most one sign before it and one after it. What only looks ahead becomes a special
// expression, because the input does not go on there.
func (r *railroadReader) itemOfPEG() (railroad.Expression, error) {
	start := r.at
	inside, ahead := r.ahead, r.take("!") || r.take("&")
	if err := r.skip(); err != nil {
		return nil, err
	}
	r.ahead = inside || ahead
	e, err := r.primary()
	if err != nil {
		return nil, err
	}
	r.ahead = inside
	end := r.at
	if err := r.skip(); err != nil {
		return nil, err
	}
	e, found := r.suffix(e)
	if found {
		end = r.at
	}
	if ahead && !inside {
		part := *r
		part.at = end
		return railroad.Special{Text: part.written(start)}, nil
	}
	return e, nil
}

// written returns what stands between a place and the cursor, with one blank for each run of blanks and comments.
func (r *railroadReader) written(from offset) string {
	part := *r
	part.at, part.end = from, r.at
	var b strings.Builder
	for !part.done() {
		start := part.at
		if part.takeMatch(part.blank) != nil {
			if !strings.HasSuffix(b.String(), " ") {
				b.WriteByte(' ')
			}
			continue
		}
		if part.takeMatch(part.text) == nil && part.takeMatch(part.name) == nil {
			part.at++
		}
		b.WriteString(string(part.src[start:part.at]))
	}
	return characters(b.String())
}

func railroadCall(name string) bool {
	switch name {
	case "terminal", "nonterminal", "special", "sequence", "choice", "optional", "oneOrMore", "zeroOrMore":
		return true
	}
	return false
}

func (r *railroadReader) call() (railroad.Expression, error) {
	if err := r.enter(); err != nil {
		return nil, err
	}
	if err := r.skip(); err != nil {
		return nil, err
	}
	start := *r
	name := r.takeMatch(r.name)
	if name == nil || !railroadCall(name[0]) {
		return nil, start.unexpected()
	}
	if err := r.expect("("); err != nil {
		return nil, err
	}
	read := r.wrapped
	switch name[0] {
	case "terminal", "nonterminal", "special":
		read = r.leaf
	case "sequence", "choice":
		read = r.list
	}
	e, err := read(name[0])
	if err != nil {
		return nil, err
	}
	if err := r.expect(")"); err != nil {
		return nil, err
	}
	r.levels--
	return e, nil
}

func (r *railroadReader) leaf(name string) (railroad.Expression, error) {
	if err := r.skip(); err != nil {
		return nil, err
	}
	start := *r
	m := r.takeMatch(r.text)
	if m == nil {
		return nil, r.unexpected()
	}
	text := unescapeRailroad(m[1] + m[2])
	if name == "terminal" {
		return railroad.Terminal{Text: characters(text)}, nil
	}
	if text = label(text); strings.TrimSpace(text) == "" {
		return nil, r.src.fail(Unsupported, start.at, m[0])
	}
	if name == "special" {
		return railroad.Special{Text: text}, nil
	}
	return railroad.Nonterminal{Name: text}, nil
}

func (r *railroadReader) wrapped(name string) (railroad.Expression, error) {
	e, err := r.call()
	if err != nil {
		return nil, err
	}
	repeat := railroad.Repeat{Expr: e}
	switch name {
	case "optional":
		repeat.Max = 1
	case "oneOrMore":
		repeat.Min = 1
	}
	return repeat, nil
}

func (r *railroadReader) list(name string) (railroad.Expression, error) {
	var all []railroad.Expression
	for {
		e, err := r.call()
		if err != nil {
			return nil, err
		}
		all = append(all, e)
		if err := r.skip(); err != nil {
			return nil, err
		}
		if !r.take(",") {
			break
		}
	}
	switch {
	case len(all) == 1:
		return all[0], nil
	case name == "sequence":
		return railroad.Sequence(all), nil
	}
	return railroad.Choice(all), nil
}
