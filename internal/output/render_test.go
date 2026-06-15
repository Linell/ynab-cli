package output

import (
	"strings"
	"testing"
)

func TestParseFormat(t *testing.T) {
	cases := map[string]Format{
		"":      FormatTable,
		"table": FormatTable,
		"json":  FormatJSON,
	}
	for in, want := range cases {
		got, err := ParseFormat(in)
		if err != nil || got != want {
			t.Errorf("ParseFormat(%q) = %q, %v; want %q, nil", in, got, err, want)
		}
	}
	if _, err := ParseFormat("xml"); err == nil {
		t.Error("ParseFormat(\"xml\") expected error, got nil")
	}
}

func TestTable(t *testing.T) {
	cases := []struct {
		name    string
		headers []string
		rows    [][]string
		aligns  []Align
		want    string
	}{
		{
			// Last column is never padded, so a single column stays flush left.
			name:    "single column",
			headers: []string{"ID"},
			rows:    [][]string{{"a"}, {"bbb"}},
			want:    "ID\na\nbbb\n",
		},
		{
			// Left columns pad to their width, then a two-space gutter follows.
			name:    "two left columns",
			headers: []string{"A", "B"},
			rows:    [][]string{{"xx", "y"}},
			want:    "A   B\nxx  y\n",
		},
		{
			// A right-aligned final column pads before the value so it ends flush.
			name:    "right aligned amount",
			headers: []string{"N", "AMT"},
			rows:    [][]string{{"x", "5"}},
			aligns:  []Align{AlignLeft, AlignRight},
			want:    "N  AMT\nx    5\n",
		},
		{
			// A row missing its trailing cell must not leave trailing spaces.
			name:    "short row trimmed",
			headers: []string{"A", "B"},
			rows:    [][]string{{"x"}},
			want:    "A  B\nx\n",
		},
		{
			// Width is counted in runes, not bytes: "é" is one column wide, so the
			// second column still lines up under the header.
			name:    "multibyte width",
			headers: []string{"A", "B"},
			rows:    [][]string{{"é", "y"}},
			want:    "A  B\né  y\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var b strings.Builder
			r := &Renderer{W: &b, Format: FormatTable}
			if err := r.Table(c.headers, c.rows, c.aligns...); err != nil {
				t.Fatalf("Table error: %v", err)
			}
			if got := b.String(); got != c.want {
				t.Errorf("Table output mismatch:\ngot:  %q\nwant: %q", got, c.want)
			}
		})
	}
}
