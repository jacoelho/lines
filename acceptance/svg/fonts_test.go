package svg_test

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/jacoelho/lines/diagram/flowchart"
	"github.com/jacoelho/lines/render/svg"
)

func TestFontNameWithAnApostropheStaysOneName(t *testing.T) {
	renamed := bytes.Clone(goregular.TTF)
	entry := bytes.Index(renamed, []byte("name"))
	start := binary.BigEndian.Uint32(renamed[entry+8:])
	names := renamed[start : start+binary.BigEndian.Uint32(renamed[entry+12:])]
	copy(names, bytes.ReplaceAll(bytes.ReplaceAll(names, []byte("Go"), []byte("G'")), []byte("\x00G\x00o"), []byte("\x00G\x00'")))
	d := flowchart.Diagram{Nodes: []flowchart.Node{{ID: "n"}}}
	im, err := svg.Render(t.Context(), d, svg.Options{Fonts: [][]byte{renamed}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `font-family="&#39;G\&#39;&#39;, `; !strings.Contains(string(im.Data), want) {
		t.Errorf("the image starts with %.300s, want %s", im.Data, want)
	}
}
