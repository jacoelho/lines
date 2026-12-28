package mermaid

import (
	"encoding/json/jsontext"
	"errors"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/usecase"
	"github.com/jacoelho/lines/internal/limit"
)

const (
	mostTableLevels = 100     // objects and lists inside each other
	mostTableBytes  = 500_000 // of the values with their whole paths, which repeat the keys around each value
)

// tableValue is a JSON value with its keys in the order of the text.
type tableValue struct {
	kind    jsontext.Kind // '{' and '[' for one that holds others
	written string        // of a value that holds none
	keys    []string
	held    []tableValue
}

// takeTable reads the JSON object at the cursor, and leaves the cursor behind it in the line of its end.
func (d *document) takeTable(c *cursor) ([]usecase.Row, error) {
	if !strings.HasPrefix(c.rest(), "{") {
		return nil, c.unexpected()
	}
	decoder := jsontext.NewDecoder(strings.NewReader(string(c.src[c.at:])), jsontext.AllowDuplicateNames(true))
	value, err := readTableValue(decoder, 1)
	if syntax, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		at := c.at + offset(syntax.ByteOffset)
		line, _, _ := strings.Cut(string(c.src[at:]), "\n")
		return nil, c.src.fail(Syntax, at, line)
	}
	if err != nil {
		return nil, err
	}
	if err := limit.Check(diagram.InputBytes, value.bytes(0), mostTableBytes); err != nil {
		return nil, err
	}
	end := c.at + offset(decoder.InputOffset())
	for len(d.body) > 0 && d.body[0].start < end {
		*c = c.through(*d.next())
	}
	c.at = end
	return value.rows("", nil), nil
}

func readTableValue(decoder *jsontext.Decoder, depth int) (tableValue, error) {
	if err := limit.Check(diagram.Levels, depth, mostTableLevels); err != nil {
		return tableValue{}, err
	}
	token, err := decoder.ReadToken()
	if err != nil {
		return tableValue{}, err
	}
	v := tableValue{kind: token.Kind(), written: token.String()}
	switch v.kind {
	case '{':
		places := map[string]int{}
		for decoder.PeekKind() != '}' {
			key, err := decoder.ReadToken()
			if err != nil {
				return v, err
			}
			name := key.String()
			held, err := readTableValue(decoder, depth+1)
			if err != nil {
				return v, err
			}
			if i, again := places[name]; again {
				v.held[i] = held
				continue
			}
			places[name] = len(v.keys)
			v.keys, v.held = append(v.keys, characters(name)), append(v.held, held)
		}
		_, err = decoder.ReadToken()
	case '[':
		for decoder.PeekKind() != ']' {
			held, err := readTableValue(decoder, depth+1)
			if err != nil {
				return v, err
			}
			v.held = append(v.held, held)
		}
		_, err = decoder.ReadToken()
	case '"':
		v.written = characters(v.written)
	}
	return v, err
}

// bytes counts the values inside, each with a path below one of a length.
func (v tableValue) bytes(path int) int {
	if len(v.held) == 0 {
		return path + len(v.written)
	}
	total := 0
	for i, held := range v.held {
		inner := path
		if v.kind == '{' {
			inner += len(v.keys[i]) + 1
		}
		total += held.bytes(inner)
	}
	return total
}

func (v tableValue) single() bool { return v.kind != '{' && v.kind != '[' }

// rows appends a row for each value inside another one, with a path such as items[0].name. A list of single values has
// its path in the first of its rows only.
func (v tableValue) rows(path string, rows []usecase.Row) []usecase.Row {
	switch {
	case v.single():
		return append(rows, usecase.Row{Path: path, Value: v.written})
	case len(v.held) == 0:
		return append(rows, usecase.Row{Path: path, Value: map[jsontext.Kind]string{'{': "{}", '[': "[]"}[v.kind]})
	case v.kind == '{':
		for i, held := range v.held {
			inner := v.keys[i]
			if path != "" {
				inner = path + "." + inner
			}
			rows = held.rows(inner, rows)
		}
		return rows
	}
	list := true
	for _, held := range v.held {
		list = list && held.single()
	}
	for i, held := range v.held {
		switch {
		case !list:
			rows = held.rows(path+"["+strconv.Itoa(i)+"]", rows)
		case i > 0:
			rows = held.rows("", rows)
		default:
			rows = held.rows(path, rows)
		}
	}
	return rows
}
