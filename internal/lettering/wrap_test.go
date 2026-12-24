package lettering

import (
	"slices"
	"testing"
	"unicode/utf8"
)

func TestWrapBreaksWordsOnlyAfterSlashes(t *testing.T) {
	for _, c := range []struct {
		name, text string
		limit      int
		want       []string
	}{
		{"no limit", "a pkg/sql/sem", 0, []string{"a pkg/sql/sem"}},
		{"fits", "a pkg/sql/sem", 13, []string{"a pkg/sql/sem"}},
		{"space first", "read and/or write", 10, []string{"read", "and/or", "write"}},
		{"slash inside a long word", "~ pkg/sql/sem", 10, []string{"~ pkg/sql/", "sem"}},
		{"no room beside the word before", "~ pkg/sql/sem", 5, []string{"~", "pkg/", "sql/", "sem"}},
		{"piece stays whole", "pkg/builtins", 4, []string{"pkg/", "builtins"}},
		{"slash at the end", "pkg/builtins/", 4, []string{"pkg/", "builtins/"}},
		{"slashes together", "https://x.io/a", 7, []string{"https://", "x.io/a"}},
		{"slash at the start", "/usr/bin", 3, []string{"/usr/", "bin"}},
		{"only slashes", "a //", 2, []string{"a", "//"}},
		{"line breaks stay", "a\nb c", 1, []string{"a", "b", "c"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Wrap(c.text, c.limit, utf8.RuneCountInString); !slices.Equal(got, c.want) {
				t.Errorf("Wrap(%q, %d) = %q, want %q", c.text, c.limit, got, c.want)
			}
		})
	}
}
