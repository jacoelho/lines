package mermaid

import (
	"cmp"
	"regexp"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/diagram/packet"
)

const packetBitsPerRow = "config.packet.bitsPerRow"

var (
	packetOrder = choice[packet.Order]{
		name:   "config.packet.bitOrder",
		values: map[string]packet.Order{"ascending": packet.Ascending, "descending": packet.Descending},
	}
	packetNumbers = choice[packet.Numbers]{
		name:   "config.packet.showBits",
		values: map[string]packet.Numbers{"true": packet.NumbersShown, "false": packet.NumbersHidden},
	}
)

var packetGrammar = grammar{
	read: readPacket, section: "packet", looks: []string{"rowHeight", "bitWidth", "paddingX", "paddingY"},
	accepts: func(s setting) bool {
		if packetOrder.accepts(s) || packetNumbers.accepts(s) {
			return true
		}
		_, found := bitsPerRow(s)
		return found
	},
}

var (
	// packetField is a statement up to the end of its label, where %% is text.
	packetField = regexp.MustCompile(`^[^"'%]*(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')?`)
	wholeNumber = regexp.MustCompile(`^(?:0|[1-9]\d*)\b`)
)

// mostPacketBits is above every packet that can be drawn.
const mostPacketBits = 1_000_000_000

// bitsPerRow returns the value of a setting that is a usable number of bits in a row.
func bitsPerRow(s setting) (bits int, found bool) {
	bits, err := strconv.Atoi(s.value)
	return bits, s.name() == packetBitsPerRow && err == nil && bits >= 1 && bits <= packet.MaxBitsPerRow
}

func readPacket(doc document) (diagram.Diagram, error) {
	d := packet.Diagram{Order: packetOrder.lastOf(doc.settings), Numbers: packetNumbers.lastOf(doc.settings)}
	for _, s := range doc.settings {
		if bits, found := bitsPerRow(s); found {
			d.BitsPerRow = bits
		}
	}
	var title string
	bits := 0
	header := doc.afterKind
	header.skipSpace()
	header.start = header.at
	for line := &header; line != nil; line = doc.next() {
		if found, err := doc.readAccessible(line); err != nil {
			return nil, err
		} else if found {
			continue
		}
		if _, err := line.dropComment(packetField); err != nil {
			return nil, err
		}
		if line.done() {
			continue
		}
		if line.takeWord("title") {
			title = label(line.rest())
			continue
		}
		f, err := readPacketField(line, bits)
		if err != nil {
			return nil, err
		}
		d.Fields = append(d.Fields, f)
		bits += f.Bits
	}
	d.Title, d.Accessible = cmp.Or(title, doc.title), doc.accessible
	return d, nil
}

// readPacketField reads a field that must start at the given bit.
func readPacketField(c *cursor, next int) (packet.Field, error) {
	var f packet.Field
	start := *c
	counted := c.take("+")
	first, err := readBits(c)
	if err != nil {
		return f, err
	}
	switch {
	case counted && first == 0, !counted && first != next:
		return f, start.unexpected()
	case counted:
		f.Bits = first
	default:
		f.Bits = 1
		c.skipSpace()
		if !c.take("-") {
			break
		}
		c.skipSpace()
		end := *c
		last, err := readBits(c)
		if err != nil {
			return f, err
		}
		if last < first {
			return f, end.unexpected()
		}
		f.Bits = last - first + 1
	}
	c.skipSpace()
	if !c.take(":") {
		return f, c.unexpected()
	}
	c.skipSpace()
	written, err := takePieString(c)
	if err != nil {
		return f, err
	}
	f.Label = label(written)
	return f, c.expectEnd()
}

func readBits(c *cursor) (int, error) {
	start := *c
	written := c.takeMatch(wholeNumber)
	if written == nil {
		return 0, start.unexpected()
	}
	bits, err := strconv.Atoi(written[0])
	if err != nil || bits > mostPacketBits {
		return 0, start.unsupported()
	}
	return bits, nil
}
