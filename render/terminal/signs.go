package terminal

import "github.com/jacoelho/lines/diagram"

// Lines by arms: up 1, down 2, left 4, right 8.
const (
	light  = " │││─┘┐┤─└┌├─┴┬┼"
	heavy  = " ┃┃┃━┛┓┫━┗┏┣━┻┳╋"
	curved = " │││─╯╮┤─╰╭├─┴┬┼"
)

var softCorners = []diagram.Shape{diagram.Rounded, diagram.Stadium, diagram.Circle, diagram.Cloud}

// Signs of a line's end that point somewhere are listed for up, down, left and right.
var (
	unicodeMarkers = map[diagram.Marker]string{
		diagram.ArrowMarker: "▲▼◀▶", diagram.TriangleMarker: "△▽◁▷", diagram.CircleMarker: "○", diagram.CrossMarker: "×",
		diagram.FilledDiamondMarker: "◆", diagram.OpenDiamondMarker: "◇", diagram.OpenArrowMarker: "↑↓←→",
	}
	asciiMarkers = map[diagram.Marker]string{
		diagram.ArrowMarker: "^v<>", diagram.TriangleMarker: "AV{}", diagram.CircleMarker: "o", diagram.CrossMarker: "x",
		diagram.FilledDiamondMarker: "*", diagram.OpenDiamondMarker: "O", diagram.OpenArrowMarker: "nu()",
	}
)

// sign marks the shape of a box, because its border is a rectangle.
type sign struct{ unicode, ascii string }

var signs = map[diagram.Shape]sign{
	diagram.Stadium:            {"⬭", "()"},
	diagram.Subroutine:         {"▥", "||"},
	diagram.Cylinder:           {"⌭", "(=)"},
	diagram.Circle:             {"○", "(o)"},
	diagram.Diamond:            {"◇", "<>"},
	diagram.Hexagon:            {"⬡", "{}"},
	diagram.Parallelogram:      {"▱", "//"},
	diagram.LeanLeft:           {"▰", "\\\\"},
	diagram.Trapezoid:          {"⏢", "/_\\"},
	diagram.InvertedTrapezoid:  {"⏷", "\\_/"},
	diagram.DoubleCircle:       {"◎", "((o))"},
	diagram.Asymmetric:         {"▷", ">"},
	diagram.Ellipse:            {"⬯", "(-)"},
	diagram.Document:           {"▤", "[~]"},
	diagram.Documents:          {"❐", "[~~]"},
	diagram.StackedRectangle:   {"❏", "[[]]"},
	diagram.Triangle:           {"△", "/\\"},
	diagram.FlippedTriangle:    {"▽", "\\/"},
	diagram.SlopedRectangle:    {"◿", "[/]"},
	diagram.Delay:              {"◗", "|)"},
	diagram.HorizontalCylinder: {"⊃", "(])"},
	diagram.LinedCylinder:      {"≣", "(==)"},
	diagram.DataStore:          {"═", "="},
	diagram.Card:               {"◢", "/]"},
	diagram.LinedRectangle:     {"◧", "|["},
	diagram.DividedRectangle:   {"⬒", "[-]"},
	diagram.WindowPane:         {"⊞", "[+]"},
	diagram.LinedDocument:      {"▧", "|~"},
	diagram.TaggedDocument:     {"◪", "[~/"},
	diagram.TaggedRectangle:    {"◲", "[]/"},
	diagram.PaperTape:          {"≈", "~~"},
	diagram.StoredData:         {"⊂", "(("},
	diagram.Display:            {"⊲", "<)"},
	diagram.LoopLimit:          {"⌂", "/-\\"},
	diagram.LeftBrace:          {"{", "{"},
	diagram.RightBrace:         {"}", "}"},
	diagram.Braces:             {"{}", "{..}"},
	diagram.Cloud:              {"☁", "~"},
	diagram.Bang:               {"✸", "!"},
	diagram.Hourglass:          {"⧗", "><"},
	diagram.Bolt:               {"ϟ", "/\\/"},
	diagram.CrossedCircle:      {"⊗", "(x)"},
	diagram.Person:             {"☺", "\\o/"},
	diagram.Boundary:           {"├○", "|-o"},
	diagram.Control:            {"↻", "(>)"},
	diagram.Entity:             {"⍜", "(_)"},
}
