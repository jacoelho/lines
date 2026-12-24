package terminal

import "github.com/jacoelho/lines/diagram"

// Lines by arms: up 1, down 2, left 4, right 8.
const (
	light  = " │││─┘┐┤─└┌├─┴┬┼"
	heavy  = " ┃┃┃━┛┓┫━┗┏┣━┻┳╋"
	curved = " │││─╯╮┤─╰╭├─┴┬┼"
)

// Signs of a line's end that point somewhere are listed for up, down, left and right.
var (
	unicodeMarkers = map[diagram.Marker]string{
		diagram.ArrowMarker: "▲▼◀▶", diagram.TriangleMarker: "△▽◁▷", diagram.CircleMarker: "○", diagram.CrossMarker: "×",
		diagram.FilledDiamondMarker: "◆", diagram.OpenDiamondMarker: "◇",
	}
	asciiMarkers = map[diagram.Marker]string{
		diagram.ArrowMarker: "^v<>", diagram.TriangleMarker: "AV{}", diagram.CircleMarker: "o", diagram.CrossMarker: "x",
		diagram.FilledDiamondMarker: "*", diagram.OpenDiamondMarker: "O",
	}

	unicodeSigns = map[diagram.Shape]string{
		diagram.Stadium: "⬭", diagram.Subroutine: "▥", diagram.Cylinder: "⌭", diagram.Circle: "○", diagram.Diamond: "◇",
		diagram.Hexagon: "⬡", diagram.Parallelogram: "▱",
	}
	asciiSigns = map[diagram.Shape]string{
		diagram.Stadium: "()", diagram.Subroutine: "||", diagram.Cylinder: "(=)", diagram.Circle: "(o)", diagram.Diamond: "<>",
		diagram.Hexagon: "{}", diagram.Parallelogram: "//",
	}
)
