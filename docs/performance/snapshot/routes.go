//go:build ignore

// Routes records exact routing results and search counts for many placements.
// Copy this same file into both revisions and run it separately from main.go:
//
//	go run docs/performance/snapshot/routes.go -large > routes.json
//
// The default six generated graphs plus ten named cases each use three placement
// seeds and two spreads. -large adds two slow cases at seed 1, spread 0, for 98
// records. There is no timing measurement or wall-clock search deadline.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/jacoelho/lines/diagram"
	"github.com/jacoelho/lines/internal/layout/graph"
	"github.com/jacoelho/lines/internal/layout/place"
	"github.com/jacoelho/lines/internal/layout/route"
)

type routeCase struct {
	name  string
	p     *graph.Problem
	heavy bool
}

type routeRecord struct {
	Case       string              `json:"case"`
	Format     string              `json:"format"`
	MaxWidth   int                 `json:"max_width"`
	Seed       uint64              `json:"seed"`
	Spread     int                 `json:"spread"`
	SHA256     string              `json:"sha256"`
	Searched   int                 `json:"searched"`
	Rects      []graph.Rect        `json:"rects"`
	Flows      []diagram.Direction `json:"flows"`
	Result     route.Result        `json:"result"`
	ErrorKind  string              `json:"error_kind"`
	ErrorStage string              `json:"error_stage"`
	Error      string              `json:"error"`
}

func main() {
	large := flag.Bool("large", false, "also route fan-in 100/right and network 200/down at seed 1, spread 0")
	filter := flag.String("filter", "", "include only named cases containing this substring")
	list := flag.Bool("list", false, "list selected placement names without placing or routing")
	seedText := flag.String("seeds", "1,2,3", "comma-separated placement seeds for the small cases")
	spreadText := flag.String("spreads", "0,2", "comma-separated extra grid spacing for the small cases")
	randomCases := flag.Int("random", 6, "number of deterministic generated problems, 0 to 100")
	flag.Parse()
	if err := routeSnapshots(context.Background(), *large, *filter, *list, *seedText, *spreadText, *randomCases); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func routeSnapshots(ctx context.Context, large bool, filter string, list bool, seedText, spreadText string, randomCases int) error {
	if randomCases < 0 || randomCases > 100 {
		return errors.New("random must be between 0 and 100")
	}
	seeds, err := numbers(seedText)
	if err != nil {
		return fmt.Errorf("seeds: %w", err)
	}
	spreadNumbers, err := numbers(spreadText)
	if err != nil {
		return fmt.Errorf("spreads: %w", err)
	}
	for _, n := range spreadNumbers {
		if n > 8 {
			return errors.New("spreads must be between 0 and 8")
		}
	}
	cases := routeCases(large, randomCases)
	cases = slices.DeleteFunc(cases, func(c routeCase) bool { return !strings.Contains(c.name, filter) })
	if len(cases) == 0 {
		return errors.New("no matching routing cases")
	}
	slices.SortFunc(cases, func(a, b routeCase) int { return strings.Compare(a.name, b.name) })
	var records []routeRecord
	for _, c := range cases {
		caseSeeds, caseSpreads := seeds, spreadNumbers
		if c.heavy {
			caseSeeds, caseSpreads = []uint64{1}, []uint64{0}
		}
		for _, seed := range caseSeeds {
			for _, spread := range caseSpreads {
				name := fmt.Sprintf("%s/seed_%d/spread_%d", c.name, seed, spread)
				if list {
					if _, err := fmt.Fprintln(os.Stdout, name); err != nil {
						return err
					}
					continue
				}
				r, err := captureRoute(ctx, c.p, name, seed, int(spread))
				if err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
				records = append(records, r)
			}
		}
	}
	if list {
		return nil
	}
	slices.SortFunc(records, func(a, b routeRecord) int { return strings.Compare(a.Case, b.Case) })
	return json.MarshalWrite(os.Stdout, records, json.Deterministic(true), jsontext.WithIndent("  "), json.FormatNilSliceAsNull(true))
}

func numbers(text string) ([]uint64, error) {
	var found []uint64
	for _, value := range strings.Split(text, ",") {
		n, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
		if err != nil {
			return nil, err
		}
		found = append(found, n)
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

func captureRoute(ctx context.Context, p *graph.Problem, name string, seed uint64, spread int) (routeRecord, error) {
	r := routeRecord{Case: name, Format: "route", Seed: seed, Spread: spread, Flows: routeFlows(p)}
	var err error
	r.Rects, err = place.Place(ctx, p, place.Attempt{Seed: seed, Spread: place.Steps(spread)})
	if err != nil {
		r.ErrorStage = "place"
	} else {
		r.Result, err = route.Route(ctx, p, r.Rects, r.Flows)
		if err != nil {
			r.ErrorStage = "route"
		}
	}
	if err != nil {
		var invalid *diagram.InvalidError
		r.ErrorKind = "error"
		if errors.As(err, &invalid) {
			r.ErrorKind = "invalid"
		}
		r.Error = err.Error()
	}
	r.Searched = r.Result.Searched
	data, marshalErr := json.Marshal(r.Result, json.Deterministic(true), json.FormatNilSliceAsNull(true))
	if marshalErr != nil {
		return routeRecord{}, marshalErr
	}
	sum := sha256.Sum256(data)
	r.SHA256 = hex.EncodeToString(sum[:])
	return r, nil
}

// Match layout.flows, including inherited container directions and upstream links.
func routeFlows(p *graph.Problem) []diagram.Direction {
	inside := p.Directions()
	found := make([]diagram.Direction, len(p.Links))
	for i, link := range p.Links {
		common := p.Items[link.From].Parent
		for common != graph.NoItem && common != link.To && !p.Ancestor(common, link.To) {
			common = p.Items[common].Parent
		}
		flow := p.Direction
		if common != graph.NoItem {
			flow = inside[common]
		}
		if link.Flow == graph.Upstream {
			switch flow {
			case diagram.Right:
				flow = diagram.Left
			case diagram.Left:
				flow = diagram.Right
			case diagram.Down:
				flow = diagram.Up
			case diagram.Up:
				flow = diagram.Down
			}
		}
		found[i] = flow
	}
	return found
}

func routeCases(large bool, randomCases int) []routeCase {
	cases := []routeCase{
		{name: "simple", p: directChain(6)},
		{name: "fan_in/25/right", p: directFan(25, diagram.Right)},
		{name: "fan_in/25/down", p: directFan(25, diagram.Down)},
		{name: "network/25/down", p: directNetwork(25, diagram.Down)},
		{name: "network/25/free", p: directNetwork(25, diagram.Free)},
		{name: "bundles", p: directBundles()},
		{name: "nested/image", p: directNested(graph.Size{Width: 40, Height: 24})},
		{name: "nested/terminal", p: directNested(graph.Size{Width: 4, Height: 3})},
		{name: "narrow_targets", p: directNarrow()},
		{name: "bars_rules_slants", p: directBars()},
	}
	for seed := range randomCases {
		cases = append(cases, routeCase{name: fmt.Sprintf("random/%02d", seed), p: directRandom(uint64(seed))})
	}
	if large {
		cases = append(cases,
			routeCase{name: "fan_in/100/right", p: directFan(100, diagram.Right), heavy: true},
			routeCase{name: "network/200/down", p: directNetwork(200, diagram.Down), heavy: true},
		)
	}
	return cases
}

func directProblem(count int, direction diagram.Direction) *graph.Problem {
	p := &graph.Problem{Items: make([]graph.Item, count), Direction: direction, Gap: graph.Size{Width: 40, Height: 40}}
	for i := range p.Items {
		p.Items[i] = graph.Item{ID: fmt.Sprintf("n%d", i), Parent: graph.NoItem, Size: graph.Size{Width: 100, Height: 60}}
	}
	return p
}

func appendLink(p *graph.Problem, from, to int) {
	p.Links = append(p.Links, graph.Link{ID: fmt.Sprintf("e%d", len(p.Links)), From: graph.ItemIndex(from), To: graph.ItemIndex(to)})
}

func directChain(count int) *graph.Problem {
	p := directProblem(count, diagram.Down)
	for i := 1; i < count; i++ {
		appendLink(p, i-1, i)
	}
	return p
}

func directFan(count int, direction diagram.Direction) *graph.Problem {
	p := directProblem(count, direction)
	for i := 1; i < count; i++ {
		appendLink(p, i, 0)
	}
	return p
}

func directNetwork(count int, direction diagram.Direction) *graph.Problem {
	p := directProblem(count, direction)
	random := rand.New(rand.NewPCG(1, 2))
	for range count * 5 / 2 {
		a := random.IntN(count)
		appendLink(p, a, min(count-1, a+1+random.IntN(20)))
	}
	return p
}

func directBundles() *graph.Problem {
	p := directProblem(4, diagram.Right)
	for i := range 9 {
		from, to := 0, 1
		if i >= 6 {
			from, to = to, from
		}
		appendLink(p, from, to)
		p.Links[i].Labels = []graph.Tag{{Size: graph.Size{Width: 36 + 12*(i%3), Height: 12}, At: graph.Position(i % 3)}}
		p.Links[i].HeadSize = graph.Size{Width: 8 + i%3*4, Height: 12}
	}
	for _, pair := range [][2]int{{0, 0}, {1, 1}, {0, 2}, {1, 3}, {2, 3}} {
		appendLink(p, pair[0], pair[1])
	}
	return p
}

func directNested(gap graph.Size) *graph.Problem {
	p := directProblem(9, diagram.Right)
	p.Gap = gap
	for i := range p.Items {
		p.Items[i].Size = graph.Size{Width: 3 * gap.Width, Height: 2 * gap.Height}
	}
	for i, direction := range []diagram.Direction{diagram.Right, diagram.Up, diagram.Left} {
		p.Items[i].Kind, p.Items[i].Direction = graph.Container, direction
		p.Items[i].Heading = graph.Size{Width: 2 * gap.Width, Height: max(1, gap.Height/2)}
		if i > 0 {
			p.Items[i].Parent = graph.ItemIndex(i - 1)
		}
	}
	p.Items[4].Parent = 0
	p.Items[5].Parent, p.Items[6].Parent = 1, 1
	p.Items[7].Parent = 2
	for _, pair := range [][2]int{{3, 0}, {3, 1}, {0, 5}, {4, 5}, {5, 7}, {7, 4}, {6, 0}, {5, 8}, {2, 8}, {3, 3}} {
		appendLink(p, pair[0], pair[1])
	}
	for i := range p.Links {
		if i%3 == 0 {
			p.Links[i].Labels = []graph.Tag{{Size: graph.Size{Width: gap.Width, Height: max(1, gap.Height/2)}}}
		}
	}
	return p
}

func directNarrow() *graph.Problem {
	p := directProblem(4, diagram.Down)
	p.Gap = graph.Size{Width: 4, Height: 3}
	for i, size := range []graph.Size{{Width: 1, Height: 1}, {Width: 1, Height: 6}, {Width: 6, Height: 1}, {Width: 6, Height: 5}} {
		p.Items[i].Size = size
	}
	for _, pair := range [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 0}, {2, 0}, {3, 3}} {
		appendLink(p, pair[0], pair[1])
	}
	return p
}

func directBars() *graph.Problem {
	p := directProblem(5, diagram.Right)
	p.Gap = graph.Size{Width: 40, Height: 24}
	p.Items[0].LongSides = true
	p.Items[0].Size = graph.Size{Width: 180, Height: 12}
	p.Items[1].Rules = []int{20, 40}
	p.Items[2].Slants = func(size graph.Size, point graph.Point) bool {
		if point.X == 0 || point.X == size.Width {
			return point.Y != size.Height/2
		}
		return point.X != size.Width/2
	}
	p.Items[2].Rigid = true
	for _, pair := range [][2]int{{0, 1}, {0, 2}, {1, 3}, {2, 3}, {3, 4}, {4, 0}, {1, 1}} {
		appendLink(p, pair[0], pair[1])
	}
	p.Links[5].Flow = graph.Upstream
	return p
}

func directRandom(seed uint64) *graph.Problem {
	random := rand.New(rand.NewPCG(seed+31, 7))
	gap := graph.Size{Width: 40, Height: 24}
	if seed%2 == 0 {
		gap = graph.Size{Width: 4, Height: 3}
	}
	p := &graph.Problem{Gap: gap, Direction: []diagram.Direction{diagram.Free, diagram.Down, diagram.Up, diagram.Right, diagram.Left}[seed%5]}
	containers := random.IntN(3)
	for i := range containers {
		parent := graph.NoItem
		if i > 0 && random.IntN(2) == 0 {
			parent = 0
		}
		p.Items = append(p.Items, graph.Item{ID: fmt.Sprintf("c%d", i), Parent: parent, Kind: graph.Container, Heading: graph.Size{Width: gap.Width, Height: gap.Height / 2}})
	}
	first, leaves := len(p.Items), 4+random.IntN(6)
	for i := range leaves {
		parent := graph.NoItem
		if containers > 0 && random.IntN(3) > 0 {
			parent = graph.ItemIndex(random.IntN(containers))
		}
		p.Items = append(p.Items, graph.Item{
			ID: fmt.Sprintf("n%d", i), Parent: parent,
			Size: graph.Size{Width: 2*gap.Width + random.IntN(3*gap.Width), Height: max(3, gap.Height+random.IntN(gap.Height))},
		})
	}
	for i := range leaves + random.IntN(5) {
		appendLink(p, first+random.IntN(leaves), first+random.IntN(leaves))
		if random.IntN(3) == 0 {
			p.Links[i].Labels = []graph.Tag{{Size: graph.Size{Width: gap.Width, Height: max(1, gap.Height/2)}, At: graph.Position(random.IntN(3))}}
		}
		if random.IntN(5) == 0 {
			p.Links[i].Flow = graph.Upstream
		}
	}
	return p
}
