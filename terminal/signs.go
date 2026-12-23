package terminal

import "github.com/jacoelho/lines"

// Lines by arms: up 1, down 2, left 4, right 8.
const (
	light  = " │││─┘┐┤─└┌├─┴┬┼"
	heavy  = " ┃┃┃━┛┓┫━┗┏┣━┻┳╋"
	curved = " │││─╯╮┤─╰╭├─┴┬┼"
)

// Signs of a line's end that point somewhere are listed for up, down, left and right.
var (
	unicodeMarkers = map[lines.Marker]string{
		lines.ArrowMarker: "▲▼◀▶", lines.TriangleMarker: "△▽◁▷", lines.CircleMarker: "○", lines.CrossMarker: "×",
		lines.FilledDiamondMarker: "◆", lines.OpenDiamondMarker: "◇",
	}
	asciiMarkers = map[lines.Marker]string{
		lines.ArrowMarker: "^v<>", lines.TriangleMarker: "AV{}", lines.CircleMarker: "o", lines.CrossMarker: "x",
		lines.FilledDiamondMarker: "*", lines.OpenDiamondMarker: "O",
	}

	unicodeSigns = map[lines.Shape]string{
		lines.Stadium: "⬭", lines.Subroutine: "▥", lines.Cylinder: "⌭", lines.Circle: "○", lines.Diamond: "◇",
		lines.Hexagon: "⬡", lines.Parallelogram: "▱",
	}
	asciiSigns = map[lines.Shape]string{
		lines.Stadium: "()", lines.Subroutine: "||", lines.Cylinder: "(=)", lines.Circle: "(o)", lines.Diamond: "<>",
		lines.Hexagon: "{}", lines.Parallelogram: "//",
	}
)
