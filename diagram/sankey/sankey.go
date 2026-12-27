// Package sankey describes Sankey diagrams: amounts that flow from one node to another.
package sankey

import (
	"context"
	"sort"
	"strconv"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/lettering"
	"github.com/jacoelho/lines/internal/limit"
	"github.com/jacoelho/lines/internal/validate"
)

// Diagram is a Sankey diagram. Its nodes are the names in the links, in the order of their first mention. In a terminal
// it is a table with the flows out of each node.
type Diagram struct {
	Title          string
	Accessible     diagram.Accessible
	Amounts        Amounts
	Prefix, Suffix string // around each amount
	Links          []Link
	Colors         map[string]diagram.Color // of nodes by name, where they are not to have one of the series
}

// Amounts says whether the drawing shows amounts as numbers.
type Amounts int

// The ways to treat amounts.
const (
	AmountsShown Amounts = iota
	AmountsHidden
)

// Link is one flow. Two links can join the same nodes, but no flow leads back to where it came from.
type Link struct {
	From, To string
	Value    float64 // from 0 to MaxValue
}

// MaxValue is the largest value of a link.
const MaxValue = 1e15

// Arrange places the diagram for a medium.
func (d Diagram) Arrange(ctx context.Context, m diagram.Medium, o diagram.Options) (diagram.Scene, error) {
	if err := ctx.Err(); err != nil {
		return diagram.Scene{}, err
	}
	if err := validate.Medium(m); err != nil {
		return diagram.Scene{}, err
	}
	if err := d.check(o); err != nil {
		return diagram.Scene{}, err
	}
	f, err := d.flow()
	if err != nil {
		return diagram.Scene{}, err
	}
	var s diagram.Scene
	if lettering.InCells(m) {
		s = f.table(m)
	} else if s, err = f.picture(ctx, m); err != nil {
		return diagram.Scene{}, err
	}
	s.Accessible = d.Accessible
	lettering.AddTitle(&s, d.Title, m)
	return s, nil
}

func (d Diagram) check(o diagram.Options) error {
	if err := limit.Edges(len(d.Links), o.MaxEdges); err != nil {
		return err
	}
	if err := validate.Known(d.Amounts, "", AmountsShown, AmountsHidden); err != nil {
		return err
	}
	if len(d.Links) == 0 {
		return &diagram.InvalidError{Reason: "a Sankey diagram needs a link"}
	}
	for _, l := range d.Links {
		if l.From == "" || l.To == "" {
			return &diagram.InvalidError{ID: validate.EdgeName("", l.From, l.To), Reason: "a node has no name"}
		}
		if !(l.Value >= 0 && l.Value <= MaxValue) {
			return &diagram.InvalidError{ID: validate.EdgeName("", l.From, l.To), Reason: "value is not a number from 0 to " + strconv.FormatFloat(MaxValue, 'f', -1, 64)}
		}
	}
	if i, found := Loop(d.Links); found {
		return &diagram.InvalidError{ID: validate.EdgeName("", d.Links[i].From, d.Links[i].To), Reason: "the flow leads back to where it came from"}
	}
	return nil
}

// Loop returns the index of the first link with which the links lead back to a node that they left.
func Loop(links []Link) (index int, found bool) {
	if !loops(links) {
		return 0, false
	}
	return sort.Search(len(links), func(i int) bool { return loops(links[:i+1]) }), true
}

func loops(links []Link) bool {
	nodes, ends := join(links)
	return len(sorted(nodes, ends)) < len(nodes)
}

// node is a name with the links that lead to it and away from it.
type node struct {
	name    string
	in, out []int
	amount  float64 // the larger one of what comes in and what goes out
}

// ends are the nodes that a link joins.
type ends struct{ from, to int }

func fromOf(e ends) int { return e.from }
func toOf(e ends) int   { return e.to }

type flow struct {
	Diagram
	ids     []string // of the links
	nodes   []node
	ends    []ends // of the links
	columns [][]int
}

func join(links []Link) ([]node, []ends) {
	var nodes []node
	index := map[string]int{}
	at := func(name string) int {
		i, known := index[name]
		if !known {
			i = len(nodes)
			index[name] = i
			nodes = append(nodes, node{name: name})
		}
		return i
	}
	joined := make([]ends, len(links))
	for i, l := range links {
		e := ends{from: at(l.From), to: at(l.To)}
		nodes[e.from].out = append(nodes[e.from].out, i)
		nodes[e.to].in = append(nodes[e.to].in, i)
		joined[i] = e
	}
	return nodes, joined
}

// sorted returns the nodes with each one after those that lead to it. It leaves out the nodes behind a loop.
func sorted(nodes []node, links []ends) []int {
	open := make([]int, len(nodes))
	var order []int
	for i, n := range nodes {
		if open[i] = len(n.in); open[i] == 0 {
			order = append(order, i)
		}
	}
	for next := 0; next < len(order); next++ {
		for _, l := range nodes[order[next]].out {
			to := links[l].to
			if open[to]--; open[to] == 0 {
				order = append(order, to)
			}
		}
	}
	return order
}

// flow joins the links of a valid diagram. A node stands in the column after the last one that leads to it, and one that
// leads nowhere in the last column.
func (d Diagram) flow() (flow, error) {
	f := flow{Diagram: d}
	f.nodes, f.ends = join(d.Links)
	column, last := make([]int, len(f.nodes)), 0
	for _, i := range sorted(f.nodes, f.ends) {
		n := &f.nodes[i]
		var in, out float64
		for _, l := range n.in {
			in += d.Links[l].Value
			column[i] = max(column[i], column[f.ends[l].from]+1)
		}
		for _, l := range n.out {
			out += d.Links[l].Value
		}
		n.amount = max(in, out)
		last = max(last, column[i])
	}
	f.columns = make([][]int, last+1)
	for i, n := range f.nodes {
		if len(n.out) == 0 {
			column[i] = last
		}
		f.columns[column[i]] = append(f.columns[column[i]], i)
	}
	var err error
	f.ids, err = validate.NameEdges(make([]string, len(d.Links)), func(i int) string { return validate.EdgeName("", d.Links[i].From, d.Links[i].To) })
	return f, err
}

// style is that of a node and of what leaves it. The colours repeat, because every node has its name beside it.
func (f flow) style(node int) diagram.Style {
	return diagram.Style{Series: node%(diagram.SeriesColors-1) + 1, Fill: f.Colors[f.nodes[node].name]}
}

// digits is how many digits of a sum are exact.
const digits = 15

// written returns an amount as text, and nothing when amounts are hidden.
func (f flow) written(amount float64) string {
	if f.Amounts == AmountsHidden {
		return ""
	}
	if amount >= MaxValue {
		return f.Prefix + strconv.FormatFloat(amount, 'f', 0, 64) + f.Suffix
	}
	return f.Prefix + strconv.FormatFloat(amount, 'g', digits, 64) + f.Suffix
}
