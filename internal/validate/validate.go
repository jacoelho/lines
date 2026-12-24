// Package validate holds the checks that every kind of diagram makes of its value, and the IDs of edges without one.
package validate

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/jacoelho/lines/diagram"
)

const defaultMaxEdges = 5000

// EdgeLimit refuses more edges than the options allow.
func EdgeLimit(edges int, o diagram.Options) error {
	if limit := cmp.Or(o.MaxEdges, defaultMaxEdges); edges > limit {
		return &diagram.InvalidError{Reason: fmt.Sprintf("%d edges, and the limit is %d", edges, limit)}
	}
	return nil
}

// Known refuses a value that is not among those of its type. The ID names the element that has it.
func Known[T ~int](value T, id string, values ...T) error {
	if !slices.Contains(values, value) {
		return &diagram.InvalidError{ID: id, Reason: fmt.Sprintf("%T has no value %d", value, int(value))}
	}
	return nil
}

// Lookup returns what stands for a value, and refuses one that is not among those of its type.
func Lookup[T ~int, V any](of map[T]V, value T, id string) (V, error) {
	found, ok := of[value]
	if !ok {
		return found, Known(value, id)
	}
	return found, nil
}

// EdgeName is what an edge is called in an error before it has a generated ID.
func EdgeName(id, from, to string) string { return cmp.Or(id, from+"->"+to) }

// Medium refuses a medium that cannot measure text.
func Medium(m diagram.Medium) error {
	if m.Measure == nil {
		return &diagram.InvalidError{Reason: "the medium has no function that measures text"}
	}
	return nil
}

// NameEdges gives each empty ID the base name of its edge, with #2 and so on for the next ones.
func NameEdges(ids []string, base func(i int) string) ([]string, error) {
	used := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, twice := used[id]; twice {
			return nil, &diagram.InvalidError{ID: id, Reason: "ID is used for two edges"}
		}
		used[id] = struct{}{}
	}
	named := make([]string, len(ids))
	count := map[string]int{}
	for i, id := range ids {
		for name := base(i); id == ""; {
			count[name]++
			next := name
			if n := count[name]; n > 1 {
				next = fmt.Sprintf("%s#%d", name, n)
			}
			if _, taken := used[next]; !taken {
				id = next
				used[id] = struct{}{}
			}
		}
		named[i] = id
	}
	return named, nil
}
